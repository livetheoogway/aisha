# AIShA zsh integration. Load with: eval "$(aisha init zsh)"
# Hotkey: set AISHA_HOTKEY before eval (default Ctrl+Space).

export AISHA_SESSION=${AISHA_SESSION:-$$-$RANDOM$RANDOM}
typeset -g _AISHA_SOCK=__AISHA_SOCK__

_aisha_ai() {
  local cmd
  cmd=$(command aisha ask --shell zsh -- "$*") || return
  [[ -n $cmd ]] && print -z -- "$cmd"
}
alias ai='noglob _aisha_ai'

# `aisha <text>` behaves like `ai`; subcommands pass through.
_aisha_cli() {
  case $1 in
    ask|init|daemon|setup|version|help|-*) command aisha "$@" ;;
    *) _aisha_ai "$@" ;;
  esac
}
alias aisha='noglob _aisha_cli'

_aisha_widget() {
  [[ -z $BUFFER ]] && return
  local cmd
  zle -I
  cmd=$(command aisha ask --shell zsh --buffer "$BUFFER" -- "$BUFFER" </dev/tty)
  if [[ $? -eq 0 && -n $cmd ]]; then
    BUFFER=$cmd
    CURSOR=${#BUFFER}
  fi
  zle reset-prompt
}
zle -N _aisha_widget
bindkey "${AISHA_HOTKEY:-^ }" _aisha_widget

# History hook: fire-and-forget to the daemon via zsocket (no fork).
# Skips `ai …`, commands with a leading space, and HISTORY_IGNORE matches.
# Falls back to `aisha record` (forks) when the daemon is not running.
if zmodload zsh/net/socket 2>/dev/null; then
  typeset -g _aisha_last=
  _aisha_preexec() { _aisha_last=$1 }
  _aisha_precmd() {
    local ex=$? c=$_aisha_last
    _aisha_last=
    [[ -z $c || $c == ' '* || $c == (ai|aisha|_aisha_ai)(| *) ]] && return
    [[ -n $HISTORY_IGNORE && $c == ${~HISTORY_IGNORE} ]] && return
    if ! zsocket $_AISHA_SOCK 2>/dev/null; then
      # Daemon down: record via the CLI, which starts it.
      command aisha record --exit $ex --cwd "$PWD" -- "$c" >/dev/null 2>&1 &!
      return
    fi
    local fd=$REPLY q=$PWD
    c=${c//\\/\\\\}; c=${c//\"/\\\"}; c=${c//$'\n'/\\n}; c=${c//$'\t'/\\t}
    q=${q//\\/\\\\}; q=${q//\"/\\\"}
    print -r -u $fd -- "{\"type\":\"record\",\"cmd\":\"$c\",\"exit\":$ex,\"cwd\":\"$q\",\"session\":\"$AISHA_SESSION\",\"ts\":$EPOCHSECONDS}" 2>/dev/null
    exec {fd}>&-
  }
  zmodload zsh/datetime 2>/dev/null
  autoload -Uz add-zsh-hook
  add-zsh-hook preexec _aisha_preexec
  precmd_functions=(_aisha_precmd ${precmd_functions:#_aisha_precmd})
fi
