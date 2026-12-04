package api

import (
	"crypto/sha256"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/db"
	"golang.org/x/crypto/bcrypt"
)

func TestRoles(t *testing.T) {
	t.Parallel()

	const (
		admin = 1 << iota
		callTaker
		dispatch
		all     = admin | callTaker
		readers = all | dispatch
	)

	want := map[string]int{
		"GET /api/v1/users/me":                         all,
		"GET /api/v1/map":                              all,
		"GET /api/v1/logs/audit":                       admin,
		"GET /api/v1/logs/audit/filters":               admin,
		"GET /api/v1/logs/audit/retention":             admin,
		"PUT /api/v1/logs/audit/retention":             admin,
		"PUT /api/v1/users/me/password":                all,
		"GET /api/v1/users/me/api-tokens":              admin,
		"POST /api/v1/users/me/api-tokens":             admin,
		"DELETE /api/v1/users/me/api-tokens/{id}":      admin,
		"GET /api/v1/incidents":                        readers,
		"GET /api/v1/queue":                            all,
		"GET /api/v1/queue/settings":                   admin,
		"PUT /api/v1/queue/settings":                   admin,
		"GET /api/v1/call-takers":                      admin,
		"PUT /api/v1/users/me/availability":            all,
		"PUT /api/v1/users/{email}/availability":       admin,
		"DELETE /api/v1/incidents":                     admin,
		"GET /api/v1/incidents/counts":                 all,
		"GET /api/v1/incidents/codes":                  all,
		"PUT /api/v1/incidents/{id}/type":              all,
		"GET /api/v1/incidents/{id}/entries":           all,
		"GET /api/v1/incidents/retention":              admin,
		"PUT /api/v1/incidents/retention":              admin,
		"GET /api/v1/incidents/{id}":                   all,
		"GET /api/v1/incidents/{id}/aml":               all,
		"POST /api/v1/incidents/{id}/close":            all,
		"POST /api/v1/incidents/{id}/merge":            all,
		"POST /api/v1/incidents/{id}/reopen":           all,
		"PUT /api/v1/incidents/{id}/location":          all,
		"DELETE /api/v1/incidents/{id}/location":       all,
		"GET /api/v1/incidents/{id}/notes":             all,
		"GET /IncidentData/v1/incidents/{id}":          readers,
		"POST /api/v1/incidents/{id}/notes":            all,
		"POST /api/v1/incidents":                       all,
		"POST /api/v1/incidents/{id}/call":             all,
		"GET /api/v1/calls":                            all,
		"GET /api/v1/calls/{id}":                       all,
		"POST /api/v1/calls/{id}/answer":               all,
		"POST /api/v1/calls/{id}/hangup":               all,
		"POST /api/v1/calls/{id}/callback":             all,
		"POST /api/v1/calls/{id}/cut-off":              all,
		"GET /api/v1/calls/counts":                     all,
		"GET /api/v1/texts":                            all,
		"POST /api/v1/texts":                           all,
		"GET /api/v1/texts/{id}":                       all,
		"GET /api/v1/texts/counts":                     all,
		"GET /api/v1/aml":                              all,
		"GET /api/v1/aml/{id}":                         all,
		"GET /api/v1/smscs":                            admin,
		"POST /api/v1/smscs":                           admin,
		"GET /api/v1/smscs/{name}":                     admin,
		"PUT /api/v1/smscs/{name}":                     admin,
		"DELETE /api/v1/smscs/{name}":                  admin,
		"GET /api/v1/sip-trunks":                       admin,
		"POST /api/v1/sip-trunks":                      admin,
		"GET /api/v1/sip-trunks/{name}":                admin,
		"PUT /api/v1/sip-trunks/{name}":                admin,
		"DELETE /api/v1/sip-trunks/{name}":             admin,
		"GET /api/v1/users":                            admin,
		"POST /api/v1/users":                           admin,
		"GET /api/v1/users/{email}":                    admin,
		"PUT /api/v1/users/{email}":                    admin,
		"DELETE /api/v1/users/{email}":                 admin,
		"PUT /api/v1/users/{email}/password":           admin,
		"DELETE /api/v1/users/{email}/password":        admin,
		"DELETE /api/v1/users/{email}/oidc":            admin,
		"GET /api/v1/oidc":                             admin,
		"PUT /api/v1/oidc":                             admin,
		"GET /api/v1/users/{email}/api-tokens":         admin,
		"POST /api/v1/users/{email}/api-tokens":        admin,
		"DELETE /api/v1/users/{email}/api-tokens/{id}": admin,
		"GET /api/v1/pprof/":                           admin,
		"GET /api/v1/pprof/allocs":                     admin,
		"GET /api/v1/pprof/goroutine":                  admin,
		"GET /api/v1/pprof/heap":                       admin,
		"GET /api/v1/pprof/threadcreate":               admin,
		"GET /api/v1/pprof/cmdline":                    admin,
		"GET /api/v1/pprof/profile":                    admin,
		"GET /api/v1/pprof/symbol":                     admin,
		"POST /api/v1/pprof/symbol":                    admin,
		"GET /api/v1/pprof/trace":                      admin,
	}

	store := openAuthStore(t)
	cfg := Config{
		Auth: store, JWTSecret: func() []byte { return []byte("0123456789abcdef0123456789abcdef") }, BcryptCost: bcrypt.MinCost,
		Now: time.Now, Logger: slog.New(slog.DiscardHandler),
	}
	a := newAuth(cfg)
	mux := http.NewServeMux()
	protected := 0

	for _, rt := range routes(cfg, a) {
		if rt.perm == public {
			continue
		}

		protected++

		mux.Handle(rt.pattern, a.authenticate(a.authorize(rt.perm, http.HandlerFunc(func(w http.ResponseWriter,
			_ *http.Request,
		) {
			w.WriteHeader(http.StatusNoContent)
		}))))
	}

	if len(want) != protected {
		t.Fatalf("the test covers %d routes, but %d need a token", len(want), protected)
	}

	bits := map[db.Role]int{db.RoleAdmin: admin, db.RoleCallTaker: callTaker, db.RoleDispatchSystem: dispatch}
	tokens := map[db.Role]string{}

	for role := range bits {
		id, err := store.CreateUser(t.Context(), db.NewUser{
			Email: strings.Repeat("x", int(role)) + "@example.com",
			Role:  role, PasswordHash: "unused",
		}, MaxNumUsers)
		if err != nil {
			t.Fatal(err)
		}

		u, err := store.GetUserByID(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}

		if role == db.RoleDispatchSystem {
			secret := "dispatchsecret"
			hash := sha256.Sum256([]byte(secret))

			if _, err := store.CreateAPIToken(t.Context(), db.NewAPIToken{
				TokenID: "dispatchtoken", Name: "cad", TokenHash: hash[:], UserID: id, CreatedAt: time.Now(),
			}); err != nil {
				t.Fatal(err)
			}

			tokens[role] = APITokenPrefix + "dispatchtoken_" + secret

			continue
		}

		sessionID, err := store.CreateSession(t.Context(), db.NewSession{
			UserID: id, TokenHash: []byte{byte(role)}, Method: db.SessionPassword,
			CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour),
		}, MaxSessionsPerUser)
		if err != nil {
			t.Fatal(err)
		}

		if tokens[role], err = a.accessToken(u, sessionID); err != nil {
			t.Fatal(err)
		}
	}

	path := strings.NewReplacer("{id}", "1", "{email}", "nobody@example.com", "{name}", "nobody")

	for route, allowedRoles := range want {
		method, pattern, _ := strings.Cut(route, " ")

		for role, token := range tokens {
			req := httptest.NewRequestWithContext(t.Context(), method, path.Replace(pattern), nil)
			req.Header.Set("Authorization", "Bearer "+token)

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			allowed := allowedRoles&bits[role] != 0
			if wantCode := map[bool]int{true: http.StatusNoContent, false: http.StatusForbidden}[allowed]; rec.Code != wantCode {
				t.Errorf("%s as role %d = %d, want %d", route, role, rec.Code, wantCode)
			}
		}
	}
}
