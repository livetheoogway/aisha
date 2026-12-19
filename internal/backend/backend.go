// Package backend talks to LLM providers.
package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Proposal is one suggested command.
type Proposal struct {
	Cmd  string `json:"cmd"`
	Why  string `json:"why"`
	Risk string `json:"risk"`
	// RiskWhy explains a non-none risk; set by the daemon's classifier.
	RiskWhy string `json:"risk_why,omitempty"`
}

// Question is a clarifying question with optional choices.
type Question struct {
	Text    string   `json:"text"`
	Options []string `json:"options,omitempty"`
}

// Answer pairs an asked question with the user's reply.
type Answer struct {
	Question string `json:"q"`
	Answer   string `json:"a"`
}

// MaxQuestions caps clarifying questions per request.
const MaxQuestions = 2

// Result is the output contract shared by all paths.
// Exactly one of Proposals or Question is meaningful; proposals win.
type Result struct {
	Proposals  []Proposal `json:"proposals"`
	Question   *Question  `json:"question"`
	NeedsTools bool       `json:"needs_tools"`
}

// Request is a fast-path query.
type Request struct {
	Query  string
	Shell  string
	OS     string
	Cwd    string
	Buffer string
	// Context is the collected environment block (already redacted).
	Context string
	// Answers to earlier clarifying questions, oldest first.
	Answers []Answer
}

// CanAsk reports whether the model may still ask a question.
func (r Request) CanAsk() bool { return len(r.Answers) < MaxQuestions }

// Backend completes a request into a Result.
type Backend interface {
	Complete(ctx context.Context, req Request) (*Result, error)
}

// ErrNoCommand means the model returned no usable command.
var ErrNoCommand = errors.New("no command proposed")

// ParseResult validates a model reply. Tolerates markdown code fences.
func ParseResult(s string) (*Result, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	var r Result
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		return nil, fmt.Errorf("invalid model JSON: %w", err)
	}
	out := r.Proposals[:0]
	for _, p := range r.Proposals {
		p.Cmd = strings.TrimSpace(p.Cmd)
		if p.Cmd != "" {
			out = append(out, p)
		}
	}
	r.Proposals = out
	if len(r.Proposals) > 0 {
		r.Question = nil
		return &r, nil
	}
	if r.Question != nil {
		r.Question.Text = strings.TrimSpace(r.Question.Text)
		opts := r.Question.Options[:0]
		for _, o := range r.Question.Options {
			if o = strings.TrimSpace(o); o != "" {
				opts = append(opts, o)
			}
		}
		r.Question.Options = opts
		if r.Question.Text != "" {
			return &r, nil
		}
	}
	return nil, ErrNoCommand
}

// SystemPrompt builds the fast-path system prompt.
func SystemPrompt(req Request) string {
	p := fmt.Sprintf(`You are AIShA, a shell command composer for %s on %s, cwd %s.
Produce the exact command the user wants. Never explain outside JSON.
Prefer one precise, explicit command; refer to the current branch as HEAD, and to "changes on this branch since X" as X...HEAD. Add alternatives only for genuinely different interpretations.
Mark risk honestly: high if it deletes data, rewrites history, or is hard to undo; low if it changes state; none if read-only.
Reply with JSON only:
{"proposals":[{"cmd":"...","why":"<=8 words","risk":"none|low|high"}],"question":null,"needs_tools":false}`,
		req.Shell, req.OS, req.Cwd)
	if req.CanAsk() {
		p += `
Only if the request is genuinely ambiguous and a wrong guess would matter, ask instead:
{"proposals":[],"question":{"text":"<short question>","options":["<2-4 short choices>"]},"needs_tools":false}
Prefer proposing alternatives over asking.`
	} else {
		p += "\nYou may not ask more questions. Propose your best command now; question must be null."
	}
	if req.Context != "" {
		p += "\nUse this context when relevant (installed tools, git state, what the user just ran):\n" + req.Context
	}
	return p
}

// UserPrompt builds the user message.
func UserPrompt(req Request) string {
	var b strings.Builder
	if req.Buffer != "" && req.Buffer != req.Query {
		fmt.Fprintf(&b, "Current prompt buffer: %s\nRequest: %s", req.Buffer, req.Query)
	} else {
		b.WriteString(req.Query)
	}
	for _, a := range req.Answers {
		fmt.Fprintf(&b, "\nYou asked: %s\nUser answered: %s", a.Question, a.Answer)
	}
	return b.String()
}
