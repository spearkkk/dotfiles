package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMeaningfulTaskTitle(t *testing.T) {
	p := Pane{Path: "/tmp/project/src", Command: "node", Program: "Codex", Project: Project{Name: "project", Root: "/tmp/project"}}
	for raw, want := range map[string]string{
		"⠋ 날씨 fallback 개선":             "날씨 fallback 개선",
		"⠋ 날씨\nfallback\x1f개선":         "날씨 fallback 개선",
		"Action required | 로그인 테스트 수정": "로그인 테스트 수정",
		"✳ Claude Code | 캐시 개선":        "캐시 개선",
		"Working | Codex | 검색 순위 수정":   "검색 순위 수정",
		"  실제 작업명  ":                   "실제 작업명",
		"fix codex startup":            "fix codex startup",
		"Codex":                        "", "Claude Code": "", "Thinking": "", "Working": "",
		"⠋ Codex": "", "Action required | /tmp/project/src": "",
		"/tmp/project/src": "", "project": "", "src": "",
		"Codex: /tmp/project/src": "", "...": "",
	} {
		p.Title = raw
		if got := taskTitle(p); got != want {
			t.Fatalf("%q: got %q want %q", raw, got, want)
		}
	}
}

func TestTaskTitleDisplayAndSearch(t *testing.T) {
	fzf, err := exec.LookPath("fzf")
	if err != nil {
		t.Skip("fzf not installed")
	}
	p := Pane{Title: "⠋ 날씨 fallback 개선", Path: "/tmp/worktrees/weather", Program: "Codex", SessionName: "personal", WindowName: "config", Project: Project{Name: "dotfiles", Root: "/tmp/dotfiles"}}
	item := feedback([]Pane{p}).Items[0]
	if item.Title != "[weather] 날씨 fallback 개선" || !strings.HasPrefix(item.Subtitle, "Codex [") || !strings.Contains(item.Subtitle, "pane") || strings.Contains(item.Subtitle, "/tmp/worktrees") || strings.Contains(item.Subtitle, "날씨 fallback 개선") || strings.Contains(item.Subtitle, " · ") {
		t.Fatal(item)
	}
	found, err := filterPanes(fzf, "날씨 flbk", []Pane{p})
	if err != nil || len(found) != 1 {
		t.Fatal(found, err)
	}
	p.Title = "Codex"
	if got := feedback([]Pane{p}).Items[0]; got.Title != "[weather]" || strings.Contains(got.Subtitle, "/tmp/") {
		t.Fatal("generic title must fall back to project without repetition", got)
	}
	p.Title = strings.Repeat("긴", 100) + "찾을수있는끝부분"
	if len([]rune(taskTitle(p))) < 100 {
		t.Fatal("search title must not be truncated")
	}
	if !strings.Contains(feedback([]Pane{p}).Items[0].Title, "…") {
		t.Fatal("display title must be bounded")
	}
	found, err = filterPanes(fzf, "찾을수있는끝부분", []Pane{p})
	if err != nil || len(found) != 1 {
		t.Fatal(found, err)
	}
}

func TestWorkingDirectoryLeaf(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for path, want := range map[string]string{home: filepath.Base(home), filepath.Join(home, "worktrees/feature/src"): "src", home + "-other/project": "project", "/": "/"} {
		if got := workingDirectoryLeaf(Pane{Path: path}); got != want {
			t.Fatalf("%q: got %q want %q", path, got, want)
		}
	}
}

func TestLivePaneTitleSnapshot(t *testing.T) {
	if os.Getenv("TAP_TMUX_LIVE_TEST") != "1" {
		t.Skip("set TAP_TMUX_LIVE_TEST=1")
	}
	tmux, err := tool("tmux")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("/private/tmp", "tap-title-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	socket := filepath.Join(root, "socket")
	call := func(args ...string) string {
		t.Helper()
		out, e := runInput(tmux, "", 2*time.Second, append([]string{"-f", "/dev/null", "-S", socket}, args...)...)
		if e != nil {
			t.Fatal(e)
		}
		return out
	}
	call("new-session", "-d", "-s", "test", "/bin/sleep", "60")
	t.Cleanup(func() { runInput(tmux, "", time.Second, "-S", socket, "kill-server") })
	call("select-pane", "-t", "test", "-T", "⠋ 날씨 fallback 개선")
	panes, err := parsePanes(call("list-panes", "-a", "-F", paneFormat))
	if err != nil || len(panes) != 1 {
		t.Fatal(panes, err)
	}
	if got := taskTitle(panes[0]); got != "날씨 fallback 개선" {
		t.Fatalf("title not safely collected: raw=%q cleaned=%q", panes[0].Title, got)
	}
}
