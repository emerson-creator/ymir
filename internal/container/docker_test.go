package container

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestWriteEnvFile(t *testing.T) {
	path, err := writeEnvFile(map[string]string{"A": "1", "SECRET": "p@ss=word"})
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("env file permissions = %o, want 600", perm)
		}
	}

	data, _ := os.ReadFile(path)
	for _, line := range []string{"A=1", "SECRET=p@ss=word"} {
		if !strings.Contains(string(data), line+"\n") {
			t.Errorf("env file is missing %q:\n%s", line, data)
		}
	}
}

func TestRunArgs(t *testing.T) {
	spec := Spec{
		Name:    "ymir-hello-1a2b3c4d",
		Image:   "ymir/hello:1a2b3c4d",
		Port:    8080,
		Network: "ymir-apps",
		Labels:  map[string]string{"ymir.app": "hello", "ymir.deployment": "1a2b"},
		Limits:  Limits{Memory: "256m", CPUs: "0.5", Pids: 256},
	}
	args := runArgs(spec, "/tmp/env")

	for _, want := range [][]string{
		{"--network", "ymir-apps"},
		{"--memory", "256m", "--memory-swap", "256m"},
		{"--cpus", "0.5"},
		{"--pids-limit", "256"},
		{"--env-file", "/tmp/env"},
		{"--label", "ymir.app=hello", "--label", "ymir.deployment=1a2b"},
	} {
		if !containsRun(args, want) {
			t.Errorf("args %v\nare missing %v", args, want)
		}
	}
	if slices.Contains(args, "--publish") {
		t.Error("a container on a network must not publish ports")
	}
	if args[len(args)-1] != spec.Image {
		t.Errorf("the image must be the last argument, got %q", args[len(args)-1])
	}
}

func TestRunArgsWithoutLimits(t *testing.T) {
	args := runArgs(Spec{Name: "x", Image: "img", Port: 80}, "")
	for _, flag := range []string{"--memory", "--cpus", "--pids-limit", "--env-file"} {
		if slices.Contains(args, flag) {
			t.Errorf("unexpected %s in %v", flag, args)
		}
	}
	if !containsRun(args, []string{"--publish", "127.0.0.1::80"}) {
		t.Errorf("expected a loopback port mapping in %v", args)
	}
}

// containsRun reports whether want appears in args as consecutive elements.
func containsRun(args, want []string) bool {
	for i := 0; i+len(want) <= len(args); i++ {
		if slices.Equal(args[i:i+len(want)], want) {
			return true
		}
	}
	return false
}
