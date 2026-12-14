package collect

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// gitTimeout caps background git work that outlives a request budget.
const gitTimeout = 3 * time.Second

// Git is tier 2: repo metadata. Results are cached per repo state;
// slow repos finish in the background and serve the next request.
type Git struct {
	mu    sync.Mutex
	cache map[string]*gitEntry
}

type gitEntry struct {
	done chan struct{}
	text string
}

// Name implements Collector.
func (*Git) Name() string { return "git" }

// Collect implements Collector.
func (g *Git) Collect(ctx context.Context, in Input) (string, error) {
	root, gitDir := findRepo(in.Cwd)
	if root == "" {
		return "", nil
	}
	key := root + "|" + mtime(filepath.Join(gitDir, "HEAD")) + "|" + mtime(filepath.Join(gitDir, "index"))
	g.mu.Lock()
	if g.cache == nil {
		g.cache = map[string]*gitEntry{}
	}
	e, ok := g.cache[key]
	if !ok {
		for k := range g.cache {
			if strings.HasPrefix(k, root+"|") {
				delete(g.cache, k)
			}
		}
		e = &gitEntry{done: make(chan struct{})}
		g.cache[key] = e
		go func() {
			defer close(e.done)
			e.text = gitInfo(root)
		}()
	}
	g.mu.Unlock()
	select {
	case <-e.done:
		return e.text, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func gitInfo(root string) string {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	var status, def, branches, remotes string
	var wg sync.WaitGroup
	run := func(dst *string, args ...string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			*dst = git(ctx, root, args...)
		}()
	}
	run(&status, "status", "--porcelain=v2", "--branch", "--untracked-files=normal")
	run(&def, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	run(&branches, "for-each-ref", "--sort=-committerdate", "--count=6", "--format=%(refname:short)", "refs/heads")
	run(&remotes, "remote")
	wg.Wait()

	var b strings.Builder
	fmt.Fprintf(&b, "root: %s\n", root)
	s := parseStatus(status)
	if s.branch != "" {
		fmt.Fprintf(&b, "branch: %s", s.branch)
		if s.upstream != "" {
			fmt.Fprintf(&b, " (upstream %s, %s)", s.upstream, s.ab)
		}
		b.WriteString("\n")
	}
	if def != "" {
		fmt.Fprintf(&b, "default branch: %s\n", strings.TrimPrefix(def, "origin/"))
	}
	if remotes != "" {
		fmt.Fprintf(&b, "remotes: %s\n", strings.Join(strings.Fields(remotes), ", "))
	}
	fmt.Fprintf(&b, "status: %d staged, %d modified, %d untracked, %d conflicted\n",
		s.staged, s.modified, s.untracked, s.conflicted)
	if branches != "" {
		fmt.Fprintf(&b, "recent branches: %s\n", strings.Join(strings.Fields(branches), ", "))
	}
	return b.String()
}

type gitStatus struct {
	branch, upstream, ab                    string
	staged, modified, untracked, conflicted int
}

func parseStatus(out string) gitStatus {
	var s gitStatus
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "# branch.head "):
			s.branch = strings.TrimPrefix(l, "# branch.head ")
		case strings.HasPrefix(l, "# branch.upstream "):
			s.upstream = strings.TrimPrefix(l, "# branch.upstream ")
		case strings.HasPrefix(l, "# branch.ab "):
			f := strings.Fields(strings.TrimPrefix(l, "# branch.ab "))
			if len(f) == 2 {
				s.ab = "ahead " + strings.TrimPrefix(f[0], "+") + ", behind " + strings.TrimPrefix(f[1], "-")
			}
		case strings.HasPrefix(l, "1 "), strings.HasPrefix(l, "2 "):
			if len(l) > 3 {
				if l[2] != '.' {
					s.staged++
				}
				if l[3] != '.' {
					s.modified++
				}
			}
		case strings.HasPrefix(l, "u "):
			s.conflicted++
		case strings.HasPrefix(l, "? "):
			s.untracked++
		}
	}
	return s
}

func git(ctx context.Context, dir string, args ...string) string {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "--no-optional-locks"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return ""
	}
	return strings.TrimSpace(out.String())
}

// findRepo walks up from dir to the nearest .git (dir or worktree file).
func findRepo(dir string) (root, gitDir string) {
	for d := dir; d != "" && d != "/"; d = filepath.Dir(d) {
		p := filepath.Join(d, ".git")
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if st.IsDir() {
			return d, p
		}
		b, err := os.ReadFile(p)
		if err == nil && strings.HasPrefix(string(b), "gitdir: ") {
			gd := strings.TrimSpace(strings.TrimPrefix(string(b), "gitdir: "))
			if !filepath.IsAbs(gd) {
				gd = filepath.Join(d, gd)
			}
			return d, gd
		}
	}
	return "", ""
}

func mtime(p string) string {
	st, err := os.Stat(p)
	if err != nil {
		return ""
	}
	return fmt.Sprint(st.ModTime().UnixNano())
}
