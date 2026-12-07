package deploy

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

// LogPath is where the build and deploy output of a deployment is stored.
func LogPath(dir string, id uuid.UUID) string {
	return filepath.Join(dir, id.String()+".log")
}

func openLog(dir string, id uuid.UUID) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(LogPath(dir, id), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

// step writes a Ymir status line, visually distinct from command output.
func step(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, "==> "+format+"\n", args...)
}