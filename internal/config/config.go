package config

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"strings"

	"github.com/ellanetworks/psap/internal/emergency"
	"gopkg.in/yaml.v3"
)

const (
	defaultAPIPort    = 5040
	defaultSIPPort    = 5060
	defaultSIPTLSPort = 5061
	defaultRTPMinPort = 20000
	defaultRTPMaxPort = 20999
	defaultWebRTCPort = 5041
)

type Config struct {
	ElementID string    `yaml:"element_id"`
	AgencyID  string    `yaml:"agency_id"`
	Logging   Logging   `yaml:"logging"`
	DB        DB        `yaml:"db"`
	API       API       `yaml:"api"`
	SIP       *SIP      `yaml:"sip"`
	Media     Media     `yaml:"media"`
	Telemetry Telemetry `yaml:"telemetry"`
}

type SIP struct {
	Name      string       `yaml:"name"`
	Addresses []netip.Addr `yaml:"addresses"`
	Port      int          `yaml:"port"`
	TLS       *SIPTLS      `yaml:"tls"`
}

type Media struct {
	RTP    RTP    `yaml:"rtp"`
	WebRTC WebRTC `yaml:"webrtc"`
}

type RTP struct {
	MinPort int `yaml:"min_port"`
	MaxPort int `yaml:"max_port"`
}

type WebRTC struct {
	Port      int          `yaml:"port"`
	Addresses []netip.Addr `yaml:"addresses"`
}

type SIPTLS struct {
	Port int    `yaml:"port"`
	Cert string `yaml:"cert"`
	Key  string `yaml:"key"`
	CA   string `yaml:"ca"`
}

func (t *SIPTLS) Load() (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(t.Cert, t.Key)
	if err != nil {
		return nil, fmt.Errorf("load the SIP certificate: %w", err)
	}

	cfg := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}

	if t.CA != "" {
		pem, err := os.ReadFile(t.CA)
		if err != nil {
			return nil, fmt.Errorf("read sip.tls.ca: %w", err)
		}

		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("sip.tls.ca holds no PEM certificate")
		}

		cfg.ClientCAs, cfg.ClientAuth = pool, tls.RequireAndVerifyClientCert
	}

	return cfg, nil
}

type Telemetry struct {
	Enabled      bool   `yaml:"enabled"`
	OTLPEndpoint string `yaml:"otlp_endpoint"`
}

type Logging struct {
	Level slog.Level `yaml:"level"`
}

type DB struct {
	Path string `yaml:"path"`
}

type API struct {
	Address netip.Addr `yaml:"address"`
	Port    int        `yaml:"port"`
	TLS     *TLS       `yaml:"tls"`
}

type TLS struct {
	Cert string `yaml:"cert"`
	Key  string `yaml:"key"`
}

func (t *TLS) Load() (*tls.Config, error) {
	if t == nil {
		return nil, nil //nolint:nilnil
	}

	cert, err := tls.LoadX509KeyPair(t.Cert, t.Key)
	if err != nil {
		return nil, fmt.Errorf("load the API certificate: %w", err)
	}

	return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}, nil
}

func (t *TLS) validate(prefix string) error {
	if t == nil {
		return nil
	}

	if t.Cert == "" || t.Key == "" {
		return fmt.Errorf("%s.tls.cert and %s.tls.key must both be set", prefix, prefix)
	}

	for _, f := range []struct{ name, path string }{{prefix + ".tls.cert", t.Cert}, {prefix + ".tls.key", t.Key}} {
		if _, err := os.Stat(f.path); err != nil {
			return fmt.Errorf("%s: %w", f.name, err)
		}
	}

	return nil
}

func (a API) ListenAddress() string {
	return netip.AddrPortFrom(a.Address, uint16(a.Port)).String()
}

func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path) // #nosec G304
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)

	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}

	if !cfg.API.Address.IsValid() {
		cfg.API.Address = netip.IPv4Unspecified()
	}

	if cfg.API.Port == 0 {
		cfg.API.Port = defaultAPIPort
	}

	if cfg.ElementID == "" {
		host, err := os.Hostname()
		if err != nil || !strings.Contains(host, ".") {
			return Config{}, fmt.Errorf("element_id is required: the host name %q is not a fully qualified domain name", host)
		}

		cfg.ElementID = host
	}

	cfg.ElementID = strings.ToLower(cfg.ElementID)

	if cfg.AgencyID == "" {
		cfg.AgencyID = cfg.ElementID
	}

	cfg.AgencyID = strings.ToLower(strings.TrimSuffix(cfg.AgencyID, "."))

	if s := cfg.SIP; s != nil {
		if err := s.resolveInterface(); err != nil {
			return Config{}, err
		}

		for i, a := range s.Addresses {
			s.Addresses[i] = a.Unmap()
		}

		if s.Port == 0 {
			s.Port = defaultSIPPort
		}

		if s.TLS != nil && s.TLS.Port == 0 {
			s.TLS.Port = defaultSIPTLSPort
		}
	}

	cfg.Media.defaults()

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) validate() error {
	if err := emergency.ValidElementID(c.ElementID); err != nil {
		return fmt.Errorf("element_id %q must be a fully qualified domain name, such as psap.example.org", c.ElementID)
	}

	if err := emergency.ValidElementID(c.AgencyID); err != nil {
		return fmt.Errorf("agency_id %q must be a fully qualified domain name, such as psap.example.org", c.AgencyID)
	}

	switch {
	case c.DB.Path == "":
		return errors.New("db.path is required")
	case c.API.Port < 1 || c.API.Port > 65535:
		return errors.New("api.port must be between 1 and 65535")
	case c.Telemetry.Enabled && c.Telemetry.OTLPEndpoint == "":
		return errors.New("telemetry.otlp_endpoint is required when telemetry.enabled is true")
	}

	if err := c.SIP.validate(); err != nil {
		return err
	}

	if err := c.Media.validate(); err != nil {
		return err
	}

	return c.API.TLS.validate("api")
}

func (m *Media) defaults() {
	if m.RTP.MinPort == 0 && m.RTP.MaxPort == 0 {
		m.RTP.MinPort, m.RTP.MaxPort = defaultRTPMinPort, defaultRTPMaxPort
	}

	if m.WebRTC.Port == 0 {
		m.WebRTC.Port = defaultWebRTCPort
	}

	for i, a := range m.WebRTC.Addresses {
		m.WebRTC.Addresses[i] = a.Unmap()
	}
}

func (m Media) validate() error {
	switch {
	case m.RTP.MinPort < 1024 || m.RTP.MaxPort > 65535 || m.RTP.MinPort >= m.RTP.MaxPort:
		return errors.New("media.rtp.min_port and media.rtp.max_port must form a range between 1024 and 65535")
	case m.RTP.MinPort%2 != 0:
		return errors.New("media.rtp.min_port must be even")
	case m.WebRTC.Port < 1 || m.WebRTC.Port > 65535:
		return errors.New("media.webrtc.port must be between 1 and 65535")
	case m.WebRTC.Port >= m.RTP.MinPort && m.WebRTC.Port <= m.RTP.MaxPort:
		return errors.New("media.webrtc.port must be outside the media.rtp range")
	}

	for i, a := range m.WebRTC.Addresses {
		if !a.IsValid() || a.IsUnspecified() {
			return fmt.Errorf("media.webrtc.addresses[%d] must be a unicast address", i)
		}
	}

	return nil
}

func (s *SIP) validate() error {
	if s == nil {
		return nil
	}

	if len(s.Addresses) == 0 {
		return errors.New("sip.addresses must hold at least one address")
	}

	seen := map[netip.Addr]bool{}

	for i, a := range s.Addresses {
		switch {
		case !a.IsValid() || a.IsUnspecified():
			return fmt.Errorf("sip.addresses[%d] must be a unicast address", i)
		case seen[a]:
			return fmt.Errorf("sip.addresses[%d] repeats %s", i, a)
		}

		seen[a] = true
	}

	if s.Port < 1 || s.Port > 65535 {
		return errors.New("sip.port must be between 1 and 65535")
	}

	t := s.TLS
	if t == nil {
		return nil
	}

	switch {
	case t.Port < 1 || t.Port > 65535:
		return errors.New("sip.tls.port must be between 1 and 65535")
	case t.Port == s.Port:
		return errors.New("sip.tls.port must differ from sip.port")
	case t.Cert == "" || t.Key == "":
		return errors.New("sip.tls.cert and sip.tls.key must both be set")
	}

	for _, f := range []struct{ name, path string }{{"sip.tls.cert", t.Cert}, {"sip.tls.key", t.Key}, {"sip.tls.ca", t.CA}} {
		if f.path == "" {
			continue
		}

		if _, err := os.Stat(f.path); err != nil {
			return fmt.Errorf("%s: %w", f.name, err)
		}
	}

	return nil
}
