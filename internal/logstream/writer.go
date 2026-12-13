package logstream

import (
	"io"

	"github.com/google/uuid"
)

// Writer wraps the log file and notifies the hub after every write.
type Writer struct {
	w   io.Writer
	hub *Hub
	id  uuid.UUID
}

func NewWriter(w io.Writer, hub *Hub, id uuid.UUID) *Writer {
	return &Writer{w: w, hub: hub, id: id}
}

func (n *Writer) Write(p []byte) (int, error) {
	k, err := n.w.Write(p)
	if k > 0 {
		n.hub.Notify(n.id)
	}
	return k, err
}
