package deploy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/emerson-creator/ymir/internal/build"
	"github.com/emerson-creator/ymir/internal/container"
	"github.com/emerson-creator/ymir/internal/logstream"
	"github.com/emerson-creator/ymir/internal/store"
	"github.com/emerson-creator/ymir/internal/store/db"
)

const healthTimeout = 60 * time.Second

// Router is the part of the reverse proxy the worker needs.
type Router interface {
	Reload(ctx context.Context) error
	URL(appName string) string
}

// Deps groups everything a Worker needs. A struct scales better than a
// constructor with eight positional parameters.
type Deps struct {
	Store   *store.Store
	Builder *build.Builder
	Runtime container.Runtime
	Router  Router
	Env     EnvSource
	Hub     *logstream.Hub
	LogDir  string
	Logger  *slog.Logger

	Wakeup       Wakeup        // the API signals new deployments here
	PollInterval time.Duration // safety net when no signal arrives
	Network      string        // Docker network for app containers ("" = publish ports)
	Limits       container.Limits
}

// EnvSource provides the decrypted environment variables of an app.
type EnvSource interface {
	Map(ctx context.Context, appID uuid.UUID) (map[string]string, error)
}

// Worker pulls queued deployments from Postgres and drives them through
// their lifecycle until the context is canceled.
type Worker struct {
	store        *store.Store
	builder      *build.Builder
	runtime      container.Runtime
	env          EnvSource
	router       Router
	hub          *logstream.Hub
	wakeup       Wakeup
	network      string
	limits       container.Limits
	logDir       string
	logger       *slog.Logger
	pollInterval time.Duration
}

func NewWorker(id int, d Deps) *Worker {
	return &Worker{
		store:        d.Store,
		builder:      d.Builder,
		runtime:      d.Runtime,
		router:       d.Router,
		env:          d.Env,
		hub:          d.Hub,
		wakeup:       d.Wakeup,
		network:      d.Network,
		limits:       d.Limits,
		logDir:       d.LogDir,
		logger:       d.Logger.With("worker", id),
		pollInterval: d.PollInterval,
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
		case <-w.wakeup:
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

	// Finish runs after execute has closed the log file, so readers that
	// see Finish know the log is complete.
	w.hub.Start(d.ID)
	defer w.hub.Finish(d.ID)

	return true, w.execute(ctx, log, d)
}

// triggerRollback marks deployments that redeploy an existing image.
const triggerRollback = "rollback"

// execute runs a claimed deployment: build (or reuse an image when rolling
// back), start, health check, go live.
func (w *Worker) execute(ctx context.Context, log *slog.Logger, d db.Deployment) error {
	// The claim already moved it: "building", or "deploying" for rollbacks.
	current := Status(d.Status)

	file, err := openLog(w.logDir, d.ID)
	if err != nil {
		return w.fail(ctx, log, d, current, fmt.Errorf("open log file: %w", err))
	}
	defer file.Close()

	// Every write to logs also wakes up the clients following it live.
	logs := logstream.NewWriter(file, w.hub, d.ID)

	// failAt records the error both in the user-facing log and in the database.
	failAt := func(stage Status, err error) error {
		step(logs, "Deployment failed: %v", err)
		return w.fail(ctx, log, d, stage, err)
	}

	step(logs, "Deployment %s started", d.ID)

	app, err := w.store.GetApp(ctx, d.AppID)
	if err != nil {
		return failAt(current, fmt.Errorf("load app: %w", err))
	}

	// --- Get an image: build it, or reuse the old one on rollback ---
	var image string
	if d.Trigger == triggerRollback {
		image, err = w.rollbackImage(ctx, d, logs)
		if err != nil {
			return failAt(StatusDeploying, err)
		}
	} else {
		image, err = w.build(ctx, log, app, d, logs)
		if err != nil {
			return failAt(StatusBuilding, err)
		}
		if err := w.move(ctx, d, StatusBuilding, StatusDeploying); err != nil {
			return err
		}
	}

	// --- Deploy ---
	c, err := w.start(ctx, app, d, image, logs)
	if err != nil {
		return failAt(StatusDeploying, err)
	}

	// --- Go live ---
	if _, err := StatusDeploying.Transition(StatusLive); err != nil {
		return err
	}
	_, superseded, err := w.store.PromoteToLive(ctx, d.AppID, d.ID)
	if err != nil {
		w.removeContainer(ctx, log, c.ID)
		return failAt(StatusDeploying, fmt.Errorf("promote to live: %w", err))
	}

	// Point traffic at the new container BEFORE stopping the old one.
	// If the reload fails, keep the old containers: the periodic reload
	// will switch traffic soon, and killing them now would cause downtime.
	if err := w.router.Reload(ctx); err != nil {
		log.Error("reload routes after deploy", "err", err)
		step(logs, "Deployment is live, but routing will update on the next refresh")
		return nil
	}
	step(logs, "Deployment is live at %s", w.router.URL(app.Name))
	log.Info("deployment is live", "address", c.Address)

	// Traffic now goes to the new version; retire the old one(s).
	for _, old := range superseded {
		if old.ContainerID != nil {
			w.removeContainer(ctx, log, *old.ContainerID)
		}
	}
	return nil
}

// build clones and builds the app, and records the result.
func (w *Worker) build(ctx context.Context, log *slog.Logger, app db.App, d db.Deployment, logs io.Writer) (string, error) {
	res, err := w.builder.Build(ctx, app, d.ID, logs)
	if err != nil {
		return "", err
	}
	err = w.store.SetDeploymentBuild(ctx, db.SetDeploymentBuildParams{
		ID:        d.ID,
		CommitSha: &res.CommitSHA,
		ImageRef:  &res.ImageRef,
	})
	if err != nil {
		return "", fmt.Errorf("save build result: %w", err)
	}
	log.Info("build finished", "image", res.ImageRef)
	return res.ImageRef, nil
}

// rollbackImage returns the image to redeploy, checking it still exists.
func (w *Worker) rollbackImage(ctx context.Context, d db.Deployment, logs io.Writer) (string, error) {
	if d.ImageRef == nil || d.RollbackOf == nil {
		return "", errors.New("rollback has no source deployment or image")
	}
	image := *d.ImageRef

	commit := "unknown"
	if d.CommitSha != nil {
		commit = shortSHA(*d.CommitSha)
	}
	step(logs, "Rolling back to deployment %s (commit %s); skipping build", d.RollbackOf.String()[:8], commit)
	step(logs, "Environment variables are the current ones, not those of the old deployment")

	ok, err := w.runtime.ImageExists(ctx, image)
	if err != nil {
		return "", fmt.Errorf("check image: %w", err)
	}
	if !ok {
		return "", fmt.Errorf("image %s no longer exists; redeploy from source instead", image)
	}
	return image, nil
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// start runs the container and waits until it answers HTTP requests.
// If anything fails, the new container is removed.
func (w *Worker) start(ctx context.Context, app db.App, d db.Deployment, image string, logs io.Writer) (container.Container, error) {
	if app.Port == nil {
		return container.Container{}, errors.New("app has no port configured")
	}
	port := int(*app.Port)

	env, err := w.env.Map(ctx, app.ID)
	if err != nil {
		return container.Container{}, fmt.Errorf("load environment variables: %w", err)
	}
	env["PORT"] = strconv.Itoa(port) // always set by Ymir

	// Only the count is logged: values may be secrets.
	step(logs, "Starting container from %s with %d environment variable(s)", image, len(env))
	if w.limits != (container.Limits{}) {
		step(logs, "Limits: %s", describeLimits(w.limits))
	}
	c, err := w.runtime.Run(ctx, container.Spec{
		Name:    fmt.Sprintf("ymir-%s-%s", app.Name, d.ID.String()[:8]),
		Image:   image,
		Port:    port,
		Env:     env,
		Network: w.network,
		Limits:  w.limits,
		Labels: map[string]string{
			"ymir.app":        app.Name,
			"ymir.deployment": d.ID.String(),
		},
	})
	if err != nil {
		return container.Container{}, fmt.Errorf("start container: %w", err)
	}

	var hostPort *int32
	if c.HostPort != 0 {
		hp := int32(c.HostPort)
		hostPort = &hp
	}
	err = w.store.SetDeploymentContainer(ctx, db.SetDeploymentContainerParams{
		ID:          d.ID,
		ContainerID: &c.ID,
		HostPort:    hostPort,
		Address:     &c.Address,
	})
	if err != nil {
		w.removeContainer(ctx, w.logger, c.ID)
		return container.Container{}, fmt.Errorf("save container: %w", err)
	}

	step(logs, "Waiting for the app to answer on port %d (timeout %s)", port, healthTimeout)
	url := "http://" + c.Address + "/"
	if err := waitHealthy(ctx, url, healthTimeout); err != nil {
		// Show the user why their app didn't come up.
		step(logs, "Last container output:")
		_ = w.runtime.Logs(context.WithoutCancel(ctx), c.ID, 50, logs)
		w.removeContainer(ctx, w.logger, c.ID)
		return container.Container{}, fmt.Errorf("health check: %w", err)
	}
	return c, nil
}

// removeContainer is best effort: a leftover container is a leak, not a
// failed deployment, so it only logs errors.
func (w *Worker) removeContainer(ctx context.Context, log *slog.Logger, id string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := w.runtime.Remove(ctx, id); err != nil {
		log.Warn("remove container", "container_id", id, "err", err)
	}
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

// describeLimits turns limits into "256m memory, 0.5 CPU, 256 processes".
func describeLimits(l container.Limits) string {
	var parts []string
	if l.Memory != "" {
		parts = append(parts, l.Memory+" memory")
	}
	if l.CPUs != "" {
		parts = append(parts, l.CPUs+" CPU")
	}
	if l.Pids > 0 {
		parts = append(parts, strconv.Itoa(l.Pids)+" processes")
	}
	return strings.Join(parts, ", ")
}
