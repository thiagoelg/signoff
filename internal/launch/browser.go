// Package launch opens the user interface in a browser window.
package launch

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// Chromium-based browsers can show a page in a window of its own, without tabs
// and without their shortcuts getting in the way.
func appBrowsers() []string {
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		var out []string
		for _, root := range []string{"/Applications", filepath.Join(home, "Applications")} {
			for _, name := range []string{"Google Chrome", "Helium", "Chromium", "Brave Browser", "Microsoft Edge", "Vivaldi"} {
				out = append(out, filepath.Join(root, name+".app", "Contents", "MacOS", name))
			}
		}
		return out
	case "windows":
		var out []string
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			root := os.Getenv(env)
			if root == "" {
				continue
			}
			for _, p := range []string{`Google\Chrome\Application\chrome.exe`, `imput\Helium\Application\chrome.exe`, `Chromium\Application\chrome.exe`, `BraveSoftware\Brave-Browser\Application\brave.exe`, `Microsoft\Edge\Application\msedge.exe`, `Vivaldi\Application\vivaldi.exe`} {
				out = append(out, filepath.Join(root, p))
			}
		}
		return out
	}
	return []string{"helium-browser", "helium", "google-chrome-stable", "google-chrome", "chromium", "chromium-browser", "brave-browser", "brave", "microsoft-edge-stable", "microsoft-edge", "vivaldi-stable", "vivaldi"}
}

const closeTimeout = 3 * time.Second

// Window is a browser process that shows only Signoff.
type Window struct {
	server  string
	process *os.Process
	closed  chan struct{}
	control *control
}

// OpenWindow shows url, which belongs to server, in a window of its own. The browser keeps what it stores in profile,
// apart from the tabs and extensions of the user.
// It returns nil when no suitable browser is installed.
func OpenWindow(server, url, profile string) (*Window, error) {
	for _, b := range appBrowsers() {
		if bin, err := exec.LookPath(b); err == nil {
			return openWith(bin, server, url, profile)
		}
	}
	return nil, nil
}

func openWith(bin, server, url, profile string) (*Window, error) {
	cmd := exec.Command(bin, "--app="+url, "--user-data-dir="+profile, "--class=signoff",
		"--no-first-run", "--no-default-browser-check", "--hide-crash-restore-bubble")
	ownGroup(cmd)
	control, err := newControl(cmd)
	if err != nil {
		return nil, err
	}
	err = cmd.Start()
	control.started()
	if err != nil {
		control.close()
		return nil, err
	}
	w := &Window{server: server, process: cmd.Process, closed: make(chan struct{}), control: control}
	go func() {
		_ = cmd.Wait()
		control.close()
		close(w.closed)
	}()
	return w, nil
}

func (w *Window) Closed() bool {
	select {
	case <-w.closed:
		return true
	default:
		return false
	}
}

// Close gives the page a moment to save what it has not saved yet.
func (w *Window) Close() {
	if w.Closed() {
		return
	}
	terminate(w.process)
	select {
	case <-w.closed:
	case <-time.After(closeTimeout):
		killGroup(w.process)
	}
}

// OpenLink shows url in the default browser.
func OpenLink(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return start("open", url)
	case "windows":
		return start("rundll32", "url.dll,FileProtocolHandler", url)
	}
	return start("xdg-open", url)
}

func start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
