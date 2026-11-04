package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/config"
	"kvserver-demo/internal/httpapi"
	"kvserver-demo/internal/observe"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.LoadEnvironment(".env")
	if err != nil {
		return err
	}
	var static http.Handler
	if cfg.StaticDir != "" {
		static, err = httpapi.StaticHandler(os.DirFS(cfg.StaticDir))
		if err != nil {
			return err
		}
	}
	business, err := cluster.New(cluster.Config{})
	if err != nil {
		return err
	}
	defer business.Close()
	observer := observe.New(business)
	defer observer.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	handler := httpapi.NewHandler(httpapi.Options{Auth: cfg.Auth, Observer: observer, Cluster: business, Logger: logger, Static: static})
	defer handler.Close()
	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           handler,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      6 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 * 1024,
		ReadHeaderTimeout: 5 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	logger.Info("starting HTTP server", "address", cfg.Address)
	select {
	case err = <-done:
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		handler.BeginShutdown()
		business.Close()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return err
		}
		handler.Close()
		connections, _ := observer.Counts()
		stats := business.Stats()
		logger.Info("shutdown complete", "requests", handler.ActiveRequests(), "subscriptions", connections, "clusterRequests", stats.ActiveRequests, "scenarioTasks", stats.ScenarioTasks)
		err = <-done
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
