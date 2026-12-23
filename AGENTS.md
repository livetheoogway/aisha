# AGENTS.md — AIShA (AI Shell Assistant)

## What this is

AIShA turns free text typed in a terminal into a shell command that is
**typed into the prompt, never executed**. Invoke it with a hotkey or
`ai <text>`. The user reviews or edits the command, then presses Enter.

It is a quick utility, not a coding agent. Every flow ends with one or more
proposed commands. Nothing else.

## Start here

If a `plans/` directory exists, read it before writing code:

1. `plans/00-HANDOFF.md`: current state, next steps, decisions already made
2. `plans/01-architecture.md`
3. `plans/02-ux.md`
4. `plans/03-agent-and-backends.md`
5. `plans/04-context-and-permissions.md`
6. `plans/05-suggestions.md`
7. `plans/06-milestones.md`

`plans/` is excluded through `.git/info/exclude` on purpose. Never commit it.

## Non-negotiable invariants

1. **Never execute a proposed command.** AIShA only writes it into the shell
   line buffer (zsh `BUFFER`, bash `READLINE_LINE`, fish `commandline`).
2. **The agent loop must end with `propose_commands`.** Every other tool is
   read-only. The agent gets no general shell execution, only an allow-list
   of read-only probes.
3. **Folder exploration needs permission.** The agent must not read files in
   a directory the user hasn't trusted. See `plans/04`.
4. **Speed comes first.** The client is a short-lived process and must
   start in under 10 ms. Heavy work happens in the daemon. Use the fast path
   (a single LLM call with no tools) first, and escalate to the agent loop
   only when needed.
5. **Destructive commands carry a risk badge** and need an extra
   confirmation before they are inserted.
6. **The backend is pluggable.** Support direct providers, `opencode serve`,
   and ACP agents. Don't hard-wire a single vendor.

## Tech stack

- Go (single static binary, `aisha`, with client and daemon subcommands)
- TUI: Bubble Tea, Lip Gloss, Bubbles
- IPC: a Unix domain socket carrying newline-delimited JSON
- Shell integrations live in `shell/` (`aisha.zsh`, `aisha.bash`,
  `aisha.fish`) and are embedded into the binary with `go:embed`

## Layout (target)

```
cmd/aisha/            entrypoint (client, daemon, setup, init <shell>)
internal/daemon/      socket server, session cache, lifecycle
internal/client/      thin client and TUI (picker, spinner, Q&A)
internal/agent/       loop, tools, prompts
internal/backend/     direct (openai/anthropic/ollama), opencode, acp
internal/context/     context collectors (git, history, env, scrollback)
internal/trust/       folder trust store
internal/history/     history and suggestion ranking
internal/risk/        destructive-command classifier
shell/                shell integration scripts
```

## Commands

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .        # must print nothing
```

## Conventions

- Keep `internal/` packages small, with explicit interfaces at boundaries
  (`Backend`, `Collector`, `TrustStore`).
- No global state. Pass `context.Context` everywhere and honour cancellation:
  Esc or Ctrl+C must abort the in-flight LLM call immediately.
- Respect `NO_COLOR` and `prefers-reduced-motion`-style settings
  (`AISHA_NO_ANIM=1`).
- Restore terminal state (cursor colour, raw mode) on every exit path.
- Never log prompts, file contents, or API keys unless `AISHA_DEBUG=1`, and
  redact secrets even then.
- Write table-driven tests. Unit-test the risk classifier and history
  ranking thoroughly.
- Commit identity for this repo: `Tushar Naik <tushar.knaik@gmail.com>`
  (already set in the local git config). Don't change it.
