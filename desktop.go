package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/thiagoelg/signoff/internal/app"
	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/install"
	"github.com/thiagoelg/signoff/internal/launch"
	"github.com/thiagoelg/signoff/internal/tray"
	"github.com/thiagoelg/signoff/web"
)

const (
	// At login, the tray can appear after the programs that want to use it.
	trayTimeout = time.Minute
	trayPoll    = time.Second
	askTimeout  = 10 * time.Second
)

func linkTo(server, code, route string) string {
	link := server + "/?code=" + code
	if route != "" {
		link += "&open=" + url.QueryEscape(route)
	}
	return link
}

// desktop opens the windows of the running server and closes them with it.
type desktop struct {
	url        string
	profile    string
	signInCode func() string

	// opening is held while a window opens, so that a second click finds it.
	opening sync.Mutex
	mu      sync.Mutex
	windows []*launch.Window
}

func (d *desktop) OpenLink(url string) error { return launch.OpenLink(url) }

// OpenWindow shows the window that is already open, or opens one.
func (d *desktop) OpenWindow(route string, tab bool) error {
	d.opening.Lock()
	defer d.opening.Unlock()
	if window := d.latest(); !tab && window != nil && window.Show(route) == nil {
		return nil
	}
	link := linkTo(d.url, d.signInCode(), route)
	if !tab {
		window, err := launch.OpenWindow(d.url, link, d.profile)
		if err != nil {
			return err
		}
		if window != nil {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.windows = append(d.windows, window)
			return nil
		}
	}
	return launch.OpenLink(link)
}

func (d *desktop) latest() *launch.Window {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.windows = slices.DeleteFunc(d.windows, (*launch.Window).Closed)
	if len(d.windows) == 0 {
		return nil
	}
	return d.windows[len(d.windows)-1]
}

func (d *desktop) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	var wg sync.WaitGroup
	for _, w := range d.windows {
		wg.Go(w.Close)
	}
	wg.Wait()
}

// join uses the server that already runs instead of starting another one.
func (o options) join(running launch.Instance) error {
	switch {
	case o.hidden:
		return nil
	case o.noOpen:
		var signIn core.SignIn
		if err := ask(running, "/api/code", nil, &signIn); err != nil {
			return err
		}
		fmt.Println(linkTo(running.URL, signIn.Code, o.target))
		return nil
	}
	return askForWindow(running, core.WindowRequest{Route: o.target, Tab: o.browser})
}

// askForWindow lets the server open the window, because the server also has to close it.
func askForWindow(i launch.Instance, window core.WindowRequest) error {
	return ask(i, "/api/window", window, nil)
}

func ask(i launch.Instance, path string, body, answer any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), askTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, i.URL+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+i.Token)
	req.Header.Set(core.ClientHeader, "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= http.StatusBadRequest {
		return fmt.Errorf("the running Signoff could not open a window (%s); quit it and start again", res.Status)
	}
	if answer == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(answer)
}

func report(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "signoff:", err)
	}
}

// waitForTray reports whether the desktop has a tray. A start without a window
// has nothing else to show, so it waits for the tray.
func waitForTray(ctx context.Context, patient bool) bool {
	if tray.Available() || !patient {
		return tray.Available()
	}
	ctx, cancel := context.WithTimeout(ctx, trayTimeout)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(trayPoll):
			if tray.Available() {
				return true
			}
		}
	}
}

// showTray keeps the icon in the tray for as long as serve runs.
func showTray(ctx context.Context, stop context.CancelFunc, serve func() error, windows *desktop, a *app.App, o options) error {
	actions := tray.Actions{
		Open:          func() { report(windows.OpenWindow("", o.browser)) },
		OpenTab:       func() { report(windows.OpenWindow("", true)) },
		Quit:          stop,
		StartsAtLogin: install.StartsAtLogin(),
	}
	// The start at login has no options, so it is not offered to a server that has some.
	if !o.demo && !o.readOnly && o.dataDir == "" {
		actions.SetStartAtLogin = install.SetStartAtLogin
	}
	icon := tray.New(actions)
	go a.KeepBoardsFresh(ctx)
	go func() {
		events, cancel := a.Events.Subscribe()
		defer cancel()
		for {
			if count, known := a.ToReview(); known {
				icon.SetToReview(count)
			}
			for (<-events).Type != core.EventTypeBoard {
			}
		}
	}()
	done := make(chan error, 1)
	go func() {
		done <- serve()
		icon.Quit()
	}()
	icon.Run()
	stop()
	return <-done
}

func installProgram() error {
	picture, err := fs.ReadFile(web.Files(), "icon.svg")
	if err != nil {
		return err
	}
	program, err := install.Add(picture)
	if err != nil {
		return err
	}
	fmt.Println("Signoff is in your app launcher now. The program is", program)
	return nil
}
