package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// windowClass is what Chromium calls an app window for 127.0.0.1 on Wayland.
// It lets the desktop find the icon of the window.
const windowClass = "chrome-127.0.0.1__-Default"

type paths struct {
	program, icon, launcher, autostart string
}

func locate() (paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return paths{}, err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return paths{}, err
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	return paths{
		program:   filepath.Join(home, ".local", "bin", "signoff"),
		icon:      filepath.Join(data, "icons", "hicolor", "scalable", "apps", "signoff.svg"),
		launcher:  filepath.Join(data, "applications", "signoff.desktop"),
		autostart: filepath.Join(config, "autostart", "signoff.desktop"),
	}, nil
}

// Add copies the running program and its icon to the home folder, and adds it to
// the app launcher. It returns where the program is now.
func Add(icon []byte) (string, error) {
	p, err := locate()
	if err != nil {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	program, err := os.ReadFile(exe)
	if err != nil {
		return "", err
	}
	return p.program, errors.Join(
		write(p.program, program, 0o755),
		write(p.icon, icon, 0o644),
		write(p.launcher, []byte(entry(p.program)), 0o644),
		refreshIcons(p.icon),
	)
}

// refreshIcons marks the icon theme as changed, because desktops cache its list of icons.
func refreshIcons(icon string) error {
	theme := filepath.Dir(filepath.Dir(filepath.Dir(icon)))
	now := time.Now()
	return os.Chtimes(theme, now, now)
}

// Remove takes back what Add and SetStartAtLogin did. Settings and drafts stay.
func Remove() error {
	p, err := locate()
	if err != nil {
		return err
	}
	var problems []error
	for _, file := range []string{p.launcher, p.autostart, p.icon, p.program} {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func StartsAtLogin() bool {
	p, err := locate()
	if err != nil {
		return false
	}
	_, err = os.Stat(p.autostart)
	return err == nil
}

func SetStartAtLogin(on bool) error {
	p, err := locate()
	if err != nil {
		return err
	}
	if !on {
		return os.Remove(p.autostart)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return write(p.autostart, []byte(entry(exe, Hidden)), 0o644)
}

// write replaces a file in one step, which also works for a program that is running.
func write(file string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	next := file + ".new"
	if err := os.WriteFile(next, data, mode); err != nil {
		return err
	}
	return os.Rename(next, file)
}

var escapes = strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`)

func entry(program string, args ...string) string {
	command := strings.Join(append([]string{`"` + escapes.Replace(program) + `"`}, args...), " ")
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Signoff
GenericName=Pull request reviews
Comment=Review GitHub pull requests
Exec=%s
Icon=signoff
Terminal=false
Categories=Development;RevisionControl;
Keywords=github;git;pull request;review;
StartupWMClass=%s
`, command, windowClass)
}
