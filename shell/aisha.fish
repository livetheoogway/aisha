# AIShA fish integration. Load with: aisha init fish | source
# Hotkey: set AISHA_HOTKEY before sourcing (fish bind syntax, default ctrl-space).

set -q AISHA_SESSION; or set -gx AISHA_SESSION (random)(random)

function _aisha_ask
    set -l cmd (command aisha ask --shell fish $argv); or return 1
    test -n "$cmd"; or return 1
    printf "%s\n" $cmd
end

# `ai <text>`: the command replaces the next prompt's buffer.
function ai --description 'AIShA: describe a command'
    set -l cmd (_aisha_ask -- (string join ' ' -- $argv)); or return
    set -g _aisha_pending $cmd
end

function aisha
    switch "$argv[1]"
        case ask init daemon setup record version help '-*'
            command aisha $argv
        case '*'
            ai $argv
    end
end

function _aisha_fill --on-event fish_prompt
    set -q _aisha_pending; or return
    set -l cmd $_aisha_pending
    set -e _aisha_pending
    commandline -r -- $cmd
end

function _aisha_widget
    set -l buf (commandline)
    test -n "$buf"; or return
    set -l cmd (_aisha_ask --buffer "$buf" -- "$buf" </dev/tty); or begin
        commandline -f repaint
        return
    end
    commandline -r -- $cmd
    commandline -f end-of-line repaint
end

if set -q AISHA_HOTKEY
    bind $AISHA_HOTKEY _aisha_widget
else if test (string split . $version)[1] -ge 4
    bind ctrl-space _aisha_widget
else
    bind -k nul _aisha_widget
end

# History hook.
function _aisha_postexec --on-event fish_postexec
    set -l ex $status
    set -l c (string trim -- $argv[1])
    test -n "$c"; or return
    string match -qr '^(ai|aisha)(\s|$)' -- $c; and return
    string match -q ' *' -- $argv[1]; and return
    command aisha record --exit $ex --cwd $PWD -- $c >/dev/null 2>&1 &
    disown 2>/dev/null
end
