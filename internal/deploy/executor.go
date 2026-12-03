package deploy

import (
	"context"
	"time"

	"github.com/emerson-creator/ymir/internal/store/db"
)

// Executor performs the actual work of a deployment. The worker only drives
// the lifecycle; how an image is built and run lives behind this interface.
type Executor interface {
	Build(ctx context.Context, d db.Deployment) error
	Deploy(ctx context.Context, d db.Deployment) error
}

// SimulatedExecutor pretends to build and deploy by waiting. It lets us test
// the queue and the lifecycle before Docker is wired in.
type SimulatedExecutor struct {
	BuildTime  time.Duration
	DeployTime time.Duration
}

func (e SimulatedExecutor) Build(ctx context.Context, _ db.Deployment) error {
	return sleep(ctx, e.BuildTime)
}

func (e SimulatedExecutor) Deploy(ctx context.Context, _ db.Deployment) error {
	return sleep(ctx, e.DeployTime)
}

// sleep waits for d or until ctx is canceled, whichever comes first.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}