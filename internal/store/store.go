package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/emerson-creator/ymir/internal/store/db"
)

// Store exposes the generated queries plus operations that need a transaction.
type Store struct {
	*db.Queries
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{Queries: db.New(pool), pool: pool}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// InTx runs fn inside a transaction. It commits if fn returns nil and rolls
// back otherwise.
func (s *Store) InTx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) // no-op once committed

	if err := fn(s.Queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// PromoteToLive marks the app's current live deployment as superseded and
// makes deploymentID live, atomically. It returns the new live deployment and
// the ones it replaced, so the caller can stop their containers.
//
// Locking the app row first serializes concurrent promotions of the same app,
// so the "one live per app" unique index is never violated.
func (s *Store) PromoteToLive(ctx context.Context, appID, deploymentID uuid.UUID) (db.Deployment, []db.Deployment, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return db.Deployment{}, nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) // no-op once committed

	q := s.Queries.WithTx(tx)

	if _, err := q.LockApp(ctx, appID); err != nil {
		return db.Deployment{}, nil, fmt.Errorf("lock app: %w", err)
	}
	superseded, err := q.SupersedeLiveDeployment(ctx, appID)
	if err != nil {
		return db.Deployment{}, nil, fmt.Errorf("supersede live deployment: %w", err)
	}
	live, err := q.UpdateDeploymentStatus(ctx, db.UpdateDeploymentStatusParams{
		ID:         deploymentID,
		FromStatus: "deploying",
		ToStatus:   "live",
	})
	if err != nil {
		return db.Deployment{}, nil, fmt.Errorf("mark live: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return db.Deployment{}, nil, fmt.Errorf("commit: %w", err)
	}
	return live, superseded, nil
}

// QueueDeployment enqueues a build-and-deploy of the app.
func (s *Store) QueueDeployment(ctx context.Context, appID uuid.UUID, trigger string) (db.Deployment, error) {
	return s.queue(ctx, appID, func(q *db.Queries) (db.Deployment, error) {
		return q.EnqueueDeployment(ctx, db.EnqueueDeploymentParams{AppID: appID, Trigger: trigger})
	})
}

// QueueRollback enqueues a deployment that redeploys target's image.
func (s *Store) QueueRollback(ctx context.Context, target db.Deployment) (db.Deployment, error) {
	return s.queue(ctx, target.AppID, func(q *db.Queries) (db.Deployment, error) {
		return q.EnqueueRollback(ctx, db.EnqueueRollbackParams{
			AppID:      target.AppID,
			RollbackOf: &target.ID,
			ImageRef:   target.ImageRef,
			CommitSha:  target.CommitSha,
		})
	})
}

// queue cancels the app's deployments that are still waiting and inserts a
// new one, atomically. Locking the app row means two requests arriving at
// the same time can't both survive: the second one cancels the first.
func (s *Store) queue(ctx context.Context, appID uuid.UUID, insert func(q *db.Queries) (db.Deployment, error)) (db.Deployment, error) {
	var d db.Deployment
	err := s.InTx(ctx, func(q *db.Queries) error {
		if _, err := q.LockApp(ctx, appID); err != nil {
			return fmt.Errorf("lock app: %w", err)
		}
		if _, err := q.CancelQueuedDeployments(ctx, appID); err != nil {
			return fmt.Errorf("cancel queued deployments: %w", err)
		}
		var err error
		d, err = insert(q)
		if err != nil {
			return fmt.Errorf("insert deployment: %w", err)
		}
		return nil
	})
	return d, err
}

var (
	// ErrBusy: a worker is building or deploying the app right now.
	ErrBusy = errors.New("a deployment is in progress")
	// ErrNotRunning: the app has no live deployment to stop.
	ErrNotRunning = errors.New("the app is not running")
)

// StopApp marks the app's live deployment as stopped and returns it, so the
// caller can remove its container. Queued deployments are canceled too:
// stopping means "nothing should run", not "run the next one".
func (s *Store) StopApp(ctx context.Context, appID uuid.UUID) (db.Deployment, error) {
	var stopped db.Deployment
	err := s.InTx(ctx, func(q *db.Queries) error {
		if err := lockIdle(ctx, q, appID); err != nil {
			return err
		}
		if _, err := q.CancelQueuedDeployments(ctx, appID); err != nil {
			return fmt.Errorf("cancel queued deployments: %w", err)
		}
		live, err := q.GetLiveDeployment(ctx, appID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotRunning
		}
		if err != nil {
			return fmt.Errorf("get live deployment: %w", err)
		}
		stopped, err = q.UpdateDeploymentStatus(ctx, db.UpdateDeploymentStatusParams{
			ID:         live.ID,
			FromStatus: "live",
			ToStatus:   "stopped",
		})
		return err
	})
	return stopped, err
}

// DeleteApp deletes the app with its deployments and env vars. It returns
// the deployments it deleted, so the caller can clean up what lives outside
// the database: containers, images and log files.
func (s *Store) DeleteApp(ctx context.Context, appID uuid.UUID) ([]db.Deployment, error) {
	var deleted []db.Deployment
	err := s.InTx(ctx, func(q *db.Queries) error {
		if err := lockIdle(ctx, q, appID); err != nil {
			return err
		}
		var err error
		deleted, err = q.ListAllDeploymentsByApp(ctx, appID)
		if err != nil {
			return fmt.Errorf("list deployments: %w", err)
		}
		return q.DeleteApp(ctx, appID)
	})
	return deleted, err
}

// lockIdle locks the app row and fails with ErrBusy if a worker is in the
// middle of a deployment: removing its container under it would leave both
// the database and Docker in a confusing state.
func lockIdle(ctx context.Context, q *db.Queries, appID uuid.UUID) error {
	if _, err := q.LockApp(ctx, appID); err != nil {
		return fmt.Errorf("lock app: %w", err)
	}
	running, err := q.CountRunningDeployments(ctx, appID)
	if err != nil {
		return fmt.Errorf("count running deployments: %w", err)
	}
	if running > 0 {
		return ErrBusy
	}
	return nil
}
