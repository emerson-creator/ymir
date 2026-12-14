package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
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
	"github.com/emerson-creator/ymir/internal/envvars"
	"github.com/emerson-creator/ymir/internal/logstream"
	"github.com/emerson-creator/ymir/internal/proxy"
	"github.com/emerson-creator/ymir/internal/secrets"
	"github.com/emerson-creator/ymir/internal/store"
	"github.com/emerson-creator/ymir/web"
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

	box, err := secrets.NewBox(cfg.SecretKey)
	if err != nil {
		return err
	}
	env := envvars.New(st, box)

	// Reverse proxy: sync container ports with Docker, then load routes
	// before accepting traffic.
	px := proxy.New(st, cfg.AppsDomain, cfg.ProxyAddr, logger)
	if cfg.AppsHTTPS {
		px.BehindTLS()
	}
	refreshRoutes := func(ctx context.Context) error {
		// Published host ports change when Docker restarts a container.
		// On a Docker network the proxy uses container names, which don't.
		if cfg.DockerNetwork == "" {
			if _, err := deploy.ReconcileHostPorts(ctx, st, rt, logger); err != nil {
				logger.Warn("reconcile host ports failed", "err", err)
			}
		}
		return px.Reload(ctx)
	}
	if err := refreshRoutes(ctx); err != nil {
		return err
	}

	// Periodic refresh: catches containers Docker restarted on a new port,
	// and any explicit Reload that was missed.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(cfg.RoutesRefresh)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := refreshRoutes(ctx); err != nil && ctx.Err() == nil {
					logger.Warn("periodic route refresh failed", "err", err)
				}
			}
		}
	}()

	// Deployment workers.
	logDir := filepath.Join(cfg.DataDir, "logs")
	hub := logstream.NewHub()
	wakeup := deploy.NewWakeup()
	deps := deploy.Deps{
		Store:   st,
		Builder: &build.Builder{},
		Runtime: container.DockerCLI{},
		Router:  px,
		Env:     env,
		Hub:     hub,
		LogDir:  logDir,
		Logger:  logger,

		Wakeup:       wakeup,
		PollInterval: cfg.PollInterval,
		Network:      cfg.DockerNetwork,
		Limits: container.Limits{
			Memory: cfg.AppMemory,
			CPUs:   cfg.AppCPUs,
			Pids:   cfg.AppPids,
		},
	}
	for i := 1; i <= cfg.Workers; i++ {
		w := deploy.NewWorker(i, deps)
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.Run(ctx)
		}()
	}

	// Two HTTP servers: the API/dashboard and the proxy for user apps.
	servers := map[string]*http.Server{
		"api": {
			Addr: cfg.HTTPAddr,
			Handler: api.New(api.Deps{
				Store:  st,
				Env:    env,
				Hub:    hub,
				LogDir: logDir,
				Logger: logger,
				AppURL: px.URL,
				UI:     web.Assets(),
				Wake:   wakeup.Notify,
				Apps:   deploy.NewManager(deps),
			}).Routes(),
			ReadHeaderTimeout: 5 * time.Second,

			// Requests inherit ctx, so long-lived streams (SSE) end when Ymir
			// shuts down instead of blocking Shutdown until its timeout.
			BaseContext: func(net.Listener) context.Context { return ctx },
		},
		"proxy": {
			Addr:              cfg.ProxyAddr,
			Handler:           px,
			ReadHeaderTimeout: 5 * time.Second,
		},
	}

	serverErr := make(chan error, len(servers))
	for name, srv := range servers {
		go func() {
			logger.Info("server starting", "server", name, "addr", srv.Addr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				serverErr <- fmt.Errorf("%s server: %w", name, err)
			}
		}()
	}
	logger.Info("apps are served at", "url", px.URL("<app>"))

	var runErr error
	select {
	case runErr = <-serverErr:
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	stop() // make sure workers see cancellation even if a server failed

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, srv := range servers {
		if err := srv.Shutdown(shutdownCtx); err != nil && runErr == nil {
			runErr = err
		}
	}

	wg.Wait() // let workers finish recording state before the pool closes
	return runErr
}
