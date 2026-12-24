package server

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestCodes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := codes{expiry: map[string]time.Time{}}
		first, late := c.create(), c.create()
		if !c.redeem(first) {
			t.Error("a new code must work")
		}
		if c.redeem(first) {
			t.Error("a code must work only once")
		}
		if c.redeem("") || c.redeem("made up") {
			t.Error("an unknown code must not work")
		}
		time.Sleep(openTime)
		if c.redeem(late) {
			t.Error("an old code must not work")
		}
	})
}
