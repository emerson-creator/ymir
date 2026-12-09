package container

import (
	"os"
	"runtime"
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