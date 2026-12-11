// Command api runs the Solosprint HTTP API.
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
	// Report time zones come from the request; embed the zone database
	// so they resolve whatever the image ships.
	_ "time/tzdata"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/config"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/httpapi"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/mongodb"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/realtime"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/report"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	connectCtx, cancelConnect := context.WithTimeout(ctx, 10*time.Second)
	store, err := mongodb.Connect(connectCtx, cfg.MongoURI, cfg.MongoDB)
	cancelConnect()
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := store.Close(closeCtx); err != nil {
			logger.Error("mongodb disconnect", "error", err)
		}
	}()
	logger.Info("mongodb connected", "database", cfg.MongoDB)

	indexCtx, cancelIndex := context.WithTimeout(ctx, 30*time.Second)
	err = store.EnsureIndexes(indexCtx)
	cancelIndex()
	if err != nil {
		return err
	}

	svc := board.NewService(store, time.Now)
	reports := report.NewService(svc, time.Now)

	// One history stream for this instance, shared by every socket.
	hub := realtime.NewHub(realtime.DefaultBuffer)
	watcherDone := make(chan struct{})
	go func() {
		realtime.NewWatcher(store, hub, logger).Run(ctx)
		close(watcherDone)
	}()

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           httpapi.NewRouter(logger, store, svc, reports, hub, cfg.WebOrigins),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening", "port", cfg.Port, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Sockets are hijacked connections, which Shutdown does not track:
	// close them through the hub and wait for their goodbyes.
	hub.Close()
	err = srv.Shutdown(shutdownCtx)
	if werr := hub.Wait(shutdownCtx); werr != nil {
		logger.Warn("websockets still open at shutdown", "error", werr)
	}
	<-watcherDone
	return err
}
