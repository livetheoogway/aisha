package history

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRecent(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "h.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, e := range []Entry{
		{Cmd: "a", Session: "s1"}, {Cmd: "b", Session: "s2"},
		{Cmd: "c", Session: "s1", Exit: 1}, {Cmd: "d", Session: "s1"},
	} {
		if err := s.Add(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		session string
		n       int
		want    []string
	}{
		{"s1", 2, []string{"c", "d"}},
		{"s2", 5, []string{"b"}},
		{"none", 2, []string{"c", "d"}},
	}
	for _, tt := range tests {
		got, err := s.Recent(ctx, tt.session, tt.n)
		if err != nil {
			t.Fatal(err)
		}
		var cmds []string
		for _, e := range got {
			cmds = append(cmds, e.Cmd)
		}
		if len(cmds) != len(tt.want) || (len(cmds) > 0 && cmds[0] != tt.want[0]) {
			t.Errorf("%s: got %v want %v", tt.session, cmds, tt.want)
		}
	}
}

func TestPersistAndCompact(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "h.jsonl")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < MaxEntries+10; i++ {
		_ = s.Add(ctx, Entry{Cmd: "c", Session: "s"})
	}
	_ = s.Add(ctx, Entry{Cmd: "last", Session: "s"})
	s.Close()

	s, err = Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if len(s.entries) != MaxEntries {
		t.Fatalf("not compacted: %d", len(s.entries))
	}
	if got, _ := s.Recent(ctx, "s", 1); got[0].Cmd != "last" {
		t.Fatalf("got %+v", got)
	}
}
