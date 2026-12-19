// Package risk classifies shell commands by how destructive they are.
//
// The classifier is deliberately conservative and rule based: it never
// lowers the risk the model reported, it only raises it.
package risk

import (
	"regexp"
	"strings"
)

// Level orders risk from harmless to destructive.
type Level int

// Risk levels.
const (
	None Level = iota
	Low
	High
)

func (l Level) String() string {
	switch l {
	case High:
		return "high"
	case Low:
		return "low"
	default:
		return "none"
	}
}

// Parse reads a model-reported level. Unknown values map to None.
func Parse(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "high":
		return High
	case "low", "medium":
		return Low
	default:
		return None
	}
}

// Verdict is the classifier's result.
type Verdict struct {
	Level  Level
	Reason string // empty when Level is None
}

// Assess combines the model's level with the classifier, keeping the higher.
func Assess(cmd, model string) Verdict {
	v := Classify(cmd)
	if m := Parse(model); m > v.Level {
		return Verdict{Level: m, Reason: "flagged by model"}
	}
	return v
}

// Classify inspects every simple command in a pipeline or list.
func Classify(cmd string) Verdict {
	if forkBomb.MatchString(cmd) {
		return Verdict{High, "fork bomb"}
	}
	if pipeToShell.MatchString(cmd) {
		return Verdict{High, "runs a downloaded script"}
	}
	best := Verdict{}
	for _, seg := range segments(cmd) {
		if v := classifySimple(seg); v.Level > best.Level {
			best = v
		}
	}
	if best.Level < Low && overwrites(cmd) {
		best = Verdict{Low, "overwrites a file"}
	}
	return best
}

var (
	forkBomb      = regexp.MustCompile(`:\s*\(\s*\)\s*\{.*:\s*\|\s*:`)
	pipeToShell   = regexp.MustCompile(`\b(curl|wget)\b[^|]*\|\s*(sudo\s+)?(ba|z|fi|da)?sh\b`)
	truncRedirect = regexp.MustCompile(`(^|[^>&0-9])>\s*([^>&|\s]+)`)
	sqlDrop       = regexp.MustCompile(`(?i)\b(drop\s+(table|database|schema)|truncate\s+table)\b`)
	sqlDeleteAll  = regexp.MustCompile(`(?i)\bdelete\s+from\s+\w+\s*;?\s*("|'|$)`)
)

// overwrites reports an unquoted "> file" redirect to a real file.
func overwrites(cmd string) bool {
	for _, m := range truncRedirect.FindAllStringSubmatch(stripQuoted(cmd), -1) {
		if !strings.HasPrefix(m[2], "/dev/") {
			return true
		}
	}
	return false
}

// stripQuoted blanks out quoted text so operators inside quotes are ignored.
func stripQuoted(cmd string) string {
	var b strings.Builder
	var quote rune
	for _, r := range cmd {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
			b.WriteRune(' ')
		case r == '\'' || r == '"':
			quote = r
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// segments splits on ; && || | and newlines, ignoring quoted text.
func segments(cmd string) [][]string {
	var out [][]string
	var cur []string
	var word strings.Builder
	inWord := false
	var quote rune
	flushWord := func() {
		if inWord {
			cur = append(cur, word.String())
			word.Reset()
			inWord = false
		}
	}
	flushSeg := func() {
		flushWord()
		if len(cur) > 0 {
			out = append(out, cur)
			cur = nil
		}
	}
	rs := []rune(cmd)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == '\\' && i+1 < len(rs):
			i++
			word.WriteRune(rs[i])
			inWord = true
		case r == ';' || r == '|' || r == '&' || r == '\n' || r == '(' || r == ')' || r == '`':
			flushSeg()
		case r == ' ' || r == '\t':
			flushWord()
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	flushSeg()
	return out
}

// wrappers precede the real command without changing what it does.
var wrappers = map[string]bool{
	"command": true, "builtin": true, "exec": true, "nohup": true, "time": true,
	"nice": true, "env": true, "xargs": true, "watch": true, "doas": true, "sudo": true,
}

func classifySimple(w []string) Verdict {
	elevated := false
	for len(w) > 0 {
		h := w[0]
		if h == "sudo" || h == "doas" {
			elevated = true
		}
		switch {
		case strings.Contains(h, "=") && !strings.HasPrefix(h, "-"):
			w = w[1:] // VAR=value
		case wrappers[h]:
			w = w[1:]
			for len(w) > 0 && strings.HasPrefix(w[0], "-") {
				w = w[1:] // wrapper flags, e.g. sudo -E, xargs -0
			}
		default:
			goto done
		}
	}
done:
	if len(w) == 0 {
		return Verdict{}
	}
	name := base(w[0])
	if strings.HasPrefix(name, "mkfs.") || strings.HasPrefix(name, "newfs_") {
		name = "mkfs"
	}
	v := classifyCmd(name, w[1:])
	if elevated && v.Level < Low {
		v = Verdict{Low, "runs as root"}
	} else if elevated && v.Level == Low {
		v = Verdict{High, v.Reason + " as root"}
	}
	return v
}

func base(s string) string {
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// flags reports whether any short flag cluster contains c, or a long flag equals one of long.
func hasFlag(args []string, short string, long ...string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if strings.HasPrefix(a, "--") {
			name, _, _ := strings.Cut(a, "=")
			for _, l := range long {
				if name == l {
					return true
				}
			}
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 && short != "" {
			for _, c := range short {
				if strings.ContainsRune(a[1:], c) {
					return true
				}
			}
		}
	}
	return false
}

func has(args []string, words ...string) bool {
	for _, a := range args {
		for _, w := range words {
			if a == w {
				return true
			}
		}
	}
	return false
}

// positional returns arguments that are not flags.
func positional(args []string) []string {
	var out []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			out = append(out, a)
		}
	}
	return out
}

func classifyCmd(name string, args []string) Verdict {
	switch name {
	case "rm", "rmdir", "unlink", "srm", "trash":
		if name == "rm" && hasFlag(args, "rR", "--recursive") {
			for _, p := range positional(args) {
				if p == "/" || p == "~" || p == "*" || p == "." || p == ".." || strings.HasPrefix(p, "/*") || p == "$HOME" {
					return Verdict{High, "recursively deletes a root, home or wildcard"}
				}
			}
			return Verdict{High, "recursively deletes files"}
		}
		if name == "rm" && hasFlag(args, "f", "--force") {
			return Verdict{High, "force-deletes files"}
		}
		return Verdict{Low, "deletes files"}
	case "shred", "wipefs", "mkfs", "fdisk", "sfdisk", "parted", "gdisk":
		return Verdict{High, "destroys disk data"}
	case "dd":
		for _, a := range args {
			if strings.HasPrefix(a, "of=") {
				return Verdict{High, "writes raw data to a device or file"}
			}
		}
		return Verdict{Low, "raw disk copy"}
	case "diskutil":
		if has(args, "eraseDisk", "eraseVolume", "zeroDisk", "secureErase", "partitionDisk", "reformat") {
			return Verdict{High, "erases a disk"}
		}
	case "chmod", "chown", "chgrp":
		if hasFlag(args, "R", "--recursive") {
			return Verdict{High, "recursively changes permissions"}
		}
		return Verdict{Low, "changes permissions"}
	case "mv", "cp":
		if hasFlag(args, "f", "--force") {
			return Verdict{Low, "may overwrite files"}
		}
	case "find":
		if has(args, "-delete") {
			return Verdict{High, "deletes matched files"}
		}
		for i, a := range args {
			if (a == "-exec" || a == "-execdir" || a == "-ok") && i+1 < len(args) {
				if v := classifyCmd(base(args[i+1]), args[i+2:]); v.Level > None {
					return v
				}
			}
		}
	case "truncate":
		return Verdict{High, "truncates files"}
	case "kill", "pkill", "killall":
		return Verdict{Low, "terminates processes"}
	case "shutdown", "reboot", "halt", "poweroff":
		return Verdict{High, "shuts down the machine"}
	case "crontab":
		if hasFlag(args, "r") {
			return Verdict{High, "removes the crontab"}
		}
	case "git":
		return classifyGit(args)
	case "gh":
		if len(args) >= 2 && args[1] == "delete" {
			return Verdict{High, "deletes a GitHub " + args[0]}
		}
		if len(args) >= 2 && (args[1] == "close" || args[1] == "merge") {
			return Verdict{Low, args[1] + "s a GitHub " + args[0]}
		}
	case "docker", "podman":
		return classifyDocker(args)
	case "kubectl", "oc":
		if has(args, "delete", "drain") {
			return Verdict{High, "deletes cluster resources"}
		}
		if has(args, "apply", "replace", "scale", "patch", "rollout", "cordon", "edit") {
			return Verdict{Low, "changes cluster state"}
		}
	case "helm":
		if has(args, "uninstall", "delete") {
			return Verdict{High, "uninstalls a release"}
		}
		if has(args, "install", "upgrade", "rollback") {
			return Verdict{Low, "changes cluster state"}
		}
	case "terraform", "tofu", "pulumi":
		if has(args, "destroy", "-destroy") {
			return Verdict{High, "destroys infrastructure"}
		}
		if has(args, "apply", "up", "import") {
			return Verdict{Low, "changes infrastructure"}
		}
	case "aws":
		for _, a := range args {
			if strings.HasPrefix(a, "delete") || strings.HasPrefix(a, "terminate") || a == "rb" ||
				(a == "rm" && hasFlag(args, "", "--recursive")) {
				return Verdict{High, "deletes cloud resources"}
			}
		}
		if has(args, "rm") {
			return Verdict{Low, "deletes cloud objects"}
		}
	case "gcloud", "az":
		if has(args, "delete") {
			return Verdict{High, "deletes cloud resources"}
		}
	case "psql", "mysql", "sqlite3", "mongosh", "redis-cli":
		joined := strings.Join(args, " ")
		if sqlDrop.MatchString(joined) || sqlDeleteAll.MatchString(joined) || has(args, "FLUSHALL", "FLUSHDB", "flushall", "flushdb") {
			return Verdict{High, "drops or wipes data"}
		}
	case "dropdb", "dropuser":
		return Verdict{High, "drops a database"}
	case "npm", "yarn", "pnpm", "cargo", "twine", "gem":
		if has(args, "publish", "unpublish", "yank", "upload", "push") {
			return Verdict{Low, "publishes a package"}
		}
	case "brew":
		if has(args, "uninstall", "remove", "rm") {
			return Verdict{Low, "uninstalls software"}
		}
	case "apt", "apt-get", "yum", "dnf", "pacman":
		if has(args, "remove", "purge", "autoremove", "-R", "-Rns") {
			return Verdict{Low, "uninstalls software"}
		}
	}
	return Verdict{}
}

func classifyGit(args []string) Verdict {
	// skip global options like -C dir, -c k=v
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if (args[0] == "-C" || args[0] == "-c") && len(args) > 1 {
			args = args[2:]
			continue
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return Verdict{}
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "push":
		if hasFlag(rest, "f", "--force", "--mirror", "--delete", "--prune") {
			return Verdict{High, "rewrites or deletes remote history"}
		}
		for _, a := range positional(rest) {
			if strings.HasPrefix(a, "+") || strings.HasPrefix(a, ":") {
				return Verdict{High, "rewrites or deletes remote history"}
			}
		}
		if hasFlag(rest, "", "--force-with-lease", "--force-if-includes") {
			return Verdict{Low, "force-pushes (with lease)"}
		}
		return Verdict{Low, "publishes commits"}
	case "reset":
		if hasFlag(rest, "", "--hard", "--merge", "--keep") {
			return Verdict{High, "discards local changes"}
		}
	case "clean":
		if hasFlag(rest, "f", "--force") && !hasFlag(rest, "n", "--dry-run") {
			return Verdict{High, "deletes untracked files"}
		}
	case "checkout", "restore":
		if has(rest, "--", ".") || hasFlag(rest, "f", "--force") || (sub == "restore" && !hasFlag(rest, "S", "--staged")) {
			return Verdict{High, "discards working tree changes"}
		}
	case "branch":
		if hasFlag(rest, "D") || (hasFlag(rest, "d", "--delete") && hasFlag(rest, "f", "--force")) {
			return Verdict{High, "force-deletes a branch"}
		}
		if hasFlag(rest, "d", "--delete") {
			return Verdict{Low, "deletes a branch"}
		}
	case "stash":
		if has(rest, "drop", "clear") {
			return Verdict{High, "discards stashed changes"}
		}
	case "rebase", "filter-branch", "filter-repo":
		return Verdict{Low, "rewrites history"}
	case "commit":
		if hasFlag(rest, "", "--amend") {
			return Verdict{Low, "rewrites the last commit"}
		}
	case "reflog":
		if has(rest, "expire", "delete") {
			return Verdict{High, "deletes recovery history"}
		}
	case "gc":
		if hasFlag(rest, "", "--prune") {
			return Verdict{Low, "prunes unreachable objects"}
		}
	case "tag":
		if hasFlag(rest, "d", "--delete") {
			return Verdict{Low, "deletes a tag"}
		}
	case "worktree":
		if has(rest, "remove") && hasFlag(rest, "f", "--force") {
			return Verdict{High, "removes a worktree with changes"}
		}
	}
	return Verdict{}
}

func classifyDocker(args []string) Verdict {
	if len(args) == 0 {
		return Verdict{}
	}
	all := strings.Join(args, " ")
	switch {
	case strings.Contains(all, "system prune"), strings.Contains(all, "volume prune"),
		strings.Contains(all, "volume rm"), strings.Contains(all, "compose down") && hasFlag(args, "v", "--volumes"):
		return Verdict{High, "deletes containers, images or volumes"}
	case has(args, "rm", "rmi", "prune", "kill") || strings.Contains(all, "compose down"):
		return Verdict{Low, "removes containers or images"}
	}
	return Verdict{}
}
