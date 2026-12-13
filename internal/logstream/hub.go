// Package logstream lets HTTP clients follow a deployment's log while it is
// being written, without polling the file.
package logstream

import (
	"sync"

	"github.com/google/uuid"
)

// Hub tracks which deployments are running and wakes up readers when their
// log grows.
//
// It broadcasts by closing a channel: every goroutine blocked on a channel
// wakes up when it is closed, no matter how many there are. The next Wait
// call gets a fresh channel.
type Hub struct {
	mu      sync.Mutex
	waiters map[uuid.UUID]chan struct{}
	running map[uuid.UUID]struct{}
}

func NewHub() *Hub {
	return &Hub{
		waiters: make(map[uuid.UUID]chan struct{}),
		running: make(map[uuid.UUID]struct{}),
	}
}

// Wait returns a channel that is closed the next time id's log changes or
// the deployment finishes.
func (h *Hub) Wait(id uuid.UUID) <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch, ok := h.waiters[id]
	if !ok {
		ch = make(chan struct{})
		h.waiters[id] = ch
	}
	return ch
}

// Notify wakes everyone waiting on id.
func (h *Hub) Notify(id uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.notifyLocked(id)
}

func (h *Hub) notifyLocked(id uuid.UUID) {
	if ch, ok := h.waiters[id]; ok {
		close(ch)
		delete(h.waiters, id)
	}
}

// Start marks a deployment as being executed by this process.
func (h *Hub) Start(id uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.running[id] = struct{}{}
}

// Finish marks a deployment as done: nothing will be written to its log
// anymore. Readers are woken up so they can send the end of the stream.
func (h *Hub) Finish(id uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.running, id)
	h.notifyLocked(id)
}

// Running reports whether id is being executed right now.
func (h *Hub) Running(id uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.running[id]
	return ok
}
