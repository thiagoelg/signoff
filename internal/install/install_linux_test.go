package install

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddAndRemove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	settings := filepath.Join(home, ".config", "signoff", "settings.json")
	if err := write(settings, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	program, err := Add([]byte("<svg/>"))
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(program); err != nil || info.Mode()&0o111 == 0 {
		t.Errorf("the program cannot be started: %v %v", info, err)
	}
	launcher := filepath.Join(home, ".local/share/applications/signoff.desktop")
	data, _ := os.ReadFile(launcher)
	if !strings.Contains(string(data), `Exec="`+program+`"`+"\n") {
		t.Errorf("launcher entry:\n%s", data)
	}
	if validate, err := exec.LookPath("desktop-file-validate"); err == nil {
		if out, err := exec.Command(validate, launcher).CombinedOutput(); err != nil {
			t.Errorf("invalid launcher entry: %s", out)
		}
	}
	if StartsAtLogin() {
		t.Error("it must not start at login before the user asks for it")
	}
	if err := SetStartAtLogin(true); err != nil || !StartsAtLogin() {
		t.Errorf("start at login: %v", err)
	}
	if err := Remove(); err != nil {
		t.Fatal(err)
	}
	var left []string
	_ = filepath.WalkDir(home, func(path string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			left = append(left, path)
		}
		return nil
	})
	if len(left) != 1 || left[0] != settings {
		t.Errorf("left after removing: %v", left)
	}
	if err := Remove(); err != nil {
		t.Errorf("removing twice: %v", err)
	}
}
