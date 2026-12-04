package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"strings"
	"time"

	"github.com/ellanetworks/psap/internal/oidc"
	"github.com/ellanetworks/psap/internal/tracing"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
)

type Config struct {
	ElementID       string
	AgencyID        string
	Map             Map
	Frontend        fs.FS
	Ready           func(ctx context.Context) []Check
	Metrics         prometheus.Gatherer
	Requests        *RequestMetrics
	Incidents       incidentStore
	Texts           textStore
	Messaging       Messaging
	AML             amlStore
	SMSCs           smscStore
	SIPTrunks       sipTrunkStore
	Calls           callStore
	Queue           queueStore
	Voice           Voice
	Sessions        SessionView
	Auth            authStore
	Audit           auditStore
	OIDC            oidcProvider
	OIDCCookieKey   func() []byte
	JWTSecret       func() []byte
	BcryptCost      int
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

	if cfg.AgencyID == "" {
		cfg.AgencyID = cfg.ElementID
	}

	a := newAuth(cfg)
	mux := http.NewServeMux()

	for _, rt := range routes(cfg, a) {
		h := rt.handler
		if rt.perm != public {
			h = a.authenticate(a.authorize(rt.perm, h))
		}

		mux.Handle(rt.pattern, cfg.Requests.instrument(rt.pattern, h))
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
	perm    permission
	handler http.Handler
}

func routes(cfg Config, a *auth) []route {
	return []route{
		{"GET /api/v1/livez", public, livez()},
		{"GET /api/v1/readyz", public, readyz(cfg)},
		{"GET /api/v1/status", public, getStatus(cfg)},
		{"GET /api/v1/openapi.yaml", public, openAPISpec()},
		{"GET /api/v1/metrics", public, getMetrics(cfg)},
		{"POST /api/v1/init", public, initialize(a)},
		{"POST /api/v1/auth/login", public, login(a)},
		{"POST /api/v1/auth/refresh", public, refresh(a)},
		{"POST /api/v1/auth/logout", public, logout(a)},
		{"GET /api/v1/auth/oidc", public, getOIDCLogin(cfg)},
		{"GET /api/v1/auth/oidc/login", public, startOIDCLogin(a)},
		{"GET " + oidc.CallbackPath, public, oidcCallback(a)},

		{"GET /api/v1/users/me", permSelf, getMyUser(a)},
		{"GET /api/v1/map", permSelf, getMap(cfg)},
		{"PUT /api/v1/users/me/password", permSelf, a.needsLogin(updateMyPassword(a))},
		{"GET /api/v1/users/me/api-tokens", permManageUsers, listAPITokens(a, myself(cfg))},
		{"POST /api/v1/users/me/api-tokens", permManageUsers, a.needsLogin(createAPIToken(a, myself(cfg)))},
		{"DELETE /api/v1/users/me/api-tokens/{id}", permManageUsers, deleteAPIToken(a, myself(cfg))},

		{"GET /api/v1/oidc", permReadOIDC, getOIDC(cfg)},
		{"PUT /api/v1/oidc", permUpdateOIDC, a.needsLogin(updateOIDC(a))},

		{"GET /api/v1/queue", permHandleIncidents, getQueue(a)},
		{"GET /api/v1/queue/settings", permConfigure, getQueueSettings(cfg)},
		{"PUT /api/v1/queue/settings", permConfigure, updateQueueSettings(a)},
		{"GET /api/v1/call-takers", permManageUsers, listCallTakers(a)},
		{"PUT /api/v1/users/me/availability", permHandleIncidents, updateMyAvailability(a)},
		{"PUT /api/v1/users/{email}/availability", permManageUsers, updateUserAvailability(a)},
		{"GET /api/v1/incidents", permReadIncidents, listIncidents(cfg)},
		{"POST /api/v1/incidents", permHandleIncidents, createIncident(a)},
		{"DELETE /api/v1/incidents", permConfigure, deleteIncidents(a)},
		{"GET /api/v1/incidents/counts", permHandleIncidents, countIncidents(cfg)},
		{"GET /api/v1/incidents/codes", permHandleIncidents, getIncidentCodes(cfg)},
		{"GET /api/v1/incidents/retention", permConfigure, getRetention(cfg)},
		{"PUT /api/v1/incidents/retention", permConfigure, updateRetention(a)},
		{"GET /api/v1/incidents/{id}", permHandleIncidents, getIncident(cfg)},
		{"GET /api/v1/incidents/{id}/aml", permHandleIncidents, listIncidentAML(cfg)},
		{"PUT /api/v1/incidents/{id}/location", permHandleIncidents, setIncidentLocation(a)},
		{"DELETE /api/v1/incidents/{id}/location", permHandleIncidents, clearIncidentLocation(a)},
		{"PUT /api/v1/incidents/{id}/type", permHandleIncidents, setIncidentType(a)},
		{"GET /api/v1/incidents/{id}/entries", permHandleIncidents, listIncidentEntries(cfg)},
		{"GET /api/v1/incidents/{id}/notes", permHandleIncidents, listIncidentNotes(cfg)},
		{"GET /IncidentData/v1/incidents/{id}", permReadIncidents, retrieveEIDO(a)},
		{"GET /IncidentData/Versions", public, incidentDataVersions()},
		{"POST /api/v1/incidents/{id}/notes", permHandleIncidents, addIncidentNote(a)},
		{"POST /api/v1/incidents/{id}/close", permHandleIncidents, closeIncident(a)},
		{"POST /api/v1/incidents/{id}/merge", permHandleIncidents, mergeIncident(a)},
		{"POST /api/v1/incidents/{id}/reopen", permHandleIncidents, reopenIncident(a)},
		{"POST /api/v1/incidents/{id}/call", permHandleIncidents, callFromIncident(a)},

		{"GET /api/v1/calls", permHandleIncidents, listCalls(cfg)},
		{"GET /api/v1/calls/counts", permHandleIncidents, countCalls(cfg)},
		{"GET /api/v1/calls/{id}", permHandleIncidents, getCall(cfg)},
		{"POST /api/v1/calls/{id}/answer", permHandleIncidents, answerCall(a)},
		{"POST /api/v1/calls/{id}/hangup", permHandleIncidents, hangUpCall(a)},
		{"POST /api/v1/calls/{id}/callback", permHandleIncidents, callBack(a)},
		{"POST /api/v1/calls/{id}/cut-off", permHandleIncidents, markCallCutOff(a)},

		{"GET /api/v1/texts", permHandleIncidents, listTexts(cfg)},
		{"POST /api/v1/texts", permHandleIncidents, sendText(a)},
		{"GET /api/v1/texts/{id}", permHandleIncidents, getText(cfg)},
		{"GET /api/v1/texts/counts", permHandleIncidents, countTexts(cfg)},

		{"GET /api/v1/aml", permHandleIncidents, listAMLReports(cfg)},
		{"GET /api/v1/aml/{id}", permHandleIncidents, getAMLReport(cfg)},

		{"GET /api/v1/smscs", permConfigure, listSMSCs(cfg)},
		{"POST /api/v1/smscs", permConfigure, createSMSC(a)},
		{"GET /api/v1/smscs/{name}", permConfigure, getSMSC(cfg)},
		{"PUT /api/v1/smscs/{name}", permConfigure, updateSMSC(a)},
		{"DELETE /api/v1/smscs/{name}", permConfigure, deleteSMSC(a)},

		{"GET /api/v1/sip-trunks", permConfigure, listSIPTrunks(cfg)},
		{"POST /api/v1/sip-trunks", permConfigure, createSIPTrunk(a)},
		{"GET /api/v1/sip-trunks/{name}", permConfigure, getSIPTrunk(cfg)},
		{"PUT /api/v1/sip-trunks/{name}", permConfigure, updateSIPTrunk(a)},
		{"DELETE /api/v1/sip-trunks/{name}", permConfigure, deleteSIPTrunk(a)},

		{"GET /api/v1/logs/audit", permReadAudit, listAuditLogs(cfg)},
		{"GET /api/v1/logs/audit/filters", permReadAudit, listAuditFilters(cfg)},
		{"GET /api/v1/logs/audit/retention", permReadAudit, getAuditRetention(cfg)},
		{"PUT /api/v1/logs/audit/retention", permConfigure, updateAuditRetention(a)},

		{"GET /api/v1/users", permManageUsers, a.needsLogin(listUsers(a))},
		{"POST /api/v1/users", permManageUsers, a.needsLogin(createUser(a))},
		{"GET /api/v1/users/{email}", permManageUsers, a.needsLogin(getUser(a))},
		{"PUT /api/v1/users/{email}", permManageUsers, a.needsLogin(updateUser(a))},
		{"DELETE /api/v1/users/{email}", permManageUsers, a.needsLogin(deleteUser(a))},
		{"PUT /api/v1/users/{email}/password", permManageUsers, a.needsLogin(updateUserPassword(a))},
		{"DELETE /api/v1/users/{email}/password", permManageUsers, a.needsLogin(deleteUserPassword(a))},
		{"DELETE /api/v1/users/{email}/oidc", permManageUsers, a.needsLogin(deleteUserOIDCLink(a))},
		{"GET /api/v1/users/{email}/api-tokens", permManageUsers, a.needsLogin(listAPITokens(a, userOfPath(cfg)))},
		{"POST /api/v1/users/{email}/api-tokens", permManageUsers, a.needsLogin(createAPIToken(a, userOfPath(cfg)))},
		{"DELETE /api/v1/users/{email}/api-tokens/{id}", permManageUsers, a.needsLogin(deleteAPIToken(a, userOfPath(cfg)))},

		{"GET /api/v1/pprof/{$}", permReadProfiles, http.HandlerFunc(pprof.Index)},
		{"GET /api/v1/pprof/allocs", permReadProfiles, pprof.Handler("allocs")},
		{"GET /api/v1/pprof/goroutine", permReadProfiles, pprof.Handler("goroutine")},
		{"GET /api/v1/pprof/heap", permReadProfiles, pprof.Handler("heap")},
		{"GET /api/v1/pprof/threadcreate", permReadProfiles, pprof.Handler("threadcreate")},
		{"GET /api/v1/pprof/cmdline", permReadProfiles, http.HandlerFunc(pprof.Cmdline)},
		{"GET /api/v1/pprof/profile", permReadProfiles, http.HandlerFunc(pprof.Profile)},
		{"GET /api/v1/pprof/symbol", permReadProfiles, http.HandlerFunc(pprof.Symbol)},
		{"POST /api/v1/pprof/symbol", permReadProfiles, http.HandlerFunc(pprof.Symbol)},
		{"GET /api/v1/pprof/trace", permReadProfiles, http.HandlerFunc(pprof.Trace)},
	}
}
