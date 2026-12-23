package launch

import "testing"

func TestRoute(t *testing.T) {
	for arg, want := range map[string]string{
		"https://github.com/cli/cli/pull/12/files": "pr/github.com/cli/cli/12",
		"ghe.corp.example/a/b/pull/3":              "pr/ghe.corp.example/a/b/3",
		"cli/cli#7":                                "pr/github.com/cli/cli/7",
		"ghe.corp.example/a/b.c#8":                 "pr/ghe.corp.example/a/b.c/8",
		"https://github.com/cli/cli/issues/12":     "",
	} {
		got, err := Route(arg)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%s: got %q, %v", arg, got, err)
		}
	}
}
