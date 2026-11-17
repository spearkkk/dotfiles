package main

import (
	"path/filepath"
	"strings"
	"time"
)

type Project struct{ Name, Root, Branch string }

func projectFor(dir string) Project {
	p := Project{Name: filepath.Base(dir), Root: dir}
	if dir == "" {
		p.Name = "unknown"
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
	p.Root = root
	if filepath.Base(common) == ".git" {
		p.Root = filepath.Dir(common)
	} else {
		// Bare and --separate-git-dir repositories have no conventional .git parent.
		// Git lists the original worktree (or bare repository) first.
		out, err := runInput("/usr/bin/git", "", time.Second, "-C", dir, "worktree", "list", "--porcelain", "-z")
		if err == nil {
			first := strings.SplitN(out, "\x00", 2)[0]
			if strings.HasPrefix(first, "worktree ") {
				p.Root = strings.TrimPrefix(first, "worktree ")
			}
		}
	}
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
