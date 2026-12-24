//go:build !windows

package launch

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

const (
	fakeServer  = "http://127.0.0.1:1"
	fakeFocus   = "SIGNOFF_FAKE_BROWSER_FOCUS"
	fakeJournal = "SIGNOFF_FAKE_BROWSER_JOURNAL"
)

func TestMain(m *testing.M) {
	if focus := os.Getenv(fakeFocus); focus != "" {
		playBrowser(focus == "true", os.Getenv(fakeJournal))
		return
	}
	os.Exit(m.Run())
}

// playBrowser answers like a browser that has one page and either gets the focus or not.
func playBrowser(focus bool, journal string) {
	log, _ := os.Create(journal)
	in, out := bufio.NewReader(os.NewFile(3, "commands")), os.NewFile(4, "answers")
	for {
		line, err := in.ReadBytes(0)
		if err != nil {
			return
		}
		var command struct {
			ID     int
			Method string
			Params struct{ Expression string }
		}
		_ = json.Unmarshal(line[:len(line)-1], &command)
		_, _ = fmt.Fprintln(log, command.Method, command.Params.Expression)
		result := map[string]any{}
		switch command.Method {
		case "Target.getTargets":
			result["targetInfos"] = []map[string]string{
				{"targetId": "other", "type": "page", "url": "https://example.com/"},
				{"targetId": "ours", "type": "page", "url": fakeServer + "/#/"},
			}
		case "Target.attachToTarget":
			result["sessionId"] = "s"
		case "Runtime.evaluate":
			result["result"] = map[string]any{"value": focus}
		}
		data, _ := json.Marshal(map[string]any{"id": command.ID, "result": result})
		_, _ = out.Write(append(data, 0))
	}
}

func TestShowWindow(t *testing.T) {
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	t.Setenv("SWAYSOCK", "")
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, focus := range []bool{true, false} {
		t.Run(fmt.Sprintf("focus %v", focus), func(t *testing.T) {
			journal := t.TempDir() + "/journal"
			t.Setenv(fakeFocus, fmt.Sprint(focus))
			t.Setenv(fakeJournal, journal)
			w, err := openWith(program, fakeServer, fakeServer+"/", t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := w.Show(`pr/github.com/kite/"kite/1`); (err == nil) != focus {
				t.Errorf("show: %v", err)
			}
			did, _ := os.ReadFile(journal)
			for _, want := range []string{`location.hash = "#/pr/github.com/kite/\"kite/1"`, "Target.activateTarget"} {
				if !strings.Contains(string(did), want) {
					t.Errorf("%q is missing in:\n%s", want, did)
				}
			}
			w.control.close()
			select {
			case <-w.closed:
			case <-time.After(5 * time.Second):
				t.Error("the browser outlives the pipes")
			}
		})
	}
}
