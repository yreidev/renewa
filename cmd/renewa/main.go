package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/renewa/renewa/internal/config"
	"github.com/renewa/renewa/internal/server"
)

func main() {
	cfg := config.Load()

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v", "version":
			fmt.Printf("%s %s\n", cfg.AppName, cfg.AppVersion)
			return
		}
	}

	logLvl := slog.LevelInfo
	switch cfg.LogLevel {
	case "debug":
		logLvl = slog.LevelDebug
	case "warn", "warning":
		logLvl = slog.LevelWarn
	case "error":
		logLvl = slog.LevelError
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLvl}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := server.NewApp(ctx, cfg)
	if err != nil {
		slog.Error("failed to initialize Renewa application", "err", err)
		os.Exit(1)
	}
	defer func() {
		if cErr := app.Close(); cErr != nil {
			slog.Warn("error during shutdown", "err", cErr)
		}
	}()

	app.StartBackgroundJobs(ctx)

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           app.Router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second, // accommodates SSE Copilot streams
		IdleTimeout:       90 * time.Second,
	}

	go func() {
		slog.Info("Renewa single-binary server listening",
			"addr", "http://"+addr,
			"version", cfg.AppVersion,
			"demoMode", cfg.DemoMode,
			"dataDir", app.DB.DataDir,
			"tz", cfg.TZ,
		)
		if lErr := httpServer.ListenAndServe(); lErr != nil && !errors.Is(lErr, http.ErrServerClosed) {
			slog.Error("http server stopped unexpectedly", "err", lErr)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down Renewa server...")

	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutCtx)
}
