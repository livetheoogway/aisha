package shell

import (
	"strings"
	"testing"
)

func TestScript(t *testing.T) {
	s, err := Script("zsh", "/tmp/it's here.sock")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s, "__AISHA_SOCK__") || !strings.Contains(s, `'/tmp/it'\''s here.sock'`) {
		t.Fatal("socket not substituted safely")
	}
	if _, err := Script("tcsh", ""); err == nil {
		t.Fatal("want error")
	}
}
