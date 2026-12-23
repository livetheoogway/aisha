# AIShA - AI Shell Assistant

> Seldom feel shell dumb.

AIShA turns plain-English intent into shell commands, right on your prompt.

![AIShA demo](res/demo.gif)

```
$ aisha show me the diff from this branch to develop
  ⟶ git diff develop...HEAD

$ aisha whats the largest file in this directory
  ⟶ find . -type f -exec stat -f '%z %N' {} + | sort -rn | head -1
```

- **Typed, never executed.** The command lands in your prompt; you edit and run it.
- **Fast.** One model call; context gathered by a background daemon.
- **Asks when unsure.** Up to 2 short questions, then a command.
- **Multiple options.** Pick with ↑/↓.
- **Risk aware.** Destructive commands get a badge and need confirmation.
- **Any OpenAI-compatible endpoint.** OpenAI, OpenRouter, Groq, Ollama, LM Studio, internal gateways.
- **Context aware.** Knows your OS, shell, installed tools, git branch/status and recent commands (secrets redacted).

Supports zsh, bash and fish on macOS and Linux. Coming: read-only agent for file-aware requests, Anthropic/opencode/ACP
backends.

## Install

```sh
brew install livetheoogway/tap/aisha
```

Or binary ([releases](https://github.com/livetheoogway/aisha/releases)):

```sh
os=$(uname -s | tr A-Z a-z); arch=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
curl -fsSL "https://github.com/livetheoogway/aisha/releases/latest/download/aisha_${os}_${arch}.tar.gz" | tar xz aisha
sudo mv aisha /usr/local/bin/
```

Downloaded via a browser on macOS? Run `xattr -d com.apple.quarantine aisha` (binaries are unsigned).

Or with Go 1.24+:

```sh
go install github.com/livetheoogway/aisha/cmd/aisha@latest
```

## Setup

```sh
aisha setup      # provider, model, API key, shell rc
exec $SHELL
```

The API key goes in the OS keychain, else `~/.config/aisha/credentials` (0600). `AISHA_API_KEY` overrides.

## Use

```sh
ai list files sorted by size      # command lands in your prompt
aisha list files sorted by size   # same
ai                                # prompt for a request
```

Or type a request and press **Ctrl+Space** to replace it with a command. Esc / Ctrl+C cancels.

| Shell | `ai <text>` | Ctrl+Space |
|---|---|---|
| zsh | fills the next prompt | replaces the line |
| fish | fills the next prompt | replaces the line |
| bash | adds to history (press ↑) | replaces the line (bash 4+; macOS ships 3.2, use `brew install bash`) |

Manual setup: `eval "$(aisha init zsh)"` / `eval "$(aisha init bash)"` in your rc, or `aisha init fish | source` in `~/.config/fish/config.fish`.
In fish, quote wildcards (`ai 'find *.log'`); zsh and bash don't need it.

- Multiple options: picker (↑/↓ or 1–9, Enter).
- Ambiguous: up to 2 clarifying questions.
- Destructive: `⚠ high` badge, `y` to insert. `--yes` skips (scripts).

Nothing is ever executed.

## Configure

`aisha setup` writes `~/.config/aisha/config.toml`. Env vars override it:

| Env                         | Purpose                                                                     |
|-----------------------------|-----------------------------------------------------------------------------|
| `AISHA_API_KEY`             | API key (else `OPENAI_API_KEY`, else keychain)                              |
| `AISHA_BASE_URL`            | any OpenAI-compatible endpoint                                              |
| `AISHA_MODEL`               | model name                                                                  |
| `AISHA_HOTKEY`              | widget key, set before init (zsh `^ `, bash `\C-@`, fish `ctrl-space`)    |
| `AISHA_NO_ANIM`, `NO_COLOR` | static, uncoloured spinner                                                  |
| `AISHA_CA_FILE`             | PEM roots for TLS (`ca_file` in config), see [TLS](#tls-internal-endpoints) |
| `AISHA_NO_DAEMON`           | run in-process, no background daemon                                        |

## How it works

A thin client talks to a per-user daemon over a Unix socket.

Per request, the daemon:

1. Collects context (50 ms per source): OS, tools, git state, last 10 commands (redacted). No file contents.
2. Calls the model.
3. Rates risk (classifier can raise the model's rating, never lower it).
4. Returns commands or a question.

It also stores history sent by the shell hook (skips ` cmd`, `ai …`, `HISTORY_IGNORE`). It never runs commands.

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

## TLS (internal endpoints)

If you see `certificate is not standards compliant`, macOS is rejecting the server's certificate (often validity > 825
days). Export your trusted roots and point AIShA at them:

```sh
security find-certificate -a -p /Library/Keychains/System.keychain \
  /System/Library/Keychains/SystemRootCertificates.keychain > ~/.config/aisha/ca.pem
```

Then either add to `~/.config/aisha/config.toml` (remember to replace `{USER}` with your username):

```toml
[fast]
ca_file = "/Users/{USER}/.config/aisha/ca.pem"
```

or `export AISHA_CA_FILE=~/.config/aisha/ca.pem`.

## Develop

```sh
make build test lint
```

## License

MIT
