package main

import (
	"fmt"
	"strings"
	"time"
)

type options struct{ menu, noClock, twelve, hideStatus bool }

func (o options) footer(h, w int, now time.Time) (int, string) {
	if h < 4 {
		return h, ""
	}
	lines := []string{"? Options"}
	if !o.noClock && h >= 6 {
		clock := "15:04"
		if o.twelve {
			clock = "3:04 PM"
		}
		lines = append(lines, now.Format("Mon Jan 2"), now.Format(clock))
	}
	if o.menu {
		lines = []string{"? Back", "C Clock " + on(!o.noClock), "T 12h " + on(o.twelve), "S Status " + on(!o.hideStatus), "L Listen here", "j/k Scroll", "q Close sidebar"}
		if len(lines) >= h {
			lines = lines[:h-1]
		}
	}
	n := h - len(lines)
	var b strings.Builder
	for i, line := range lines {
		color := "80"
		if i > 0 {
			color = "250"
		}
		fmt.Fprintf(&b, "\033[%d;1H\033[38;5;%sm%s\033[0m", n+i+1, color, clip(" "+line, w))
	}
	return n, b.String()
}
func on(v bool) string {
	if v {
		return "on"
	}
	return "off"
}
func (o *options) handle(ev event, n int, active string) bool {
	k := ev.key
	if k == 0 && ev.y > n {
		if !o.menu {
			o.menu = true
			return true
		}
		i := ev.y - n - 1
		if i >= 5 {
			return true
		}
		k = "?ctsl"[i]
	}
	if k == '?' {
		o.menu = !o.menu
		return true
	}
	if !o.menu {
		return false
	}
	switch k {
	case 'c', 'C':
		o.noClock = !o.noClock
	case 't', 'T':
		o.twelve = !o.twelve
	case 's', 'S':
		o.hideStatus = !o.hideStatus
	case 'l', 'L':
		msg := "StageManager: status listener enabled"
		if active == "" {
			msg = "StageManager: no app selected"
		} else if err := listen(active, ""); err != nil {
			msg = "StageManager: " + err.Error()
		}
		tm("display-message", msg)
	default:
		return false
	}
	return true
}

// Submit the layout change and the client switch in one tmux command queue.
// Never wait for the next poll to move the pane after a sidebar click.
func activate(p, client, wid string, w int, r row) error {
	target := r.sid + ":" + r.wid
	var args []string
	if r.wid != "" && r.wid != wid {
		args = append(args, "join-pane", "-bfhd", "-s", p, "-t", r.pane, "-l", fmt.Sprint(w), ";")
	}
	if client != "" {
		args = append(args, "switch-client", "-c", client, "-t", target)
	} else {
		args = append(args, "select-window", "-t", target)
	}
	if r.pane != "" {
		args = append(args, ";", "select-pane", "-t", r.pane, ";", "set-option", "-pu", "-t", r.pane, "@stage_unread")
	}
	_, err := tm(args...)
	if err == nil && r.wid != "" && r.wid != wid {
		// tmux applies the new client geometry at the end of the switch queue.
		_, err = tm("if-shell", "-F", "-t", p, fmt.Sprintf("#{!=:#{pane_width},%d}", w), fmt.Sprintf("resize-pane -t %s -x %d", p, w))
	}
	return err
}
