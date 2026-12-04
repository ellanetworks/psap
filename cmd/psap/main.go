package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/config"
	"github.com/ellanetworks/psap/internal/logging"
	"github.com/ellanetworks/psap/internal/server"
	"github.com/ellanetworks/psap/ui"
)

func main() {
	configPath := flag.String("config", "psap.yaml", "path to the configuration file")

	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		logging.New(os.Stdout, slog.LevelInfo).Error("psap stopped", slog.Any("error", err))
		os.Exit(1)
	}

	logger := logging.New(os.Stdout, cfg.Logging.Level)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := start(ctx, cfg, logger); err != nil {
		logger.ErrorContext(ctx, "psap stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func start(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	tlsConfig, err := cfg.API.TLS.Load()
	if err != nil {
		return err
	}

	var sipTLS *tls.Config

	if cfg.SIP != nil && cfg.SIP.TLS != nil {
		if sipTLS, err = cfg.SIP.TLS.Load(); err != nil {
			return err
		}
	}

	var lc net.ListenConfig

	ln, err := lc.Listen(ctx, "tcp", cfg.API.ListenAddress())
	if err != nil {
		return fmt.Errorf("listen api: %w", err)
	}

	return server.Run(ctx, server.Config{
		ElementID: cfg.ElementID, AgencyID: cfg.AgencyID, Listener: ln, TLS: tlsConfig, DBPath: cfg.DB.Path, Frontend: ui.FS(), Telemetry: cfg.Telemetry, Logger: logger,
		SIP: cfg.SIP, SIPTLS: sipTLS, Media: cfg.Media, Map: api.Map{TileURL: cfg.Map.TileURL, Attribution: cfg.Map.Attribution, MaxZoom: cfg.Map.MaxZoom},
	})
}
