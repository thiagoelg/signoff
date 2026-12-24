# Signoff

Signoff is a fast desktop tool for reviewing GitHub pull requests. It works with github.com and with GitHub Enterprise Server, on Linux, macOS and Windows.

- **No tokens to manage.** It uses the logins of the [GitHub CLI](https://cli.github.com).
- **Fast at any size.** It mounts only the lines near the screen, so a pull request with 72,000 changed lines opens in about 0.1 seconds once its data is on your machine, and scrolls at 60 frames per second. Finding, selecting and copying work on the whole diff.
- **Code navigation in the diff.** Ctrl+click a name to go to its definition. No clone is needed.
- **Drafts until you publish.** Comments stay on your machine until you finish the review, and then arrive as one review.
- **Keyboard first.** Press `?` for all shortcuts, or `Ctrl+K` to go to any file, pull request or command.

## Start

Download the program for your system from the [latest release](https://github.com/thiagoelg/signoff/releases/latest). It is a single file.

| System | File |
| --- | --- |
| Linux | [`signoff-linux-amd64`](https://github.com/thiagoelg/signoff/releases/latest/download/signoff-linux-amd64), or [`signoff-linux-arm64`](https://github.com/thiagoelg/signoff/releases/latest/download/signoff-linux-arm64) for ARM |
| macOS | [`signoff-darwin-arm64`](https://github.com/thiagoelg/signoff/releases/latest/download/signoff-darwin-arm64) for Apple silicon, or [`signoff-darwin-amd64`](https://github.com/thiagoelg/signoff/releases/latest/download/signoff-darwin-amd64) for Intel |
| Windows | [`signoff-windows-amd64.exe`](https://github.com/thiagoelg/signoff/releases/latest/download/signoff-windows-amd64.exe), or [`signoff-windows-arm64.exe`](https://github.com/thiagoelg/signoff/releases/latest/download/signoff-windows-arm64.exe) for ARM |

On Linux and macOS, download it in a terminal and make it executable. Replace the file name with the one for your system:

```sh
curl -fL -o signoff https://github.com/thiagoelg/signoff/releases/latest/download/signoff-linux-amd64
chmod +x signoff
```

The programs are not signed. macOS blocks one that you downloaded with a browser, until you run `xattr -d com.apple.quarantine <file>`. Windows may warn you on the first start: choose "More info", then "Run anyway". `SHA256SUMS` in the release has the checksums. The macOS files can appear a little later than the others.

Then start it. On Windows, the program is called `signoff-windows-amd64.exe` unless you rename it.

```sh
./signoff                     # the board
./signoff owner/repo#123      # one pull request, also as a URL
./signoff demo                # try everything on a fake GitHub on your machine
./signoff --read-only         # look around without changing anything on GitHub
```

The first start leads you through what is missing. Signoff can download the GitHub CLI, tells you how to install Git, and logs you in to github.com or to a GitHub Enterprise with a code that you enter in your browser. If you already use `gh` and `git`, you go straight to the board. To add another GitHub later, run `gh auth login --hostname github.example.com` and restart Signoff.

The window is a Chromium-based browser in app mode, apart from your own tabs and extensions, or a tab of your default browser if there is none. Links to web pages open in your default browser. `./signoff --help` lists all flags.

To start it from your app launcher on Linux, run `./signoff install`. It copies the program to `~/.local/bin` and adds an entry with the icon. Run it again after an update, then quit Signoff in the tray and start it again. `signoff uninstall` removes both, but keeps your settings and drafts.

Signoff stays in the system tray after you close its window, so it opens faster and keeps the board fresh. The menu of the icon shows how many pull requests wait for your review, opens the board in a window or in a browser tab, starts Signoff at login, and quits it. "Open Signoff" brings the open window to the front. Without a tray, as in GNOME without an extension, Signoff ends with its last window.

Signoff looks for news every five minutes. It shows a notification when someone asks for your review, and when a pull request gets commits after you reviewed it. On Linux, a click on it opens the pull request. You can turn notifications off in the settings.

## Go anywhere

The bar at the top finds everything. Press `Ctrl+K` or `Ctrl+P`, or click it. The first character says what to look for:

| Start with | To find |
| --- | --- |
| nothing | Files, pull requests and commands. `client.go:27` opens a file at a line, `#12` or a link opens a pull request |
| `>` | Commands, also with `Ctrl+Shift+P` |
| `#` | Functions, types and constants |
| `%` | Text in the repository |
| `:` | A line of the current file |

The arrows next to the bar, or `Alt+←` and `Alt+→`, go back and forward through the code, the pull requests and the board.

## Follow your pull requests on a board

The board starts with six columns: To review, Reviewed, Tracked, My PRs, Ready to merge and Merged. All of them except Tracked fill themselves with a GitHub search.

- Press `t` to track pull requests. The list shows the open ones in the repositories you watch on GitHub, and you can add more repositories to it. What you pick goes to Tracked.
- Drag a card to any column, or press `m`. It stays there until you move or remove it, or until it is merged. Then it goes to Merged.
- Drag a card up or down to prioritize it, or press `J` and `K`. The cards you ordered stay on top, and new ones appear below them. The menu of a column brings back the order by latest activity.
- Merged pull requests leave the board after 7 days. To change that, choose Edit in the menu of the Merged column.
- The filter finds titles, repositories, people and labels. The filter and the chosen organization or repository are still there when you open Signoff again.
- With more than one GitHub instance, every card shows the short name of its instance, such as `github` or `acme` for `github.acme.com`.
- Press `N` to add a column, with or without a search. The menu of a column edits, moves and deletes it. Drag its header to reorder the board.
- Drag the gap between two columns to resize them, or press `<` and `>`. A double click on the gap brings back the default widths.

| Keys | What they do |
| --- | --- |
| `h` `j` `k` `l`, or the arrows | Select a card |
| `J` `K` | Move the card down or up in its column |
| `H` `L`, `m` | Move the card to the left or right, or to a column by name |
| `<` `>` | Make the column of the selected card narrower or wider |
| `Delete` | Remove a card that you placed from its column |
| `Enter` | Review it |
| `Esc`, or a click on empty space | Clear the filter, then the selection |
| `o`, `r` | Show only one organization or repository |
| `g` `h` | Open it on GitHub |
| `/`, `Ctrl+Enter` | Filter the board, search all of GitHub |

## Review a pull request

A pull request opens on its Overview: the description, one timeline with every commit, comment and review, the reviewers, the checks and what blocks merging. A comment on code shows the lines it is about. Files has the diff.

| Keys | What they do |
| --- | --- |
| `j` `k`, `n` `p`, `[` `]` | Next or previous line, change, file |
| `J` `K`, or drag over the line numbers | Select lines |
| `c`, `s`, `C` | Comment on the lines, suggest a change, comment on the file |
| `.` `,` | Next or previous comment |
| `r`, `x` | Reply to a thread, resolve it |
| `Enter`, `Delete` | Edit your comment or draft, delete your draft |
| `v` | Mark the file as viewed and go to the next one |
| `d`, `u`, `i` or Ctrl+click | Go to the definition, find usages, show the signature |
| `f`, `t`, `T`, `Ctrl+Shift+F` | Open the whole file, go to a file, go to a symbol, search the repository |
| `Ctrl+G` | Go to a line |
| `/` | Find in the diff |
| `1`, `2`, `{` `}` | All changes, changes since your last review, commit by commit |
| `m`, `w`, `e` | Split or unified, ignore whitespace, show more context |
| `o` | Switch between Overview and Files |
| `Esc` | Go back one step: discard a comment, close the panel, return to the Overview, then to the pull request you came from or to the board |
| `Ctrl+Shift+P` | Preview the comment you are writing, or go back to writing |
| `Ctrl+Enter`, `a`, `A` | Add or finish the review, approve, request changes |

On macOS, use Cmd instead of Ctrl. Right-click a line, a file or a pull request for its menu.

With the mouse, click the `+` next to a line, or drag it over several lines. "Suggest a change" in the comment box inserts the selected code for you to edit.

The review screen also helps you read less:

- Lock files and other generated files start folded.
- Moved code is blue, so you can tell it from new code.
- "Submit and open the next" goes straight to the next open pull request of the same column.

## Code navigation

Go to definition, find usages, the signature on hover and the symbol search work without any setup. Signoff reads the source text of the whole repository and follows scopes, imports and declared types. It never builds or runs code of the repository.

It knows Go, TypeScript, JavaScript and Python best, and also covers Java, Kotlin, C#, C, C++, Rust, Swift, PHP, Ruby, Dart, Lua, Shell and more. When Signoff cannot tell which of several things a name means, it lists them with the most likely one first. Names from outside of the repository, such as the standard library, have no definition to show.

## Let agents prepare reviews

`signoff mcp` is an [MCP](https://modelcontextprotocol.io) server on standard input and output. For example, in Claude Code:

```sh
claude mcp add signoff -- /path/to/signoff mcp
```

An agent can then list and read pull requests, read files, search the code, and draft comments and a summary. The drafts appear in the open window, marked with the name of the agent.

The MCP server has no tool for publishing, and Signoff refuses every request from it that would change something on GitHub. You read the drafts, edit or delete them, and submit the review yourself. Once you edit a draft, the agent can no longer change it.

## Disk space

For code navigation, Signoff keeps a small copy of each repository whose pull requests it loads, in `signoff/mirrors` in the cache folder of your system. It deletes a copy 30 days after its last use, and downloads it again when you need it. Your settings and drafts are in another folder and never expire.

## Development

Building needs Go 1.27, Node 26 and pnpm.

```sh
make build                      # the program for your system, as ./signoff
make install                    # build it and add it to the app launcher on Linux
make check test                 # linters, module boundaries and all tests
make generate                   # after changing internal/core
make release                    # binaries for all platforms in release/. Only a Mac builds the macOS ones with the menu bar icon
cd web && pnpm test --watch
```

To publish a release, push a version tag, such as `git tag v0.1.0 && git push origin v0.1.0`. GitHub Actions then builds the binaries and publishes them as a GitHub release. The macOS files follow when GitHub has a free Mac. If it finds none in 15 minutes, re-run the failed jobs of the workflow. A tag with a hyphen, such as `v0.1.0-rc.1`, becomes a pre-release.

### Modules

`main.go` starts the program, `wire.go` connects the modules, and `desktop.go` handles windows and the tray. Everything else depends on `internal/core`, which holds the shared types.

| Module | Job |
| --- | --- |
| `internal/app` | Use cases. It defines the interfaces that the modules below implement. |
| `internal/github`, `internal/ghauth` | GitHub's APIs, and the logins of `gh` |
| `internal/gitrepo` | Small mirrors of repositories |
| `internal/diff`, `internal/highlight` | Parsing diffs, finding moved code and changed words, syntax colors |
| `internal/codeintel` | Code navigation: the index and the search for definitions and usages |
| `internal/store` | Settings, drafts and caches on disk |
| `internal/server` | The HTTP API for the window and for agents |
| `internal/mcp` | Tools for agents, on top of the HTTP API |
| `internal/launch` | Opening the window and finding a running Signoff |
| `internal/tray`, `internal/install` | The tray icon, the app launcher entry and the start at login |
| `internal/demo` | The fake GitHub for `signoff demo` and for tests |
| `web/src` | The user interface, in layers: `lib`, `api`, `text`, `diff` and `code`, `ui`, `state`, `features`. `theme` has the colors, sizes and fonts. |

Two checks enforce the boundaries. `internal/arch/arch_test.go` lists which Go packages may import each other, and `web/.dependency-cruiser.cjs` does the same for the user interface.

### Extending

- **A language for code navigation:** add its file endings and keywords in `internal/codeintel/scan.go`, and how it introduces names in `scope.go`.
- **A shortcut or command:** add it to `reviewCommands` in `web/src/features/review/commands.ts`. The help and the omnibar pick it up.
- **A tool for agents:** add it in `internal/mcp`. If it writes something, also allow its path in `internal/server/agents.go`.
- **A color or a size:** change the CSS variables in `web/src/theme/tokens.css`. Both themes are in that file, and no other file sets a color of its own.
- **A control:** reuse one from `web/src/ui`, or add it there with its CSS module and export it from `index.ts`.

### Security

The server listens only on the loopback interface and needs a random token that changes on every start. It checks the `Host` header against DNS rebinding, and a strict content security policy keeps scripts in pull requests from running.

## License

Signoff is available under the [MIT License](LICENSE).
