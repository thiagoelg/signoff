package launch

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var shorthand = regexp.MustCompile(`^(?:([\w.-]+\.[\w.-]+)/)?([\w.-]+)/([\w.-]+)#(\d+)$`)

// Route turns a pull request URL, or "owner/repo#1", into a route of the web UI.
func Route(arg string) (string, error) {
	if m := shorthand.FindStringSubmatch(arg); m != nil {
		host := m[1]
		if host == "" {
			host = "github.com"
		}
		return strings.Join([]string{"pr", host, m[2], m[3], m[4]}, "/"), nil
	}
	if !strings.Contains(arg, "://") {
		arg = "https://" + arg
	}
	u, err := url.Parse(arg)
	if err == nil {
		if p := strings.Split(strings.Trim(u.Path, "/"), "/"); len(p) >= 4 && p[2] == "pull" {
			return strings.Join([]string{"pr", u.Host, p[0], p[1], p[3]}, "/"), nil
		}
	}
	return "", fmt.Errorf("%q is not a pull request; use its URL or owner/repo#number", arg)
}
