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

	"gopkg.in/yaml.v3"
)

const (
	defaultAPIPort    = 5040
	defaultSIPPort    = 5060
	defaultSIPTLSPort = 5061
)

type Config struct {
	Logging   Logging   `yaml:"logging"`
	DB        DB        `yaml:"db"`
	API       API       `yaml:"api"`
	SIP       *SIP      `yaml:"sip"`
	Telemetry Telemetry `yaml:"telemetry"`
}

type SIP struct {
	Name      string       `yaml:"name"`
	Addresses []netip.Addr `yaml:"addresses"`
	Port      int          `yaml:"port"`
	TLS       *SIPTLS      `yaml:"tls"`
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

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) validate() error {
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

	return c.API.TLS.validate("api")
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
