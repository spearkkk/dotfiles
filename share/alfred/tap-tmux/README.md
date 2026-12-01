# tap-tmux

Fuzzy search local tmux panes in Alfred. Type **`tmx`**, then a project,
branch, session, window or program name. Enter opens that pane in an already-open
Ghostty tmux terminal. No window, tab or terminal is created.

The title is `[directory-leaf] task name`, using the last component of the actual
working directory and the cleaned application-provided pane title. If no useful
task name is available, only `[directory-leaf]` is shown. Linked worktrees use
their actual current directory's leaf, not the original repository name.
The subtitle uses `Program [branch] [session / window:index / pane index]`, without
dot separators. It shows program, branch, session, window and pane; detached worktrees
show a short commit and directory. Full working paths and original repository
names remain searchable without cluttering the display.
Spinners and known status/program prefixes are removed. Generic app/host/directory
titles are excluded. Task-title display is limited to 64 characters plus an ellipsis, but search uses
the full cleaned title. Titles are read in the existing tmux snapshot: no AI
request, conversation-log reading, hook configuration, or persistent title cache.
This is a best-effort app-provided hint, not an automatically generated summary.
Full paths and worktree directories are searchable without being displayed.
For an unusual `--separate-git-dir` layout where Git does not record the original
working directory, the canonical Git metadata directory supplies the project name.
Multiple terms are ANDed and scored together by fzf in one pass. Query operators
are treated as literal fuzzy-search characters. Results are pane-level, including
multiple panes per project; tied scores retain session/window/pane order.
Retained panes whose process has exited (`remain-on-exit`) show `종료됨` in the
subtitle and follow all live matches. Fuzzy order is preserved within both groups.
They remain selectable so you can inspect their retained output; activation does
not restart the process. If the live working directory is unavailable after exit,
the pane's starting directory is used as a fallback.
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

After the first import, update the installed workflow with:

```sh
bash setup/build-tap-tmux.sh --install
```

The installer reads Alfred's `syncfolder` preference and updates the matching
bundle in that active preferences folder, preserving workflow settings. Without
sync it uses the standard Application Support folder. It refuses missing or
duplicate installations rather than silently updating an inactive copy.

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
- The pane option `@activity` (set by the tmux activity hooks) is read in the same
  `list-panes` call. `waiting` and `completed` show as `[입력 대기]` / `[완료]` in the
  subtitle; `working`, empty, or unknown values show nothing. Codex state comes from
  its pane title; Claude state comes from Claude Code hooks
  (see `share/docs/claude-tmux-activity.md`).
- Existing Ghostty terminals are matched to clients on the selected tmux server
  by TTY. Only writable clients are eligible. A writable terminal already on the target session is preferred (most recently
  active client when there are several). Otherwise the frontmost eligible Ghostty
  window is used: its selected tab's focused terminal comes first, followed by
  other splits in that tab, then hidden tabs. Only an eligible tmux terminal is
  switched to the target session.
- If all matching Ghostty clients are read-only, activation reports that fact
  without switching or focusing them. Client permissions and flags are not changed.
- If Ghostty is closed, or no existing terminal is attached to this tmux server,
  activation fails with a notification stating the reason. No new window, tab
  or split is created, including during tests. Open a tmux terminal in Ghostty first.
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
contains the socket, stable session/window/pane IDs, and server PID/start time.
The server identity is revalidated before activation and again inside the server
command that switches panes. If the server restarts, old results are rejected even
when IDs are reused. Run `tmx` again to obtain fresh results. Targets from older
workflow versions without server identity are also rejected and must be refreshed.
Build output stays under the ignored `dist/` directory.
