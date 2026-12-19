# AIShA — AI Shell Agent

> Say what you want. Get the command. Hit Enter yourself.

AIShA turns plain-English intent into shell commands, right on your prompt.

```
$ ai show me the diff from this branch to develop
  ⟶ git diff develop...HEAD
```

- **Typed, never executed.** The command lands in your prompt so you can edit
  it before running it.
- **Fast.** Simple requests use a single model call. Requests that need more
  context (for example, checking whether `employee.json` exists and what it
  contains) use a short, read-only agent loop.
- **Asks when unsure.** If your request is broad, AIShA asks a short
  clarifying question in colour, then still ends with a command.
- **Multiple options.** If several commands fit, choose one with ↑/↓.
- **Permission based.** AIShA never looks inside a folder until you trust it.
- **Risk aware.** Destructive commands get a badge and need confirmation.
- **Bring your own brain.** Use direct providers (OpenAI, Anthropic, Ollama),
  headless `opencode serve`, or any ACP-compatible agent.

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
```

Or type a request and press **Ctrl+Space** to replace it with a command.
Esc / Ctrl+C cancels.

- **Several readings?** A picker appears: ↑/↓ (or 1–9), Enter to insert.
- **Ambiguous?** AIShA may ask up to two short questions; pick an option or
  type your own answer.
- **Destructive?** Commands that delete data or rewrite history get a
  `⚠ high` badge and need a `y` before they are inserted. A built-in
  classifier backs up the model, so it can raise risk but never lower it.
  `aisha ask --yes` skips the prompt (for scripts).

Nothing is ever executed; the command only lands in your prompt.

## Configure

`aisha setup` writes `~/.config/aisha/config.toml`. Env vars override it:

| Env | Purpose |
|---|---|
| `AISHA_API_KEY` | API key (else `OPENAI_API_KEY`, else keychain) |
| `AISHA_BASE_URL` | any OpenAI-compatible endpoint |
| `AISHA_MODEL` | model name |
| `AISHA_HOTKEY` | widget key, set before `eval` (default `^ `) |
| `AISHA_NO_ANIM`, `NO_COLOR` | static, uncoloured spinner |
| `AISHA_CA_FILE` | PEM roots for TLS (`ca_file` in config), see below |
| `AISHA_NO_DAEMON` | run in-process, no background daemon |

### Internal endpoints on macOS

If you see `certificate is not standards compliant`, macOS is rejecting the
server's certificate (often validity > 825 days). Export your trusted roots
and point AIShA at them:

```sh
security find-certificate -a -p /Library/Keychains/System.keychain \
  /System/Library/Keychains/SystemRootCertificates.keychain > ~/.config/aisha/ca.pem
echo 'ca_file = "'$HOME'/.config/aisha/ca.pem"' # add under [fast] in config.toml
```

## How it works

`aisha` itself is a thin client that starts in a few milliseconds. The
heavy lifting happens in a background daemon: one per user, shared by all
terminal tabs, listening on a Unix socket.

### The daemon

For every request (`ai …` or Ctrl+Space) the daemon:

1. Gathers context, giving each source at most 50 ms: OS, shell, installed
   tools, git branch and status, and your last 10 commands with secrets
   redacted. Nothing from inside your files is sent.
2. Calls the model, including your answers to any clarifying questions.
3. Runs each proposal through the risk classifier, which can raise the
   model's risk rating but never lower it.
4. Sends back the commands or a question, with status updates along the way
   (these drive the spinner).

It also keeps your command history. The zsh hook sends each command you run
(with exit code, directory and session) over the socket without forking.
Commands starting with a space, `ai …` lines and `HISTORY_IGNORE` matches
are skipped.

The daemon **never runs commands** and keeps no state other than history.

**Lifecycle**

- **Start:** automatic, on the first `ai` or recorded command.
- **Idle exit:** after 30 minutes with no requests (`idle_timeout` under
  `[daemon]` in `config.toml`).
- **Upgrade:** when the `aisha` binary changes, the old daemon exits on the
  next request and a fresh one starts. You never need to restart it by hand.
- **Cancel:** Esc or Ctrl+C aborts the in-flight model call immediately.
- **No daemon:** if it can't start, or `AISHA_NO_DAEMON=1` is set, the
  client does the same work in-process (slower, but it still works).

```sh
aisha daemon status    # running? which build?
aisha daemon stop
aisha daemon run       # run in the foreground
```

**Files**

| Path | Contents |
|---|---|
| `~/.config/aisha/config.toml` | settings |
| `~/.local/share/aisha/history.jsonl` | command history |
| `~/.cache/aisha/daemon.log` | daemon log |
| `$XDG_RUNTIME_DIR/aisha.sock` or `~/.cache/aisha/aisha.sock` | socket (override with `AISHA_SOCKET`) |

XDG variables (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_CACHE_HOME`) are
respected.

## Develop

```sh
make build test lint
```

## License

MIT
