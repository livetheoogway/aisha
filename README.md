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

A background daemon (`aisha daemon`, auto-started, exits after 30 min idle)
keeps connections warm and gathers context: OS, installed tools, git state,
and your last 10 commands (secrets redacted). Nothing from inside your
files is sent. History lives in `~/.local/share/aisha/history.jsonl`;
prefix a command with a space to keep it out.

```sh
aisha daemon status | stop
```

## Develop

```sh
make build test lint
```

## License

MIT
