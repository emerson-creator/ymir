// Package build turns a Git repository into a Docker image.
package build

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"github.com/emerson-creator/ymir/internal/store/db"
)

type Result struct {
	CommitSHA string
	ImageRef  string
}

type Builder struct{}

// Build clones the app's repository and builds its Dockerfile. All command
// output is written to logs so the user can follow the build.
func (b *Builder) Build(ctx context.Context, app db.App, deploymentID uuid.UUID, logs io.Writer) (Result, error) {
	dir, err := os.MkdirTemp("", "ymir-build-*")
	if err != nil {
		return Result{}, fmt.Errorf("create build dir: %w", err)
	}
	defer os.RemoveAll(dir)

	fmt.Fprintf(logs, "==> Cloning %s (branch %s)\n", app.RepoUrl, app.Branch)
	err = run(ctx, logs, "", "git", "clone",
		"--depth", "1", "--single-branch", "--branch", app.Branch,
		"--", app.RepoUrl, dir)
	if err != nil {
		return Result{}, fmt.Errorf("git clone: %w", err)
	}

	sha, err := output(ctx, dir, "git", "rev-parse", "HEAD")
	if err != nil {
		return Result{}, fmt.Errorf("read commit: %w", err)
	}

	// filepath.IsLocal rejects things like "../../etc/passwd".
	if !filepath.IsLocal(app.DockerfilePath) {
		return Result{}, fmt.Errorf("dockerfile path %q must be inside the repository", app.DockerfilePath)
	}
	dockerfile := filepath.Join(dir, app.DockerfilePath)
	if _, err := os.Stat(dockerfile); errors.Is(err, fs.ErrNotExist) {
		return Result{}, fmt.Errorf("no Dockerfile found at %q", app.DockerfilePath)
	}

	image := fmt.Sprintf("ymir/%s:%s", app.Name, deploymentID.String()[:8])
	fmt.Fprintf(logs, "==> Building image %s from commit %s\n", image, short(sha, 7))
	err = run(ctx, logs, dir, "docker", "build",
		"--progress=plain",
		"--file", dockerfile,
		"--tag", image,
		"--label", "ymir.app="+app.Name,
		"--label", "ymir.deployment="+deploymentID.String(),
		".")
	if err != nil {
		return Result{}, fmt.Errorf("docker build: %w", err)
	}

	return Result{CommitSHA: sha, ImageRef: image}, nil
}

// run executes a command streaming stdout and stderr into logs.
func run(ctx context.Context, logs io.Writer, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout = logs
	cmd.Stderr = logs // same writer for both: exec serializes the writes
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0", // fail instead of hanging on private repos
		"DOCKER_BUILDKIT=1",
	)
	return cmd.Run()
}

// output executes a command and returns its trimmed stdout.
func output(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func short(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}