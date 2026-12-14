package deploy

import (
	"errors"
	"testing"
)

func TestTransitions(t *testing.T) {
	tests := []struct {
		name string
		from Status
		to   Status
		ok   bool
	}{
		{"happy path: queued to building", StatusQueued, StatusBuilding, true},
		{"happy path: building to deploying", StatusBuilding, StatusDeploying, true},
		{"happy path: deploying to live", StatusDeploying, StatusLive, true},
		{"rollback skips build", StatusQueued, StatusDeploying, true},
		{"build fails", StatusBuilding, StatusFailed, true},
		{"newer deploy replaces live", StatusLive, StatusSuperseded, true},
		{"user stops a live app", StatusLive, StatusStopped, true},
		{"only a live app can stop", StatusBuilding, StatusStopped, false},
		{"stopped is terminal", StatusStopped, StatusLive, false},
		{"cannot skip to live", StatusQueued, StatusLive, false},
		{"cannot cancel while deploying", StatusDeploying, StatusCanceled, false},
		{"failed is terminal", StatusFailed, StatusQueued, false},
		{"superseded cannot come back", StatusSuperseded, StatusLive, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.from.Transition(tt.to)
			if tt.ok {
				if err != nil {
					t.Fatalf("expected success, got %v", err)
				}
				if got != tt.to {
					t.Fatalf("got %s, want %s", got, tt.to)
				}
				return
			}
			var invalid ErrInvalidTransition
			if !errors.As(err, &invalid) {
				t.Fatalf("expected ErrInvalidTransition, got %v", err)
			}
			if got != tt.from {
				t.Fatalf("status must not change on error: got %s, want %s", got, tt.from)
			}
		})
	}
}

func TestTerminal(t *testing.T) {
	terminal := map[Status]bool{
		StatusQueued: false, StatusBuilding: false, StatusDeploying: false, StatusLive: false,
		StatusFailed: true, StatusSuperseded: true, StatusCanceled: true, StatusStopped: true,
	}
	for s, want := range terminal {
		if got := s.Terminal(); got != want {
			t.Errorf("%s.Terminal() = %v, want %v", s, got, want)
		}
	}
	if Status("bogus").Terminal() {
		t.Error("unknown status must not be terminal")
	}
}