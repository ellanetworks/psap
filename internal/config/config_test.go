package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log/slog"
	"math/big"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()

	if !strings.Contains(content, "element_id:") {
		content = "element_id: psap.test\n" + content
	}

	path := filepath.Join(t.TempDir(), "psap.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestLoad(t *testing.T) {
	cfg, err := Load(writeConfig(t, "element_id: PSAP.example.org\nlogging:\n  level: debug\ndb:\n  path: /var/lib/psap/psap.db\napi:\n  address: 127.0.0.1\n  port: 8080\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.ElementID != "psap.example.org" {
		t.Errorf("ElementID = %q, want psap.example.org", cfg.ElementID)
	}

	if cfg.AgencyID != "psap.example.org" {
		t.Errorf("AgencyID = %q, want the element ID", cfg.AgencyID)
	}

	if cfg.Logging.Level != slog.LevelDebug {
		t.Errorf("Logging.Level = %v, want debug", cfg.Logging.Level)
	}

	if cfg.DB.Path != "/var/lib/psap/psap.db" {
		t.Errorf("DB.Path = %q, want /var/lib/psap/psap.db", cfg.DB.Path)
	}

	if want := netip.MustParseAddr("127.0.0.1"); cfg.API.Address != want {
		t.Errorf("API.Address = %v, want %v", cfg.API.Address, want)
	}

	if got := cfg.API.ListenAddress(); got != "127.0.0.1:8080" {
		t.Errorf("API.ListenAddress() = %q, want 127.0.0.1:8080", got)
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(writeConfig(t, "db:\n  path: psap.db\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Logging.Level != slog.LevelInfo {
		t.Errorf("Logging.Level = %v, want info", cfg.Logging.Level)
	}

	if got := cfg.API.ListenAddress(); got != "0.0.0.0:5040" {
		t.Errorf("API.ListenAddress() = %q, want 0.0.0.0:5040", got)
	}

	if cfg.API.TLS != nil {
		t.Errorf("API.TLS = %+v, want nil", cfg.API.TLS)
	}
}

func TestElementIDDefaultsToAFullyQualifiedHostName(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "psap.yaml")
	if err := os.WriteFile(path, []byte("db:\n  path: psap.db\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)

	if strings.Contains(host, ".") {
		if err != nil || cfg.ElementID != strings.ToLower(host) {
			t.Fatalf("Load = %q, %v, want the host name %q", cfg.ElementID, err, host)
		}

		return
	}

	if err == nil || !strings.Contains(err.Error(), "element_id is required") {
		t.Fatalf("Load with the host name %q = %v, want element_id is required", host, err)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := map[string]struct {
		content string
		want    string
	}{
		"unknown key":     {content: "logging:\n  level: info\nunknown: 1\n", want: "parse config"},
		"invalid level":   {content: "logging:\n  level: loud\n", want: "parse config"},
		"not yaml":        {content: "logging: [\n", want: "parse config"},
		"invalid address": {content: "api:\n  address: nowhere\n", want: "parse config"},
		"missing db path": {content: "logging:\n  level: info\n", want: "db.path is required"},
		"port too high":   {content: "db:\n  path: psap.db\napi:\n  port: 70000\n", want: "api.port"},
		"negative port":   {content: "db:\n  path: psap.db\napi:\n  port: -1\n", want: "api.port"},
		"bad element id":  {content: "element_id: psap_1\ndb:\n  path: psap.db\n", want: "element_id"},
		"bare host name":  {content: "element_id: psap\ndb:\n  path: psap.db\n", want: "fully qualified"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeConfig(t, tc.content))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestLoadAPITLS(t *testing.T) {
	dir := t.TempDir()
	cert, key := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")

	for _, f := range []string{cert, key} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cfg, err := Load(writeConfig(t, "db:\n  path: psap.db\napi:\n  tls:\n    cert: "+cert+"\n    key: "+key+"\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if want := (&TLS{Cert: cert, Key: key}); cfg.API.TLS == nil || *cfg.API.TLS != *want {
		t.Errorf("API.TLS = %+v, want %+v", cfg.API.TLS, want)
	}

	if _, err := cfg.API.TLS.Load(); err == nil || !strings.Contains(err.Error(), "load the API certificate") {
		t.Errorf("TLS.Load error = %v, want a certificate error", err)
	}

	tests := map[string]struct {
		content string
		want    string
	}{
		"missing key":  {content: "db:\n  path: psap.db\napi:\n  tls:\n    cert: " + cert + "\n", want: "api.tls.cert and api.tls.key must both be set"},
		"missing cert": {content: "db:\n  path: psap.db\napi:\n  tls:\n    key: " + key + "\n", want: "api.tls.cert and api.tls.key must both be set"},
		"absent file":  {content: "db:\n  path: psap.db\napi:\n  tls:\n    cert: " + cert + "\n    key: " + filepath.Join(dir, "none.pem") + "\n", want: "api.tls.key"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeConfig(t, tc.content))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestLoadTelemetry(t *testing.T) {
	const valid = "db:\n  path: psap.db\n"

	cfg, err := Load(writeConfig(t, valid+"telemetry:\n  enabled: true\n  otlp_endpoint: collector:4317\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if want := (Telemetry{Enabled: true, OTLPEndpoint: "collector:4317"}); cfg.Telemetry != want {
		t.Fatalf("telemetry = %+v, want %+v", cfg.Telemetry, want)
	}

	if cfg, err = Load(writeConfig(t, valid)); err != nil || cfg.Telemetry != (Telemetry{}) {
		t.Fatalf("telemetry = %+v, %v, want off", cfg.Telemetry, err)
	}

	if _, err := Load(writeConfig(t, valid+"telemetry:\n  enabled: true\n")); err == nil ||
		!strings.Contains(err.Error(), "telemetry.otlp_endpoint is required") {
		t.Fatalf("Load without telemetry.otlp_endpoint = %v", err)
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err == nil || !strings.Contains(err.Error(), "read config") {
		t.Fatalf("Load error = %v, want read config", err)
	}
}

func TestExampleConfig(t *testing.T) {
	if _, err := Load(filepath.Join("..", "..", "psap.yaml")); err != nil {
		t.Fatalf("Load psap.yaml: %v", err)
	}
}

func TestLoadSIP(t *testing.T) {
	cfg, err := Load(writeConfig(t, "db:\n  path: psap.db\n"))
	if err != nil || cfg.SIP != nil {
		t.Fatalf("no sip section = %+v, %v", cfg.SIP, err)
	}

	cfg, err = Load(writeConfig(t, "db:\n  path: psap.db\nsip:\n  addresses: [10.0.0.5, \"::ffff:10.0.0.6\"]\n"))
	if err != nil {
		t.Fatal(err)
	}

	want := []netip.Addr{netip.MustParseAddr("10.0.0.5"), netip.MustParseAddr("10.0.0.6")}
	if !slices.Equal(cfg.SIP.Addresses, want) || cfg.SIP.Port != 5060 || cfg.SIP.TLS != nil {
		t.Fatalf("sip = %+v", cfg.SIP)
	}

	cfg, err = Load(writeConfig(t, "db:\n  path: psap.db\nsip:\n  name: lo\n"))
	if err != nil || !slices.Contains(cfg.SIP.Addresses, netip.MustParseAddr("127.0.0.1")) {
		t.Fatalf("sip.name lo = %+v, %v", cfg.SIP, err)
	}

	cert, key := writeCert(t)

	cfg, err = Load(writeConfig(t, "db:\n  path: psap.db\nsip:\n  addresses: [10.0.0.5]\n  port: 5070\n  tls:\n    cert: "+
		cert+"\n    key: "+key+"\n"))
	if err != nil || cfg.SIP.Port != 5070 || cfg.SIP.TLS.Port != 5061 {
		t.Fatalf("sip with TLS = %+v, %v", cfg.SIP, err)
	}

	if _, err := cfg.SIP.TLS.Load(); err != nil {
		t.Fatalf("Load the SIP TLS: %v", err)
	}

	for name, content := range map[string]string{
		"no address":          "sip:\n  port: 5060\n",
		"name and addresses":  "sip:\n  name: lo\n  addresses: [10.0.0.5]\n",
		"unknown interface":   "sip:\n  name: nonexistent0\n",
		"unspecified address": "sip:\n  addresses: [0.0.0.0]\n",
		"repeated address":    "sip:\n  addresses: [10.0.0.5, 10.0.0.5]\n",
		"bad port":            "sip:\n  addresses: [10.0.0.5]\n  port: 70000\n",
		"same TLS port":       "sip:\n  addresses: [10.0.0.5]\n  tls:\n    port: 5060\n    cert: " + cert + "\n    key: " + key + "\n",
		"TLS without key":     "sip:\n  addresses: [10.0.0.5]\n  tls:\n    cert: " + cert + "\n",
		"missing CA":          "sip:\n  addresses: [10.0.0.5]\n  tls:\n    cert: " + cert + "\n    key: " + key + "\n    ca: /nonexistent\n",
	} {
		if _, err := Load(writeConfig(t, "db:\n  path: psap.db\n"+content)); err == nil || !strings.Contains(err.Error(), "sip.") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func writeCert(t *testing.T) (string, string) {
	t.Helper()

	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "psap"}, NotAfter: time.Now().Add(time.Hour)}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}

	kder, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	cert, key := filepath.Join(dir, "sip.pem"), filepath.Join(dir, "sip.key")

	if err := os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}), 0o600); err != nil {
		t.Fatal(err)
	}

	return cert, key
}

func TestLoadMedia(t *testing.T) {
	cfg, err := Load(writeConfig(t, "db:\n  path: psap.db\n"))
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Media.RTP != (RTP{MinPort: 20000, MaxPort: 20999}) || cfg.Media.WebRTC.Port != 5041 {
		t.Fatalf("media defaults = %+v", cfg.Media)
	}

	cfg, err = Load(writeConfig(t, "db:\n  path: psap.db\nmedia:\n  rtp:\n    min_port: 30000\n    max_port: 30099\n"+
		"  webrtc:\n    port: 3478\n    addresses: [\"::ffff:203.0.113.7\"]\n"))
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Media.RTP != (RTP{MinPort: 30000, MaxPort: 30099}) || cfg.Media.WebRTC.Port != 3478 ||
		!slices.Equal(cfg.Media.WebRTC.Addresses, []netip.Addr{netip.MustParseAddr("203.0.113.7")}) {
		t.Fatalf("media = %+v", cfg.Media)
	}

	for content, want := range map[string]string{
		"media:\n  rtp:\n    min_port: 30001\n    max_port: 30099\n": "media.rtp.min_port must be even",
		"media:\n  rtp:\n    min_port: 30000\n    max_port: 20000\n": "must form a range",
		"media:\n  rtp:\n    min_port: 80\n    max_port: 100\n":      "must form a range",
		"media:\n  rtp:\n    min_port: 30000\n    max_port: 30000\n": "must form a range",
		"media:\n  webrtc:\n    port: 20010\n":                       "outside the media.rtp range",
		"media:\n  webrtc:\n    port: 70000\n":                       "media.webrtc.port",
		"media:\n  webrtc:\n    addresses: [0.0.0.0]\n":              "media.webrtc.addresses[0]",
	} {
		if _, err := Load(writeConfig(t, "db:\n  path: psap.db\n"+content)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error = %v, want %q", content, err, want)
		}
	}
}

func TestAgencyID(t *testing.T) {
	cfg, err := Load(writeConfig(t, "element_id: ella1.psap.example.org\nagency_id: PSAP.example.org.\ndb:\n  path: /tmp/psap.db\n"))
	if err != nil || cfg.AgencyID != "psap.example.org" {
		t.Fatalf("Load = %q, %v, want psap.example.org", cfg.AgencyID, err)
	}

	if _, err := Load(writeConfig(t, "element_id: psap.example.org\nagency_id: psap\ndb:\n  path: /tmp/psap.db\n")); err == nil {
		t.Fatal("an agency_id that is not a domain name was accepted")
	}
}

func TestMap(t *testing.T) {
	cfg, err := Load(writeConfig(t, "element_id: psap.example.org\ndb:\n  path: /tmp/psap.db\n"))
	if err != nil || cfg.Map.TileURL != DefaultTileURL || cfg.Map.Attribution != DefaultAttribution || cfg.Map.MaxZoom != 19 {
		t.Fatalf("default map = %+v, %v", cfg.Map, err)
	}

	cfg, err = Load(writeConfig(t, "element_id: psap.example.org\ndb:\n  path: /tmp/psap.db\nmap:\n"+
		"  tile_url: https://tiles.example.org/{z}/{x}/{y}.png?key=abc\n  attribution: Example Maps\n  max_zoom: 20\n"))
	if err != nil || cfg.Map.Attribution != "Example Maps" || cfg.Map.MaxZoom != 20 {
		t.Fatalf("map = %+v, %v", cfg.Map, err)
	}

	for _, bad := range []string{
		"  tile_url: https://tiles.example.org/{z}/{x}.png\n  attribution: x\n",
		"  tile_url: ftp://tiles.example.org/{z}/{x}/{y}.png\n  attribution: x\n",
		"  tile_url: https://tiles.example.org/{z}/{x}/{y}.png\n",
		"  max_zoom: 30\n",
	} {
		if _, err := Load(writeConfig(t, "element_id: psap.example.org\ndb:\n  path: /tmp/psap.db\nmap:\n"+bad)); err == nil {
			t.Errorf("map %q was accepted", bad)
		}
	}
}
