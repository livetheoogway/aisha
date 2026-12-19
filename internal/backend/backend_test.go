package backend

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParseResult(t *testing.T) {
	tests := []struct {
		name, in, want string
		wantErr        bool
	}{
		{"plain", `{"proposals":[{"cmd":"git diff develop...HEAD"}]}`, "git diff develop...HEAD", false},
		{"fenced", "```json\n{\"proposals\":[{\"cmd\":\"ls -la\"}]}\n```", "ls -la", false},
		{"skips blank", `{"proposals":[{"cmd":"  "},{"cmd":"pwd"}]}`, "pwd", false},
		{"empty", `{"proposals":[]}`, "", true},
		{"garbage", `sure! run ls`, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := ParseResult(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("want error, got %+v", r)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := r.Proposals[0].Cmd; got != tt.want {
				t.Fatalf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestParseQuestion(t *testing.T) {
	r, err := ParseResult(`{"proposals":[],"question":{"text":" Which diff? ","options":["committed"," ","working tree"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if r.Question.Text != "Which diff?" || len(r.Question.Options) != 2 {
		t.Fatalf("got %+v", r.Question)
	}
	r, err = ParseResult(`{"proposals":[{"cmd":"ls"}],"question":{"text":"x"}}`)
	if err != nil || r.Question != nil {
		t.Fatalf("proposals should win over question: %+v %v", r, err)
	}
	if _, err := ParseResult(`{"proposals":[],"question":{"text":"  "}}`); err == nil {
		t.Fatal("blank question should fail")
	}
}

func TestPromptsWithAnswers(t *testing.T) {
	req := Request{Query: "diff", Answers: []Answer{{Question: "Which diff?", Answer: "committed"}}}
	if u := UserPrompt(req); !strings.Contains(u, "User answered: committed") {
		t.Fatalf("user prompt: %q", u)
	}
	if s := SystemPrompt(req); !strings.Contains(s, "ask instead") {
		t.Fatal("should still allow a question")
	}
	req.Answers = append(req.Answers, Answer{Question: "b", Answer: "c"})
	if s := SystemPrompt(req); strings.Contains(s, "ask instead") || !strings.Contains(s, "may not ask") {
		t.Fatal("should forbid questions after the limit")
	}
}

func fakeServer(t *testing.T, replies ...string) (*httptest.Server, *int32) {
	t.Helper()
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
			return
		}
		i := atomic.AddInt32(&n, 1) - 1
		resp := map[string]any{"choices": []any{map[string]any{
			"message": map[string]string{"role": "assistant", "content": replies[int(i)%len(replies)]},
		}}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func TestOpenAIComplete(t *testing.T) {
	srv, n := fakeServer(t, `oops`, `{"proposals":[{"cmd":"git diff develop...HEAD","risk":"none"}]}`)
	o := &OpenAI{BaseURL: srv.URL, APIKey: "k", Model: "m"}
	r, err := o.Complete(context.Background(), Request{Query: "diff vs develop"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Proposals[0].Cmd != "git diff develop...HEAD" || *n != 2 {
		t.Fatalf("got %+v after %d calls", r, *n)
	}
}

func TestOpenAIError(t *testing.T) {
	srv, _ := fakeServer(t, `{}`)
	o := &OpenAI{BaseURL: srv.URL, APIKey: "wrong", Model: "m"}
	if _, err := o.Complete(context.Background(), Request{Query: "x"}); err == nil || err.Error() != "provider: bad key" {
		t.Fatalf("got %v", err)
	}
}

func TestDebugLogIsRedacted(t *testing.T) {
	srv, _ := fakeServer(t, `{"proposals":[{"cmd":"ls"}]}`)
	var buf strings.Builder
	o := &OpenAI{BaseURL: srv.URL, APIKey: "k", Model: "m", Debug: log.New(&buf, "", 0)}
	secret := "ghp_abcdefghijklmnopqrstuvwxyz0123"
	if _, err := o.Complete(context.Background(), Request{Query: "use token " + secret}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, secret) || !strings.Contains(out, "use token") || !strings.Contains(out, "< HTTP 200") {
		t.Fatalf("debug log:\n%s", out)
	}
}
