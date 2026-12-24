//go:build !windows

package launch

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	showTimeout  = 5 * time.Second
	focusTimeout = time.Second
	focusPoll    = 50 * time.Millisecond
)

// control talks to the browser of a window over a pair of pipes, which no other program can reach.
// The browser ends when the pipes close, so it cannot outlive Signoff.
type control struct {
	commands *os.File
	theirs   []*os.File
	over     chan struct{}

	mu      sync.Mutex
	last    int
	waiting map[int]chan answer
}

type answer struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func newControl(cmd *exec.Cmd) (*control, error) {
	commandsOut, commandsIn, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	answersOut, answersIn, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err, commandsOut.Close(), commandsIn.Close())
	}
	// The browser expects them as the file descriptors 3 and 4, which are the first extra files.
	cmd.ExtraFiles = []*os.File{commandsOut, answersIn}
	cmd.Args = append(cmd.Args, "--remote-debugging-pipe")
	c := &control{commands: commandsIn, theirs: cmd.ExtraFiles, over: make(chan struct{}), waiting: map[int]chan answer{}}
	go c.read(answersOut)
	return c, nil
}

// started closes the ends of the pipes that belong to the browser.
func (c *control) started() {
	for _, f := range c.theirs {
		_ = f.Close()
	}
}

func (c *control) close() { _ = c.commands.Close() }

func (c *control) read(answers *os.File) {
	defer close(c.over)
	defer func() { _ = answers.Close() }()
	in := bufio.NewReader(answers)
	for {
		line, err := in.ReadBytes(0)
		if err != nil {
			return
		}
		var a answer
		if json.Unmarshal(line[:len(line)-1], &a) != nil {
			continue
		}
		c.mu.Lock()
		if waiting, ok := c.waiting[a.ID]; ok {
			delete(c.waiting, a.ID)
			waiting <- a
		}
		c.mu.Unlock()
	}
}

func (c *control) call(ctx context.Context, session, method string, params map[string]any, out any) error {
	c.mu.Lock()
	c.last++
	id, answered := c.last, make(chan answer, 1)
	c.waiting[id] = answered
	command := map[string]any{"id": id, "method": method, "params": params}
	if session != "" {
		command["sessionId"] = session
	}
	data, err := json.Marshal(command)
	if err == nil {
		_, err = c.commands.Write(append(data, 0))
	}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.waiting, id)
	}()
	if err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.over:
		return errors.New("the browser no longer listens")
	case a := <-answered:
		if a.Error != nil {
			return fmt.Errorf("%s: %s", method, a.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(a.Result, out)
	}
}

// page finds the page of Signoff. The browser may still be starting.
func (c *control) page(ctx context.Context, server string) (string, error) {
	for {
		var found struct {
			TargetInfos []struct{ TargetID, Type, URL string }
		}
		if err := c.call(ctx, "", "Target.getTargets", nil, &found); err != nil {
			return "", err
		}
		for _, t := range found.TargetInfos {
			if t.Type == "page" && strings.HasPrefix(t.URL, server+"/") {
				return t.TargetID, nil
			}
		}
		if err := pause(ctx); err != nil {
			return "", err
		}
	}
}

func pause(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(focusPoll):
		return nil
	}
}

// Show brings the window to the front and opens route in it, unless that is empty.
// It returns an error when the desktop did not give the focus to the window.
func (w *Window) Show(route string) error {
	ctx, cancel := context.WithTimeout(context.Background(), showTimeout)
	defer cancel()
	c := w.control
	page, err := c.page(ctx, w.server)
	if err != nil {
		return err
	}
	var attached struct{ SessionID string }
	if err := c.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": page, "flatten": true}, &attached); err != nil {
		return err
	}
	defer func() {
		_ = c.call(ctx, "", "Target.detachFromTarget", map[string]any{"sessionId": attached.SessionID}, nil)
	}()
	evaluate := func(script string) (bool, error) {
		var out struct{ Result struct{ Value any } }
		err := c.call(ctx, attached.SessionID, "Runtime.evaluate", map[string]any{"expression": script, "returnByValue": true}, &out)
		yes, _ := out.Result.Value.(bool)
		return yes, err
	}
	if route != "" {
		hash, err := json.Marshal("#/" + route)
		if err != nil {
			return err
		}
		if _, err := evaluate("location.hash = " + string(hash)); err != nil {
			return err
		}
	}
	if err := c.call(ctx, "", "Target.activateTarget", map[string]any{"targetId": page}, nil); err != nil {
		return err
	}
	focusWindow(ctx, w.process.Pid)
	for end := time.Now().Add(focusTimeout); time.Now().Before(end); {
		if focused, err := evaluate("document.hasFocus()"); focused || err != nil {
			return err
		}
		if err := pause(ctx); err != nil {
			return err
		}
	}
	return errors.New("the desktop did not bring the window to the front")
}
