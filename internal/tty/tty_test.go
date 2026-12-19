package tty

import "testing"

func TestDecode(t *testing.T) {
	tests := map[string]string{
		"\x1b": keyCancel, "\x03": keyCancel, "\x1b[A": keyUp, "\x1bOB": keyDown,
		"\r": keyEnter, "\x7f": keyBack, "\x1b[C": "", "a": "a", "é": "é",
	}
	for in, want := range tests {
		if got := decode(in); got != want {
			t.Errorf("decode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFit(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"hello", 0, "hello"},
		{"hello", 10, "hello"},
		{"hello world", 6, "hello…"},
		{"\x1b[2mhello world\x1b[0m", 6, "\x1b[2mhello…\x1b[0m"},
		{"héllo", 3, "hé…"},
	}
	for _, tt := range tests {
		if got := fit(tt.in, tt.width); got != tt.want {
			t.Errorf("fit(%q,%d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
	}
}
