// Package api exposes Ymir's HTTP JSON API.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/emerson-creator/ymir/internal/envvars"
	"github.com/emerson-creator/ymir/internal/logstream"
	"github.com/emerson-creator/ymir/internal/store"
)

type Server struct {
	store  *store.Store
	env    *envvars.Service
	hub    *logstream.Hub
	logDir string
	logger *slog.Logger
}

func New(st *store.Store, env *envvars.Service, hub *logstream.Hub, logDir string, logger *slog.Logger) *Server {
	return &Server{store: st, env: env, hub: hub, logDir: logDir, logger: logger}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)

	mux.HandleFunc("GET /api/apps", s.listApps)
	mux.HandleFunc("POST /api/apps", s.createApp)
	mux.HandleFunc("GET /api/apps/{id}", s.getApp)

	mux.HandleFunc("GET /api/apps/{id}/deployments", s.listDeployments)
	mux.HandleFunc("POST /api/apps/{id}/deployments", s.createDeployment)
	mux.HandleFunc("GET /api/deployments/{id}/logs", s.deploymentLogs)
	mux.HandleFunc("GET /api/deployments/{id}/logs/stream", s.streamDeploymentLogs)
	mux.HandleFunc("POST /api/deployments/{id}/rollback", s.rollbackDeployment)

	mux.HandleFunc("GET /api/apps/{id}/env", s.listEnv)
	mux.HandleFunc("PUT /api/apps/{id}/env", s.setEnv)
	mux.HandleFunc("DELETE /api/apps/{id}/env/{key}", s.deleteEnv)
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
