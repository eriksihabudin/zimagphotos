//go:build !cli

package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"app/core"
	"app/internal/cli"
	"app/internal/web"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if cli.IsCLIInvocation(os.Args[1:]) {
		os.Exit(cli.Run(os.Args[1:], cli.Info{
			ExecutableName: "gotohp",
			HasGUI:         false,
			Version:        getAppVersion(),
		}))
	}

	runWebServer()
}

func runWebServer() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	if cfgPath := os.Getenv("GOTOHP_CONFIG"); cfgPath != "" {
		if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
			logger.Error("failed to create config directory", "path", cfgPath, "err", err)
			os.Exit(1)
		}
		if err := core.LoadConfig(cfgPath); err != nil {
			logger.Error("failed to load config", "path", cfgPath, "err", err)
			os.Exit(1)
		}
	} else {
		// Ensure default config path is resolved so ConfigPath is populated.
		_ = (&core.ConfigManager{}).GetConfig()
	}

	dataDir := os.Getenv("GOTOHP_DATA_DIR")
	if dataDir == "" {
		if core.ConfigPath != "" {
			dataDir = filepath.Dir(core.ConfigPath)
		} else {
			dataDir = "/config"
		}
	}

	browseRoots := web.ResolveBrowseRoots(os.Getenv("GOTOHP_BROWSE_ROOTS"))
	version := getAppVersion()

	srv, err := web.NewServer(web.ServerConfig{
		Version:     version,
		DataDir:     dataDir,
		BrowseRoots: browseRoots,
		Assets:      assets,
		Logger:      logger,
	})
	if err != nil {
		logger.Error("failed to initialize web server", "err", err)
		os.Exit(1)
	}

	srv.StartScheduler()

	host := os.Getenv("GOTOHP_HOST")
	if host == "" {
		host = "0.0.0.0"
	}
	port := os.Getenv("GOTOHP_PORT")
	if port == "" {
		port = "8080"
	}
	addr := fmt.Sprintf("%s:%s", host, port)

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		logger.Info("gotohp Web UI listening", "addr", addr, "version", version, "config", core.ConfigPath, "dataDir", dataDir)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "err", err)
			os.Exit(1)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	logger.Info("shutting down gotohp...")
	srv.StopScheduler()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
