package install

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const label = "com.github.thiagoelg.signoff"

func Add([]byte) (string, error) {
	return "", errors.New("signoff install works only on Linux so far")
}

func Remove() error { return SetStartAtLogin(false) }

func agentFile() (string, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist"), err
}

func StartsAtLogin() bool {
	file, err := agentFile()
	if err != nil {
		return false
	}
	_, err = os.Stat(file)
	return err == nil
}

func SetStartAtLogin(on bool) error {
	file, err := agentFile()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(file); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	var program bytes.Buffer
	if err := xml.EscapeText(&program, []byte(exe)); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>%s</string>
<key>ProgramArguments</key><array><string>%s</string><string>%s</string></array>
<key>RunAtLoad</key><true/>
</dict></plist>
`, label, program.String(), Hidden), 0o644)
}
