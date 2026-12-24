//go:build linux

package launch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCloseWindow(t *testing.T) {
	for name, tc := range map[string]struct {
		script string
		most   time.Duration
	}{
		"browser that ends when asked": {"exec sleep 60", time.Second},
		"browser that hangs":           {"trap '' TERM; sleep 60 & wait; wait", closeTimeout + time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "browser")
			if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+tc.script+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			w, err := openWith(bin, "http://127.0.0.1", "http://127.0.0.1/", t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(100 * time.Millisecond)
			start := time.Now()
			w.Close()
			if took := time.Since(start); took > tc.most {
				t.Errorf("closing took %v", took)
			}
			select {
			case <-w.closed:
			case <-time.After(time.Second):
				t.Error("the browser still runs")
			}
		})
	}
}
