// Package deploy contains the deployment orchestrator and the lifecycle
// state machine every deployment goes through.
package deploy

import "fmt"

// Status is the lifecycle state of a single deployment.
type Status string

const (
	StatusQueued     Status = "queued"     // waiting for a worker
	StatusBuilding   Status = "building"   // cloning the repo and building the image
	StatusDeploying  Status = "deploying"  // starting the container and running health checks
	StatusLive       Status = "live"       // receiving traffic
	StatusFailed     Status = "failed"     // build or deploy failed (terminal)
	StatusSuperseded Status = "superseded" // was live, replaced by a newer deployment (terminal)
	StatusCanceled   Status = "canceled"   // canceled by the user before going live (terminal)
	StatusStopped    Status = "stopped"    // was live, taken down by the user (terminal)
)

// transitions lists every legal move. Anything not listed here is rejected.
//
// queued -> deploying exists for rollbacks: a rollback is a new deployment
// that reuses an already built image, so it skips the build step.
var transitions = map[Status][]Status{
	StatusQueued:    {StatusBuilding, StatusDeploying, StatusCanceled},
	StatusBuilding:  {StatusDeploying, StatusFailed, StatusCanceled},
	StatusDeploying: {StatusLive, StatusFailed},
	StatusLive:      {StatusSuperseded, StatusStopped},
}

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	switch s {
	case StatusQueued, StatusBuilding, StatusDeploying, StatusLive,
		StatusFailed, StatusSuperseded, StatusCanceled, StatusStopped:
		return true
	}
	return false
}

// Terminal reports whether no further transitions are possible from s.
func (s Status) Terminal() bool {
	return s.Valid() && len(transitions[s]) == 0
}

// CanTransition reports whether moving from s to next is allowed.
func (s Status) CanTransition(next Status) bool {
	for _, allowed := range transitions[s] {
		if allowed == next {
			return true
		}
	}
	return false
}

// ErrInvalidTransition is returned when a state change is not allowed.
type ErrInvalidTransition struct {
	From, To Status
}

func (e ErrInvalidTransition) Error() string {
	return fmt.Sprintf("invalid deployment transition: %s -> %s", e.From, e.To)
}

// Transition returns next if the move is legal, or an ErrInvalidTransition.
func (s Status) Transition(next Status) (Status, error) {
	if !s.CanTransition(next) {
		return s, ErrInvalidTransition{From: s, To: next}
	}
	return next, nil
}