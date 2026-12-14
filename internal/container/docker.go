package container

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// DockerCLI implements Runtime by calling the docker command-line client.
type DockerCLI struct{}

// Compile-time check that DockerCLI satisfies Runtime.
var _ Runtime = DockerCLI{}

func (d DockerCLI) Run(ctx context.Context, spec Spec) (Container, error) {
	var envFile string
	if len(spec.Env) > 0 {
		f, err := writeEnvFile(spec.Env)
		if err != nil {
			return Container{}, err
		}
		defer os.Remove(f)
		envFile = f
	}

	out, err := docker(ctx, runArgs(spec, envFile)...)
	if err != nil {
		return Container{}, err
	}
	id := strings.TrimSpace(out)

	if spec.Network != "" {
		// Docker's embedded DNS resolves the container name on the network,
		// and the name never changes, even when Docker restarts the container.
		return Container{ID: id, Address: fmt.Sprintf("%s:%d", spec.Name, spec.Port)}, nil
	}

	hostPort, err := d.HostPort(ctx, id, spec.Port)
	if err != nil {
		_ = d.Remove(context.WithoutCancel(ctx), id)
		return Container{}, err
	}
	return Container{ID: id, HostPort: hostPort, Address: fmt.Sprintf("127.0.0.1:%d", hostPort)}, nil
}

// runArgs builds the `docker run` arguments for spec. It is a pure function,
// separate from Run, so it can be tested without Docker.
func runArgs(spec Spec, envFile string) []string {
	args := []string{
		"run", "--detach",
		"--name", spec.Name,
		"--restart", "unless-stopped",
	}
	if spec.Network != "" {
		// Same network as Ymir: reachable by name, nothing published on the host.
		args = append(args, "--network", spec.Network)
	} else {
		// Empty host port = Docker picks a free one. Bound to loopback only:
		// apps are reached through Ymir, never directly from outside.
		args = append(args, "--publish", fmt.Sprintf("127.0.0.1::%d", spec.Port))
	}
	args = append(args, limitArgs(spec.Limits)...)
	if envFile != "" {
		args = append(args, "--env-file", envFile)
	}
	// Sorted so the command is the same every time (and easy to test).
	for _, k := range slices.Sorted(maps.Keys(spec.Labels)) {
		args = append(args, "--label", k+"="+spec.Labels[k])
	}
	return append(args, spec.Image)
}

func limitArgs(l Limits) []string {
	var args []string
	if l.Memory != "" {
		// Swap gets the same value: the app can't dodge the limit by swapping,
		// it is stopped (and restarted) when it goes over.
		args = append(args, "--memory", l.Memory, "--memory-swap", l.Memory)
	}
	if l.CPUs != "" {
		args = append(args, "--cpus", l.CPUs)
	}
	if l.Pids > 0 {
		args = append(args, "--pids-limit", strconv.Itoa(l.Pids))
	}
	return args
}

// HostPort asks Docker which host port was mapped to the container port.
// `docker port` prints lines like "127.0.0.1:49153".
func (DockerCLI) HostPort(ctx context.Context, id string, port int) (int, error) {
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

func (DockerCLI) ImageExists(ctx context.Context, ref string) (bool, error) {
	_, err := docker(ctx, "image", "inspect", "--format", "{{.Id}}", ref)
	if err == nil {
		return true, nil
	}
	if strings.Contains(err.Error(), "No such image") {
		return false, nil
	}
	return false, err
}

func (DockerCLI) RemoveImages(ctx context.Context, label string) error {
	_, err := docker(ctx, "image", "prune", "--all", "--force", "--filter", "label="+label)
	return err
}

func (DockerCLI) Logs(ctx context.Context, id string, tail int, w io.Writer) error {
	cmd := exec.CommandContext(ctx, "docker", "logs", "--tail", strconv.Itoa(tail), id)
	cmd.Stdout, cmd.Stderr = w, w
	return cmd.Run()
}

// writeEnvFile writes env vars to a private temp file (mode 0600).
// Passing them as --env KEY=VALUE arguments would expose secret values to
// anyone on the host who can list processes (ps aux).
func writeEnvFile(env map[string]string) (path string, err error) {
	f, err := os.CreateTemp("", "ymir-env-*")
	if err != nil {
		return "", fmt.Errorf("create env file: %w", err)
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(f.Name())
		}
	}()

	for k, v := range env {
		if _, err = fmt.Fprintf(f, "%s=%s\n", k, v); err != nil {
			return "", fmt.Errorf("write env file: %w", err)
		}
	}
	return f.Name(), nil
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