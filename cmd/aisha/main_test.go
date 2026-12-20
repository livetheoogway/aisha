package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func capture(t *testing.T, f func() int) (string, int) {
	t.Helper()
	r, w, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = w
	code := f()
	w.Close()
	os.Stdout = old
	b, _ := io.ReadAll(r)
	return string(b), code
}

func TestAsk(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"proposals\":[{\"cmd\":\"git diff develop...HEAD\"}]}"}}]}`))
	}))
	defer srv.Close()
	t.Setenv("AISHA_BASE_URL", srv.URL)
	t.Setenv("AISHA_API_KEY", "k")
	isolate(t)
	for _, args := range [][]string{{"ask", "diff", "vs", "develop"}, {"diff", "vs", "develop"}} {
		out, code := capture(t, func() int { return run(args) })
		if code != 0 || out != "git diff develop...HEAD\n" {
			t.Fatalf("%v: code=%d out=%q", args, code, out)
		}
	}
}

func TestInitZsh(t *testing.T) {
	out, code := capture(t, func() int { return run([]string{"init", "zsh"}) })
	if code != 0 || !strings.Contains(out, "print -z") {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if _, code := capture(t, func() int { return run([]string{"init", "tcsh"}) }); code != exitUsage {
		t.Fatalf("want usage error, got %d", code)
	}
}

func isolate(t *testing.T) {
	t.Helper()
	d := t.TempDir()
	for _, e := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(e, d)
	}
	t.Setenv("AISHA_NO_DAEMON", "1")
	t.Setenv("AISHA_NO_KEYCHAIN", "1")
}

func TestHighRiskNeedsConfirmation(t *testing.T) {
	if f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0); err == nil {
		f.Close()
		t.Skip("has a terminal; confirmation would prompt")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"proposals\":[{\"cmd\":\"git reset --hard\",\"risk\":\"none\"}]}"}}]}`))
	}))
	defer srv.Close()
	t.Setenv("AISHA_BASE_URL", srv.URL)
	t.Setenv("AISHA_API_KEY", "k")
	isolate(t)
	if out, code := capture(t, func() int { return run([]string{"ask", "discard", "changes"}) }); code != exitErr || out != "" {
		t.Fatalf("want refusal, got code=%d out=%q", code, out)
	}
	if out, code := capture(t, func() int { return run([]string{"ask", "--yes", "discard", "changes"}) }); code != 0 || out != "git reset --hard\n" {
		t.Fatalf("--yes: code=%d out=%q", code, out)
	}
}

func TestShellSetup(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("ZDOTDIR", "")
	t.Setenv("XDG_CONFIG_HOME", "/h/.config")
	for sh, want := range map[string]string{
		"zsh":  "/h/.zshrc",
		"fish": "/h/.config/fish/conf.d/aisha.fish",
	} {
		rc, line, ok := shellSetup(sh)
		if !ok || rc != want || !strings.Contains(line, "aisha init "+sh) {
			t.Errorf("%s: %q %q %v", sh, rc, line, ok)
		}
	}
	if rc, _, ok := shellSetup("bash"); !ok || !strings.HasPrefix(rc, "/h/.bash") {
		t.Errorf("bash: %q", rc)
	}
	if _, _, ok := shellSetup("tcsh"); ok {
		t.Error("tcsh should be unsupported")
	}
}
