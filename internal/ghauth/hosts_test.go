package ghauth

import (
	"strings"
	"testing"
)

func TestParseHosts(t *testing.T) {
	hosts := parseHosts(strings.NewReader(`ghe.corp.example:
    git_protocol: https
    users:
        first:
        second:
    user: second
github.com:
    users:
        octo:
            oauth_token: x
    git_protocol: ssh
    user: octo
`))
	if len(hosts) != 2 {
		t.Fatalf("got %d hosts", len(hosts))
	}
	if hosts[0].Name != "github.com" || hosts[0].User != "octo" || hosts[0].API != "https://api.github.com" {
		t.Errorf("unexpected first host: %+v", hosts[0])
	}
	if hosts[1].User != "second" || hosts[1].GraphQL != "https://ghe.corp.example/api/graphql" || hosts[1].API != "https://ghe.corp.example/api/v3" {
		t.Errorf("unexpected second host: %+v", hosts[1])
	}
}

func TestDataResidencyHost(t *testing.T) {
	if h := NewHost("acme.ghe.com", ""); h.API != "https://api.acme.ghe.com" {
		t.Errorf("got %s", h.API)
	}
}
