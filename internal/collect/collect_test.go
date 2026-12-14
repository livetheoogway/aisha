package collect

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fake struct {
	name  string
	text  string
	delay time.Duration
	err   error
}

func (f fake) Name() string { return f.name }
func (f fake) Collect(ctx context.Context, _ Input) (string, error) {
	select {
	case <-time.After(f.delay):
		return f.text, f.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func TestRunDropsLateAndFailing(t *testing.T) {
	start := time.Now()
	got := Run(context.Background(), Input{}, 30*time.Millisecond,
		fake{name: "a", text: "A"},
		fake{name: "slow", text: "S", delay: time.Second},
		fake{name: "bad", text: "B", err: errors.New("x")},
		fake{name: "c", text: "C"},
	)
	if time.Since(start) > 200*time.Millisecond {
		t.Fatal("budget not enforced")
	}
	if len(got) != 2 || got[0].Name != "a" || got[1].Name != "c" {
		t.Fatalf("got %+v", got)
	}
	if f := Format(got); f != "## a\nA\n## c\nC\n" {
		t.Fatalf("format %q", f)
	}
}

func TestParseStatus(t *testing.T) {
	out := `# branch.oid abc
# branch.head feat
# branch.upstream origin/feat
# branch.ab +2 -1
1 M. N... 100644 100644 100644 a b x.go
1 .M N... 100644 100644 100644 a b y.go
1 MM N... 100644 100644 100644 a b z.go
u UU N... 1 2 3 4 a b c w.go
? new.txt`
	s := parseStatus(out)
	want := gitStatus{branch: "feat", upstream: "origin/feat", ab: "ahead 2, behind 1",
		staged: 2, modified: 2, untracked: 1, conflicted: 1}
	if s != want {
		t.Fatalf("got %+v", s)
	}
}

func TestGitAndEnv(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "x"}} {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=a@b", "-c", "user.name=a"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	_ = os.WriteFile(filepath.Join(dir, "u.txt"), nil, 0o600)
	sub := filepath.Join(dir, "sub")
	_ = os.Mkdir(sub, 0o700)

	g := &Git{}
	in := Input{Cwd: sub, Path: os.Getenv("PATH")}
	got := Run(context.Background(), in, 5*time.Second, g, &Env{})
	text := Format(got)
	for _, want := range []string{"branch: main", "1 untracked", "tools: ", "git"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if s, _ := g.Collect(context.Background(), Input{Cwd: "/"}); s != "" {
		t.Errorf("non-repo should be empty, got %q", s)
	}
}
