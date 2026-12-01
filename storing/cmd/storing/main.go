// Command storing — File Storing Service.
//
// main — это composition root: единственное место, которое знает о всех
// конкретных реализациях и связывает их через интерфейсы (порты).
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

	"vyshbuild/storing/internal/adapters/in/httpapi"
	"vyshbuild/storing/internal/adapters/out/blob"
	"vyshbuild/storing/internal/adapters/out/jsonrepo"
	"vyshbuild/storing/internal/adapters/out/system"
	"vyshbuild/storing/internal/app"
	"vyshbuild/storing/internal/config"
)

func main() {
	if err := run(); err != nil {
		slog.Error("storing-service stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()

	blobs, err := blob.NewLocalDisk(filepath.Join(cfg.DataDir, "files"))
	if err != nil {
		return err
	}
	repo, err := jsonrepo.Open(filepath.Join(cfg.DataDir, "submissions.json"))
	if err != nil {
		return err
	}

	svc := app.NewService(repo, blobs, system.UUIDGenerator{}, system.Clock{})
	handler := httpapi.NewHandler(svc, cfg.MaxUploadBytes)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return serve(srv, "storing-service")
}

// serve запускает сервер и корректно останавливает его по SIGINT/SIGTERM.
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
