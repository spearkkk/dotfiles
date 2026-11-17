package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed ghostty.applescript
var ghosttyScript string

type GhosttyState struct {
	Window   string `json:"window"`
	Terminal string `json:"terminal"`
	TTY      string `json:"tty"`
}

func parseGhosttyState(raw string) (GhosttyState, error) {
	f := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	if len(f) != 3 || f[0] == "" || f[1] == "" || !strings.HasPrefix(f[2], "/dev/tty") || strings.ContainsAny(f[2], "\r\x00") {
		return GhosttyState{}, fmt.Errorf("invalid Ghostty terminal response")
	}
	return GhosttyState{f[0], f[1], f[2]}, nil
}
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
func ghostty(args ...string) (GhosttyState, error) {
	out, e := runInput("/usr/bin/osascript", ghosttyScript, 12*time.Second, append([]string{"-"}, args...)...)
	if e != nil {
		return GhosttyState{}, e
	}
	return parseGhosttyState(out)
}

func stateDir() (string, error) {
	dir := os.Getenv("alfred_workflow_cache")
	if dir == "" {
		cache, e := os.UserCacheDir()
		if e != nil {
			return "", e
		}
		dir = filepath.Join(cache, "tap-tmux")
	}
	return dir, os.MkdirAll(dir, 0700)
}

type Client struct {
	TTY, Session string
	Activity     int64
}

func parseClients(raw string) ([]Client, error) {
	clients := []Client{}
	for _, row := range strings.Split(strings.TrimSpace(raw), "\n") {
		if row == "" {
			continue
		}
		fields := strings.Split(row, "\t")
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid tmux client response")
		}
		activity, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil {
			return nil, err
		}
		clients = append(clients, Client{fields[0], fields[1], activity})
	}
	return clients, nil
}

func chooseExisting(terminals []GhosttyState, clients []Client, session string) (GhosttyState, error) {
	var selected GhosttyState
	bestActivity := int64(-1)
	// Prefer a terminal already attached to the selected session.
	for _, terminal := range terminals {
		for _, client := range clients {
			if terminal.TTY == client.TTY && client.Session == session && client.Activity > bestActivity {
				selected, bestActivity = terminal, client.Activity
			}
		}
	}
	if bestActivity >= 0 {
		return selected, nil
	}
	// Ghostty inventory puts its front window first. Reuse the first eligible terminal.
	for _, terminal := range terminals {
		for _, client := range clients {
			if terminal.TTY == client.TTY {
				return terminal, nil
			}
		}
	}
	return GhosttyState{}, fmt.Errorf("열려 있는 Ghostty 창에서 이 서버에 연결된 tmux 클라이언트를 찾을 수 없습니다. Ghostty에서 tmux에 연결한 뒤 다시 선택하세요")
}

func existingGhostty() ([]GhosttyState, error) {
	out, e := runInput("/usr/bin/osascript", ghosttyScript, 8*time.Second, "-", "list")
	if e != nil {
		return nil, fmt.Errorf("열려 있는 Ghostty 창을 확인할 수 없습니다: %w", e)
	}
	states := []GhosttyState{}
	for _, row := range strings.Split(strings.TrimSpace(out), "\n") {
		if row == "" {
			continue
		}
		fields := strings.Split(row, "\t")
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid Ghostty inventory")
		}
		state, err := parseGhosttyState(strings.Join(fields, "\n"))
		if err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	return states, nil
}

func verifyTarget(tmux string, t Target) error {
	out, e := runInput(tmux, "", 2*time.Second, "-S", t.Socket, "list-panes", "-s", "-t", t.Session, "-F", "#{session_id}\t#{window_id}\t#{pane_id}")
	if e != nil {
		return fmt.Errorf("tmux 작업이 종료되었거나 서버에 연결할 수 없습니다: %w", e)
	}
	want := t.Session + "\t" + t.Window + "\t" + t.Pane
	for _, row := range strings.Split(strings.TrimSpace(out), "\n") {
		if row == want {
			return nil
		}
	}
	return fmt.Errorf("선택한 pane이 더 이상 존재하지 않습니다. tmx로 다시 검색하세요")
}

func activate(raw string) error {
	t, e := decodeTarget(raw)
	if e != nil {
		return e
	}
	tmux, e := tool("tmux")
	if e != nil {
		return e
	}
	if e = verifyTarget(tmux, t); e != nil {
		return e
	}
	dir, e := stateDir()
	if e != nil {
		return e
	}
	lock, e := os.OpenFile(filepath.Join(dir, "activate.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	// Bound concurrent activations without leaving blocked Alfred jobs behind.
	deadline := time.Now().Add(15 * time.Second)
	for {
		e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if e == nil {
			break
		}
		if e != syscall.EWOULDBLOCK {
			return e
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("another tap-tmux activation is still running")
		}
		time.Sleep(50 * time.Millisecond)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	terminals, e := existingGhostty()
	if e != nil {
		return e
	}
	out, e := runInput(tmux, "", 2*time.Second, "-S", t.Socket, "list-clients", "-F", "#{client_tty}\t#{session_id}\t#{client_activity}")
	if e != nil {
		return e
	}
	clients, e := parseClients(out)
	if e != nil {
		return e
	}
	state, e := chooseExisting(terminals, clients, t.Session)
	if e != nil {
		return e
	}

	if e = verifyTarget(tmux, t); e != nil {
		return e
	}
	for _, args := range [][]string{
		{"switch-client", "-c", state.TTY, "-t", t.Session},
		{"select-window", "-t", t.Session + ":" + t.Window},
		{"select-pane", "-t", t.Pane},
	} {
		if _, e = runInput(tmux, "", 2*time.Second, append([]string{"-S", t.Socket}, args...)...); e != nil {
			return e
		}
	}
	_, e = ghostty("focus", state.Window, state.Terminal)
	return e
}

func notifyError() {
	_, _ = runInput("/usr/bin/osascript", "", 3*time.Second, "-e", `display notification "작업 이동에 실패했습니다. Alfred Workflow 디버거를 확인하세요." with title "tap-tmux"`)
}
