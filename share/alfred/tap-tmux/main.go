package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var commandContext = context.Background()

func runInput(name, input string, timeout time.Duration, args ...string) (string, error) {
	return runInputContext(commandContext, name, input, timeout, args...)
}

func runInputContext(parent context.Context, name, input string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		err := syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
	c.WaitDelay = 200 * time.Millisecond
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
	// A child may outlive a normally exited parent while holding stdout/stderr.
	if c.Process != nil {
		_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s: %w", filepath.Base(name), ctx.Err())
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	commandContext = ctx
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
			notifyError(err)
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "unknown command")
		os.Exit(2)
	}
}
