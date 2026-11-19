package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Target struct {
	Socket      string `json:"socket"`
	Session     string `json:"session"`
	Window      string `json:"window"`
	Pane        string `json:"pane"`
	ServerPID   int    `json:"server_pid"`
	ServerStart int64  `json:"server_start"`
}
type Pane struct {
	Target
	SessionName, WindowName, Command, Path, TTY, Program string
	WindowIndex, PaneIndex, PID                          int
	Project                                              Project
	Dead                                                 bool
	Title, Activity                                      string
}
type Item struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Arg      string `json:"arg,omitempty"`
	Valid    bool   `json:"valid"`
	Icon     *Icon  `json:"icon,omitempty"`
}
type Icon struct {
	Path string `json:"path"`
}
type Feedback struct {
	Items []Item `json:"items"`
}

var idPattern = regexp.MustCompile(`^[0-9]+$`)

func decodeTarget(raw string) (Target, error) {
	var t Target
	if e := json.Unmarshal([]byte(raw), &t); e != nil {
		return t, e
	}
	if !filepath.IsAbs(t.Socket) || strings.ContainsAny(t.Socket, "\x00\n") {
		return t, fmt.Errorf("invalid tmux socket")
	}
	if t.ServerPID <= 0 || t.ServerStart <= 0 {
		return t, fmt.Errorf("검색 결과의 서버 정보가 없습니다. tmx로 다시 검색하세요")
	}
	for _, id := range []struct{ s, prefix string }{{t.Session, "$"}, {t.Window, "@"}, {t.Pane, "%"}} {
		if !strings.HasPrefix(id.s, id.prefix) || !idPattern.MatchString(strings.TrimPrefix(id.s, id.prefix)) {
			return t, fmt.Errorf("invalid tmux target")
		}
	}
	return t, nil
}

func parsePanes(raw string) ([]Pane, error) {
	panes := []Pane{}
	for _, row := range strings.Split(strings.TrimSuffix(raw, "\n"), "\n") {
		if row == "" {
			continue
		}
		f := strings.Split(row, "\x1f")
		if len(f) != 17 {
			return nil, fmt.Errorf("unexpected tmux pane format")
		}
		wi, e1 := strconv.Atoi(f[4])
		pi, e2 := strconv.Atoi(f[7])
		pid, e3 := strconv.Atoi(f[10])
		// tmux clears pane_pid after exit while retaining the pane and its output.
		if f[14] == "1" && f[10] == "" {
			pid = 0
			e3 = nil
		}
		if e1 != nil || e2 != nil || e3 != nil {
			return nil, fmt.Errorf("invalid pane indices")
		}
		serverPID, e4 := strconv.Atoi(f[12])
		serverStart, e5 := strconv.ParseInt(f[13], 10, 64)
		if e4 != nil || e5 != nil {
			return nil, fmt.Errorf("invalid tmux server identity")
		}
		if f[14] != "0" && f[14] != "1" {
			return nil, fmt.Errorf("invalid tmux pane state")
		}
		t := Target{Socket: f[0], Session: f[1], Window: f[3], Pane: f[6], ServerPID: serverPID, ServerStart: serverStart}
		b, _ := json.Marshal(t)
		if _, e := decodeTarget(string(b)); e != nil {
			return nil, e
		}
		panes = append(panes, Pane{Target: t, SessionName: f[2], WindowName: f[5], WindowIndex: wi, PaneIndex: pi, Command: f[8], Path: f[9], PID: pid, TTY: f[11], Dead: f[14] == "1", Title: f[15], Activity: f[16]})
	}
	sort.SliceStable(panes, func(i, j int) bool {
		a, b := panes[i], panes[j]
		if a.SessionName != b.SessionName {
			return a.SessionName < b.SessionName
		}
		if a.WindowIndex != b.WindowIndex {
			return a.WindowIndex < b.WindowIndex
		}
		return a.PaneIndex < b.PaneIndex
	})
	return panes, nil
}

const paneFormat = "#{socket_path}\x1f#{session_id}\x1f#{session_name}\x1f#{window_id}\x1f#{window_index}\x1f#{window_name}\x1f#{pane_id}\x1f#{pane_index}\x1f#{pane_current_command}\x1f#{?pane_current_path,#{pane_current_path},#{pane_start_path}}\x1f#{pane_pid}\x1f#{pane_tty}\x1f#{pid}\x1f#{start_time}\x1f#{pane_dead}\x1f#{s/[\x01-\x1f\x7f]/ /:pane_title}\x1f#{@activity}"

func search(query string) (Feedback, error) {
	tmux, e := tool("tmux")
	if e != nil {
		return Feedback{}, e
	}
	fzf, e := tool("fzf")
	if e != nil {
		return Feedback{}, e
	}
	raw, e := runInput(tmux, "", 2*time.Second, "list-panes", "-a", "-F", paneFormat)
	if e != nil {
		return Feedback{}, fmt.Errorf("tmux 서버에 연결할 수 없습니다: %w", e)
	}
	panes, e := parsePanes(raw)
	if e != nil {
		return Feedback{}, e
	}
	// This snapshot is transient. Neither process arguments nor pane contents are persisted.
	ps, _ := runInput("/bin/ps", "", 2*time.Second, "-axo", "pid=,ppid=,pgid=,tpgid=,tty=,args=")
	processes := parseProcesses(ps)
	paths := make([]string, len(panes))
	for i, pane := range panes {
		paths[i] = pane.Path
	}
	projects := collectProjects(commandContext, paths, newProjectLoader())
	if err := commandContext.Err(); err != nil {
		return Feedback{}, err
	}
	for i := range panes {
		p := &panes[i]
		p.Project = projects[p.Path]
		if p.Dead {
			p.Program = p.Command
			continue
		}
		foreground := 0
		for _, proc := range processes {
			if proc.TTY == p.TTY && proc.TPGID > 0 {
				foreground = proc.TPGID
				break
			}
		}
		p.Program = programFor(*p, processes, foreground)
	}
	panes, e = filterPanes(fzf, query, panes)
	if e != nil {
		return Feedback{}, e
	}
	return feedback(panes), nil
}

func feedback(panes []Pane) Feedback {
	f := Feedback{Items: []Item{}}
	ordered := append([]Pane(nil), panes...)
	// Stable partition keeps fuzzy rank within live and retained-dead groups.
	sort.SliceStable(ordered, func(i, j int) bool { return !ordered[i].Dead && ordered[j].Dead })
	for _, p := range ordered {
		arg, _ := json.Marshal(p.Target)
		title := "[" + workingDirectoryLeaf(p) + "]"
		details := []string{}
		if task := taskTitle(p); task != "" {
			title += " " + displayTaskTitle(task)
		}
		if p.Program != "" {
			details = append(details, p.Program)
		}
		if label := activityLabel(p.Activity); label != "" {
			details = append(details, "["+label+"]")
		}
		if p.Project.Branch != "" {
			details = append(details, "["+p.Project.Branch+"]")
		}
		details = append(details, fmt.Sprintf("[%s / %s:%d / pane %d]", p.SessionName, p.WindowName, p.WindowIndex, p.PaneIndex))
		if p.Dead {
			details = append(details, "[종료됨]")
		}
		f.Items = append(f.Items, Item{Title: title, Subtitle: strings.Join(details, " "), Arg: string(arg), Valid: true, Icon: programIcon(p.Program)})
	}
	return f
}

// Only states worth acting on are shown; working or unknown values stay silent.
func activityLabel(activity string) string {
	switch activity {
	case "waiting":
		return "입력 대기"
	case "completed":
		return "완료"
	}
	return ""
}

func programIcon(program string) *Icon {
	switch strings.ToLower(program) {
	case "codex":
		return &Icon{Path: "icons/codex.png"}
	case "claude", "claude-code":
		return &Icon{Path: "icons/claude.png"}
	case "nvim", "neovim":
		return &Icon{Path: "icons/neovim.png"}
	default:
		return &Icon{Path: "icon.png"}
	}
}

func filterPanes(fzf, query string, panes []Pane) ([]Pane, error) {
	if strings.TrimSpace(query) == "" {
		return panes, nil
	}
	var input strings.Builder
	for i, p := range panes {
		hay := strings.Join([]string{p.Project.Name, p.Project.Root, p.Project.Branch, p.Path, p.SessionName, p.WindowName, p.Command, p.Program, taskTitle(p)}, " ")
		hay = strings.NewReplacer("\n", " ", "\r", " ", "\t", " ", "\x00", " ").Replace(hay)
		fmt.Fprintf(&input, "%d\t%s \x00", i, hay)
	}
	out, e := runInput(fzf, input.String(), 2*time.Second, "--read0", "--print0", "--delimiter=\t", "--nth=2..", "--extended", "--exact", "--tiebreak=index", "--filter="+fuzzyQuery(query))
	if e != nil {
		var exit *exec.ExitError
		if errors.As(e, &exit) && exit.ExitCode() == 1 {
			return []Pane{}, nil
		}
		return nil, e
	}
	result := []Pane{}
	for _, r := range strings.Split(out, "\x00") {
		if r == "" {
			continue
		}
		index, err := strconv.Atoi(strings.SplitN(r, "\t", 2)[0])
		if err != nil || index < 0 || index >= len(panes) {
			return nil, fmt.Errorf("invalid fuzzy result")
		}
		result = append(result, panes[index])
	}
	return result, nil
}

func fuzzyQuery(query string) string {
	terms := strings.Fields(query)
	// In fzf's exact mode, a leading quote switches a term back to fuzzy.
	// It also shields leading !/^/|. A trailing escaped space shields $ and
	// quotes from suffix operators; every candidate is padded with that space.
	// Unlike shell syntax, fzf has no general backslash escape for operators.
	for i, term := range terms {
		terms[i] = "'" + term + "\\ "
	}
	return strings.Join(terms, " ")
}

type Process struct {
	PID, PPID, PGID, TPGID int
	TTY, Args              string
}

func parseProcesses(raw string) []Process {
	out := []Process{}
	for _, row := range strings.Split(raw, "\n") {
		fields := strings.Fields(row)
		if len(fields) < 6 {
			continue
		}
		nums := []int{}
		for _, v := range fields[:4] {
			n, _ := strconv.Atoi(v)
			nums = append(nums, n)
		}
		tty := fields[4]
		if !strings.HasPrefix(tty, "/") {
			tty = "/dev/" + tty
		}
		out = append(out, Process{nums[0], nums[1], nums[2], nums[3], tty, strings.Join(fields[5:], " ")})
	}
	return out
}
func programFor(p Pane, processes []Process, foreground int) string {
	label := p.Command
	for _, proc := range processes {
		if proc.TTY != p.TTY || proc.PGID != foreground || foreground <= 0 {
			continue
		}
		// Only descendants of this pane's initial process may identify its foreground job.
		pid := proc.PID
		seen := map[int]bool{}
		for pid != p.PID && pid > 1 && !seen[pid] {
			seen[pid] = true
			parent := 0
			for _, candidate := range processes {
				if candidate.PID == pid {
					parent = candidate.PPID
					break
				}
			}
			pid = parent
		}
		if pid != p.PID {
			continue
		}
		fields := strings.Fields(proc.Args)
		// Executable plus initial wrapper path only; never infer a program from a prompt argument.
		for i, arg := range fields {
			if i > 1 {
				break
			}
			if i == 1 {
				runtime := filepath.Base(fields[0])
				if runtime != "node" && runtime != "bun" && runtime != "python3" && runtime != "python" {
					break
				}
				if !strings.Contains(arg, "/") {
					break
				}
			}
			name := filepath.Base(arg)
			if name == "codex" {
				return "Codex"
			}
			if name == "claude" || name == "claude-code" {
				return "Claude"
			}
		}
	}
	if label == "codex" {
		return "Codex"
	}
	if label == "claude" || label == "claude-code" {
		return "Claude"
	}
	return label
}
