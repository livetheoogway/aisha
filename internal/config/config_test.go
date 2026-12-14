package config

import (
	"testing"
	"time"
)

func TestLoadSaveRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("AISHA_MODEL", "")
	t.Setenv("AISHA_BASE_URL", "")
	c, err := Load()
	if err != nil || c.Fast.Model != "gpt-4.1-mini" {
		t.Fatalf("defaults: %+v %v", c, err)
	}
	c.Fast = Providers["ollama"]
	c.Daemon.IdleTimeout = Duration{5 * time.Minute}
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || got != c {
		t.Fatalf("got %+v want %+v (%v)", got, c, err)
	}
	t.Setenv("AISHA_MODEL", "override")
	if got, _ := Load(); got.Fast.Model != "override" {
		t.Fatalf("env override ignored: %+v", got.Fast)
	}
}
