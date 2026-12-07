package container

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strconv"
	"strings"
)

// DockerCLI implements Runtime by calling the docker command-line client.
type DockerCLI struct{}

// Compile-time check that DockerCLI satisfies Runtime.
var _ Runtime = DockerCLI{}

func (d DockerCLI) Run(ctx context.Context, spec Spec) (Container, error) {
	args := []string{
		"run", "--detach",
		"--name", spec.Name,
		"--restart", "unless-stopped",
		// Empty host port = Docker picks a free one. Bound to loopback only:
		// apps are reached through Ymir, never directly from outside.
		"--publish", fmt.Sprintf("127.0.0.1::%d", spec.Port),
	}
	for k, v := range spec.Env {
		args = append(args, "--env", k+"="+v)
	}
	for k, v := range spec.Labels {
		args = append(args, "--label", k+"="+v)
	}
	args = append(args, spec.Image)

	out, err := docker(ctx, args...)
	if err != nil {
		return Container{}, err
	}
	id := strings.TrimSpace(out)

	hostPort, err := d.hostPort(ctx, id, spec.Port)
	if err != nil {
		_ = d.Remove(context.WithoutCancel(ctx), id)
		return Container{}, err
	}
	return Container{ID: id, HostPort: hostPort}, nil
}

// hostPort asks Docker which host port was mapped to the container port.
// `docker port` prints lines like "127.0.0.1:49153".
func (DockerCLI) hostPort(ctx context.Context, id string, port int) (int, error) {
	out, err := docker(ctx, "port", id, fmt.Sprintf("%d/tcp", port))
	if err != nil {
		return 0, err
	}
	first, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	_, p, err := net.SplitHostPort(strings.TrimSpace(first))
	if err != nil {
		return 0, fmt.Errorf("parse docker port output %q: %w", out, err)
	}
	return strconv.Atoi(p)
}

// Remove stops the container gracefully (SIGTERM, then SIGKILL after 10s)
// and deletes it.
func (DockerCLI) Remove(ctx context.Context, id string) error {
	_, _ = docker(ctx, "stop", "--time", "10", id)
	_, err := docker(ctx, "rm", "--force", id)
	return err
}

func (DockerCLI) Logs(ctx context.Context, id string, tail int, w io.Writer) error {
	cmd := exec.CommandContext(ctx, "docker", "logs", "--tail", strconv.Itoa(tail), id)
	cmd.Stdout, cmd.Stderr = w, w
	return cmd.Run()
}

// docker runs a docker command and returns its stdout. On failure the error
// includes stderr, which is where docker explains what went wrong.
func docker(ctx context.Context, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}