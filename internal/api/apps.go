package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/emerson-creator/ymir/internal/store/db"
)

type createAppRequest struct {
	Name    string `json:"name"`
	RepoURL string `json:"repo_url"`
	Branch  string `json:"branch"`
	Port    *int32 `json:"port"`
}

func (s *Server) createApp(w http.ResponseWriter, r *http.Request) {
	var req createAppRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	if req.Name == "" || req.RepoURL == "" {
		writeError(w, http.StatusBadRequest, "name and repo_url are required")
		return
	}
	if !strings.HasPrefix(req.RepoURL, "https://") {
		writeError(w, http.StatusBadRequest, "repo_url must be an https:// URL")
		return
	}
	if req.Branch == "" {
		req.Branch = "main"
	}

	app, err := s.store.CreateApp(r.Context(), db.CreateAppParams{
		Name:           req.Name,
		Kind:           "web",
		RepoUrl:        req.RepoURL,
		Branch:         req.Branch,
		DockerfilePath: "Dockerfile",
		Port:           req.Port,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505": // unique_violation
				writeError(w, http.StatusConflict, "an app with that name already exists")
				return
			case "23514": // check_violation
				writeError(w, http.StatusBadRequest, "invalid value ("+pgErr.ConstraintName+")")
				return
			}
		}
		s.logger.Error("create app", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusCreated, app)
}

func (s *Server) listApps(w http.ResponseWriter, r *http.Request) {
	apps, err := s.store.ListApps(r.Context())
	if err != nil {
		s.logger.Error("list apps", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, apps)
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requireApp(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, app)
}

// requireApp loads the app named by the {id} path parameter. When it can't,
// it writes the error response itself and returns ok=false.
func (s *Server) requireApp(w http.ResponseWriter, r *http.Request) (db.App, bool) {
	id, ok := pathUUID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid app id")
		return db.App{}, false
	}
	app, err := s.store.GetApp(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "app not found")
		return db.App{}, false
	}
	if err != nil {
		s.logger.Error("get app", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return db.App{}, false
	}
	return app, true
}
