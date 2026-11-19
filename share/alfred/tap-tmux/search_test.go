package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSearchHundredPanes(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "dotfiles")
	os.Mkdir(repo, 0755)
	gitTest(t, repo, "init", "-b", "main")
	var rows strings.Builder
	for i := 0; i < 100; i++ {
		dir := filepath.Join(repo, fmt.Sprint(i))
		os.Mkdir(dir, 0755)
		fmt.Fprintf(&rows, "/tmp/test-socket\x1f$1\x1fpersonal\x1f@%d\x1f%d\x1fconfig\x1f%%%d\x1f0\x1ffish\x1f%s\x1f123\x1f/dev/tty%d\x1f456\x1f1700000000\x1f0\x1f\x1f\n", i, i, i, dir, i)
	}
	fixture := filepath.Join(root, "panes")
	os.WriteFile(fixture, []byte(rows.String()), 0600)
	tmux := filepath.Join(root, "tmux")
	os.WriteFile(tmux, []byte("#!/bin/sh\nexec /bin/cat "+shellQuote(fixture)+"\n"), 0700)
	t.Setenv("TAP_TMUX_TMUX", tmux)
	// Exclude first execution of the newly-created fixture executable (macOS
	// security checks), just as the latency target excludes initial startup.
	if _, err := search(""); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	f, e := search("dtf")
	elapsed := time.Since(start)
	if e != nil || len(f.Items) != 100 {
		t.Fatalf("%v items=%d", e, len(f.Items))
	}
	t.Logf("100 panes in distinct directories: %s", elapsed)
	// Timing is reported, not asserted: CI load and cold filesystem caches vary.
}

func TestParsePanesAndTargets(t *testing.T) {
	rows := "/tmp/socket\x1f$1\x1fpersonal\x1f@2\x1f2\x1fconfig\x1f%12\x1f1\x1ffish\x1f/tmp/한 글\x1f123\x1f/dev/ttys001\x1f456\x1f1700000000\x1f0\x1f\x1f\n"
	panes, err := parsePanes(rows)
	if err != nil || len(panes) != 1 {
		t.Fatalf("parse: %v %v", panes, err)
	}
	p := panes[0]
	if p.Path != "/tmp/한 글" || p.Pane != "%12" {
		t.Fatal(p)
	}
	if p.ServerPID != 456 || p.ServerStart != 1700000000 {
		t.Fatal("server identity missing", p.Target)
	}
	raw, _ := json.Marshal(p.Target)
	if _, err := decodeTarget(string(raw)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{}`, `{"socket":"/tmp/s","session":"$1","pane":"%1","window":"@1"}`, `{"socket":"/tmp/s","session":"oops","pane":"%1","window":"@1","server_pid":456,"server_start":1700000000}`, `{"socket":"/tmp/s","session":"$1","pane":"%1;kill","window":"@1","server_pid":456,"server_start":1700000000}`} {
		if _, err := decodeTarget(bad); err == nil {
			t.Fatal("accepted invalid target", bad)
		}
	}
	if _, err := parsePanes("malformed"); err == nil {
		t.Fatal("accepted malformed row")
	}
}

func gitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", dir}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	b, e := c.CombinedOutput()
	if e != nil {
		t.Fatalf("git %v: %s %v", args, b, e)
	}
	return strings.TrimSpace(string(b))
}

func TestProjectNamesAndWorktrees(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "원본 repo")
	os.Mkdir(repo, 0755)
	gitTest(t, repo, "init", "-b", "main")
	gitTest(t, repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "Initial")
	sub := filepath.Join(repo, "src")
	os.Mkdir(sub, 0755)
	wt := filepath.Join(root, "temporary-worktree")
	gitTest(t, repo, "worktree", "add", "-b", "fix/weather", wt)
	for _, dir := range []string{repo, sub, wt} {
		p := projectFor(dir)
		if p.Name != "원본 repo" {
			t.Fatalf("%s: %+v", dir, p)
		}
	}
	if p := projectFor(wt); p.Branch != "fix/weather" {
		t.Fatal(p)
	}
	gitTest(t, wt, "checkout", "--detach")
	if p := projectFor(wt); !strings.Contains(p.Branch, "temporary-worktree") {
		t.Fatal(p)
	}
	if p := projectFor(root); p.Name != filepath.Base(root) || p.Branch != "" {
		t.Fatal(p)
	}
	if p := projectFor("/"); p.Name != "/" {
		t.Fatal(p)
	}
}

func TestWorktreeWithSeparateGitDirectory(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "original")
	os.Mkdir(repo, 0755)
	gitTest(t, repo, "init", "-b", "main", "--separate-git-dir="+filepath.Join(root, "metadata"))
	gitTest(t, repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "Initial")
	wt := filepath.Join(root, "scratch")
	gitTest(t, repo, "worktree", "add", "-b", "feature", wt)
	// Without core.worktree, Git does not record the separate metadata directory's
	// original working-tree path. Its own canonical metadata name is the fallback.
	if p := projectFor(wt); p.Name != "metadata" {
		t.Fatal(p)
	}
	bare := filepath.Join(root, "canonical.git")
	gitTest(t, root, "clone", "--bare", repo, bare)
	bareWT := filepath.Join(root, "bare-scratch")
	gitTest(t, bare, "worktree", "add", bareWT, "main")
	if p := projectFor(bareWT); p.Name != "canonical.git" {
		t.Fatal(p)
	}
}

func TestForegroundProgramIdentification(t *testing.T) {
	processes := parseProcesses("100 1 100 101 ttys001 /bin/fish\n101 100 101 101 ttys001 /opt/homebrew/bin/node /opt/bin/claude\n102 100 102 101 ttys001 codex --background\n103 101 101 101 ttys001 /bin/worker\n")
	p := Pane{PID: 100, TTY: "/dev/ttys001", Command: "node"}
	if got := programFor(p, processes, 101); got != "Claude" {
		t.Fatal(got)
	}
	p.Command = "fish"
	if got := programFor(p, processes, 100); got != "fish" {
		t.Fatal("background AI mistaken for foreground", got)
	}
	if got := programFor(p, processes, 999); got != "fish" {
		t.Fatal(got)
	}
}

func TestProgramArgumentsAreNotExecutables(t *testing.T) {
	for _, command := range []string{"rg claude", "vim codex", "echo claude", "fish -c codex"} {
		p := Pane{PID: 100, TTY: "/dev/ttys001", Command: strings.Fields(command)[0]}
		processes := []Process{{PID: 100, PPID: 1, PGID: 100, TPGID: 100, TTY: p.TTY, Args: command}}
		if got := programFor(p, processes, 100); got != p.Command {
			t.Fatalf("%s identified as %s", command, got)
		}
	}
}

func TestFuzzyAndAlfredResults(t *testing.T) {
	fzf, err := exec.LookPath("fzf")
	if err != nil {
		t.Skip("fzf not installed")
	}
	panes := []Pane{
		{Target: Target{Socket: "/tmp/s", Session: "$1", Window: "@1", Pane: "%1", ServerPID: 456, ServerStart: 1700000000}, SessionName: "personal", WindowName: "config", Path: "/tmp/dotfiles", Program: "Codex", Project: Project{Name: "dotfiles", Root: "/tmp/dotfiles", Branch: "main"}},
		{Target: Target{Socket: "/tmp/s", Session: "$1", Window: "@2", Pane: "%2", ServerPID: 456, ServerStart: 1700000000}, SessionName: "work", WindowName: "api", Path: "/tmp/backend", Program: "Claude", Project: Project{Name: "backend", Root: "/tmp/backend", Branch: "fix/cache"}},
	}
	for q, want := range map[string]string{"dtf": "dotfiles", "cld": "backend", "bk cld": "backend"} {
		found, e := filterPanes(fzf, q, panes)
		if e != nil || len(found) == 0 || found[0].Project.Name != want {
			t.Fatalf("%s: %v %v", q, found, e)
		}
	}
	empty, e := filterPanes(fzf, "zzzzzz", panes)
	if e != nil || len(empty) != 0 {
		t.Fatal(empty, e)
	}
	rows := feedback(panes).Items
	if rows[0].Title != "[dotfiles]" || !strings.Contains(rows[0].Subtitle, "Codex") {
		t.Fatal(rows)
	}
	b, _ := json.Marshal(feedback(panes))
	if strings.Contains(string(b), `"uid"`) {
		t.Fatal("Alfred must preserve fuzzy order")
	}
}
