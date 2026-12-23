package highlight

import (
	"os"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestTokensCoverEveryLine(t *testing.T) {
	for _, file := range []string{"a.go", "a.ts", "a.py", "a.rs", "a.md", "a.yaml"} {
		text := "x := \"héllo 😀\" // done\n\n/* two\nlines */ y()\n"
		lines := strings.Split(text, "\n")
		tokens := Text(file, text)
		if len(tokens) != len(lines) {
			t.Errorf("%s: got %d token lines, want %d", file, len(tokens), len(lines))
			continue
		}
		for i, line := range tokens {
			sum := 0
			for j := 0; j < len(line); j += 2 {
				sum += line[j]
			}
			if want := len(utf16.Encode([]rune(lines[i]))); sum != want {
				t.Errorf("%s line %d: tokens cover %d units, want %d", file, i, sum, want)
			}
		}
	}
}

func TestClassesMatchGitHub(t *testing.T) {
	for _, tc := range []struct {
		file, line, word string
		want             int
	}{
		{"a.ts", "const a = { ok: true };", "const", keyword},
		{"a.ts", "const a = { ok: true };", "ok", constant},
		{"a.ts", "const a = { ok: true };", "true", constant},
		{"a.ts", "const a = b;", "=", constant},
		{"a.ts", "async run(): Promise<void> {}", "run", function},
		{"a.ts", "async run(): Promise<void> {}", "Promise", plain},
		{"a.ts", "this.api.fetch(42);", "this", plain},
		{"a.ts", "this.api.fetch(42);", "api", constant},
		{"a.ts", "this.api.fetch(42);", "fetch", function},
		{"a.ts", "this.api.fetch(42);", "42", constant},
		{"a.ts", "throw new RangeError();", "RangeError", className},
		{"a.ts", "let a: List<Item>;", "Item", plain},
		{"a.tsx", `const x = <Card title="x" />;`, "Card", className},
		{"a.tsx", `const x = <Card title="x" />;`, "title", constant},
		{"a.go", "func (s *S) Do(w http.ResponseWriter) {}", "Do", function},
		{"a.go", "func (s *S) Do(w http.ResponseWriter) {}", "ResponseWriter", plain},
		{"a.go", `return fmt.Errorf("x", nil)`, "Errorf", constant},
		{"a.go", "return check(nil)", "check", plain},
		{"a.go", "return check(nil)", "nil", constant},
		{"a.py", "if a not in b: pass", "not", constant},
		{"a.py", "def f(a: Config): pass", "Config", plain},
		{"A.java", "int a = foo.bar(1);", "=", plain},
		{"A.java", "int a = foo.bar(1);", "bar", function},
		{"a.rs", "/// Text", "/// Text", comment},
		{"a.json", `{"key": "text"}`, `"key"`, tag},
		{"a.json", `{"key": "text"}`, `"text"`, str},
		{"a.yaml", "key: some text", "some text", str},
	} {
		at, got := strings.Index(tc.line, tc.word), -1
		tokens := Text(tc.file, tc.line)[0]
		for i, end := 0, 0; i < len(tokens) && got < 0; i += 2 {
			end += tokens[i]
			if at < end {
				got = tokens[i+1]
			}
		}
		if got != tc.want {
			t.Errorf("%s: %q in %q has class %d, want %d", tc.file, tc.word, tc.line, got, tc.want)
		}
	}
}

func TestUnknownLanguage(t *testing.T) {
	if Text("file.unknownext", "text") != nil {
		t.Error("expected no tokens")
	}
}

func BenchmarkGo(b *testing.B) {
	data, err := os.ReadFile("highlight.go")
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		Text("a.go", string(data))
	}
}
