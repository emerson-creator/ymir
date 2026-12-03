package store

import (
	"context"
	"fmt"

	"github.com/google/uuid"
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

// PromoteToLive marks the app's current live deployment as superseded and
// makes deploymentID live, atomically. Locking the app row first serializes
// concurrent promotions of the same app, so the "one live per app" unique
// index is never violated.
func (s *Store) PromoteToLive(ctx context.Context, appID, deploymentID uuid.UUID) (db.Deployment, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return db.Deployment{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) // no-op once committed

	q := s.Queries.WithTx(tx)

	if _, err := q.LockApp(ctx, appID); err != nil {
		return db.Deployment{}, fmt.Errorf("lock app: %w", err)
	}
	if err := q.SupersedeLiveDeployment(ctx, appID); err != nil {
		return db.Deployment{}, fmt.Errorf("supersede live deployment: %w", err)
	}
	d, err := q.UpdateDeploymentStatus(ctx, db.UpdateDeploymentStatusParams{
		ID:         deploymentID,
		FromStatus: "deploying",
		ToStatus:   "live",
	})
	if err != nil {
		return db.Deployment{}, fmt.Errorf("mark live: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return db.Deployment{}, fmt.Errorf("commit: %w", err)
	}
	return d, nil
}