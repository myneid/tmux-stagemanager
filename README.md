# tmux-stagemanager

Go 1.22+, tmux (tested on macOS 3.5a), stty. No downloaded dependencies.
Build with go build . and test with go test ./... and bash smoke.sh.
The smoke test creates an isolated server, a mock receiver and temporary files under /tmp.
No configuration is loaded into your normal server.

## Try it separately
From a **new terminal outside tmux** in this directory:

    tmux -L stage-demo -f /dev/null new-session -s demo -n chat

Inside that demo:

    tmux set -g mouse on
    tmux new-window -d -n editor
    tmux new-session -d -s work -n mail
    ./tmux-stagemanager toggle

Drag the pane border, click a window or session name, click the triangle to fold,
or scroll. q inside the sidebar closes it. Optional binding in a test session:

    tmux bind-key T run-shell -b "$PWD/tmux-stagemanager toggle #{pane_id} '#{client_tty}'"

One ordinary left pane starts at 18 columns. It follows one attached client
by polling every 600 ms. No global hooks, mouse bindings, status or bell changes.
This is a real split: it takes space, participates in pane numbering and is visible
to other clients viewing the same window. Use one sidebar per server. Close it
before detaching or killing the last application pane. Zoom, linked windows,
tiny layouts and concurrent clients are not covered. Keep native tmux mouse on
for drag/click. Existing window indices and names are displayed as-is.

## Notifications (independent of the UI)
Only in a trusted pane with no existing pipe:

    ./tmux-stagemanager listen "$TMUX_PANE"
    printf '\033]7501;state=done:app=ClawChat:msg=SGVsbG8=\007'

This tests counts without forwarding. Counts are accepted completion events,
not mailbox unread totals. Click a window to acknowledge its active app pane,
or run ./tmux-stagemanager ack in the source pane. For a fresh pane, to enable
real ClawChat detection and forward previews to Blink **instead**:

    ./tmux-stagemanager listen "$TMUX_PANE" "$HOME/.local/bin/ring"

That mode sets pane option @osc7501_bell on. Only raw ClawChat done packets
with valid base64 text are accepted. Passthrough packets are ignored to avoid
duplicate delivery. Any program in that pane can emit a preview. A bounded
queue may drop bursts. No preview history. The reader ends with the pane;
to stop manually, only if the pipe is still ours, use tmux pipe-pane -t "$TMUX_PANE".
Never run that stop command on another program's pipe. No Tabby migration
or automatic installation. No real device delivery tested.
