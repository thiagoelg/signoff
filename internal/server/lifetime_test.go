package server

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestLifetime(t *testing.T) {
	for name, tc := range map[string]struct {
		use  func(l *lifetime)
		want time.Duration
	}{
		"no window ever opens": {func(*lifetime) {}, openTime},
		"the only window closes": {func(l *lifetime) {
			l.windowOpened()
			time.Sleep(time.Hour)
			l.windowClosed()
		}, time.Hour + reloadTime},
		"a window reloads": {func(l *lifetime) {
			l.windowOpened()
			l.windowClosed()
			time.Sleep(time.Second)
			l.windowOpened()
			time.Sleep(time.Hour)
			l.windowClosed()
		}, time.Hour + time.Second + reloadTime},
		"one of two windows closes": {func(l *lifetime) {
			l.windowOpened()
			l.windowOpened()
			l.windowClosed()
			time.Sleep(time.Hour)
			l.windowClosed()
		}, time.Hour + reloadTime},
		"another window is on its way": {func(l *lifetime) {
			l.windowOpened()
			l.windowClosed()
			l.extend(openTime)
		}, openTime},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				l := newLifetime()
				tc.use(l)
				<-l.over
				if got := time.Since(start); got != tc.want {
					t.Errorf("ended after %v, want %v", got, tc.want)
				}
			})
		})
	}
}
