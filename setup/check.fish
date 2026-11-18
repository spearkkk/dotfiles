#!/usr/bin/env fish

set script_dir (cd (dirname (status --current-filename)); and pwd)
set repo_root (dirname "$script_dir")
# Lua unit tests load modules relative to the repository, not the caller's cwd.
cd "$repo_root"; or exit 1
set theme_colors "$repo_root/home/.config/fish/conf.d/0010-theme-colors.fish"
set logger "$repo_root/home/.config/fish/conf.d/0011-logger.fish"

if test -f "$theme_colors"
    source "$theme_colors"
end

if test -f "$logger"
    source "$logger"
else
    function log_section; echo; echo "== $argv =="; end
    function log_step; echo "[STEP] $argv"; end
    function log_info; echo "[INFO] $argv"; end
    function log_success; echo "[ OK ] $argv"; end
    function log_done; echo "[DONE] $argv"; end
    function log_warn; echo "[WARN] $argv"; end
    function log_error; echo "[ERR ] $argv" >&2; end
end

function usage
    echo "Usage: fish setup/check.fish"
    echo
    echo "Runs regression tests (including Nudge), layout, syntax, stow, plist, and secret checks."
end

for arg in $argv
    switch "$arg"
        case '-h' '--help'
            usage
            exit 0
        case '*'
            log_error "Unexpected argument: $arg"
            usage
            exit 2
    end
end

set failures 0
set temp_parent /tmp
if set -q TMPDIR; and test -n "$TMPDIR"
    set temp_parent "$TMPDIR"
end

function mark_fail --argument-names message
    log_error "$message"
    set --global failures (math $failures + 1)
end

function require_command --argument-names command_name
    if not type -q "$command_name"
        mark_fail "Missing required command: $command_name"
        return 1
    end
    return 0
end

function check_files --argument-names label command_name flag
    set dirs $argv[4..-1]
    set files

    for dir in $dirs
        if test -d "$dir"
            set --append files (find "$dir" -type f -name "*.$label" -print)
        end
    end

    if test (count $files) -eq 0
        log_info "No .$label files found."
        return 0
    end

    log_info "Checking "(count $files)" .$label files."

    for file in $files
        if not command "$command_name" "$flag" "$file"
            mark_fail "$label syntax failed: $file"
        end
    end
end

function check_layout
    set -l allowed \
        .git \
        .gitignore \
        .worktrees \
        AGENTS.md \
        CLAUDE.md \
        README.md \
        home \
        profiles \
        setup \
        share

    for entry in (find "$repo_root" -mindepth 1 -maxdepth 1 -print | sort)
        set -l name (basename "$entry")
        if not contains -- "$name" $allowed
            mark_fail "Unexpected repository root entry: $name"
        end
    end

    set -l misplaced_templates
    for profile_home in "$repo_root"/profiles/*/home
        if test -d "$profile_home"
            set --append misplaced_templates (find "$profile_home" -type f -name '*.template')
        end
    end

    for template in $misplaced_templates
        mark_fail "Template belongs under profile setup/templates/home: $template"
    end
end

function check_templates
    set -l templates
    for template_home in "$repo_root"/profiles/*/setup/templates/home
        if test -d "$template_home"
            set --append templates (find "$template_home" -type f -name '*.template' | sort)
        end
    end

    if test (count $templates) -eq 0
        log_info "No profile templates found."
        return
    end

    log_info "Checking "(count $templates)" profile templates."
    for src in $templates
        switch "$src"
            case '*.toml.template'
                if not env SRC="$src" python3 -c 'import os, pathlib, tomllib; tomllib.loads(pathlib.Path(os.environ["SRC"]).read_text())'
                    mark_fail "TOML template validation failed: $src"
                end
            case '*.json.template'
                if not env SRC="$src" python3 -c 'import json, os, pathlib; json.loads(pathlib.Path(os.environ["SRC"]).read_text())'
                    mark_fail "JSON template validation failed: $src"
                end
        end
    end
end

function stow_base_simulate --argument-names target_dir
    log_info "Base source: $repo_root/home"
    if not stow --simulate --verbose --restow --no-folding --target="$target_dir" --dir="$repo_root/home" . >/dev/null 2>&1 2>&1
        mark_fail "Stow simulation failed: base"
    end
end

function stow_profile_simulate --argument-names profile source_dir
    if not test -d "$source_dir"
        log_info "Skip missing profile package: $profile ($source_dir)"
        return 0
    end

    set target_dir (mktemp -d "$temp_parent/dotfiles-check-profile.XXXXXX")
    if test -z "$target_dir"
        mark_fail "Failed to create temporary stow target for profile: $profile"
        return 1
    end

    stow --no-folding --target="$target_dir" --dir="$repo_root/home" . >/dev/null 2>&1
    set base_status $status
    if test $base_status -ne 0
        rm -rf "$target_dir"
        mark_fail "Failed to stage base dotfiles for profile simulation: $profile"
        return 1
    end

    log_info "Profile source: $source_dir"
    if not stow --simulate --verbose --restow --no-folding --target="$target_dir" --dir="$source_dir" . >/dev/null 2>&1
        mark_fail "Stow simulation failed: $profile"
    end

    rm -rf "$target_dir"
end

log_section "Dotfiles check"

log_step "Check required tools"
require_command fish
require_command bash
require_command find
require_command python3
require_command ssh
require_command stow
require_command jq
require_command uu-timeout
require_command lockf
require_command mise
if test (uname) = Darwin
    require_command plutil
end
if not type -q luac
    log_warn "luac not found; Lua syntax checks will be skipped."
end
if not type -q rg
    log_warn "ripgrep not found; secret scan will be skipped."
end

log_step "Repository layout"
check_layout

log_step "Profile templates"
check_templates

log_step "Fish syntax"
check_files fish fish -n \
    "$repo_root/setup" \
    "$repo_root/home" \
    "$repo_root/profiles"

log_step "Shell syntax"
check_files sh bash -n \
    "$repo_root/setup" \
    "$repo_root/home" \
    "$repo_root/profiles"

log_step "Internal executable layout"
if not bash "$repo_root/setup/tests/libexec-layout.test.sh"
    mark_fail "Internal executable layout checks failed."
end

log_step "LaunchAgent lifecycle (isolated fixtures)"
if not bash "$repo_root/setup/tests/launchagents.test.sh"
    mark_fail "LaunchAgent lifecycle tests failed."
end

log_step "SketchyBar calendar cache (isolated fixtures)"
if not bash "$repo_root/setup/tests/sketchybar-calendar.test.sh"
    mark_fail "SketchyBar calendar cache tests failed."
end

log_step "SketchyBar calendar query timeout (isolated fixtures)"
if not bash "$repo_root/setup/tests/sketchybar-calendar-timeout.test.sh"
    mark_fail "SketchyBar calendar query timeout tests failed."
end

log_step "SSH config"
if not bash "$repo_root/setup/tests/ssh-config.test.sh"
    mark_fail "SSH config test failed"
end

log_step "tmux pane activity"
if not bash "$repo_root/setup/tests/tmux-reconcile-pane-activity.test.sh"
    mark_fail "tmux pane activity test failed"
end

log_step "tmux Nudge integration"
if not test -x "$repo_root/home/.local/libexec/tmux-notify-pane-activity"
    mark_fail "tmux Nudge helper is not executable"
else if not bash "$repo_root/setup/tests/tmux-nudge.test.sh"
    mark_fail "tmux Nudge integration test failed"
end
if not bash "$repo_root/setup/tests/tmux-nudge-integration.test.sh"
    mark_fail "tmux Nudge isolated-server test failed"
end

log_step "tmux pane context"
if not test -x "$repo_root/home/.local/libexec/tmux-manage-pane-context"
    mark_fail "tmux pane context helper is not executable"
else if not bash "$repo_root/setup/tests/tmux-manage-pane-context.test.sh"
    mark_fail "tmux pane context test failed"
end

log_step "tmux pane focus"
if not bash "$repo_root/setup/tests/tmux-pane-focus.test.sh"
    mark_fail "tmux pane focus test failed"
end

log_step "tmux pane movement"
if not bash "$repo_root/setup/tests/tmux-move-pane.test.sh"
    mark_fail "tmux pane movement test failed"
end

log_step "Sketchybar front app"
if not REPO_ROOT="$repo_root" mise exec lua@5.4 -- lua "$repo_root/setup/tests/front-app.test.lua"
    mark_fail "Sketchybar front app test failed"
end

log_step "Sketchybar profile loader"
set -l lua_bin (mise where lua@5.4)/bin/lua
if not env LUA_BIN="$lua_bin" bash "$repo_root/setup/tests/sketchybar-profile.test.sh"
    mark_fail "Sketchybar profile loader test failed"
end

log_step "Sketchybar bridge installer (offline fixtures)"
if not env LUA_BIN="$lua_bin" bash "$repo_root/setup/tests/sketchybar-install.test.sh"
    mark_fail "Sketchybar bridge installer tests failed"
end

log_step "Sketchibar independent bar (offline fixtures)"
if not python3 "$repo_root/setup/tests/sketchibar.test.py"
    mark_fail "Sketchibar launcher and configuration tests failed"
end
if not python3 "$repo_root/setup/tests/sketchibar-data.test.py"
    mark_fail "Sketchibar live data tests failed"
end

log_step "Sketchybar icon states"
if not "$lua_bin" "$repo_root/setup/tests/sketchybar-icons.test.lua"
    mark_fail "Sketchybar icon tests failed"
end

if not env REPO_ROOT="$repo_root" "$lua_bin" "$repo_root/setup/tests/sketchybar-todays-label.test.lua"
    mark_fail "Sketchybar todays label tests failed"
end

if not "$lua_bin" "$repo_root/setup/tests/sketchybar-cafe.test.lua"
    mark_fail "Sketchybar Coffee event tests failed"
end

log_step "Sketchybar weather"
if not env LUA_BIN="$lua_bin" bash "$repo_root/setup/tests/sketchybar-weather.test.sh"
    mark_fail "Sketchybar weather tests failed"
end

log_step "Nudge unit and storage tests"
for test_file in "$repo_root"/setup/tests/nudge-*.test.lua
    log_info (basename "$test_file")
    if not "$lua_bin" "$test_file"
        mark_fail "Nudge test failed: "(basename "$test_file")
    end
end

log_step "Nudge CLI (mocked Hammerspoon IPC)"
if not env LUA_BIN="$lua_bin" bash "$repo_root/setup/tests/nudge-cli.test.sh"
    mark_fail "Nudge CLI test failed"
end

log_step "cw multi-context"
if not bash "$repo_root/setup/tests/cw-multi-context.test.sh"
    mark_fail "cw multi-context test failed"
end

log_step "cw pane placement"
if not bash "$repo_root/setup/tests/cw-pane-placement.test.sh"
    mark_fail "cw pane placement test failed"
end

log_step "cw rollback integration"
if not bash "$repo_root/setup/tests/cw-rollback-integration.test.sh"
    mark_fail "cw rollback integration test failed"
end

log_step "Codex temporary workspace"
if not sh "$repo_root/setup/tests/codext.test.sh"
    mark_fail "Codex temporary workspace test failed"
end

log_step "Runtime shell environment"
if not sh "$repo_root/setup/tests/runtime-environment.test.sh"
    mark_fail "Runtime shell environment test failed"
end

log_step "Zsh profile migration"
if not bash "$repo_root/setup/tests/zprofile-migration.test.sh"
    mark_fail "Zsh profile migration test failed"
end

log_step "Bootstrap step selection (isolated fixtures)"
if not bash "$repo_root/setup/tests/bootstrap-steps.test.sh"
    mark_fail "Bootstrap step selection tests failed"
end

log_step "Personal Brewfile"
if not bash "$repo_root/setup/tests/personal-brewfile.test.sh"
    mark_fail "personal Brewfile test failed"
end

log_step "Neovim tooling"
if not bash "$repo_root/setup/tests/nvim-tooling.test.sh"
    mark_fail "Neovim tooling test failed"
end

log_step "Artifact preview"
if not bash "$repo_root/setup/tests/openit.test.sh"
    mark_fail "Artifact preview test failed"
end

if type -q luac
    log_step "Lua syntax"
    check_files lua luac -p \
        "$repo_root/home" \
        "$repo_root/profiles"
end

if test (uname) = Darwin
    log_step "LaunchAgent plist validation"
    if test -f "$repo_root/setup/launchagents/Makefile"
        if not make -C "$repo_root/setup/launchagents" validate
            mark_fail "LaunchAgent validation failed."
        end
    else
        mark_fail "LaunchAgent Makefile is missing."
    end
end

log_step "Stow simulation: base"
set base_stow_target (mktemp -d "$temp_parent/dotfiles-check-base.XXXXXX")
if test -z "$base_stow_target"
    mark_fail "Failed to create temporary stow target for base."
else
    stow_base_simulate "$base_stow_target"
    rm -rf "$base_stow_target"
end

log_step "Stow simulation: profiles"
for profile_dir in "$repo_root"/profiles/*
    if test -d "$profile_dir/home"
        stow_profile_simulate (basename "$profile_dir") "$profile_dir/home"
    end
end

if type -q rg
    log_step "Secret scan"
    set scan_paths
    for path in AGENTS.md CLAUDE.md README.md home setup share profiles/personal .gitignore
        if test -e "$repo_root/$path"
            set --append scan_paths "$repo_root/$path"
        end
    end

    set secret_pattern '(AKIA[0-9A-Z]{16}|github_pat_[A-Za-z0-9_]{20,}|ghp_[A-Za-z0-9]{36,}|glpat-[A-Za-z0-9_-]{20,}|sk-[A-Za-z0-9_-]{20,}|xox[baprs]-[A-Za-z0-9-]{20,}|Authorization:[[:space:]]*Bearer[[:space:]]+[A-Za-z0-9._-]{20,}|(?i:(api|access|refresh|secret|private|auth)[_-]?(key|token))[[:space:]]*=[[:space:]]*["'\''][^"'\''][^"'\''][^"'\''][^"'\''][^"'\''][^"'\''][^"'\''][^"'\''][^"'\''][^"'\''][^"'\''][^"'\'']+["'\''])'

    if test (count $scan_paths) -gt 0
        rg -n --hidden --glob '!profiles/work/**' --glob '!.git/**' --glob '!*.png' --glob '!*.jpg' --glob '!*.jpeg' --glob '!*.gif' --glob '!*.svg' --glob '!*.pdf' --pcre2 "$secret_pattern" $scan_paths
        set rg_status $status

        switch $rg_status
            case 0
                mark_fail "Potential secret pattern found. Review the matches above."
            case 1
                log_success "No high-signal secret patterns found."
            case '*'
                mark_fail "Secret scan failed with rg status $rg_status."
        end
    else
        log_info "No paths found for secret scan."
    end
end

if test $failures -gt 0
    log_error "$failures check(s) failed."
    exit 1
end

log_done "All checks passed."
