// Package api exposes Ymir's HTTP JSON API.
package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/emerson-creator/ymir/internal/envvars"
	"github.com/emerson-creator/ymir/internal/logstream"
	"github.com/emerson-creator/ymir/internal/store"
	"github.com/emerson-creator/ymir/internal/store/db"
)

// Deps groups what the API needs, like deploy.Deps does for workers.
type Deps struct {
	Store  *store.Store
	Env    *envvars.Service
	Hub    *logstream.Hub
	LogDir string
	Logger *slog.Logger
	// AppURL returns the public address of an app (from the proxy).
	AppURL func(appName string) string
	// UI holds the built dashboard; nil in development, where Vite serves it.
	UI fs.FS
	// Wake tells the workers a deployment was queued.
	Wake func()
	// Apps stops and deletes apps.
	Apps AppManager
}

// AppManager takes apps down (implemented by deploy.Manager).
type AppManager interface {
	Stop(ctx context.Context, appID uuid.UUID) (db.Deployment, error)
	Delete(ctx context.Context, app db.App) error
}

type Server struct {
	store  *store.Store
	env    *envvars.Service
	hub    *logstream.Hub
	logDir string
	logger *slog.Logger
	appURL func(string) string
	ui     fs.FS
	wake   func()
	apps   AppManager
}

func New(d Deps) *Server {
	return &Server{
		store:  d.Store,
		env:    d.Env,
		hub:    d.Hub,
		logDir: d.LogDir,
		logger: d.Logger,
		appURL: d.AppURL,
		ui:     d.UI,
		wake:   d.Wake,
		apps:   d.Apps,
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)

	mux.HandleFunc("GET /api/apps", s.listApps)
	mux.HandleFunc("POST /api/apps", s.createApp)
	mux.HandleFunc("GET /api/apps/{id}", s.getApp)
	mux.HandleFunc("DELETE /api/apps/{id}", s.deleteApp)
	mux.HandleFunc("POST /api/apps/{id}/stop", s.stopApp)

	mux.HandleFunc("GET /api/apps/{id}/deployments", s.listDeployments)
	mux.HandleFunc("POST /api/apps/{id}/deployments", s.createDeployment)
	mux.HandleFunc("GET /api/deployments/{id}/logs", s.deploymentLogs)
	mux.HandleFunc("GET /api/deployments/{id}/logs/stream", s.streamDeploymentLogs)
	mux.HandleFunc("POST /api/deployments/{id}/rollback", s.rollbackDeployment)

	mux.HandleFunc("GET /api/apps/{id}/env", s.listEnv)
	mux.HandleFunc("PUT /api/apps/{id}/env", s.setEnv)
	mux.HandleFunc("DELETE /api/apps/{id}/env/{key}", s.deleteEnv)

	// Unknown API paths answer JSON, never the dashboard's HTML. It must be
	// "GET /api/" and not "/api/": the latter conflicts with "GET /" and
	// ServeMux panics on conflicting patterns.
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	if s.ui != nil {
		mux.Handle("GET /", spaHandler(s.ui))
	}
	return mux
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		s.logger.Warn("health check failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
