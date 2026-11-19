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
	ReadOnly     bool
}

const clientFormat = "#{client_tty}\t#{session_id}\t#{client_activity}\t#{client_readonly}"

func parseClients(raw string) ([]Client, error) {
	clients := []Client{}
	for _, row := range strings.Split(strings.TrimSuffix(raw, "\n"), "\n") {
		if row == "" {
			continue
		}
		fields := strings.Split(row, "\t")
		if len(fields) != 4 {
			return nil, fmt.Errorf("invalid tmux client response")
		}
		// Control-mode clients without a terminal cannot belong to Ghostty.
		if fields[0] == "" {
			continue
		}
		activity, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil {
			return nil, err
		}
		if fields[3] != "0" && fields[3] != "1" {
			return nil, fmt.Errorf("invalid tmux client read-only state")
		}
		clients = append(clients, Client{TTY: fields[0], Session: fields[1], Activity: activity, ReadOnly: fields[3] == "1"})
	}
	return clients, nil
}

func chooseExisting(terminals []GhosttyState, clients []Client, session string) (GhosttyState, error) {
	var selected GhosttyState
	bestActivity := int64(-1)
	// Prefer a writable terminal already attached to the selected session.
	for _, terminal := range terminals {
		for _, client := range clients {
			if !client.ReadOnly && terminal.TTY == client.TTY && client.Session == session && client.Activity > bestActivity {
				selected, bestActivity = terminal, client.Activity
			}
		}
	}
	if bestActivity >= 0 {
		return selected, nil
	}
	// Inventory prioritizes the front window, then the selected tab's focused
	// terminal, its other splits, and finally hidden tabs. Reuse the first match.
	readOnlyAvailable := false
	for _, terminal := range terminals {
		for _, client := range clients {
			if terminal.TTY == client.TTY {
				if client.ReadOnly {
					readOnlyAvailable = true
					continue
				}
				return terminal, nil
			}
		}
	}
	if readOnlyAvailable {
		return GhosttyState{}, fmt.Errorf("기존 Ghostty tmux 터미널이 모두 읽기 전용입니다. 입력 가능한 기존 터미널이 필요합니다. 새 탭이나 창은 열지 않습니다")
	}
	return GhosttyState{}, fmt.Errorf("사용할 수 있는 Ghostty tmux 터미널이 없습니다. 새 탭이나 창은 열지 않습니다")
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
	out, e := runInput(tmux, "", 2*time.Second, "-S", t.Socket, "list-panes", "-s", "-t", t.Session, "-F", "#{pid}\t#{start_time}\t#{session_id}\t#{window_id}\t#{pane_id}")
	if e != nil {
		return fmt.Errorf("tmux 작업이 종료되었거나 서버에 연결할 수 없습니다: %w", e)
	}
	want := t.Session + "\t" + t.Window + "\t" + t.Pane
	for _, row := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.SplitN(row, "\t", 3)
		if len(fields) != 3 {
			return fmt.Errorf("invalid tmux verification response")
		}
		if fields[0] != strconv.Itoa(t.ServerPID) || fields[1] != strconv.FormatInt(t.ServerStart, 10) {
			return staleServerError()
		}
		if fields[2] == want {
			return nil
		}
	}
	return fmt.Errorf("선택한 pane이 더 이상 존재하지 않습니다. tmx로 다시 검색하세요")
}

func staleServerError() error {
	return fmt.Errorf("tmux 서버가 재시작되었습니다. tmx로 다시 검색하세요")
}

func switchTarget(tmux string, t Target, state GhosttyState) error {
	// Check inside the same server command that performs the switch. A restart
	// between verifyTarget and this call must not select reused IDs in a new server.
	condition := fmt.Sprintf("#{&&:#{==:#{pid},%d},#{==:#{start_time},%d}}", t.ServerPID, t.ServerStart)
	commands := []string{}
	for _, args := range [][]string{
		{"switch-client", "-c", state.TTY, "-t", t.Session},
		{"select-window", "-t", t.Session + ":" + t.Window},
		{"select-pane", "-t", t.Pane},
	} {
		quoted := make([]string, len(args))
		for i, arg := range args {
			quoted[i] = shellQuote(arg)
		}
		commands = append(commands, strings.Join(quoted, " "))
	}
	const marker = "tap-tmux:server-identity-changed"
	out, err := runInput(tmux, "", 2*time.Second, "-S", t.Socket, "if-shell", "-F", condition, strings.Join(commands, " ; "), "display-message -p "+shellQuote(marker))
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) == marker {
		return staleServerError()
	}
	return nil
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
	out, e := runInput(tmux, "", 2*time.Second, "-S", t.Socket, "list-clients", "-F", clientFormat)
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
	if e = switchTarget(tmux, t, state); e != nil {
		return e
	}
	_, e = ghostty("focus", state.Window, state.Terminal)
	return e
}

func notifyError(err error) {
	_, _ = runInput("/usr/bin/osascript", "", 3*time.Second, "-e", `on run argv
display notification (item 1 of argv) with title "tap-tmux"
end run`, err.Error())
}
