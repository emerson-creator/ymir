package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/emerson-creator/ymir/internal/envvars"
)

type envVarResponse struct {
	Key       string    `json:"key"`
	Value     *string   `json:"value,omitempty"` // only with ?reveal=true
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Server) listEnv(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requireApp(w, r)
	if !ok {
		return
	}
	vars, err := s.env.List(r.Context(), app.ID)
	if err != nil {
		s.logger.Error("list env vars", "app_id", app.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	reveal := r.URL.Query().Get("reveal") == "true"
	out := make([]envVarResponse, 0, len(vars))
	for _, v := range vars {
		item := envVarResponse{Key: v.Key, UpdatedAt: v.UpdatedAt}
		if reveal {
			item.Value = &v.Value
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, out)
}

type setEnvRequest struct {
	Vars map[string]string `json:"vars"`
}

func (s *Server) setEnv(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requireApp(w, r)
	if !ok {
		return
	}
	var req setEnvRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}

	err := s.env.Set(r.Context(), app.ID, req.Vars)
	if errors.Is(err, envvars.ErrInvalid) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		s.logger.Error("set env vars", "app_id", app.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"updated": len(req.Vars),
		"note":    "changes apply on the next deployment",
	})
}

func (s *Server) deleteEnv(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requireApp(w, r)
	if !ok {
		return
	}
	deleted, err := s.env.Delete(r.Context(), app.ID, r.PathValue("key"))
	if err != nil {
		s.logger.Error("delete env var", "app_id", app.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "variable not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}