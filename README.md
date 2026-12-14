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

## Status

Early development. Nothing to install yet.

## License

MIT
