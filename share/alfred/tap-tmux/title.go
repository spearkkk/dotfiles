package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var titleANSI = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
var titleHostname, _ = os.Hostname()

// Titles are app-provided hints, not inferred summaries or conversation reads.
// Keep the full cleaned title for matching, and truncate only its display copy.
func taskTitle(p Pane) string {
	title := titleANSI.ReplaceAllString(p.Title, "")
	title = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, title)), " ")
	prefixes := []string{"Action required | ", "Working | ", "Thinking | ", "Waiting | ", "Idle | ", "Completed | ", "Codex | ", "Codex: ", "Claude | ", "Claude: ", "Claude Code | ", "Claude Code: "}
	if p.Program != "" {
		prefixes = append(prefixes, p.Program+": ")
	}
	if p.Command != "" {
		prefixes = append(prefixes, p.Command+": ")
	}
	for {
		previous := title
		title = strings.TrimLeftFunc(title, func(r rune) bool {
			return unicode.IsSpace(r) || (r >= 0x2800 && r <= 0x28ff) || strings.ContainsRune("✻✽✶✳✢✦●◉✓✔⏳", r)
		})
		for _, prefix := range prefixes {
			if len(title) >= len(prefix) && strings.EqualFold(title[:len(prefix)], prefix) {
				title = strings.TrimSpace(title[len(prefix):])
				break
			}
		}
		if title == previous {
			break
		}
	}
	redundant := []string{"", "...", "…", ".", "Codex", "Claude", "Claude Code", "Ghostty", "fish", "zsh", "bash", "sh", "node", "nvim", "neovim", "Working", "Thinking", "Waiting", "Ready", "Idle", "Completed", "Action required", "작업 중", "대기 중", "완료", p.Program, p.Command, p.Project.Name, filepath.Base(p.Path), titleHostname, strings.TrimSuffix(titleHostname, ".local")}
	for _, path := range []string{p.Path, p.Project.Root} {
		if path == "" {
			continue
		}
		redundant = append(redundant, filepath.Clean(path))
		if home, err := os.UserHomeDir(); err == nil {
			if path == home {
				redundant = append(redundant, "~")
			} else if strings.HasPrefix(path, home+"/") {
				redundant = append(redundant, "~"+strings.TrimPrefix(path, home))
			}
		}
	}
	for _, value := range redundant {
		if strings.EqualFold(title, value) {
			return ""
		}
	}
	return title
}

func displayTaskTitle(title string) string {
	runes := []rune(title)
	if len(runes) > 64 {
		return string(runes[:64]) + "…"
	}
	return title
}

func workingDirectoryLeaf(p Pane) string {
	path := p.Path
	if path == "" {
		path = p.Project.Root
	}
	if path != "" {
		return filepath.Base(filepath.Clean(path))
	}
	if p.Project.Name != "" {
		return p.Project.Name
	}
	return "unknown"
}
