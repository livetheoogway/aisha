package redact

import (
	"strings"
	"testing"
)

func TestString(t *testing.T) {
	m := Mask
	tests := []struct{ in, want string }{
		{"git status", "git status"},
		{"export OPENAI_API_KEY=sk-abc", "export OPENAI_API_KEY=" + m},
		{"export GITHUB_TOKEN='x y z'", "export GITHUB_TOKEN=" + m},
		{`AWS_SECRET_ACCESS_KEY="abc/def"`, "AWS_SECRET_ACCESS_KEY=" + m},
		{"password=hunter2 ls", "password=" + m + " ls"},
		{"mysql -u root --password hunter2", "mysql -u root --password " + m},
		{"psql --password=hunter2", "psql --password=" + m},
		{"curl -H 'Authorization: Bearer abc.def' x", "curl -H 'Authorization: Bearer " + m + "' x"},
		{"git clone https://bob:s3cret@github.com/x", "git clone https://bob:" + m + "@github.com/x"},
		{"echo AKIAIOSFODNN7EXAMPLE", "echo " + m},
		{"gh auth login ghp_aaaaaaaaaaaaaaaaaaaaaaaaaaaa", "gh auth login " + m},
		{"tok github_pat_11AAAAAAAAAAAAAAAAAAAAAA_bbb", "tok " + m},
		{"slack xoxb-1234567890-abcdef", "slack " + m},
		{"key sk-proj-abcdefghijklmnopqrstuvwxyz012", "key " + m},
		{"key sk-ant-api03-abcdefghijklmnopqrstuv", "key " + m},
		{"g AIzaSyA-1234567890abcdefghijklmnopqrstu", "g " + m},
		{"jwt eyJhbGciOiJIUzI1.eyJzdWIiOiIxMjM0.SflKxwRJSMeKKF2QT4", "jwt " + m},
		{"-----BEGIN RSA PRIVATE KEY-----\nMIIE\n-----END RSA PRIVATE KEY-----", m},
		{"cat keys.txt", "cat keys.txt"},
		{"git log --author=bob", "git log --author=bob"},
	}
	for _, tt := range tests {
		if got := String(tt.in); got != tt.want {
			t.Errorf("String(%q)\n got %q\nwant %q", tt.in, got, tt.want)
		}
	}
}

func TestNoLeak(t *testing.T) {
	for _, s := range []string{"hunter2", "s3cret", "sk-abc"} {
		in := "export DB_PASSWORD=" + s
		if strings.Contains(String(in), s) {
			t.Errorf("leaked %q", s)
		}
	}
}
