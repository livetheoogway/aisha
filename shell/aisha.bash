# AIShA bash integration. Load with: eval "$(aisha init bash)"
# Hotkey: set AISHA_HOTKEY before eval (readline syntax, default "\C-@" = Ctrl+Space).
# bash cannot prefill the next prompt, so `ai <text>` puts the command in
# history: press Up to edit it. The hotkey (bash 4+) fills the line directly.

export AISHA_SESSION=${AISHA_SESSION:-$$-$RANDOM$RANDOM}

_aisha_ai() {
  local cmd
  cmd=$(command aisha ask --shell bash -- "$*") || return
  [[ -n $cmd ]] || return
  history -s -- "$cmd"
  printf '\e[2m%s  (↑ to edit)\e[0m\n' "$cmd" >&2
}
alias ai='set -f; _aisha_ai_noglob'
_aisha_ai_noglob() { set +f; _aisha_ai "$@"; }

_aisha_cli() {
  case $1 in
    ask|init|daemon|setup|record|version|help|-*) command aisha "$@" ;;
    *) _aisha_ai "$@" ;;
  esac
}
alias aisha='set -f; _aisha_cli_noglob'
_aisha_cli_noglob() { set +f; _aisha_cli "$@"; }

if (( BASH_VERSINFO[0] >= 4 )); then
  _aisha_widget() {
    [[ -z $READLINE_LINE ]] && return
    local cmd
    cmd=$(command aisha ask --shell bash --buffer "$READLINE_LINE" -- "$READLINE_LINE" </dev/tty)
    if [[ $? -eq 0 && -n $cmd ]]; then
      READLINE_LINE=$cmd
      READLINE_POINT=${#cmd}
    fi
  }
  bind -x "\"${AISHA_HOTKEY:-\\C-@}\": _aisha_widget"
fi

# History hook: send each new history entry to the daemon in the background.
_aisha_last_hist=
_aisha_precmd() {
  local ex=$? n c
  read -r n c <<<"$(HISTTIMEFORMAT= builtin history 1)"
  if [[ -n $n && $n != "$_aisha_last_hist" ]]; then
    _aisha_last_hist=$n
    case $c in
      ''|ai|ai\ *|aisha|aisha\ *|_aisha_*) ;;
      *) (command aisha record --exit "$ex" --cwd "$PWD" -- "$c" >/dev/null 2>&1 &) ;;
    esac
  fi
  return $ex
}
if [[ ${PROMPT_COMMAND[*]} != *_aisha_precmd* ]]; then
  PROMPT_COMMAND="_aisha_precmd${PROMPT_COMMAND:+;$PROMPT_COMMAND}"
fi
