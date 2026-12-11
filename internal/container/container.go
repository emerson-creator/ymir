// Package container runs and manages application containers.
//
// It is not called "runtime" to avoid shadowing Go's standard runtime package.
package container

import (
	"context"
	"io"
)

// Spec describes a container to start.
type Spec struct {
	Name   string
	Image  string
	Port   int // port the app listens on inside the container
	Env    map[string]string
	Labels map[string]string
}

// Container is a running container.
type Container struct {
	ID       string
	HostPort int // port on 127.0.0.1 mapped to Spec.Port
}

// Runtime is everything Ymir needs from a container engine. Docker is the
// only implementation today; Kubernetes could be another one.
type Runtime interface {
	Run(ctx context.Context, spec Spec) (Container, error)
	Remove(ctx context.Context, id string) error
	Logs(ctx context.Context, id string, tail int, w io.Writer) error
	// HostPort reports the host port currently mapped to the container port.
	// It can change when Docker restarts the container.
	HostPort(ctx context.Context, id string, port int) (int, error)
	// ImageExists reports whether an image is available locally.
	ImageExists(ctx context.Context, ref string) (bool, error)
}