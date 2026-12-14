package collect

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var commonTools = []string{
	"git", "gh", "glab", "docker", "podman", "kubectl", "helm", "k9s", "terraform",
	"aws", "gcloud", "az", "jq", "yq", "rg", "fd", "fzf", "bat", "eza", "exa",
	"curl", "wget", "httpie", "http", "ssh", "rsync", "tar", "zip", "unzip",
	"make", "just", "go", "cargo", "rustc", "node", "npm", "pnpm", "yarn", "bun",
	"deno", "python3", "pip", "uv", "poetry", "ruby", "java", "mvn", "gradle",
	"dotnet", "brew", "apt", "dnf", "pacman", "systemctl", "launchctl",
	"tmux", "nvim", "vim", "psql", "mysql", "sqlite3", "redis-cli", "ffmpeg",
	"convert", "sed", "awk", "gsed", "gawk", "xargs", "parallel", "watch",
}

// Env is tier 0: OS, shell, terminal, cwd, installed tools.
type Env struct {
	mu    sync.Mutex
	cache map[string]string // PATH → tools line
}

// Name implements Collector.
func (*Env) Name() string { return "environment" }

// Collect implements Collector.
func (e *Env) Collect(_ context.Context, in Input) (string, error) {
	return fmt.Sprintf("os: %s, shell: %s, term: %s\ncwd: %s\ntools: %s\n",
		in.OS, in.Shell, in.Term, in.Cwd, e.tools(in.Path)), nil
}

func (e *Env) tools(path string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if v, ok := e.cache[path]; ok {
		return v
	}
	dirs := filepath.SplitList(path)
	var found []string
	for _, t := range commonTools {
		for _, d := range dirs {
			if st, err := os.Stat(filepath.Join(d, t)); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				found = append(found, t)
				break
			}
		}
	}
	v := strings.Join(found, ", ")
	if e.cache == nil {
		e.cache = map[string]string{}
	}
	e.cache[path] = v
	return v
}
