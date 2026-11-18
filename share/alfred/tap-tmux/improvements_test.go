package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestCommandDeadlineAndInheritedPipes(t *testing.T) {
	start := time.Now()
	_, err := runInput("/bin/sh", "", 100*time.Millisecond, "-c", "sleep 3 & wait")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline cause lost: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("child held pipe for %s", elapsed)
	}
	start = time.Now()
	_, err = runInput("/bin/sh", "", time.Second, "-c", "sleep 3 & exit 0")
	if err == nil {
		t.Fatal("inherited pipe should be bounded, not silently accepted")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("pipe wait was %s", elapsed)
	}
}

func TestDeadlineTerminatesChildProcess(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "child.pid")
	_, err := runInput("/bin/sh", "", 200*time.Millisecond, "-c", "sleep 20 & echo $! > "+shellQuote(pidfile)+"; wait")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(pidfile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Kill(pid, syscall.SIGKILL)
	deadline := time.Now().Add(time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatal("child survived command deadline")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFuzzyCombinesTermsAndTreatsOperatorsLiterally(t *testing.T) {
	fzf, err := exec.LookPath("fzf")
	if err != nil {
		t.Skip("fzf not installed")
	}
	panes := []Pane{{Project: Project{Name: "alpha"}, Program: "nxoxdxe"}, {Project: Project{Name: "axlxp!h!a"}, Program: "node"}}
	a, err := filterPanes(fzf, "alpha node", panes)
	if err != nil {
		t.Fatal(err)
	}
	b, err := filterPanes(fzf, "node alpha", panes)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("term order changed ranking")
	}
	for _, term := range []string{"!abc", "^abc", "abc$", "'abc", "abc'", "'", "|", "$", "a|b", `a\b`, `abc\`} {
		ps := []Pane{{Project: Project{Name: term}}, {Project: Project{Name: "abc"}}}
		got, err := filterPanes(fzf, term, ps)
		if err != nil || len(got) != 1 || got[0].Project.Name != term {
			t.Fatalf("literal %q: %v %v", term, got, err)
		}
	}
}

func TestDistinctDirectoriesShareWorktreeQueries(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	os.Mkdir(repo, 0755)
	gitTest(t, repo, "init", "-b", "main")
	paths := []string{}
	for i := 0; i < 100; i++ {
		dir := filepath.Join(repo, fmt.Sprint(i))
		os.Mkdir(dir, 0755)
		paths = append(paths, dir)
	}
	var calls atomic.Int32
	loader := func(dir string) Project { calls.Add(1); return projectFor(dir) }
	projects := collectProjects(context.Background(), paths, loader)
	if calls.Load() != 1 {
		t.Fatalf("same worktree queried %d times", calls.Load())
	}
	for _, dir := range paths {
		if projects[dir].Name != "repo" {
			t.Fatal(projects[dir])
		}
	}
	nested := filepath.Join(paths[0], "nested")
	os.Mkdir(nested, 0755)
	gitTest(t, nested, "init", "-b", "inner")
	projects = collectProjects(context.Background(), []string{paths[0], nested}, projectFor)
	if projects[nested].Name != "nested" || projects[nested].Branch != "inner" {
		t.Fatal("nested repository merged into parent", projects)
	}
}

func TestProjectWorkersBoundedAndCanceled(t *testing.T) {
	root := t.TempDir()
	paths := []string{}
	for i := 0; i < 12; i++ {
		p := filepath.Join(root, fmt.Sprint(i))
		os.MkdirAll(filepath.Join(p, ".git"), 0755)
		paths = append(paths, p)
	}
	var active, max atomic.Int32
	loader := func(dir string) Project {
		current := active.Add(1)
		defer active.Add(-1)
		for {
			old := max.Load()
			if current <= old || max.CompareAndSwap(old, current) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		return Project{Name: filepath.Base(dir)}
	}
	got := collectProjects(context.Background(), paths, loader)
	if max.Load() > 4 || max.Load() < 2 || len(got) != len(paths) {
		t.Fatalf("concurrency=%d results=%d", max.Load(), len(got))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var calls atomic.Int32
	collectProjects(ctx, paths, func(string) Project { calls.Add(1); return Project{} })
	if calls.Load() != 0 {
		t.Fatal("started work after cancellation")
	}
}

func TestCollectWorktreesSubmodulesAndFailureFallback(t *testing.T) {
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	repo := filepath.Join(root, "original")
	os.Mkdir(repo, 0755)
	gitTest(t, repo, "init", "-b", "main")
	gitTest(t, repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "Initial")
	wt := filepath.Join(root, "worktree")
	gitTest(t, repo, "worktree", "add", "-b", "feature", wt)
	module := filepath.Join(root, "module")
	os.Mkdir(module, 0755)
	gitTest(t, module, "init", "-b", "module-main")
	gitTest(t, module, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "Initial")
	submodule := filepath.Join(repo, "submodule")
	gitTest(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", module, "submodule")
	paths := []string{repo, wt, submodule, root}
	projects := collectProjects(context.Background(), paths, newProjectLoader())
	if projects[repo].Name != "original" || projects[repo].Branch != "main" || projects[wt].Name != "original" || projects[wt].Branch != "feature" {
		t.Fatal(projects)
	}
	if projects[submodule].Root == projects[repo].Root || projects[submodule].Branch != "module-main" {
		t.Fatal("submodule identity merged", projects)
	}
	if projects[root].Git || projects[root].Name != filepath.Base(root) {
		t.Fatal("non-Git fallback", projects[root])
	}
	sub := filepath.Join(repo, "src")
	os.Mkdir(sub, 0755)
	failed := collectProjects(context.Background(), []string{sub, wt}, func(dir string) Project {
		if dir == repo {
			return fallbackProject(dir)
		}
		return projectFor(dir)
	})
	if failed[sub].Name != "src" || failed[wt].Branch != "feature" {
		t.Fatal("failure affected other worktree or wrong cwd fallback", failed)
	}
}

func TestCommandCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var once sync.Once
	time.AfterFunc(100*time.Millisecond, func() { once.Do(cancel) })
	start := time.Now()
	_, err := runInputContext(ctx, "/bin/sh", "", 5*time.Second, "-c", "sleep 3 & wait")
	if !errors.Is(err, context.Canceled) || time.Since(start) > time.Second {
		t.Fatal(err, time.Since(start))
	}
}

func TestFuzzyFailureAfterPartialOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fzf")
	os.WriteFile(path, []byte("#!/bin/sh\nprintf '0\\tpartial\\0'\nexit 2\n"), 0700)
	_, err := filterPanes(path, "a", []Pane{{Project: Project{Name: "a"}}})
	if err == nil || !strings.Contains(err.Error(), "exit status 2") {
		t.Fatal("partial output hid execution failure", err)
	}
}
