package launch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"time"
)

// Instance is how other processes reach a running server.
type Instance struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

// Running returns the server that was announced in file, if it still answers.
func Running(file string) *Instance {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var i Instance
	if json.Unmarshal(data, &i) != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, i.URL+"/api/boot", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+i.Token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil
	}
	return &i
}

const (
	startTimeout = 15 * time.Second
	startPoll    = 50 * time.Millisecond
)

// Start runs Signoff in the background, so that it outlives this process, and
// waits until it is announced in file.
func Start(ctx context.Context, file string, args ...string) (*Instance, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, args...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	timeout := time.After(startTimeout)
	for {
		if i := Running(file); i != nil {
			return i, nil
		}
		select {
		case err := <-exited:
			return nil, fmt.Errorf("Signoff stopped right after it was started: %w", err)
		case <-timeout:
			return nil, errors.New("Signoff did not start in time")
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(startPoll):
		}
	}
}

func Announce(file string, i Instance) error {
	data, err := json.Marshal(i)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}

// Withdraw leaves the file alone if another server has announced itself since.
func Withdraw(file string, i Instance) {
	data, err := os.ReadFile(file)
	var announced Instance
	if err == nil && json.Unmarshal(data, &announced) == nil && announced == i {
		_ = os.Remove(file)
	}
}
