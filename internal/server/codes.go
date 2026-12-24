package server

import (
	"crypto/rand"
	"sync"
	"time"
)

// codes let a browser sign in once. Other users of the machine can read the
// address that a browser was started with, so it must be worthless after that.
type codes struct {
	mu     sync.Mutex
	expiry map[string]time.Time
}

func (c *codes) create() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for code, end := range c.expiry {
		if now.After(end) {
			delete(c.expiry, code)
		}
	}
	code := rand.Text()
	c.expiry[code] = now.Add(openTime)
	return code
}

func (c *codes) redeem(code string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	end, known := c.expiry[code]
	delete(c.expiry, code)
	return known && time.Now().Before(end)
}
