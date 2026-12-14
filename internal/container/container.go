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
	// Network, if set, attaches the container to this Docker network instead
	// of publishing its port on the host.
	Network string
	Limits  Limits
}

// Limits caps what one app can use, so a runaway app (a memory leak, a busy
// loop, a fork bomb) can't starve the other apps or the host.
// Zero values mean "no limit".
type Limits struct {
	Memory string // e.g. "512m"
	CPUs   string // e.g. "0.5" is half a core
	Pids   int    // maximum number of processes
}

// Container is a running container.
type Container struct {
	ID       string
	HostPort int    // port on 127.0.0.1 mapped to Spec.Port; 0 on a network
	Address  string // host:port where Ymir reaches the app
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
	// RemoveImages deletes the unused images that carry this label
	// ("key=value"), to free disk space.
	RemoveImages(ctx context.Context, label string) error
}