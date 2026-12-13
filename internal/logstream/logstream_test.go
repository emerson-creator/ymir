package logstream

import (
	"bytes"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLineReaderGrowingFile(t *testing.T) {
	var file bytes.Buffer // behaves like a file being appended to
	lr := NewLineReader(&file, 0)

	file.WriteString("cloning\nbuild")
	lines, err := lr.ReadLines()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].Text != "cloning" || lines[0].Offset != 8 {
		t.Fatalf("first read: got %+v", lines)
	}

	// The rest of the unfinished line arrives later.
	file.WriteString("ing image\r\ndone\n")
	lines, _ = lr.ReadLines()
	if len(lines) != 2 || lines[0].Text != "building image" || lines[1].Text != "done" {
		t.Fatalf("second read: got %+v", lines)
	}
	if lines[1].Offset != int64(len("cloning\nbuilding image\r\ndone\n")) {
		t.Fatalf("offset = %d", lines[1].Offset)
	}

	file.WriteString("no newline")
	lines, _ = lr.ReadLines()
	if len(lines) != 0 {
		t.Fatalf("partial line must wait, got %+v", lines)
	}
	if last, ok := lr.Flush(); !ok || last.Text != "no newline" {
		t.Fatalf("flush: got %+v %v", last, ok)
	}
}

func TestHubWakesAllWaiters(t *testing.T) {
	h := NewHub()
	id := uuid.New()

	a, b := h.Wait(id), h.Wait(id)
	h.Notify(id)

	for _, ch := range []<-chan struct{}{a, b} {
		select {
		case <-ch:
		case <-time.After(time.Second):
			t.Fatal("waiter was not woken up")
		}
	}

	// After a notification, waiters get a new, open channel.
	select {
	case <-h.Wait(id):
		t.Fatal("new wait channel should still be open")
	default:
	}
}

func TestHubFinish(t *testing.T) {
	h := NewHub()
	id := uuid.New()

	h.Start(id)
	if !h.Running(id) {
		t.Fatal("expected running")
	}
	ch := h.Wait(id)
	h.Finish(id)

	if h.Running(id) {
		t.Fatal("expected not running after Finish")
	}
	select {
	case <-ch:
	default:
		t.Fatal("Finish must wake waiters")
	}
}
