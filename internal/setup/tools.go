package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/thiagoelg/signoff/internal/core"
	"github.com/thiagoelg/signoff/internal/ghauth"
)

// managers lists package managers with the commands that install the GitHub CLI and git.
var managers = map[string][]struct{ program, gh, git string }{
	"linux": {
		{"pacman", "sudo pacman -S github-cli", "sudo pacman -S git"},
		{"apt", "sudo apt install gh", "sudo apt install git"},
		{"dnf", "sudo dnf install gh", "sudo dnf install git"},
		{"zypper", "sudo zypper install gh", "sudo zypper install git"},
		{"apk", "sudo apk add github-cli", "sudo apk add git"},
	},
	"darwin": {
		{"brew", "brew install gh", "brew install git"},
		{"xcode-select", "", "xcode-select --install"},
	},
	"windows": {
		{"winget", "winget install --id GitHub.cli", "winget install --id Git.Git"},
	},
}

func ghTool() core.Tool {
	tool := core.Tool{Page: "https://cli.github.com", CanDownload: ghauth.CanDownload()}
	_, err := exec.LookPath("gh")
	tool.Found = err == nil
	for _, m := range managers[runtime.GOOS] {
		if _, err := exec.LookPath(m.program); err == nil && tool.Command == "" {
			tool.Command = m.gh
		}
	}
	return tool
}

func gitTool() core.Tool {
	tool := core.Tool{Page: "https://git-scm.com/downloads", Found: gitWorks()}
	for _, m := range managers[runtime.GOOS] {
		if _, err := exec.LookPath(m.program); err == nil && tool.Command == "" {
			tool.Command = m.git
		}
	}
	return tool
}

func gitWorks() bool {
	git, err := exec.LookPath("git")
	if err != nil {
		return false
	}
	if runtime.GOOS == "darwin" && git == "/usr/bin/git" {
		// Every Mac has this file, but it only works with the developer tools.
		return exec.Command("xcode-select", "-p").Run() == nil
	}
	return true
}

// extendPath adds the folders where programs usually are. Programs started from a
// desktop launcher often miss them, and a running program does not learn about new ones.
func extendPath(own string) {
	folders := []string{"/opt/homebrew/bin", "/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin", own}
	if runtime.GOOS == "windows" {
		programs := os.Getenv("ProgramFiles")
		folders = []string{filepath.Join(programs, "GitHub CLI"), filepath.Join(programs, "Git", "cmd"), own}
	}
	all := filepath.SplitList(os.Getenv("PATH"))
	for _, folder := range folders {
		if filepath.IsAbs(folder) && !slices.Contains(all, folder) {
			all = append(all, folder)
		}
	}
	_ = os.Setenv("PATH", strings.Join(all, string(filepath.ListSeparator)))
}
