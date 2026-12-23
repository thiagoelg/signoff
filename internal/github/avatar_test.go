package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/thiagoelg/signoff/internal/ghauth"
)

func TestAvatar(t *testing.T) {
	body := "\x89PNG\r\n\x1a\n"
	asked := ""
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.String()
		_, _ = w.Write([]byte(body))
	}))
	defer api.Close()
	c := NewClient(&ghauth.Host{Name: "ghe.example", API: api.URL, Static: "secret"}, true)

	for _, address := range []string{"https://avatars.ghe.example/u/7?s=48", "https://ghe.example/avatars/u/7?s=48"} {
		picture, err := c.Avatar(context.Background(), address)
		if err != nil || string(picture) != body || asked != "/enterprise/avatars/u/7?s=48" {
			t.Errorf("%s: %q, %v, asked for %s", address, picture, err, asked)
		}
	}

	asked = ""
	for _, address := range []string{"https://evil.example/u/7", "https://ghe.example/api/v3/user", "https://avatars.ghe.example/u/../../user"} {
		if _, err := c.Avatar(context.Background(), address); err == nil || asked != "" {
			t.Errorf("%s must not be requested, but got %v and asked for %q", address, err, asked)
		}
	}

	body = "<svg xmlns='http://www.w3.org/2000/svg'><script/></svg>"
	if _, err := c.Avatar(context.Background(), "https://avatars.ghe.example/u/7"); err == nil {
		t.Error("only bitmaps may pass")
	}
}
