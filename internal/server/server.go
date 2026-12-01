package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/config"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/esme"
	"github.com/ellanetworks/psap/internal/tracing"
	"github.com/ellanetworks/psap/version"
	"github.com/ellanetworks/smsc/smpp"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	versioncollector "github.com/prometheus/client_golang/prometheus/collectors/version"
	"go.opentelemetry.io/otel/trace"
)

const (
	shutdownTimeout        = 5 * time.Second
	tracingShutdownTimeout = 5 * time.Second
	readHeaderTimeout      = 10 * time.Second
	readTimeout            = 30 * time.Second
	writeTimeout           = 5 * time.Minute
	idleTimeout            = 2 * time.Minute
	maxHeaderBytes         = 64 << 10
	databaseUnavailable    = "the database does not answer"
	CheckDatabase          = "database"
)

type Config struct {
	Listener       net.Listener
	TLS            *tls.Config
	DBPath         string
	Frontend       fs.FS
	Telemetry      config.Telemetry
	TracerProvider trace.TracerProvider
	Logger         *slog.Logger
}

func Run(ctx context.Context, cfg Config) (err error) {
	owned := false

	defer func() {
		if !owned && cfg.Listener != nil {
			_ = cfg.Listener.Close()
		}
	}()

	tp, shutdownTracing, err := newTracerProvider(ctx, cfg)
	if err != nil {
		return err
	}

	defer func() {
		tracingCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tracingShutdownTimeout)
		defer cancel()

		if err := shutdownTracing(tracingCtx); err != nil {
			cfg.Logger.WarnContext(tracingCtx, "failed to export the last spans", slog.Any("error", err))
		}
	}()

	database, err := db.Open(ctx, cfg.DBPath, db.WithTracerProvider(tp))
	if err != nil {
		return err
	}

	defer func() {
		if cerr := database.Close(); cerr != nil {
			err = errors.Join(err, fmt.Errorf("close database: %w", cerr))
		}
	}()

	requests := api.NewRequestMetrics()

	esmes := esme.New(esme.Config{Handler: acknowledge{logger: cfg.Logger}, Logger: cfg.Logger})

	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()

		esmes.Close(closeCtx)
	}()

	store := reconciling{DB: database, esmes: esmes, logger: cfg.Logger}
	store.reconcile(ctx)

	srv := &http.Server{
		Handler: api.NewHandler(api.Config{
			Frontend:        cfg.Frontend,
			Ready:           readiness(database, cfg.Logger),
			Metrics:         newRegistry(database, requests, esmes.Collectors()...),
			Requests:        requests,
			Texts:           database,
			SMSCs:           store,
			Sessions:        esmes,
			SecureTransport: cfg.TLS != nil,
			TracerProvider:  tp,
			Logger:          cfg.Logger,
		}),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		TLSConfig:         cfg.TLS,
	}

	served := make(chan error, 1)

	go func() {
		if cfg.TLS != nil {
			served <- srv.ServeTLS(cfg.Listener, "", "")
			return
		}

		served <- srv.Serve(cfg.Listener)
	}()

	owned = true

	v := version.Get()

	cfg.Logger.InfoContext(ctx, "psap started", slog.String("version", v.Version), slog.String("revision", v.Revision),
		slog.String("api", cfg.Listener.Addr().String()), slog.Bool("tls", cfg.TLS != nil), slog.String("db", cfg.DBPath))

	var failed error

	select {
	case <-ctx.Done():
	case err := <-served:
		failed = fmt.Errorf("serve api: %w", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		cfg.Logger.ErrorContext(shutdownCtx, "api shutdown", slog.Any("error", err))

		if err := srv.Close(); err != nil {
			cfg.Logger.ErrorContext(shutdownCtx, "api close", slog.Any("error", err))
		}
	}

	if failed != nil {
		return failed
	}

	cfg.Logger.InfoContext(shutdownCtx, "psap stopped")

	return nil
}

func newTracerProvider(ctx context.Context, cfg Config) (trace.TracerProvider, func(context.Context) error, error) {
	none := func(context.Context) error { return nil }

	switch {
	case cfg.TracerProvider != nil:
		return cfg.TracerProvider, none, nil
	case !cfg.Telemetry.Enabled:
		return nil, none, nil
	}

	tp, err := tracing.NewProvider(ctx, cfg.Telemetry.OTLPEndpoint, version.Get().Version, cfg.Logger)
	if err != nil {
		return nil, nil, fmt.Errorf("start tracing: %w", err)
	}

	return tp, tp.Shutdown, nil
}

func readiness(database *db.DB, logger *slog.Logger) func(ctx context.Context) []api.Check {
	return func(ctx context.Context) []api.Check {
		check := api.Check{Name: CheckDatabase, OK: true}

		if err := database.Ping(ctx); err != nil {
			logger.WarnContext(ctx, "readiness check failed", slog.String("check", CheckDatabase), slog.Any("error", err))
			check = api.Check{Name: CheckDatabase, Detail: databaseUnavailable}
		}

		return []api.Check{check}
	}
}

func newRegistry(database *db.DB, requests *api.RequestMetrics, more ...prometheus.Collector) *prometheus.Registry {
	v := version.Get()

	build := prometheus.Labels{"version": v.Version}
	if v.Revision != "" {
		build["revision"] = v.Revision
	}

	registry := prometheus.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		versioncollector.NewCollector("ellapsap", versioncollector.WithExtraConstLabels(build)),
	)
	registry.MustRegister(database.Collectors()...)
	registry.MustRegister(requests.Collectors()...)
	registry.MustRegister(more...)

	return registry
}

type reconciling struct {
	*db.DB
	esmes  *esme.Manager
	logger *slog.Logger
}

func (r reconciling) reconcile(ctx context.Context) {
	ctx = context.WithoutCancel(ctx)

	smscs, err := r.ListSMSCs(ctx)
	if err != nil {
		r.logger.ErrorContext(ctx, "failed to read the SMSCs", slog.Any("error", err))
		return
	}

	if err := r.esmes.Apply(ctx, smscs); err != nil {
		r.logger.ErrorContext(ctx, "failed to apply the SMSCs", slog.Any("error", err))
	}
}

func (r reconciling) CreateSMSC(ctx context.Context, s db.SMSC) (db.SMSC, error) {
	out, err := r.DB.CreateSMSC(ctx, s)
	if err == nil {
		r.reconcile(ctx)
	}

	return out, err
}

func (r reconciling) UpdateSMSC(ctx context.Context, s db.SMSC) error {
	err := r.DB.UpdateSMSC(ctx, s)
	if err == nil {
		r.reconcile(ctx)
	}

	return err
}

func (r reconciling) DeleteSMSC(ctx context.Context, name string) error {
	err := r.DB.DeleteSMSC(ctx, name)
	if err == nil {
		r.reconcile(ctx)
	}

	return err
}

type acknowledge struct {
	logger *slog.Logger
}

func (a acknowledge) Deliver(ctx context.Context, o esme.Origin, _ *smpp.Session, m *smpp.DeliverSM) smpp.Response {
	a.logger.InfoContext(ctx, "text received", slog.String("smsc", o.SMSC), slog.String("account", o.Account),
		slog.String("destination", m.Destination.Addr),
		slog.Int("priority_flag", int(m.PriorityFlag)), slog.Int("data_coding", int(m.DataCoding)))

	return smpp.Response{Status: smpp.StatusOK, PDU: &smpp.DeliverSMResp{}}
}
