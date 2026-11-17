package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveTMUXTargetValidation(t *testing.T) {
	if os.Getenv("TAP_TMUX_LIVE_TEST") != "1" {
		t.Skip("set TAP_TMUX_LIVE_TEST=1 to run an isolated tmux server")
	}
	tmux, err := tool("tmux")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("/private/tmp", "tap-tmux-target-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	socket := filepath.Join(root, "it's a socket")
	call := func(args ...string) string {
		t.Helper()
		out, e := runInput(tmux, "", 3*time.Second, append([]string{"-S", socket}, args...)...)
		if e != nil {
			t.Fatal(e)
		}
		return strings.TrimSpace(out)
	}
	call("new-session", "-d", "-s", "test", "/bin/sleep", "60")
	t.Cleanup(func() { runInput(tmux, "", time.Second, "-S", socket, "kill-server") })
	raw := call("list-panes", "-a", "-F", paneFormat)
	panes, e := parsePanes(raw)
	if e != nil || len(panes) != 1 {
		t.Fatal(panes, e)
	}
	target := panes[0].Target
	if err := verifyTarget(tmux, target); err != nil {
		t.Fatal(err)
	}
	wrong := target
	wrong.Window = "@99999"
	if verifyTarget(tmux, wrong) == nil {
		t.Fatal("accepted moved/missing window")
	}
	call("kill-pane", "-t", target.Pane)
	if verifyTarget(tmux, target) == nil {
		t.Fatal("accepted closed pane")
	}
}

func TestShellQuote(t *testing.T) {
	got := shellQuote("/tmp/it's a repo")
	if got != "'/tmp/it'\"'\"'s a repo'" {
		t.Fatal(got)
	}
}
func TestGhosttyStateValidation(t *testing.T) {
	for _, raw := range []string{"window\nterminal\n/dev/ttys001\n", "window\nterminal\n/dev/ttys002"} {
		s, e := parseGhosttyState(raw)
		if e != nil || !strings.HasPrefix(s.TTY, "/dev/tty") {
			t.Fatal(s, e)
		}
	}
	for _, raw := range []string{"", "w\nt\n", "w\nt\nnot-a-tty", "w\nt\n/dev/tty1\nextra"} {
		if _, e := parseGhosttyState(raw); e == nil {
			t.Fatal("invalid state accepted", raw)
		}
	}
}

func TestChooseExistingGhosttyClient(t *testing.T) {
	front := GhosttyState{"front", "t1", "/dev/ttys001"}
	back := GhosttyState{"back", "t2", "/dev/ttys002"}
	clients := []Client{{TTY: front.TTY, Session: "$1", Activity: 200}, {TTY: back.TTY, Session: "$2", Activity: 100}}
	got, err := chooseExisting([]GhosttyState{front, back}, clients, "$2")
	if err != nil || got != back {
		t.Fatal("reuse window already on target session", got, err)
	}
	got, err = chooseExisting([]GhosttyState{front, back}, clients, "$3")
	if err != nil || got != front {
		t.Fatal("reuse front existing tmux terminal", got, err)
	}
	if _, err = chooseExisting([]GhosttyState{front}, clients[1:], "$2"); err == nil {
		t.Fatal("must fail rather than create a new window or overwrite a shell")
	}
	if _, err = chooseExisting(nil, clients, "$2"); err == nil {
		t.Fatal("must not launch Ghostty without existing terminals")
	}
}

func TestParseClients(t *testing.T) {
	clients, err := parseClients("/dev/ttys001\t$1\t123\n/dev/ttys002\t$2\t456\n")
	if err != nil || len(clients) != 2 || clients[1].Activity != 456 {
		t.Fatal(clients, err)
	}
}
