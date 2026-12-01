# Claude Code tmux activity hooks

Claude's pane title does not change with its state (it stays `✳ <task>` while working), so unlike Codex it is not
detected from `pane_title`. Claude Code hooks report state to `~/.local/libexec/tmux-reconcile-pane-activity`
through `~/.local/libexec/claude-tmux-activity`, which is a silent no-op outside tmux.

Merge into `~/.claude/settings.json` (not tracked in this repo):

```json
{
  "hooks": {
    "UserPromptSubmit": [{ "hooks": [{ "type": "command", "command": "~/.local/libexec/claude-tmux-activity working" }] }],
    "PostToolUse": [{ "hooks": [{ "type": "command", "command": "~/.local/libexec/claude-tmux-activity working" }] }],
    "Notification": [{ "matcher": "permission_prompt|elicitation_dialog", "hooks": [{ "type": "command", "command": "~/.local/libexec/claude-tmux-activity waiting" }] }],
    "Stop": [{ "hooks": [{ "type": "command", "command": "~/.local/libexec/claude-tmux-activity completed" }] }],
    "SessionEnd": [{ "hooks": [{ "type": "command", "command": "~/.local/libexec/claude-tmux-activity idle" }] }]
  }
}
```

- `PostToolUse -> working` clears `waiting` once a permission prompt is approved and the tool runs. Drop it if the
  per-tool process spawn is unwanted; `waiting` then lasts until `Stop`.
- Panes with hooks are marked `@activity_source=claude`; title reconciliation skips them. `SessionEnd` clears the mark.
  If Claude is killed without `SessionEnd`, run `tmux set-option -pu -t <pane> @activity_source`.
- `Notification` is limited by `matcher` to permission and question prompts. Without it, the `idle_prompt`
  reminder Claude sends after a finished turn would flip a completed pane to `waiting`.
