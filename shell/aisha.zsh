# AIShA zsh integration. Load with: eval "$(aisha init zsh)"
# Hotkey: set AISHA_HOTKEY before eval (default Ctrl+Space).

_aisha_ai() {
  local cmd
  cmd=$(command aisha ask --shell zsh -- "$*") || return
  [[ -n $cmd ]] && print -z -- "$cmd"
}
alias ai='noglob _aisha_ai'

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
