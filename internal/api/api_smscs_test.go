package api_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/esme"
)

const smscs = "/api/v1/smscs"

func call[T any](t *testing.T, h http.Handler, method, path, body string, want int) T {
	t.Helper()

	rec := serve(h, request(method, path, body))
	if rec.Code != want {
		t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body.String(), want)
	}

	var resp struct {
		Result T `json:"result"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}

	return resp.Result
}

func callError(t *testing.T, h http.Handler, method, path, body string, want int) string {
	t.Helper()

	rec := serve(h, request(method, path, body))
	if rec.Code != want {
		t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body.String(), want)
	}

	var resp api.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Error == "" {
		t.Fatalf("%s %s: body %s is not an error", method, path, rec.Body.String())
	}

	return resp.Error
}

type fakeSessions map[string][]esme.Session

func (f fakeSessions) Sessions(name string) ([]esme.Session, bool) {
	s, ok := f[name]

	return s, ok
}

func smscBody(name string) string {
	b, _ := json.Marshal(map[string]any{
		"name": name, "addresses": []string{"10.0.0.1:2775"},
		"texts": map[string]any{"system_id": "tcc", "password": "secret"},
	})

	return string(b)
}

func smscHandler(t *testing.T, sessions api.SessionView) http.Handler {
	t.Helper()

	cfg := testConfig(t, openStore(t))
	cfg.Sessions = sessions

	return api.NewHandler(cfg)
}

func TestSMSCs(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	h := smscHandler(t, fakeSessions{"ella-smsc": {{
		Account: esme.AccountTexts, Address: "10.0.0.1:2775", Status: esme.StatusBound,
		Since: since, SMSCSystemID: "ella-smsc",
	}}})

	created := call[api.SMSC](t, h, http.MethodPost, smscs, smscBody("ella-smsc"), http.StatusCreated)

	want := api.SMSC{
		Name: "ella-smsc", Enabled: true, Addresses: []string{"10.0.0.1:2775"},
		Texts: api.Account{SystemID: "tcc", Password: "secret"},
		Sessions: []api.Session{{
			Account: "texts", Address: "10.0.0.1:2775", Status: "bound", Since: since,
			SMSCSystemID: "ella-smsc",
		}},
		CreatedAt: created.CreatedAt,
	}

	got, _ := json.Marshal(created)
	wantJSON, _ := json.Marshal(want)

	if string(got) != string(wantJSON) {
		t.Fatalf("created = %s, want %s", got, wantJSON)
	}

	cert, key := selfSigned(t)
	update, _ := json.Marshal(map[string]any{
		"enabled": false, "addresses": []string{"smsc-1:2775", "smsc-2:2775"}, "texts": map[string]any{"system_id": "tcc"}, "aml": map[string]any{"system_id": "aml", "password": "p"},
		"tls": map[string]any{"enabled": true, "server_name": "smsc", "ca_certificate": cert, "certificate": cert, "key": key},
	})

	updated := call[api.SMSC](t, h, http.MethodPut, smscs+"/ella-smsc", string(update), http.StatusOK)
	if updated.Enabled || len(updated.Addresses) != 2 || updated.AML == nil ||
		*updated.AML != (api.Account{SystemID: "aml", Password: "p"}) || !updated.TLS.Enabled || updated.TLS.Key != key ||
		updated.Texts.Password != "" {
		t.Fatalf("updated = %+v", updated)
	}

	list := call[api.ListSMSCsResponse](t, h, http.MethodGet, smscs, "", http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].Name != "ella-smsc" {
		t.Fatalf("list = %+v", list)
	}

	if msg := callError(t, h, http.MethodPut, smscs+"/ella-smsc", smscBody("other"), http.StatusBadRequest); !strings.Contains(msg, "name") {
		t.Fatalf("rename = %q", msg)
	}

	if got := call[api.SMSC](t, h, http.MethodPut, smscs+"/ella-smsc", smscBody(""), http.StatusOK); got.AML != nil {
		t.Fatalf("AML after an update without it = %+v", got.AML)
	}

	callError(t, h, http.MethodPost, smscs, smscBody("ella-smsc"), http.StatusConflict)
	call[api.MessageResponse](t, h, http.MethodDelete, smscs+"/ella-smsc", "", http.StatusOK)

	for _, m := range []string{http.MethodGet, http.MethodDelete} {
		callError(t, h, m, smscs+"/ella-smsc", "", http.StatusNotFound)
	}

	callError(t, h, http.MethodPut, smscs+"/ella-smsc", smscBody(""), http.StatusNotFound)
}

func TestSMSCSessionTimes(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	h := smscHandler(t, fakeSessions{"ella-smsc": {{
		Account: esme.AccountAML, Address: "a:1", Status: esme.StatusDisconnected,
		LastError: "smpp: bind refused", LastErrorAt: at, NextAttempt: at.Add(time.Second),
	}}})

	c := call[api.SMSC](t, h, http.MethodPost, smscs, smscBody("ella-smsc"), http.StatusCreated)

	s := c.Sessions[0]
	if s.Account != "aml" || s.LastErrorAt == nil || !s.LastErrorAt.Equal(at) || s.NextAttempt == nil ||
		!s.NextAttempt.Equal(at.Add(time.Second)) {
		t.Fatalf("session = %+v", s)
	}
}

func TestAddSMSCRejects(t *testing.T) {
	t.Parallel()

	h := smscHandler(t, nil)
	cert, key := selfSigned(t)

	base := func(change func(map[string]any)) string {
		m := map[string]any{
			"name": "ella-smsc", "addresses": []string{"10.0.0.1:2775"}, "texts": map[string]any{"system_id": "tcc"},
		}
		change(m)
		b, _ := json.Marshal(m)

		return string(b)
	}

	for name, tc := range map[string]struct {
		change func(map[string]any)
		want   string
	}{
		"bad name":          {func(m map[string]any) { m["name"] = "SMSC" }, "name"},
		"no texts account":  {func(m map[string]any) { delete(m, "texts") }, "texts.system_id"},
		"long system_id":    {func(m map[string]any) { m["texts"] = map[string]any{"system_id": strings.Repeat("s", 16)} }, "texts.system_id"},
		"control character": {func(m map[string]any) { m["texts"] = map[string]any{"system_id": "tc\tc"} }, "printable"},
		"long password":     {func(m map[string]any) { m["texts"] = map[string]any{"system_id": "t", "password": "123456789"} }, "texts.password"},
		"empty AML account": {func(m map[string]any) { m["aml"] = map[string]any{} }, "aml.system_id"},
		"long AML password": {func(m map[string]any) { m["aml"] = map[string]any{"system_id": "a", "password": "123456789"} }, "aml.password"},
		"no address":        {func(m map[string]any) { m["addresses"] = []string{} }, "addresses"},
		"no port":           {func(m map[string]any) { m["addresses"] = []string{"10.0.0.1"} }, "host:port"},
		"port 0":            {func(m map[string]any) { m["addresses"] = []string{"10.0.0.1:0"} }, "port"},
		"duplicate address": {func(m map[string]any) { m["addresses"] = []string{"a:1", "a:1"} }, "twice"},
		"too many addresses": {func(m map[string]any) {
			m["addresses"] = []string{"a:1", "a:2", "a:3", "a:4", "a:5", "a:6", "a:7", "a:8", "a:9"}
		}, "addresses"},
		"bind field":       {func(m map[string]any) { m["bind"] = "transceiver" }, "Invalid"},
		"bad CA":           {func(m map[string]any) { m["tls"] = map[string]any{"enabled": true, "ca_certificate": "x"} }, "ca_certificate"},
		"certificate only": {func(m map[string]any) { m["tls"] = map[string]any{"enabled": true, "certificate": cert} }, "both"},
		"wrong key":        {func(m map[string]any) { m["tls"] = map[string]any{"enabled": true, "certificate": cert, "key": cert} }, "tls.key"},
		"unknown field":    {func(m map[string]any) { m["role"] = "tcc" }, "Invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			msg := callError(t, h, http.MethodPost, smscs, base(tc.change), http.StatusBadRequest)
			if !strings.Contains(msg, tc.want) {
				t.Fatalf("error = %q, want it to mention %q", msg, tc.want)
			}
		})
	}

	ok := base(func(m map[string]any) {
		m["tls"] = map[string]any{"enabled": true, "certificate": cert, "key": key}
		m["aml"] = map[string]any{"system_id": "aml"}
	})

	c := call[api.SMSC](t, h, http.MethodPost, smscs, ok, http.StatusCreated)
	if !slices.Equal(c.Addresses, []string{"10.0.0.1:2775"}) || c.Sessions == nil || c.AML == nil {
		t.Fatalf("created = %+v", c)
	}
}

func selfSigned(t *testing.T) (string, string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "psap"}, NotBefore: time.Now(),
		NotAfter: time.Now().Add(time.Hour),
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
}
