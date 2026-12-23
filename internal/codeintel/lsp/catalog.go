package lsp

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Spec describes one language server. To support another language, add an entry
// to Catalog.
type Spec struct {
	Name      string
	Languages []string
	// Extensions maps file extensions to LSP language identifiers.
	Extensions map[string]string
	// Commands are tried in order; the first one installed is used.
	Commands [][]string
	Install  string
	Options  map[string]any
	// Settings answer the server's workspace/configuration requests, by section.
	Settings map[string]any
	Env      []string
	// RunsRepoCode marks servers that execute build scripts, plugins or project
	// files. They start only for repositories the user trusts.
	RunsRepoCode bool
}

var Catalog = []Spec{
	{
		Name: "gopls", Languages: []string{"Go"},
		Extensions: map[string]string{".go": "go"},
		Commands:   [][]string{{"gopls"}},
		Install:    "go install golang.org/x/tools/gopls@latest",
		// Without these the go command could download and run a toolchain chosen
		// by the pull request, or call a C compiler with its flags.
		Env: []string{"GOTOOLCHAIN=local", "CGO_ENABLED=0", "GOFLAGS=-mod=readonly"},
	},
	{
		Name: "typescript", Languages: []string{"TypeScript", "JavaScript"},
		Extensions: map[string]string{".ts": "typescript", ".mts": "typescript", ".cts": "typescript", ".tsx": "typescriptreact", ".js": "javascript", ".mjs": "javascript", ".cjs": "javascript", ".jsx": "javascriptreact"},
		Commands:   [][]string{{"typescript-language-server", "--stdio"}, {"vtsls", "--stdio"}},
		Install:    "npm install -g typescript typescript-language-server",
		Options:    map[string]any{"disableAutomaticTypingAcquisition": true, "plugins": []any{}},
	},
	{
		Name: "python", Languages: []string{"Python"},
		Extensions: map[string]string{".py": "python", ".pyi": "python"},
		Commands:   [][]string{{"basedpyright-langserver", "--stdio"}, {"pyright-langserver", "--stdio"}},
		Install:    "npm install -g pyright",
		Settings:   map[string]any{"python.analysis": map[string]any{"diagnosticMode": "openFilesOnly"}},
	},
	{
		Name: "clangd", Languages: []string{"C", "C++", "Objective-C"},
		Extensions: map[string]string{".c": "c", ".h": "cpp", ".cc": "cpp", ".cpp": "cpp", ".cxx": "cpp", ".hpp": "cpp", ".hh": "cpp", ".m": "objective-c", ".mm": "objective-cpp"},
		Commands:   [][]string{{"clangd", "--background-index=false", "--clang-tidy=false"}},
		Install:    "install the clangd package of your system",
	},
	{
		Name: "php", Languages: []string{"PHP"},
		Extensions: map[string]string{".php": "php"},
		Commands:   [][]string{{"intelephense", "--stdio"}},
		Install:    "npm install -g intelephense",
	},
	{
		Name: "bash", Languages: []string{"Shell"},
		Extensions: map[string]string{".sh": "shellscript", ".bash": "shellscript"},
		Commands:   [][]string{{"bash-language-server", "start"}},
		Install:    "npm install -g bash-language-server",
	},
	{
		Name: "rust-analyzer", Languages: []string{"Rust"},
		Extensions:   map[string]string{".rs": "rust"},
		Commands:     [][]string{{"rust-analyzer"}},
		Install:      "rustup component add rust-analyzer",
		RunsRepoCode: true,
		Options:      map[string]any{"checkOnSave": false, "cachePriming": map[string]any{"enable": false}},
	},
	{
		Name: "jdtls", Languages: []string{"Java"},
		Extensions:   map[string]string{".java": "java"},
		Commands:     [][]string{{"jdtls"}},
		Install:      "install the jdtls package (Eclipse JDT Language Server)",
		RunsRepoCode: true,
	},
	{
		Name: "kotlin", Languages: []string{"Kotlin"},
		Extensions:   map[string]string{".kt": "kotlin", ".kts": "kotlin"},
		Commands:     [][]string{{"kotlin-lsp", "--stdio"}, {"kotlin-language-server"}},
		Install:      "install kotlin-lsp from https://github.com/Kotlin/kotlin-lsp",
		RunsRepoCode: true,
	},
	{
		Name: "csharp", Languages: []string{"C#"},
		Extensions:   map[string]string{".cs": "csharp"},
		Commands:     [][]string{{"csharp-ls"}, {"omnisharp", "-lsp"}},
		Install:      "dotnet tool install --global csharp-ls",
		RunsRepoCode: true,
	},
	{
		Name: "ruby", Languages: []string{"Ruby"},
		Extensions:   map[string]string{".rb": "ruby"},
		Commands:     [][]string{{"ruby-lsp"}, {"solargraph", "stdio"}},
		Install:      "gem install ruby-lsp",
		RunsRepoCode: true,
	},
	{
		Name: "swift", Languages: []string{"Swift"},
		Extensions:   map[string]string{".swift": "swift"},
		Commands:     [][]string{{"sourcekit-lsp"}},
		Install:      "sourcekit-lsp ships with the Swift toolchain",
		RunsRepoCode: true,
	},
	{
		Name: "lua", Languages: []string{"Lua"},
		Extensions:   map[string]string{".lua": "lua"},
		Commands:     [][]string{{"lua-language-server"}},
		Install:      "install the lua-language-server package",
		RunsRepoCode: true,
	},
}

func (s *Spec) handles(file string) bool {
	return s.Extensions[strings.ToLower(path.Ext(file))] != ""
}

// find returns the command line of the first installed server.
func (s *Spec) find() []string {
	for _, c := range s.Commands {
		if bin := lookPath(c[0]); bin != "" {
			return append([]string{bin}, c[1:]...)
		}
	}
	return nil
}

func lookPath(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	// Apps started from a desktop launcher often miss the shell's PATH additions.
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	dirs := []string{
		filepath.Join(home, "go", "bin"), filepath.Join(home, ".cargo", "bin"), filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".local", "share", "nvim", "mason", "bin"), filepath.Join(home, ".dotnet", "tools"),
		"/opt/homebrew/bin", "/usr/local/bin",
	}
	for _, d := range dirs {
		file := filepath.Join(d, name)
		if runtime.GOOS == "windows" {
			file += ".exe"
		}
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			return file
		}
	}
	return ""
}
