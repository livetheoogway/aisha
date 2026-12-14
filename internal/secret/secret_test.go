package secret

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileFallback(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AISHA_NO_KEYCHAIN", "1")
	t.Setenv("AISHA_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	if _, err := Store("sk-test"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, "aisha", "credentials"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("perm: %v %v", st, err)
	}
	if got := APIKey(); got != "sk-test" {
		t.Fatalf("got %q", got)
	}
	t.Setenv("AISHA_API_KEY", "env")
	if got := APIKey(); got != "env" {
		t.Fatalf("env should win, got %q", got)
	}
}
