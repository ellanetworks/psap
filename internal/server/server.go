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
	"sync"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/config"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/esme"
	"github.com/ellanetworks/psap/internal/oidc"
	"github.com/ellanetworks/psap/internal/texts"
	"github.com/ellanetworks/psap/internal/tracing"
	"github.com/ellanetworks/psap/version"
	"github.com/ellanetworks/smsc/smpp"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	versioncollector "github.com/prometheus/client_golang/prometheus/collectors/version"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/crypto/bcrypt"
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
	BcryptCost     int
	Logger         *slog.Logger
}

func Run(ctx context.Context, cfg Config) (err error) {
	owned := false

	defer func() {
		if !owned && cfg.Listener != nil {
			_ = cfg.Listener.Close()
		}
	}()

	if c := cfg.BcryptCost; c != 0 && (c < bcrypt.MinCost || c > bcrypt.MaxCost) {
		return fmt.Errorf("bcrypt cost %d is out of range [%d, %d]", c, bcrypt.MinCost, bcrypt.MaxCost)
	}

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

	secrets, err := database.InitSecrets(ctx)
	if err != nil {
		return fmt.Errorf("read the secrets: %w", err)
	}

	oidcSettings, err := database.GetOIDC(ctx)
	if err != nil {
		return fmt.Errorf("read the OIDC settings: %w", err)
	}

	requests := api.NewRequestMetrics()

	notifier := texts.NewNotifier()
	handler := &deliverer{}
	esmes := esme.New(esme.Config{Handler: handler, Logger: cfg.Logger})
	messaging := texts.New(texts.Config{Store: database, Sender: esmes, Notifier: notifier, Logger: cfg.Logger})
	handler.texts = messaging

	maintenanceCtx, stopMaintenance := context.WithCancel(context.WithoutCancel(ctx))

	var maintenance sync.WaitGroup

	maintenance.Go(func() { maintain(maintenanceCtx, database, messaging, cfg.Logger) })

	defer func() {
		stopMaintenance()
		maintenance.Wait()
	}()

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
			Metrics:         newRegistry(database, requests, append(esmes.Collectors(), messaging.Collectors()...)...),
			Requests:        requests,
			Texts:           database,
			Messaging:       messaging,
			AML:             database,
			SMSCs:           store,
			Sessions:        esmes,
			Auth:            database,
			OIDC:            oidc.NewLive(database, oidcSettings),
			OIDCCookieKey:   func() []byte { return secrets.OIDCCookieKey },
			JWTSecret:       func() []byte { return secrets.JWT },
			BcryptCost:      cfg.BcryptCost,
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

type deliverer struct {
	texts *texts.Service
}

func (d *deliverer) Deliver(ctx context.Context, o esme.Origin, s *smpp.Session, m *smpp.DeliverSM) smpp.Response {
	return d.texts.Deliver(ctx, o, s, m)
}

const maintenanceInterval = 30 * time.Second

func maintain(ctx context.Context, database *db.DB, messaging *texts.Service, logger *slog.Logger) {
	t := time.NewTicker(maintenanceInterval)
	defer t.Stop()

	for {
		messaging.Expire(ctx)

		if r, err := database.GetTextRetention(ctx); err != nil {
			logger.WarnContext(ctx, "failed to read the text retention", slog.Any("error", err))
		} else if n, err := database.DeleteTexts(ctx, time.Now().Add(-time.Duration(r.MaxAgeDays)*24*time.Hour)); err != nil {
			logger.WarnContext(ctx, "failed to delete old texts", slog.Any("error", err))
		} else if n > 0 {
			logger.InfoContext(ctx, "old texts deleted", slog.Int64("texts", n))
		}

		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
