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
}

// Result is the output contract shared by all paths.
type Result struct {
	Proposals  []Proposal `json:"proposals"`
	Question   *string    `json:"question"`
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
}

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
	if len(r.Proposals) == 0 {
		return nil, ErrNoCommand
	}
	return &r, nil
}

// SystemPrompt builds the fast-path system prompt.
func SystemPrompt(req Request) string {
	p := fmt.Sprintf(`You are AIShA, a shell command composer for %s on %s, cwd %s.
Produce the exact command the user wants. Never explain outside JSON.
Prefer one precise, explicit command; refer to the current branch as HEAD, and to "changes on this branch since X" as X...HEAD. Add alternatives only for genuinely different interpretations.
Reply with JSON only:
{"proposals":[{"cmd":"...","why":"<=8 words","risk":"none|low|high"}],"question":null,"needs_tools":false}`,
		req.Shell, req.OS, req.Cwd)
	if req.Context != "" {
		p += "\nUse this context when relevant (installed tools, git state, what the user just ran):\n" + req.Context
	}
	return p
}

// UserPrompt builds the user message.
func UserPrompt(req Request) string {
	if req.Buffer != "" && req.Buffer != req.Query {
		return fmt.Sprintf("Current prompt buffer: %s\nRequest: %s", req.Buffer, req.Query)
	}
	return req.Query
}
