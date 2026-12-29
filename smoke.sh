#!/bin/bash
set -eu
d=$(mktemp -d /tmp/stagemanager.XXXXXXXX)
unset TMUX TMUX_PANE
t(){ tmux -S "$d/s" "$@"; }
t -f /dev/null new-session -d -s demo -n chat -x 100 -y 28 'exec /bin/sh -i'
trap 't kill-server || :' EXIT
export TMUX="$d/s,$(t display -p '#{pid}'),0"
t new-window -d -n code 'exec /bin/sh -i'
t new-session -d -s work -n mail 'exec /bin/sh -i'
printf '#!/bin/sh\nprintf "%%s\\n" "$@" >> %s/log\n' "$d" > "$d/mock"
chmod +x "$d/mock"
t set -g mouse on
python3 -c 'import os,pty,sys; os.environ.pop("TMUX",None); os.environ["TERM"]="xterm-256color"; pty.spawn(["tmux","-S",sys.argv[1],"attach","-t","demo"])' "$d/s" < <(sleep 12) >/dev/null &
sleep .4
tty=$(t list-clients -F "#{client_tty}")
test -n "$tty"
./tmux-stagemanager toggle %0 "$tty"
./tmux-stagemanager listen %0 "$d/mock"
sleep .5
t list-panes -a -F '#{pane_id} #{pane_width} #{pane_pipe} #{@osc7501_bell} #{@stage_view} #{pane_current_command}'
t send-keys -t %0 -l "printf '\033]7501;state=done:app=ClawChat:msg=SGVsbG8=\033\\134'"
t send-keys -t %0 Enter
sleep 1
t capture-pane -pt %3 |head -6
cat "$d/log"
field(){ t display -pt "$1" "$2"; }
test "$(field %0 '#{@stage_unread}')" = 1
test "$(field %2 '#{@stage_unread}#{@osc7501_bell}')" = ""
test "$(field %0 '#{@osc7501_bell}')" = on
test "$(tail -1 "$d/log")" = Hello
t pipe-pane -t %1 "cat > '$d/existing'"
if ./tmux-stagemanager listen %1;then exit 1; fi
t send -t %1 'echo original' Enter
t resize-pane -t %3 -x 24
sleep .8
click(){ t send -t %3 -l "$(printf '\033[<0;%s;%sM' "$1" "$2")"; sleep .9; }
t capture-pane -pt %3 | grep -q '? Options'
t send -t %3 -l '?'
sleep .2
t capture-pane -pt %3 | grep -q 'Clock on'
t send -t %3 -l '?'
sleep .2
t set -pu -t %0 @stage_unread
sleep .35
# Set and click within one server command queue, before the next poll.
t set -pt %0 @stage_unread 1 \; send -t %3 -l "$(printf '\033[<0;5;2M')"
sleep .3
test "$(field %0 '#{@stage_unread}')" = ''
t set -pt %0 @stage_unread 1
t send -t %0 -l "printf '\033Ptmux;\033\033]7501;state=working:app=claude:progress=40\007\033\134'"
t send -t %0 Enter
sleep .45
test "$(field %0 '#{@stage_status}')" = '40%'
t capture-pane -pt %3 | grep -q '40%'
test "$(wc -l < "$d/log" | tr -d ' ')" = 6
click 5 3
t list-clients -F '#{client_tty} #{session_name} #{window_name}'
t list-panes -a -F '#{pane_id} #{window_name} #{pane_width}'
test "$(field %3 '#{window_name} #{pane_width}')" = 'code 24'
click 1 4
if t capture-pane -pt %3 |grep -q mail;then exit 1;fi
click 1 4
click 5 5
test "$(field %3 '#{session_name}')" = work
click 5 2
test "$(field %3 '#{window_name}')" = chat
test "$(field %0 '#{@stage_unread}')" = ''
grep -q original "$d/existing"
./tmux-stagemanager toggle %0
sleep .9
test "$(t list-panes -a -F '#{pane_id}'|wc -l|tr -d ' ')" = 3
test "$(field %0 '#{pane_pipe}')" = 1
echo PASS
