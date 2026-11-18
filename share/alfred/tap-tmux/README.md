# tap-tmux

Fuzzy search local tmux panes in Alfred. Type **`tmx`**, then a project,
branch, session, window or program name. Enter opens that pane in an already-open
Ghostty tmux terminal. No window, tab or terminal is created.

The title is the repository name, including for linked Git worktrees. Outside
Git it is the current directory name. The subtitle shows session, window,
pane, program and branch; detached worktrees show a short commit and directory.
Full paths and worktree directories are searchable without being displayed.
For an unusual `--separate-git-dir` layout where Git does not record the original
working directory, the canonical Git metadata directory supplies the project name.
Multiple terms are ANDed and scored together by fzf in one pass. Query operators
are treated as literal fuzzy-search characters. Results are pane-level, including
multiple panes per project; tied scores retain session/window/pane order.
Codex (OpenAI), Claude and Neovim have bundled result icons. Other programs and
the workflow itself use the tmux icon. See `icons/SOURCES.md` in the installed
workflow for icon sources and licensing.

## Build and install

Requires macOS, Go 1.23+ to build, tmux, fzf, Alfred Powerpack and a Ghostty
version exposing AppleScript terminal enumeration, TTY and focus commands
(as provided by the Ghostty 1.3+ scripting interface). No Go runtime is required
after building. `setup/Brewfile` already includes Go, tmux and fzf.

From the dotfiles root:

```sh
bash setup/build-tap-tmux.sh
open share/alfred/tap-tmux/dist/tap-tmux.alfredworkflow
```

Import the workflow in Alfred. On first activation, grant Automation access to
Ghostty if macOS prompts. This workflow does not use simulated keystrokes or the
clipboard. Existing Alfred terminal integration is independent.

The workflow locates tmux and fzf in `/opt/homebrew/bin`, `/usr/local/bin`, then
PATH. Optional Alfred workflow environment variables `TAP_TMUX_TMUX` and
`TAP_TMUX_FZF` override them. Git uses `/usr/bin/git`. Search reads the default
local tmux server; remote SSH tmux servers and additional sockets are not searched.

## Behavior and limits

- Search is on demand, with no daemon or persistent index. Git queries are shared
  across subdirectories of the same worktree and use at most four workers.
  Repository identity is shared across linked worktrees, while branches remain
  worktree-specific. Nested repositories and submodules keep separate identities.
  Git failure affects only that directory's metadata, falling back to its name.
- External commands have deadlines. Cancellation terminates their process group;
  inherited output pipes may delay exit by at most another 200ms. SIGINT/SIGTERM
  also cancels pending command work when Alfred terminates an older search.
- Codex and Claude are identified using the current command and foreground process
  group on the pane's TTY. Unrecognized wrappers retain the tmux command name.
  Process arguments are inspected transiently, never written to logs or cache.
- Existing Ghostty terminals are matched to clients on the selected tmux server
  by TTY. A terminal already on the target session is preferred (most recently
  active client when there are several). Otherwise the frontmost eligible Ghostty
  window's terminal is reused and switched to the target session.
- If Ghostty is closed, or no existing terminal is attached to this tmux server,
  activation fails with a notification. Open a tmux terminal in Ghostty first.
  Shells and other applications are never overwritten with an attach command.
- Window and pane selection is shared with other clients attached to the same
  tmux session. The workflow does not create mirror sessions.
- Activations are serialized with a lock in Alfred's workflow cache, falling back
  to `~/Library/Caches/tap-tmux/`. Window identities are discovered live each time;
  the previous version's cached `ghostty.json` is no longer used.
- Errors appear in Alfred search results or as an activation failure notification.
  See Alfred's workflow debugger for diagnostics.

## CLI and tests

```sh
./dist/tap-tmux search 'dtf cdx'
# activate accepts the opaque JSON target returned in an item's arg:
./dist/tap-tmux activate '<target JSON>'
go test ./...
go vet ./...
```

Search stdout contains only Alfred JSON. Diagnostics go to stderr. The target
contains the socket and stable session/window/pane IDs, revalidated on activation.
Build output stays under the ignored `dist/` directory.
