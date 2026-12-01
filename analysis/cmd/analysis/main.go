// Command analysis — File Analysis (Build) Service.
// main — composition root: здесь конкретные адаптеры подключаются к портам.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"vyshbuild/analysis/internal/adapters/primary/httpapi"
	"vyshbuild/analysis/internal/adapters/secondary/jsonrepo"
	"vyshbuild/analysis/internal/adapters/secondary/storeclient"
	"vyshbuild/analysis/internal/adapters/secondary/system"
	"vyshbuild/analysis/internal/adapters/secondary/ziparchive"
	"vyshbuild/analysis/internal/app"
	"vyshbuild/analysis/internal/config"
	"vyshbuild/analysis/internal/domain"
	"vyshbuild/analysis/internal/domain/rules"
)

func main() {
	if err := run(); err != nil {
		slog.Error("analysis-service stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()

	repo, err := jsonrepo.Open(filepath.Join(cfg.DataDir, "reports.json"))
	if err != nil {
		return err
	}
	store := storeclient.New(cfg.StoreURL, cfg.Timeout, cfg.MaxArtifactBytes)
	inspector := ziparchive.New(ziparchive.DefaultLimits)
	checker := domain.NewBuildChecker(rules.Common(cfg.MaxProjectBytes), rules.Profiles())

	svc := app.NewService(repo, store, inspector, checker, system.Clock{})
	handler := httpapi.NewHandler(svc)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return serve(srv, "analysis-service")
}

func serve(srv *http.Server, name string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info(name+" started", "addr", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	slog.Info(name + " shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
