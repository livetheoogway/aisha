# AIShA — AI Shell Agent

> Seldom feel shell dumb.

AIShA turns plain-English intent into shell commands, right on your prompt.

```
$ ai show me the diff from this branch to develop
  ⟶ git diff develop...HEAD
```

- **Typed, never executed.** The command lands in your prompt so you can edit it before running it.
- **Fast.** Simple requests use a single model call. Requests that need more context (for example, checking whether
  `employee.json` exists and what it contains) use a short, read-only agent loop.
- **Asks when unsure.** If your request is broad, AIShA asks a short clarifying question in colour, then still ends with
  a command.
- **Multiple options.** If several commands fit, choose one with ↑/↓.
- **Permission based.** AIShA never looks inside a folder until you trust it.
- **Risk aware.** Destructive commands get a badge and need confirmation.
- **Bring your own brain.** Use direct providers (OpenAI, Anthropic, Ollama), headless `opencode serve`, or any
  ACP-compatible agent.

## Install

Requires Go 1.24+ and zsh (bash/fish coming).

```sh
go install github.com/livetheoogway/aisha/cmd/aisha@latest
aisha setup      # provider, model, API key (OS keychain), ~/.zshrc
exec zsh
```

## Use

```sh
ai list files sorted by size      # command lands in your prompt
aisha list files sorted by size   # same
ai                                # prompt for a request
```

Or type a request and press **Ctrl+Space** to replace it with a command. Esc / Ctrl+C cancels.

- Multiple options: picker (↑/↓ or 1–9, Enter).
- Ambiguous: up to 2 clarifying questions.
- Destructive: `⚠ high` badge, `y` to insert. `--yes` skips (scripts).

Nothing is ever executed.

## Configure

`aisha setup` writes `~/.config/aisha/config.toml`. Env vars override it:

| Env                         | Purpose                                            |
|-----------------------------|----------------------------------------------------|
| `AISHA_API_KEY`             | API key (else `OPENAI_API_KEY`, else keychain)     |
| `AISHA_BASE_URL`            | any OpenAI-compatible endpoint                     |
| `AISHA_MODEL`               | model name                                         |
| `AISHA_HOTKEY`              | widget key, set before `eval` (default `^ `)       |
| `AISHA_NO_ANIM`, `NO_COLOR` | static, uncoloured spinner                         |
| `AISHA_CA_FILE`             | PEM roots for TLS (`ca_file` in config), see below |
| `AISHA_NO_DAEMON`           | run in-process, no background daemon               |

### Internal endpoints on macOS

If you see `certificate is not standards compliant`, macOS is rejecting the server's certificate (often validity > 825
days). Export your trusted roots and point AIShA at them:

```sh
security find-certificate -a -p /Library/Keychains/System.keychain \
  /System/Library/Keychains/SystemRootCertificates.keychain > ~/.config/aisha/ca.pem
echo 'ca_file = "'$HOME'/.config/aisha/ca.pem"' # add under [fast] in config.toml
```

## How it works

A thin client talks to a per-user daemon over a Unix socket.

Per request, the daemon:

1. Collects context (50 ms per source): OS, tools, git state, last 10 commands (redacted). No file contents.
2. Calls the model.
3. Rates risk (classifier can raise the model's rating, never lower it).
4. Returns commands or a question.

It also stores history sent by the zsh hook (skips ` cmd`, `ai …`, `HISTORY_IGNORE`). It never runs commands.

- Auto-starts on first use; exits after 30 min idle (`[daemon] idle_timeout`).
- Restarts itself when the binary changes.
- Esc/Ctrl+C aborts the model call.
- `AISHA_NO_DAEMON=1`, or daemon unavailable: runs in-process.

```sh
aisha daemon status | stop | run
aisha daemon stop && AISHA_DEBUG=1 aisha daemon run   # watch prompts and replies
```

| Path                                                         | Contents                |
|--------------------------------------------------------------|-------------------------|
| `~/.config/aisha/config.toml`                                | config                  |
| `~/.local/share/aisha/history.jsonl`                         | history                 |
| `~/.cache/aisha/daemon.log`                                  | log                     |
| `$XDG_RUNTIME_DIR/aisha.sock` or `~/.cache/aisha/aisha.sock` | socket (`AISHA_SOCKET`) |

## Develop

```sh
make build test lint
```

## License

MIT
