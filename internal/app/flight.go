package app

import (
	"container/list"
	"context"
	"sync"

	"github.com/thiagoelg/signoff/internal/core"
)

type flight[T any] struct {
	done  chan struct{}
	value T
	err   error
}

// flights lets concurrent callers with the same key share one call.
type flights[T any] struct {
	tasks  *tasks
	mu     sync.Mutex
	active map[string]*flight[T]
}

// do keeps the call running when one caller gives up, because others may still wait for it.
func (f *flights[T]) do(ctx context.Context, key string, fn func(context.Context) (T, error)) (T, error) {
	f.mu.Lock()
	if f.active == nil {
		f.active = map[string]*flight[T]{}
	}
	call, running := f.active[key]
	if !running {
		call = &flight[T]{done: make(chan struct{})}
		started := f.tasks.start(func(ctx context.Context) {
			call.value, call.err = fn(ctx)
			f.mu.Lock()
			delete(f.active, key)
			f.mu.Unlock()
			close(call.done)
		})
		if !started {
			f.mu.Unlock()
			var zero T
			return zero, context.Canceled
		}
		f.active[key] = call
	}
	f.mu.Unlock()
	select {
	case <-call.done:
		return call.value, call.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

const maxDiffs = 40

// diffCache remembers the diffs that windows are showing, for later requests by ID.
type diffCache struct {
	mu    sync.Mutex
	byID  map[string]*list.Element
	order list.List
}

func (c *diffCache) get(id string) *core.Diff {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.byID[id]
	if !ok {
		return nil
	}
	c.order.MoveToFront(e)
	return e.Value.(*core.Diff)
}

func (c *diffCache) put(d *core.Diff) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byID == nil {
		c.byID = map[string]*list.Element{}
	}
	if e, ok := c.byID[d.ID]; ok {
		e.Value = d
		c.order.MoveToFront(e)
		return
	}
	c.byID[d.ID] = c.order.PushFront(d)
	if c.order.Len() > maxDiffs {
		oldest := c.order.Back()
		delete(c.byID, oldest.Value.(*core.Diff).ID)
		c.order.Remove(oldest)
	}
}
