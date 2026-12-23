package demo

import (
	"fmt"
	"time"

	"github.com/thiagoelg/signoff/internal/core"
)

// notWatched is the repository that the viewer has to add by name.
const notWatched = "website"

// sample is a small repository. testdata/<name>/base holds its main branch, and
// testdata/<name>/<number>-<commit> the files that a commit of a pull request writes.
type sample struct {
	name  string
	rules rules
	pulls []samplePull
}

type samplePull struct {
	pull
	ago time.Duration
	// messages has one entry for each commit.
	messages []string
	threads  []sampleThread
}

type sampleThread struct {
	path     string
	line     int
	comments []sampleComment
}

type sampleComment struct{ author, body string }

const (
	hour = time.Hour
	day  = 24 * time.Hour
)

var samples = []sample{
	{name: "forecast", pulls: []samplePull{
		{ago: 3 * hour, messages: []string{"Cache the forecast model between requests"},
			pull: pull{number: 11, title: "Cache the forecast model between requests", author: "ana", branch: "cache-model", requested: []string{Viewer, "ravi"}, labels: labels("performance"),
				body:   "Every request loaded 80 MB from disk. The model now stays in memory until its file changes.\n\n- p50 goes from **410 ms** to **12 ms**\n- Memory grows by 80 MB for each worker",
				checks: []object{check("test", "SUCCESS", "86 tests passed"), check("ruff", "SUCCESS", ""), check("benchmark", "SUCCESS", "34 times faster")}},
			threads: []sampleThread{{path: "forecast/service.py", line: 26, comments: []sampleComment{
				{"ravi", "What happens when the file is replaced while a request reads it?"},
				{"ana", "The deploy writes a new file and renames it, so a reader sees the old or the new one."}}}}},
		{ago: 5 * hour, messages: []string{"Fix the wind chill below -40°"},
			pull: pull{number: 12, title: "Fix the wind chill below -40°", author: Viewer, branch: "wind-chill", labels: labels("bug"),
				body:    "The result was cut off at -40°, which hid dangerous cold from the stations in Yukon.",
				checks:  []object{check("test", "SUCCESS", "87 tests passed"), check("ruff", "SUCCESS", "")},
				reviews: []*review{{author: "mona", state: "APPROVED", body: "Good find!"}}}},
		{ago: 2 * day, messages: []string{"Drop support for Python 3.10 and 3.11"},
			pull: pull{number: 13, title: "Drop support for Python 3.10 and 3.11", author: "hubot", branch: "python-312", state: "MERGED", labels: labels("breaking change"),
				body:    "Nobody has used them since September.",
				checks:  []object{check("test", "SUCCESS", "86 tests passed")},
				reviews: []*review{{author: Viewer, state: "APPROVED"}}}},
		{ago: 40 * day, messages: []string{"Describe the training data"},
			pull: pull{number: 9, title: "Describe the training data", author: "hubot", branch: "model-card", state: "MERGED", labels: labels("documentation"),
				body:    "People asked where the numbers come from.",
				reviews: []*review{{author: Viewer, state: "APPROVED"}}}},
	}},
	{name: "station", pulls: []samplePull{
		{ago: 8 * hour, messages: []string{"Debounce the rain sensor"},
			pull: pull{number: 21, title: "Debounce the rain sensor", author: "ravi", branch: "debounce", labels: labels("bug", "hardware"),
				body:    "The reed switch bounces, so light rain was counted up to three times.",
				checks:  []object{check("cargo test", "SUCCESS", "31 tests passed"), check("clippy", "SUCCESS", "")},
				reviews: []*review{{author: Viewer, state: "APPROVED", body: "Tested on the station on my roof."}}}},
		{ago: 20 * hour, messages: []string{"Sleep between measurements to save battery"},
			pull: pull{number: 22, title: "Sleep between measurements to save battery", author: Viewer, branch: "deep-sleep", labels: labels("hardware"),
				body:    "Measures once a minute and turns the radio off in between.",
				checks:  []object{check("cargo test", "SUCCESS", "30 tests passed"), check("size", "FAILURE", "The binary is 2 KB over its limit")},
				reviews: []*review{{author: "ravi", state: "CHANGES_REQUESTED", body: "The gusts between two measurements get lost."}}},
			threads: []sampleThread{{path: "src/main.rs", line: 19, comments: []sampleComment{
				{"ravi", "Can the anemometer keep counting during the deep sleep?"}}}}},
		{ago: 6 * day, messages: []string{"Read the raw pressure of the BMP390"},
			pull: pull{number: 23, title: "Support the BMP390 barometer", author: "yuki", branch: "bmp390", draft: true, labels: labels("hardware"),
				body: "Still missing: the calibration."}},
	}},
	{name: "infra", pulls: []samplePull{
		{ago: 90 * time.Minute, messages: []string{"Upgrade Postgres to 18"},
			pull: pull{number: 31, title: "Upgrade Postgres to 18", author: "ravi", branch: "postgres-18", requested: []string{Viewer}, labels: labels("database"),
				body:     "The upgrade takes about 20 minutes. I would like to run it on Sunday at 6:00.",
				checks:   []object{check("plan", "SUCCESS", "1 to add, 1 to change"), check("policy", "FAILURE", "Deletion protection must stay on")},
				comments: []*comment{{author: "ana", body: "Are the extensions ready for version 18?"}}}},
		{ago: 4 * hour, messages: []string{"Alert when a station stops reporting"},
			pull: pull{number: 32, title: "Alert when a station stops reporting", author: "ana", branch: "silent-stations", labels: labels("monitoring"),
				body:   "We noticed the last outage only after two days.",
				checks: []object{check("plan", "SUCCESS", "No changes"), check("promtool", "", "")}}},
		{ago: 4 * day, messages: []string{"Turn off the old staging cluster"},
			pull: pull{number: 33, title: "Turn off the old staging cluster", author: Viewer, branch: "staging-old", state: "MERGED", labels: labels("costs"),
				body:    "Saves about 900 € a month.",
				checks:  []object{check("plan", "SUCCESS", "1 to change")},
				reviews: []*review{{author: "ravi", state: "APPROVED"}}}},
	}},
	{name: "website", pulls: []samplePull{
		{ago: 50 * time.Minute, messages: []string{"Add the dark colors", "Follow the setting of the system"},
			pull: pull{number: 41, title: "Dark mode for the forecast page", author: "yuki", branch: "dark-mode", labels: labels("enhancement", "design"),
				body:    "Adds a dark theme and follows the setting of the system.",
				checks:  []object{check("build", "SUCCESS", ""), check("lighthouse", "SUCCESS", "Accessibility 100")},
				reviews: []*review{{author: Viewer, state: "CHANGES_REQUESTED", body: "Pure black is hard to read. Could you soften it?"}}}},
		{ago: 30 * hour, messages: []string{"Translate the install guide to Portuguese"},
			pull: pull{number: 42, title: "Translate the install guide to Portuguese", author: "mona", branch: "pt-install", labels: labels("translation"),
				body: "The first page of the Portuguese site."}},
	}},
}

var enterpriseSamples = []sample{
	{name: "invoice-reconciliation-service", rules: rules{approvals: 1, checks: []string{"jenkins/pr-build/unit-tests", "jenkins/pr-build/build-image", "jenkins/pr-checks/detect-secrets", "jenkins/pr-checks/licenses"}, canBypass: true}, pulls: []samplePull{
		{ago: 55 * time.Minute, messages: []string{"Match statements by reference", "Match statements by amount and date"},
			pull: pull{number: 333, title: "feat(FIN-204417): match the bank statements of every subsidiary with its invoices", author: "omar", branch: "fin-204417-match-statements-before-year-end-close-2026--stack-4-matching", requested: []string{"ravi"}, labels: labels("enhancement"),
				body: "Matches by reference first, then by amount and date.",
				checks: []object{check("jenkins/pr-build/unit-tests", "FAILURE", "3 of 418 tests failed"), check("jenkins/pr-build/build-image", "SUCCESS", "Built in 2m 10s"),
					check("jenkins/pr-checks/detect-secrets", "FAILURE", "1 possible secret"), check("jenkins/pr-checks/spelling", "FAILURE", "2 typos")},
				reviews:  []*review{{author: "lena", state: "APPROVED"}, {author: Viewer, state: "COMMENTED", body: "Reading the rest tomorrow."}},
				comments: []*comment{{author: "lena", body: "Please merge this one before the freeze."}}}},
	}},
	{name: "billing", rules: rules{approvals: 1, checks: []string{"gradle"}}, pulls: []samplePull{
		{ago: 2 * hour, messages: []string{"Calculate invoices without rounding errors"},
			pull: pull{number: 101, title: "Calculate invoices without rounding errors", author: "omar", branch: "exact-totals", requested: []string{Viewer}, labels: labels("bug"),
				body:   "The totals used `double`, so some invoices were wrong by one cent.",
				checks: []object{check("gradle", "SUCCESS", "212 tests passed"), check("security", "SUCCESS", "")}},
			threads: []sampleThread{{path: "src/main/java/acme/billing/Invoice.java", line: 18, comments: []sampleComment{
				{"lena", "Does finance expect HALF_EVEN here, or HALF_UP?"}}}}},
		{ago: 7 * hour, messages: []string{"Find unsent invoices faster"},
			pull: pull{number: 102, title: "Find unsent invoices faster", author: Viewer, branch: "unsent-index", labels: labels("performance", "database"),
				body:   "The nightly job took 40 minutes. With the index it takes 12 seconds.",
				checks: []object{check("gradle", "SUCCESS", "211 tests passed")}}},
		{ago: 3 * day, messages: []string{"Store the currency of an invoice"},
			pull: pull{number: 103, title: "Store the currency of an invoice", author: "lena", branch: "currency", state: "MERGED", labels: labels("database"),
				body:    "The first step before we sell outside of the euro zone.",
				checks:  []object{check("gradle", "SUCCESS", "211 tests passed")},
				reviews: []*review{{author: Viewer, state: "APPROVED"}}}},
	}},
	{name: "handbook", pulls: []samplePull{
		{ago: 26 * hour, messages: []string{"Explain how to swap an on-call week"},
			pull: pull{number: 201, title: "Explain how to swap an on-call week", author: "lena", branch: "swap-weeks", labels: labels("documentation"),
				body: "New colleagues ask this every month."}},
	}},
}

func labels(names ...string) []object {
	colors := map[string]string{
		"bug": "d73a4a", "breaking change": "b60205", "costs": "0e8a16", "database": "5319e7", "design": "d876e3",
		"documentation": "0075ca", "enhancement": "a2eeef", "hardware": "fbca04", "monitoring": "1d76db",
		"performance": "e99695", "refactoring": "c5def5", "translation": "bfd4f2", "area: client": "5319e7", "needs docs": "fbca04", "v2.4": "0e8a16",
	}
	out := []object{}
	for _, name := range names {
		out = append(out, object{"name": name, "color": colors[name]})
	}
	return out
}

func (h *Hub) sampleBuilder(s sample) builder {
	return func(now time.Time) (*repository, []*pull, error) { return h.buildSample(s, now) }
}

func (h *Hub) buildSample(s sample, now time.Time) (*repository, []*pull, error) {
	r := h.newRepo(s.name)
	if err := r.git.init(); err != nil {
		return nil, nil, err
	}
	if err := r.git.overlay(s.name + "/base"); err != nil {
		return nil, nil, err
	}
	base, err := r.git.commit("mona", now.Add(-30*day).Format(time.RFC3339), "Start the project")
	if err != nil {
		return nil, nil, err
	}
	r.base, r.rules = base.sha, s.rules
	pulls := []*pull{}
	for _, sp := range s.pulls {
		p := sp.pull
		p.updated = now.Add(-sp.ago)
		if _, err := r.git.run(nil, "checkout", "-q", "-b", p.branch, "main"); err != nil {
			return nil, nil, err
		}
		for i, message := range sp.messages {
			if err := r.git.overlay(fmt.Sprintf("%s/%d-%d", s.name, p.number, i+1)); err != nil {
				return nil, nil, err
			}
			written := p.updated.Add(-time.Duration(len(sp.messages)-i) * 12 * hour)
			c, err := r.git.commit(p.author, written.Format(time.RFC3339), message)
			if err != nil {
				return nil, nil, err
			}
			p.commits = append(p.commits, c)
		}
		// The seeded IDs contain the number of the pull request, so they are unique
		// although the repositories are built at the same time.
		id := int64(p.number * 10_000)
		add := func(c comment) *comment {
			id++
			c.id, c.created = id, p.updated.Add(-hour)
			return &c
		}
		seeded := []*comment{}
		for _, c := range p.comments {
			seeded = append(seeded, add(*c))
		}
		p.comments = seeded
		reviews := []*review{}
		for i, rv := range p.reviews {
			reviews = append(reviews, &review{id: fmt.Sprintf("R_%d_%d", p.number, i), state: rv.state, author: rv.author, body: rv.body, sha: p.commits[0].sha, created: p.updated.Add(-2 * hour)})
		}
		p.reviews = reviews
		for i, t := range sp.threads {
			made := &thread{id: fmt.Sprintf("T_%d_%d", p.number, i), draft: core.Draft{Path: t.path, Line: t.line, Side: core.SideRight}}
			for _, c := range t.comments {
				made.comments = append(made.comments, add(comment{author: c.author, body: c.body}))
			}
			for _, r := range p.reviews {
				if r.author == t.comments[0].author {
					made.reviewID = r.id
				}
			}
			p.threads = append(p.threads, made)
		}
		pulls = append(pulls, &p)
	}
	return r, pulls, r.finish(pulls)
}
