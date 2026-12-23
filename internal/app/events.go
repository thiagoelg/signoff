package app

import (
	"sync"

	"github.com/thiagoelg/signoff/internal/core"
)

const eventBuffer = 64

// Events hands every published event to all subscribers.
type Events struct {
	mu   sync.Mutex
	subs map[chan core.Event]struct{}
}

func NewEvents() *Events { return &Events{subs: map[chan core.Event]struct{}{}} }

func (e *Events) Subscribe() (events <-chan core.Event, cancel func()) {
	ch := make(chan core.Event, eventBuffer)
	e.mu.Lock()
	e.subs[ch] = struct{}{}
	e.mu.Unlock()
	return ch, func() {
		e.mu.Lock()
		delete(e.subs, ch)
		e.mu.Unlock()
	}
}

func (e *Events) Publish(ev core.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for ch := range e.subs {
		select {
		case ch <- ev:
		default:
			// A stalled window must not block the others.
		}
	}
}

func (e *Events) RepoStatus(s core.RepoStatus) {
	e.Publish(core.Event{Type: core.EventTypeRepo, Repo: &s})
}
