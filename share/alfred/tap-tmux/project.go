package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Project struct {
	Name, Root, Branch string
	Git                bool
}

func fallbackProject(dir string) Project {
	name := filepath.Base(dir)
	if dir == "" {
		name = "unknown"
	}
	return Project{Name: name, Root: dir}
}

// Find the closest repository boundary before sharing worktree metadata. A
// nested .git file/directory must win over an already-seen parent repository.
func worktreeBoundary(dir string) string {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return dir
	}
	for current := resolved; ; current = filepath.Dir(current) {
		if _, err := os.Stat(filepath.Join(current, ".git")); err == nil {
			return current
		}
		if head, err := os.Stat(filepath.Join(current, "HEAD")); err == nil && !head.IsDir() {
			if objects, err := os.Stat(filepath.Join(current, "objects")); err == nil && objects.IsDir() {
				return current
			}
		}
		if filepath.Dir(current) == current {
			return dir
		}
	}
}

// Each unique worktree is loaded once; results are assigned by input path, not
// completion order. A slow repository uses one of four slots, never all slots.
func collectProjects(ctx context.Context, paths []string, load func(string) Project) map[string]Project {
	groups := map[string][]string{}
	for _, dir := range paths {
		if ctx.Err() != nil {
			break
		}
		key := worktreeBoundary(dir)
		groups[key] = append(groups[key], dir)
	}
	result := map[string]Project{}
	var mu sync.Mutex
	var workers sync.WaitGroup
	jobs := make(chan string)
	for i := 0; i < 4; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for key := range jobs {
				if ctx.Err() != nil {
					continue
				}
				project := load(key)
				mu.Lock()
				for _, dir := range groups[key] {
					if project.Git {
						result[dir] = project
					} else {
						result[dir] = fallbackProject(dir)
					}
				}
				mu.Unlock()
			}
		}()
	}
	for key := range groups {
		if ctx.Err() != nil {
			break
		}
		select {
		case jobs <- key:
		case <-ctx.Done():
		}
	}
	close(jobs)
	workers.Wait()
	return result
}

func projectFor(dir string) Project { return newProjectLoader()(dir) }

// Canonical repository identity is shared by common Git directory. Branch and
// detached-HEAD metadata are intentionally loaded per worktree, not per repo.
func newProjectLoader() func(string) Project {
	type commonProject struct {
		once sync.Once
		root string
	}
	var commonRoots sync.Map
	return func(dir string) Project {
		p := fallbackProject(dir)
		if dir == "" {
			return p
		}
		out, e := runInput("/usr/bin/git", "", time.Second, "-C", dir, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
		if e != nil {
			return p
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) != 2 {
			return p
		}
		root, common := lines[0], lines[1]
		p.Git = true
		value, _ := commonRoots.LoadOrStore(common, &commonProject{})
		identity := value.(*commonProject)
		identity.once.Do(func() {
			identity.root = root
			if filepath.Base(common) == ".git" {
				identity.root = filepath.Dir(common)
				return
			}
			out, err := runInput("/usr/bin/git", "", time.Second, "-C", dir, "worktree", "list", "--porcelain", "-z")
			if err == nil {
				first := strings.SplitN(out, "\x00", 2)[0]
				if strings.HasPrefix(first, "worktree ") {
					identity.root = strings.TrimPrefix(first, "worktree ")
				}
			}
		})
		p.Root = identity.root
		p.Name = filepath.Base(p.Root)
		branch, e := runInput("/usr/bin/git", "", time.Second, "-C", dir, "symbolic-ref", "--quiet", "--short", "HEAD")
		if e == nil {
			p.Branch = strings.TrimSpace(branch)
		} else {
			hash, e := runInput("/usr/bin/git", "", time.Second, "-C", dir, "rev-parse", "--short", "HEAD")
			if e == nil {
				p.Branch = "detached " + strings.TrimSpace(hash) + " · " + filepath.Base(root)
			}
		}
		return p
	}
}
