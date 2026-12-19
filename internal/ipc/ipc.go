// Package ipc defines the NDJSON protocol between client and daemon.
package ipc

import (
	"bufio"
	"encoding/json"
	"io"

	"github.com/livetheoogway/aisha/internal/backend"
)

// Message types.
const (
	TypeAsk       = "ask"
	TypeCancel    = "cancel"
	TypeRecord    = "record"
	TypePing      = "ping"
	TypeShutdown  = "shutdown"
	TypeStatus    = "status"
	TypeProposals = "proposals"
	TypeQuestion  = "question"
	TypeError     = "error"
	TypePong      = "pong"
)

// ErrVersionMismatch is sent when client and daemon builds differ.
const ErrVersionMismatch = "version_mismatch"

// Msg is one protocol line. Fields are used per Type.
type Msg struct {
	Type    string `json:"type"`
	ID      string `json:"id,omitempty"`
	Version string `json:"version,omitempty"`

	// ask
	Query   string `json:"query,omitempty"`
	Shell   string `json:"shell,omitempty"`
	OS      string `json:"os,omitempty"`
	Cwd     string `json:"cwd,omitempty"`
	Buffer  string `json:"buffer,omitempty"`
	Term    string `json:"term,omitempty"`
	Path    string `json:"path,omitempty"`
	Session string `json:"session,omitempty"`
	// Answers to clarifying questions asked earlier in this request.
	Answers []backend.Answer `json:"answers,omitempty"`

	// record
	Cmd  string `json:"cmd,omitempty"`
	Exit int    `json:"exit,omitempty"`
	TS   int64  `json:"ts,omitempty"`

	// status / error
	Phase   string `json:"phase,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Message string `json:"message,omitempty"`

	// proposals
	Commands []backend.Proposal `json:"commands,omitempty"`

	// question
	Question *backend.Question `json:"question,omitempty"`
}

// Encoder writes messages, one per line.
type Encoder struct{ enc *json.Encoder }

// NewEncoder returns an Encoder.
func NewEncoder(w io.Writer) *Encoder { return &Encoder{enc: json.NewEncoder(w)} }

// Send writes m.
func (e *Encoder) Send(m Msg) error { return e.enc.Encode(m) }

// Decoder reads messages, one per line.
type Decoder struct{ sc *bufio.Scanner }

// NewDecoder returns a Decoder. Lines are capped at 1 MiB.
func NewDecoder(r io.Reader) *Decoder {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	return &Decoder{sc: sc}
}

// Next reads the next message. Malformed lines are skipped.
func (d *Decoder) Next() (Msg, error) {
	for d.sc.Scan() {
		var m Msg
		if json.Unmarshal(d.sc.Bytes(), &m) == nil {
			return m, nil
		}
	}
	if err := d.sc.Err(); err != nil {
		return Msg{}, err
	}
	return Msg{}, io.EOF
}
