package main

import (
	"io"
	"os"
	"os/exec"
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
		out, e := runInput(tmux, "", 3*time.Second, append([]string{"-f", "/dev/null", "-S", socket}, args...)...)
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
	// A valid guard must execute commands, and failures must reach the caller.
	if err := switchTarget(tmux, target, GhosttyState{TTY: "/dev/no-such-client"}); err == nil {
		t.Fatal("switch command failure was ignored")
	}
	client := exec.Command(tmux, "-S", socket, "-C", "attach-session", "-t", target.Session)
	stdin, err := client.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	client.Stdout = io.Discard
	client.Stderr = io.Discard
	if err = client.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdin.Close(); client.Process.Kill(); client.Wait() })
	name := ""
	for i := 0; i < 50; i++ {
		name = strings.TrimSpace(call("list-clients", "-F", "#{client_name}"))
		if name != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if name == "" {
		t.Fatal("test client did not attach")
	}
	if err := switchTarget(tmux, target, GhosttyState{TTY: name}); err != nil {
		t.Fatal("valid guarded switch failed", err)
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

func TestLiveTMUXRejectsResultsFromRestartedServer(t *testing.T) {
	if os.Getenv("TAP_TMUX_LIVE_TEST") != "1" {
		t.Skip("set TAP_TMUX_LIVE_TEST=1")
	}
	tmux, err := tool("tmux")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("/private/tmp", "tap-restart-")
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
	call("new-session", "-d", "-s", "old-project", "/bin/sleep", "60")
	t.Cleanup(func() { runInput(tmux, "", time.Second, "-S", socket, "kill-server") })
	old, e := parsePanes(call("list-panes", "-a", "-F", paneFormat))
	if e != nil || len(old) != 1 {
		t.Fatal(old, e)
	}
	call("kill-server")
	for i := 0; i < 50; i++ {
		_, err = runInput(tmux, "", time.Second, "-f", "/dev/null", "-S", socket, "new-session", "-d", "-s", "unrelated-project", "/bin/sleep", "60")
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	current, e := parsePanes(call("list-panes", "-a", "-F", paneFormat))
	if e != nil || len(current) != 1 {
		t.Fatal(current, e)
	}
	if old[0].Session != current[0].Session || old[0].Window != current[0].Window || old[0].Pane != current[0].Pane {
		t.Fatal("fixture did not reproduce ID reuse")
	}
	if verifyTarget(tmux, old[0].Target) == nil {
		t.Fatal("accepted stale target after server restart")
	}
	if err := switchTarget(tmux, old[0].Target, GhosttyState{TTY: "/dev/no-such-client"}); err == nil || !strings.Contains(err.Error(), "재시작") {
		t.Fatal("in-command stale-server guard failed", err)
	}
	if e := verifyTarget(tmux, current[0].Target); e != nil {
		t.Fatal("fresh target rejected", e)
	}
	changedStart := current[0].Target
	changedStart.ServerStart++
	if verifyTarget(tmux, changedStart) == nil {
		t.Fatal("server start time mismatch accepted")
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
	if _, err = chooseExisting([]GhosttyState{front}, clients[1:], "$2"); err == nil || !strings.Contains(err.Error(), "터미널이 없습니다") {
		t.Fatal("must report no terminal rather than create one", err)
	}
	if _, err = chooseExisting(nil, clients, "$2"); err == nil {
		t.Fatal("must not launch Ghostty without existing terminals")
	}
}

func TestParseClients(t *testing.T) {
	clients, err := parseClients("/dev/ttys001\t$1\t123\t0\n/dev/ttys002\t$2\t456\t1\n")
	if err != nil || len(clients) != 2 || clients[1].Activity != 456 || clients[0].ReadOnly || !clients[1].ReadOnly {
		t.Fatal(clients, err)
	}
	if _, err := parseClients("/dev/ttys001\t$1\t123\tunknown"); err == nil {
		t.Fatal("unknown read-only state must not be treated as writable")
	}
	if clients, err := parseClients("\t$1\t123\t1\n"); err != nil || len(clients) != 0 {
		t.Fatal("nonterminal clients must be ignored", clients, err)
	}
}

func TestLiveTMUXReadOnlyFlags(t *testing.T) {
	if os.Getenv("TAP_TMUX_LIVE_TEST") != "1" {
		t.Skip("set TAP_TMUX_LIVE_TEST=1")
	}
	tmux, err := tool("tmux")
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("/private/tmp", "tap-readonly-")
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
	for _, readOnly := range []bool{true, false} {
		args := []string{"-S", socket, "-C", "attach-session", "-t", "test"}
		if readOnly {
			args = append(args, "-r")
		}
		client := exec.Command(tmux, args...)
		stdin, e := client.StdinPipe()
		if e != nil {
			t.Fatal(e)
		}
		client.Stdout = io.Discard
		client.Stderr = io.Discard
		if e = client.Start(); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { stdin.Close(); client.Process.Kill(); client.Wait() })
	}
	var clients []Client
	for i := 0; i < 50; i++ {
		// Control clients have no Ghostty TTY; use their client name to verify the
		// same session/activity/read-only fields without opening any GUI terminal.
		clients, err = parseClients(call("list-clients", "-F", "#{client_name}\t#{session_id}\t#{client_activity}\t#{client_readonly}"))
		if err != nil {
			t.Fatal(err)
		}
		if len(clients) == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(clients) != 2 || clients[0].ReadOnly == clients[1].ReadOnly {
		t.Fatal("read-only flag not detected", clients)
	}
	terminals := []GhosttyState{}
	for _, client := range clients {
		terminals = append(terminals, GhosttyState{TTY: client.TTY})
	}
	selected, err := chooseExisting(terminals, clients, clients[0].Session)
	if err != nil {
		t.Fatal(err)
	}
	for _, client := range clients {
		if client.TTY == selected.TTY && client.ReadOnly {
			t.Fatal("selected live read-only client")
		}
	}
}

func TestWritableClientTakesPriority(t *testing.T) {
	front := GhosttyState{"front", "t1", "/dev/ttys001"}
	back := GhosttyState{"back", "t2", "/dev/ttys002"}
	clients := []Client{{TTY: front.TTY, Session: "$1", Activity: 999, ReadOnly: true}, {TTY: back.TTY, Session: "$2", Activity: 100}}
	got, err := chooseExisting([]GhosttyState{front, back}, clients, "$1")
	if err != nil || got != back {
		t.Fatal("read-only target-session client preferred over writable client", got, err)
	}
	got, err = chooseExisting([]GhosttyState{front, back}, clients, "$3")
	if err != nil || got != back {
		t.Fatal("read-only front client preferred over writable client", got, err)
	}
	if _, err = chooseExisting([]GhosttyState{front}, clients, "$1"); err == nil || !strings.Contains(err.Error(), "읽기 전용") {
		t.Fatal("must explain when all eligible clients are read-only", err)
	}
	if _, err = chooseExisting(nil, clients, "$1"); err == nil || strings.Contains(err.Error(), "읽기 전용") {
		t.Fatal("unrelated read-only clients must not affect missing Ghostty message", err)
	}
}
