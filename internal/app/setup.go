package app

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/thiagoelg/signoff/internal/core"
)

// Setup helps the user to get what Signoff needs.
type Setup interface {
	State() core.Setup
	DownloadGH()
	Login(host string)
	CancelLogin()
}

var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

type badAddress string

func (a badAddress) Error() string {
	return fmt.Sprintf("%q is not the address of a GitHub.", string(a))
}

func (badAddress) HTTPStatus() int { return http.StatusBadRequest }

// Connect starts to use the current logins of the user.
func (a *App) Connect() error {
	hosts, err := a.FindHosts()
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hosts = hosts
	return nil
}

// Login starts to log in to the host of address, which can also be the link of a page.
func (a *App) Login(address string) error {
	host := strings.ToLower(strings.TrimSpace(address))
	if _, rest, found := strings.Cut(host, "://"); found {
		host = rest
	}
	host, _, _ = strings.Cut(host, "/")
	if !hostPattern.MatchString(host) {
		return badAddress(address)
	}
	a.Setup.Login(host)
	return nil
}
