package ghauth

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var (
	codePattern = regexp.MustCompile(`\b[0-9A-Z]{4}-[0-9A-Z]{4}\b`)
	pagePattern = regexp.MustCompile(`https://\S+/login/device\S*`)
)

// Login runs "gh auth login" and waits until the user has confirmed it in a browser.
// It calls onCode with the code that the user has to enter at page.
func Login(ctx context.Context, host string, onCode func(code, page string)) error {
	gh, err := ghPath()
	if err != nil {
		return err
	}
	output, input := io.Pipe()
	cmd := exec.CommandContext(ctx, gh, "auth", "login", "--hostname", host, "--web")
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "GH_PROMPT_DISABLED=1")
	cmd.Stdout, cmd.Stderr = input, input
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return err
	}
	ended := make(chan error, 1)
	go func() {
		ended <- cmd.Wait()
		_ = input.Close()
	}()
	var said []string
	code, page := "", "https://"+host+"/login/device"
	for lines := bufio.NewScanner(output); lines.Scan(); {
		line := strings.TrimSpace(lines.Text())
		foundCode, foundPage := codePattern.FindString(line), pagePattern.FindString(line)
		switch {
		case foundCode != "":
			code = foundCode
		case foundPage != "":
			page = foundPage
		case line != "":
			said = append(said, line)
			continue
		default:
			continue
		}
		if code != "" {
			onCode(code, page)
		}
	}
	if err := <-ended; err != nil {
		if len(said) > 0 {
			return errors.New(strings.Join(said, "\n"))
		}
		return err
	}
	return nil
}
