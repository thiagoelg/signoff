package server

import (
	"sync"
	"time"
)

const (
	// A window that reloads disconnects for a moment.
	reloadTime = 2 * time.Second
	// A browser that starts for the first time can take long to show the window.
	openTime = 5 * time.Minute
)

// lifetime ends when no window needs the server any more.
type lifetime struct {
	over chan struct{}

	mu      sync.Mutex
	windows int
	until   time.Time
	timer   *time.Timer
	once    sync.Once
}

func newLifetime() *lifetime {
	l := &lifetime{over: make(chan struct{})}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.until = time.Now().Add(openTime)
	l.timer = time.AfterFunc(openTime, l.check)
	return l
}

func (l *lifetime) check() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.windows > 0 {
		return
	}
	if left := time.Until(l.until); left > 0 {
		l.timer.Reset(left)
		return
	}
	l.once.Do(func() { close(l.over) })
}

func (l *lifetime) windowOpened() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.windows++
}

func (l *lifetime) windowClosed() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.windows--
	if l.windows == 0 {
		l.until = time.Now().Add(reloadTime)
		l.timer.Reset(reloadTime)
	}
}

// extend keeps the server for at least d longer.
func (l *lifetime) extend(d time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if until := time.Now().Add(d); until.After(l.until) {
		l.until = until
	}
}
