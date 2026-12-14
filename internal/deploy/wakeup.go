package deploy

// Wakeup lets the API tell idle workers that a deployment was just queued,
// so they start right away instead of waiting for their next poll. That keeps
// polling rare, and the database can sleep when nothing is happening.
type Wakeup chan struct{}

func NewWakeup() Wakeup {
	return make(Wakeup, 1)
}

// Notify never blocks: if a wake-up is already pending, one is enough,
// because the worker that takes it drains the whole queue.
func (w Wakeup) Notify() {
	select {
	case w <- struct{}{}:
	default:
	}
}
