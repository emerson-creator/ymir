package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/emerson-creator/ymir/internal/store"
	"github.com/emerson-creator/ymir/internal/store/db"
)

// appResponse is an app as the dashboard sees it: its settings plus where it
// is served and how its latest deployment went.
type appResponse struct {
	db.App
	URL              string            `json:"url"`
	LatestDeployment *latestDeployment `json:"latest_deployment"`
}

type latestDeployment struct {
	ID        uuid.UUID `json:"id"`
	Status    string    `json:"status"`
	CommitSha *string   `json:"commit_sha"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) toAppResponse(app db.App, latest *db.Deployment) appResponse {
	res := appResponse{App: app, URL: s.appURL(app.Name)}
	if latest != nil {
		res.LatestDeployment = &latestDeployment{
			ID:        latest.ID,
			Status:    latest.Status,
			CommitSha: latest.CommitSha,
			CreatedAt: latest.CreatedAt,
		}
	}
	return res
}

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
	writeJSON(w, http.StatusCreated, s.toAppResponse(app, nil))
}

func (s *Server) listApps(w http.ResponseWriter, r *http.Request) {
	apps, err := s.store.ListApps(r.Context())
	if err != nil {
		s.logger.Error("list apps", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	latest, err := s.store.ListLatestDeployments(r.Context())
	if err != nil {
		s.logger.Error("list latest deployments", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// Two queries and a map instead of one query per app (no N+1).
	byApp := make(map[uuid.UUID]*db.Deployment, len(latest))
	for i := range latest {
		byApp[latest[i].AppID] = &latest[i]
	}

	out := make([]appResponse, 0, len(apps))
	for _, app := range apps {
		out = append(out, s.toAppResponse(app, byApp[app.ID]))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requireApp(w, r)
	if !ok {
		return
	}
	var latest *db.Deployment
	d, err := s.store.GetLatestDeployment(r.Context(), app.ID)
	switch {
	case err == nil:
		latest = &d
	case !errors.Is(err, pgx.ErrNoRows):
		s.logger.Error("get latest deployment", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, s.toAppResponse(app, latest))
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

func (s *Server) stopApp(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requireApp(w, r)
	if !ok {
		return
	}
	d, err := s.apps.Stop(r.Context(), app.ID)
	if s.writeLifecycleError(w, "stop app", err) {
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) deleteApp(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requireApp(w, r)
	if !ok {
		return
	}
	if s.writeLifecycleError(w, "delete app", s.apps.Delete(r.Context(), app)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeLifecycleError answers the errors stop and delete can return. It
// reports whether it wrote a response.
func (s *Server) writeLifecycleError(w http.ResponseWriter, action string, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, store.ErrBusy):
		writeError(w, http.StatusConflict, "A deployment is in progress. Wait for it to finish and try again.")
	case errors.Is(err, store.ErrNotRunning):
		writeError(w, http.StatusConflict, "The app is not running.")
	default:
		s.logger.Error(action, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
	return true
}
