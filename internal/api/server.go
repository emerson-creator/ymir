// Package api exposes Ymir's HTTP JSON API.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/emerson-creator/ymir/internal/store"
)

type Server struct {
	store  *store.Store
	logDir string
	logger *slog.Logger
}

func New(st *store.Store, logDir string, logger *slog.Logger) *Server {
	return &Server{store: st, logDir: logDir, logger: logger}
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