package api

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"

	"github.com/emerson-creator/ymir/internal/deploy"
	"github.com/emerson-creator/ymir/internal/store/db"
)

func (s *Server) createDeployment(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requireApp(w, r)
	if !ok {
		return
	}

	d, err := s.store.EnqueueDeployment(r.Context(), db.EnqueueDeploymentParams{
		AppID:   app.ID,
		Trigger: "manual",
	})
	if err != nil {
		s.logger.Error("enqueue deployment", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	// 202: accepted for processing, not done yet.
	writeJSON(w, http.StatusAccepted, d)
}

func (s *Server) listDeployments(w http.ResponseWriter, r *http.Request) {
	appID, ok := pathUUID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid app id")
		return
	}
	ds, err := s.store.ListDeploymentsByApp(r.Context(), appID)
	if err != nil {
		s.logger.Error("list deployments", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, ds)
}

func (s *Server) deploymentLogs(w http.ResponseWriter, r *http.Request) {
	// Parsing as a UUID also guarantees the id can't be a path like "../x".
	id, ok := pathUUID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid deployment id")
		return
	}
	f, err := os.Open(deploy.LogPath(s.logDir, id))
	if errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusNotFound, "no logs for this deployment")
		return
	}
	if err != nil {
		s.logger.Error("open deployment log", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.Copy(w, f)
}
