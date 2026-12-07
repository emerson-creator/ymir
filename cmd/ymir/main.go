package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/emerson-creator/ymir/internal/api"
	"github.com/emerson-creator/ymir/internal/build"
	"github.com/emerson-creator/ymir/internal/config"
	"github.com/emerson-creator/ymir/internal/container"
	"github.com/emerson-creator/ymir/internal/deploy"
	"github.com/emerson-creator/ymir/internal/proxy"
	"github.com/emerson-creator/ymir/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("ymir exited with error", "err", err)
		os.Exit(1)
	}
}

// run holds the real program so that deferred cleanups execute before exit.
func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Fail fast if the tools Ymir shells out to are missing.
	for _, bin := range []string{"git", "docker"} {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("%s is required but was not found in PATH", bin)
		}
	}

	pool, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	logger.Info("connected to database")

	st := store.New(pool)

	// Anything left mid-flight by a previous run can't be resumed safely.
	n, err := st.FailStuckDeployments(ctx)
	if err != nil {
		return fmt.Errorf("reconcile deployments: %w", err)
	}
	if n > 0 {
		logger.Warn("marked interrupted deployments as failed", "count", n)
	}

	rt := container.DockerCLI{}

	// Reverse proxy: load routes before accepting traffic.
	px := proxy.New(st, cfg.AppsDomain, cfg.ProxyAddr, logger)
	if err := px.Reload(ctx); err != nil {
		return err
	}

	var wg sync.WaitGroup

	// Deployment workers.
	logDir := filepath.Join(cfg.DataDir, "logs")
	builder := &build.Builder{}
	for i := 1; i <= cfg.Workers; i++ {
		w := deploy.NewWorker(i, st, builder, rt, px, logDir, logger)
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.Run(ctx)
		}()
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.New(st, logDir, logger).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("server starting", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	var runErr error
	select {
	case runErr = <-serverErr:
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	stop() // make sure workers see cancellation even if the server failed

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && runErr == nil {
		runErr = err
	}

	wg.Wait() // let workers finish recording state before the pool closes
	return runErr
}