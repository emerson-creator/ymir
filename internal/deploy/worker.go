package deploy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/emerson-creator/ymir/internal/store"
	"github.com/emerson-creator/ymir/internal/store/db"
)

// Worker pulls queued deployments from Postgres and drives them through
// their lifecycle until the context is canceled.
type Worker struct {
	store        *store.Store
	exec         Executor
	logger       *slog.Logger
	pollInterval time.Duration
}

func NewWorker(id int, st *store.Store, exec Executor, logger *slog.Logger) *Worker {
	return &Worker{
		store:        st,
		exec:         exec,
		logger:       logger.With("worker", id),
		pollInterval: 2 * time.Second,
	}
}

// Run blocks until ctx is canceled.
func (w *Worker) Run(ctx context.Context) {
	w.logger.Info("worker started")
	defer w.logger.Info("worker stopped")

	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		w.drain(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// drain processes deployments until the queue is empty.
func (w *Worker) drain(ctx context.Context) {
	for ctx.Err() == nil {
		found, err := w.processNext(ctx)
		if err != nil {
			w.logger.Error("processing deployment", "err", err)
		}
		if !found {
			return
		}
	}
}

// processNext claims and runs one deployment. It reports whether a
// deployment was found, so the caller knows if the queue is empty.
func (w *Worker) processNext(ctx context.Context) (bool, error) {
	d, err := w.store.ClaimNextDeployment(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim deployment: %w", err)
	}

	log := w.logger.With("deployment_id", d.ID, "app_id", d.AppID)
	log.Info("deployment claimed")

	if err := w.exec.Build(ctx, d); err != nil {
		return true, w.fail(ctx, log, d, StatusBuilding, err)
	}
	if err := w.move(ctx, d, StatusBuilding, StatusDeploying); err != nil {
		return true, err
	}
	log.Info("build finished")

	if err := w.exec.Deploy(ctx, d); err != nil {
		return true, w.fail(ctx, log, d, StatusDeploying, err)
	}
	if _, err := StatusDeploying.Transition(StatusLive); err != nil {
		return true, err
	}
	if _, err := w.store.PromoteToLive(ctx, d.AppID, d.ID); err != nil {
		return true, fmt.Errorf("promote to live: %w", err)
	}
	log.Info("deployment is live")
	return true, nil
}

// move validates a transition against the state machine and persists it.
func (w *Worker) move(ctx context.Context, d db.Deployment, from, to Status) error {
	if _, err := from.Transition(to); err != nil {
		return err
	}
	_, err := w.store.UpdateDeploymentStatus(ctx, db.UpdateDeploymentStatusParams{
		ID:         d.ID,
		FromStatus: string(from),
		ToStatus:   string(to),
	})
	if err != nil {
		return fmt.Errorf("move %s -> %s: %w", from, to, err)
	}
	return nil
}

// fail records a failed deployment. It must work even when ctx was canceled
// (e.g. during shutdown), so it detaches from ctx's cancellation.
func (w *Worker) fail(ctx context.Context, log *slog.Logger, d db.Deployment, from Status, cause error) error {
	log.Warn("deployment failed", "stage", from, "err", cause)

	if _, err := from.Transition(StatusFailed); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	msg := cause.Error()
	_, err := w.store.UpdateDeploymentStatus(ctx, db.UpdateDeploymentStatusParams{
		ID:           d.ID,
		FromStatus:   string(from),
		ToStatus:     string(StatusFailed),
		ErrorMessage: &msg,
	})
	if err != nil {
		return fmt.Errorf("record failure: %w", err)
	}
	return nil
}