package demo

import "testing"

func TestStart(t *testing.T) {
	h, err := Start(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	got := map[string]file{}
	for _, f := range h.pulls[0].files {
		got[f.path] = f
	}
	if f := got["web/src/WindCard.tsx"]; f.status != "renamed" || f.oldPath != "web/src/StationCard.tsx" {
		t.Errorf("rename: %+v", f)
	}
	if f := got["web/public/warning.png"]; f.status != "added" || f.patch != "" {
		t.Errorf("binary: %+v", f)
	}
	if n := len(h.pulls[1].files); n != largeFiles {
		t.Errorf("large pull request has %d files", n)
	}
	enterprise, err := StartEnterprise(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer enterprise.Close()
	for _, p := range append(enterprise.pulls, h.pulls...) {
		files := map[string]file{}
		for _, f := range p.files {
			files[f.path] = f
		}
		if len(files) == 0 {
			t.Errorf("%s#%d changes nothing", p.repo.name, p.number)
		}
		for _, thread := range p.threads {
			if !thread.outdated && !files[thread.draft.Path].contains(thread.draft.Line, thread.draft.Side) {
				t.Errorf("seeded thread on %s:%d of %s#%d is outside the diff", thread.draft.Path, thread.draft.Line, p.repo.name, p.number)
			}
		}
	}
}
