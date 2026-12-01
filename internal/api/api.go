package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"strings"
	"time"

	"github.com/ellanetworks/psap/internal/tracing"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
)

type Config struct {
	Frontend        fs.FS
	Ready           func(ctx context.Context) []Check
	Metrics         prometheus.Gatherer
	Requests        *RequestMetrics
	Texts           textStore
	Messaging       Messaging
	AML             amlStore
	SMSCs           smscStore
	Sessions        SessionView
	SecureTransport bool
	TracerProvider  trace.TracerProvider
	Now             func() time.Time
	Logger          *slog.Logger
}

func NewHandler(cfg Config) http.Handler {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}

	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	mux := http.NewServeMux()

	for _, rt := range routes(cfg) {
		mux.Handle(rt.pattern, cfg.Requests.instrument(rt.pattern, rt.handler))
	}

	if cfg.Frontend != nil {
		mux.Handle("GET /", Frontend(cfg.Frontend))
	}

	return traced(cfg, securityHeaders(cfg, http.NewCrossOriginProtection().Handler(mux)))
}

var untraced = map[string]bool{"/api/v1/livez": true, "/api/v1/readyz": true, "/api/v1/metrics": true}

func traced(cfg Config, next http.Handler) http.Handler {
	if cfg.TracerProvider == nil {
		return next
	}

	route := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)

		if i := strings.IndexByte(r.Pattern, '/'); i >= 0 {
			trace.SpanFromContext(r.Context()).SetAttributes(semconv.HTTPRoute(r.Pattern[i:]))
		}
	})

	return otelhttp.NewHandler(route, "",
		otelhttp.WithTracerProvider(cfg.TracerProvider),
		otelhttp.WithPropagators(tracing.Propagator),
		otelhttp.WithPublicEndpointFn(func(*http.Request) bool { return true }),
		otelhttp.WithFilter(func(r *http.Request) bool {
			return strings.HasPrefix(r.URL.Path, "/api/") && !untraced[r.URL.Path] && !strings.HasPrefix(r.URL.Path, "/api/v1/pprof/")
		}),
	)
}

func securityHeaders(cfg Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")

		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}

		if cfg.SecureTransport {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}

		next.ServeHTTP(w, r)
	})
}

type route struct {
	pattern string
	handler http.Handler
}

func routes(cfg Config) []route {
	return []route{
		{"GET /api/v1/livez", livez()},
		{"GET /api/v1/readyz", readyz(cfg)},
		{"GET /api/v1/status", getStatus(cfg)},
		{"GET /api/v1/openapi.yaml", openAPISpec()},
		{"GET /api/v1/metrics", getMetrics(cfg)},

		{"GET /api/v1/texts", listTexts(cfg)},
		{"POST /api/v1/texts", sendText(cfg)},
		{"DELETE /api/v1/texts", deleteTexts(cfg)},
		{"GET /api/v1/texts/{id}", getText(cfg)},
		{"GET /api/v1/texts/conversations", listConversations(cfg)},
		{"GET /api/v1/texts/counts", countTexts(cfg)},
		{"GET /api/v1/texts/retention", getTextRetention(cfg)},
		{"PUT /api/v1/texts/retention", updateTextRetention(cfg)},

		{"GET /api/v1/aml", listAMLReports(cfg)},
		{"GET /api/v1/aml/{id}", getAMLReport(cfg)},

		{"GET /api/v1/smscs", listSMSCs(cfg)},
		{"POST /api/v1/smscs", createSMSC(cfg)},
		{"GET /api/v1/smscs/{name}", getSMSC(cfg)},
		{"PUT /api/v1/smscs/{name}", updateSMSC(cfg)},
		{"DELETE /api/v1/smscs/{name}", deleteSMSC(cfg)},

		{"GET /api/v1/pprof/{$}", http.HandlerFunc(pprof.Index)},
		{"GET /api/v1/pprof/allocs", pprof.Handler("allocs")},
		{"GET /api/v1/pprof/goroutine", pprof.Handler("goroutine")},
		{"GET /api/v1/pprof/heap", pprof.Handler("heap")},
		{"GET /api/v1/pprof/threadcreate", pprof.Handler("threadcreate")},
		{"GET /api/v1/pprof/cmdline", http.HandlerFunc(pprof.Cmdline)},
		{"GET /api/v1/pprof/profile", http.HandlerFunc(pprof.Profile)},
		{"GET /api/v1/pprof/symbol", http.HandlerFunc(pprof.Symbol)},
		{"POST /api/v1/pprof/symbol", http.HandlerFunc(pprof.Symbol)},
		{"GET /api/v1/pprof/trace", http.HandlerFunc(pprof.Trace)},
	}
}
