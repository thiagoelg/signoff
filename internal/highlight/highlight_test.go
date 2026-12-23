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
