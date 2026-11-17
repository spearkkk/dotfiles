package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func runInput(name, input string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.Stdin = strings.NewReader(input)
	// User fzf options and shell startup settings must not affect the protocol.
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "FZF_DEFAULT_OPTS=") && !strings.HasPrefix(v, "FZF_DEFAULT_OPTS_FILE=") {
			c.Env = append(c.Env, v)
		}
	}
	var stderr bytes.Buffer
	c.Stderr = &stderr
	b, err := c.Output()
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s timed out", filepath.Base(name))
	}
	if err != nil {
		return string(b), fmt.Errorf("%s: %w: %s", filepath.Base(name), err, strings.TrimSpace(stderr.String()))
	}
	return string(b), nil
}

func tool(name string) (string, error) {
	key := "TAP_TMUX_" + strings.ToUpper(name)
	if path := os.Getenv(key); path != "" {
		if p, e := exec.LookPath(path); e == nil {
			return p, nil
		}
		return "", fmt.Errorf("%s is not executable", key)
	}
	for _, prefix := range []string{"/opt/homebrew/bin", "/usr/local/bin"} {
		p := filepath.Join(prefix, name)
		if _, e := os.Stat(p); e == nil {
			if resolved, e := exec.LookPath(p); e == nil {
				return resolved, nil
			}
		}
	}
	if p, e := exec.LookPath(name); e == nil {
		return p, nil
	}
	return "", fmt.Errorf("%s is required; install it with Homebrew", name)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: tap-tmux search [query] | activate <target>")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "search":
		result, err := search(strings.Join(os.Args[2:], " "))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			result = Feedback{Items: []Item{{Title: "tap-tmux: 검색할 수 없습니다", Subtitle: err.Error(), Valid: false}}}
		}
		json.NewEncoder(os.Stdout).Encode(result)
	case "activate":
		var err error
		if len(os.Args) != 3 {
			err = fmt.Errorf("missing target")
		} else {
			err = activate(os.Args[2])
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			notifyError()
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "unknown command")
		os.Exit(2)
	}
}
