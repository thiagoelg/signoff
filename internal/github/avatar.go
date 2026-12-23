package github

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var avatarPath = regexp.MustCompile(`^(?:/avatars)?(/[a-z]+/[\w-]+)$`)

// Avatar loads a picture of a GitHub Enterprise Server. The avatar host of such a
// server accepts only a browser session, but its API serves the same pictures.
func (c *Client) Avatar(ctx context.Context, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || (u.Host != c.Host.Name && u.Host != "avatars."+c.Host.Name) {
		return nil, &APIError{Status: http.StatusBadRequest, Message: "not an avatar of " + c.Host.Name}
	}
	path := avatarPath.FindStringSubmatch(u.Path)
	if path == nil {
		return nil, &APIError{Status: http.StatusBadRequest, Message: "not an avatar of " + c.Host.Name}
	}
	var data []byte
	if err := c.Get(ctx, "/enterprise/avatars"+path[1]+"?"+u.Query().Encode(), &data); err != nil {
		return nil, err
	}
	// The window shows this from its own origin, so nothing but a bitmap may pass.
	if !strings.HasPrefix(http.DetectContentType(data), "image/") {
		return nil, &APIError{Status: http.StatusBadGateway, Message: c.Host.Name + " sent no picture"}
	}
	return data, nil
}
