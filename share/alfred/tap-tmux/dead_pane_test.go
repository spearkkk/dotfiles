package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDeadPanesFollowLiveMatches(t *testing.T) {
	panes := []Pane{
		{Dead: true, Project: Project{Name: "best-dead"}, Program: "Codex"},
		{Project: Project{Name: "live-first"}, Program: "fish"},
		{Dead: true, Project: Project{Name: "other-dead"}},
		{Project: Project{Name: "live-second"}, Program: "Claude"},
	}
	rows := feedback(panes).Items
	for i, name := range []string{"live-first", "live-second", "best-dead", "other-dead"} {
		if rows[i].Title != "["+name+"]" {
			t.Fatalf("unexpected order: %+v", rows)
		}
		if strings.Contains(rows[i].Subtitle, "종료됨") != (i >= 2) {
			t.Fatal("wrong dead status", rows[i])
		}
		if !rows[i].Valid {
			t.Fatal("retained output must remain selectable", rows[i])
		}
	}
	if panes[0].Project.Name != "best-dead" {
		t.Fatal("feedback mutated fuzzy rank input")
	}
}

func TestLiveRetainedDeadPane(t *testing.T) {
	if os.Getenv("TAP_TMUX_LIVE_TEST") != "1" {
		t.Skip("set TAP_TMUX_LIVE_TEST=1")
	}
	tmux, err := tool("tmux")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("/private/tmp", "tap-dead-")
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
	call("new-session", "-d", "-s", "test", "-c", root, "/bin/sleep", "60")
	t.Cleanup(func() { runInput(tmux, "", time.Second, "-S", socket, "kill-server") })
	call("set-window-option", "-g", "remain-on-exit", "on")
	call("new-window", "-d", "-t", "test", "-n", "ended", "-c", root, "/bin/sh", "-c", "exit 7")
	var panes []Pane
	for i := 0; i < 50; i++ {
		raw := call("list-panes", "-a", "-F", paneFormat)
		panes, err = parsePanes(raw)
		if err != nil {
			t.Fatal(err)
		}
		if len(panes) == 2 && (panes[0].Dead || panes[1].Dead) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(panes) != 2 {
		t.Fatal("missing retained pane")
	}
	dead := 0
	for _, pane := range panes {
		if pane.Dead {
			dead++
			if pane.Path != root {
				t.Fatal("dead pane lost its starting directory", pane.Path)
			}
		}
	}
	if dead != 1 {
		t.Fatalf("expected one dead pane: %+v", panes)
	}
	rows := feedback(panes).Items
	if strings.Contains(rows[0].Subtitle, "종료됨") || !strings.Contains(rows[1].Subtitle, "종료됨") {
		t.Fatal(rows)
	}
}
