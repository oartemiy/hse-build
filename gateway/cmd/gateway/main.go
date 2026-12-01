// Command gateway — API Gateway ВышBuild: единая точка входа для клиентов.
// main — composition root: HTTP-клиенты подключаются к портам app.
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

	"vyshbuild/gateway/internal/adapters/primary/httpapi"
	"vyshbuild/gateway/internal/adapters/secondary/clients"
	"vyshbuild/gateway/internal/app"
	"vyshbuild/gateway/internal/config"
)

func main() {
	if err := run(); err != nil {
		slog.Error("gateway stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()

	store := clients.NewStore(cfg.StoreURL, cfg.StoreTimeout)
	analysis := clients.NewAnalysis(cfg.AnalysisURL, cfg.AnalysisTimeout)

	svc := app.NewService(store, analysis, store, analysis)
	handler := httpapi.NewHandler(svc, cfg.MaxUploadBytes)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		slog.Info("gateway started", "addr", srv.Addr, "storing", cfg.StoreURL, "analysis", cfg.AnalysisURL)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	slog.Info("gateway shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
