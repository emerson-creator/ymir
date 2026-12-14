package deploy

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/emerson-creator/ymir/internal/container"
	"github.com/emerson-creator/ymir/internal/store"
	"github.com/emerson-creator/ymir/internal/store/db"
)

// Manager stops and deletes apps: the operations that take something down,
// as opposed to the worker, which brings things up.
type Manager struct {
	store   *store.Store
	runtime container.Runtime
	router  Router
	logDir  string
	logger  *slog.Logger
}

func NewManager(d Deps) *Manager {
	return &Manager{
		store:   d.Store,
		runtime: d.Runtime,
		router:  d.Router,
		logDir:  d.LogDir,
		logger:  d.Logger.With("component", "manager"),
	}
}

// Stop takes a live app down. Its image is kept, so it can be started again
// in seconds by redeploying that image (a rollback to the stopped deployment).
func (m *Manager) Stop(ctx context.Context, appID uuid.UUID) (db.Deployment, error) {
	stopped, err := m.store.StopApp(ctx, appID)
	if err != nil {
		return db.Deployment{}, err
	}

	// The cleanup must finish even if the HTTP client goes away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()

	// Remove the route first, so visitors get a clean 404 instead of a 502
	// from a container that is shutting down.
	m.reloadRoutes(ctx)
	if stopped.ContainerID != nil {
		m.removeContainer(ctx, *stopped.ContainerID)
	}
	m.logger.Info("app stopped", "app_id", appID, "deployment_id", stopped.ID)
	return stopped, nil
}

// Delete removes the app and everything it left behind: its container,
// its images, its log files and its rows in the database.
func (m *Manager) Delete(ctx context.Context, app db.App) error {
	deleted, err := m.store.DeleteApp(ctx, app.ID)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()

	m.reloadRoutes(ctx)
	for _, d := range deleted {
		// Containers of older deployments were removed when they were
		// replaced; only the live one is still running.
		if d.Status == string(StatusLive) && d.ContainerID != nil {
			m.removeContainer(ctx, *d.ContainerID)
		}
		if err := os.Remove(LogPath(m.logDir, d.ID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			m.logger.Warn("remove log file", "deployment_id", d.ID, "err", err)
		}
	}
	// Containers are gone, so every image of the app is unused now.
	if err := m.runtime.RemoveImages(ctx, "ymir.app="+app.Name); err != nil {
		m.logger.Warn("remove images", "app", app.Name, "err", err)
	}

	m.logger.Info("app deleted", "app", app.Name, "deployments", len(deleted))
	return nil
}

func (m *Manager) reloadRoutes(ctx context.Context) {
	if err := m.router.Reload(ctx); err != nil {
		m.logger.Warn("reload routes", "err", err)
	}
}

func (m *Manager) removeContainer(ctx context.Context, id string) {
	if err := m.runtime.Remove(ctx, id); err != nil {
		m.logger.Warn("remove container", "container_id", id, "err", err)
	}
}
