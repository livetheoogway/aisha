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
go install github.com/tushar-naik/aisha/cmd/aisha@latest
echo 'eval "$(aisha init zsh)"' >> ~/.zshrc
echo 'export AISHA_API_KEY=sk-...' >> ~/.zshrc   # or OPENAI_API_KEY
exec zsh
```

## Use

```sh
ai list files sorted by size      # command lands in your prompt
```

Or type a request and press **Ctrl+Space** to replace it with a command.
Esc / Ctrl+C cancels.

## Configure

| Env | Default |
|---|---|
| `AISHA_API_KEY` | `$OPENAI_API_KEY` |
| `AISHA_BASE_URL` | `https://api.openai.com/v1` |
| `AISHA_MODEL` | `gpt-4.1-mini` |
| `AISHA_HOTKEY` | `^ ` (Ctrl+Space), set before `eval` |
| `AISHA_NO_ANIM`, `NO_COLOR` | unset |

Any OpenAI-compatible endpoint works. Local Ollama, no key:

```sh
export AISHA_BASE_URL=http://localhost:11434/v1 AISHA_MODEL=qwen2.5-coder
```

## Develop

```sh
make build test lint
```

## Status

Early development: zsh, single-shot fast path.

## License

MIT
