// Package launch opens the user interface in a browser window.
package launch

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// Open shows url in an app window, or in the default browser when plain is true
// or no suitable browser is installed.
func Open(url string, plain bool) error {
	if !plain {
		for _, b := range appBrowsers() {
			if bin, err := exec.LookPath(b); err == nil {
				return start(bin, "--app="+url, "--class=signoff")
			}
		}
	}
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
