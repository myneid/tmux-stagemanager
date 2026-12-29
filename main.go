package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var self, _ = os.Executable()
var socket string

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func tm(a ...string) (string, error) {
	if socket != "" {
		a = append([]string{"-S", socket}, a...)
	}
	cmd := exec.Command("tmux", a...)
	cmd.Stderr = os.Stderr
	out, e := cmd.Output()
	return strings.TrimSuffix(string(out), "\n"), e
}
func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run(a []string) error {
	if len(a) == 4 && a[0] == "receive" {
		socket = a[3]
		return receive("%"+a[1], a[2])
	}
	if len(a) == 2 && a[0] == "view" {
		return view(os.Getenv("TMUX_PANE"), a[1])
	}
	if len(a) > 0 && len(a) <= 3 {
		p := os.Getenv("TMUX_PANE")
		if len(a) > 1 {
			p = a[1]
		}
		if !regexp.MustCompile("^%[0-9]+$").MatchString(p) {
			return errors.New("specify a pane ID like %3")
		}
		var e error
		socket, e = tm("display-message", "-p", "-t", p, "#{socket_path}")
		if e != nil {
			return e
		}
		extra := ""
		if len(a) == 3 {
			extra = a[2]
		}
		switch a[0] {
		case "listen":
			return listen(p, extra)
		case "ack":
			_, e = tm("set-option", "-pu", "-t", p, "@stage_unread")
			return e
		case "toggle":
			out, e := tm("list-panes", "-t", p, "-F", "#{pane_id} #{@stage_view}")
			if e != nil {
				return e
			}
			for _, line := range strings.Split(out, "\n") {
				if id, ok := strings.CutSuffix(line, " 1"); ok {
					_, e = tm("set-option", "-p", "-t", id, "@stage_close", "1")
					return e
				}
			}
			if extra == "" {
				extra, _ = tm("display-message", "-p", "-t", p, "#{client_tty}")
			}
			_, e = tm("split-window", "-bfhd", "-l", "18", "-t", p, self, "view", extra)
			return e
		}
	}
	return errors.New("usage: tmux-stagemanager toggle [PANE [CLIENT_TTY]] | listen PANE [ABSOLUTE_RING_PATH] | ack [PANE]")
}

type row struct {
	sid, wid, pane, label string
	count                 int
	active                bool
	status                string
}

func num(v string) int { n, _ := strconv.Atoi(v); return n }
func clean(v string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, v)
}
func clip(v string, w int) string {
	for i, r := range v {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		w--
		if r >= 0x1100 && (r <= 0x115f || r >= 0x2e80) {
			w--
		}
		if w < 0 {
			return v[:i]
		}
	}
	return v
}
func render(rows []row, fold map[string]bool, w int) string {
	var b strings.Builder
	b.WriteString("\033[H\033[J")
	for i, r := range rows {
		prefix, color := "  ", "\033[38;5;250m"
		if r.wid == "" {
			prefix = "▾ "
			if fold[r.sid] {
				prefix = "▸ "
			}
			color = "\033[1;38;5;80m"
		} else if r.active {
			prefix = "› "
			color = "\033[1;38;5;231;48;5;24m"
		}
		badge := ""
		if r.count > 0 {
			badge = fmt.Sprintf(" %d", r.count)
		}
		if r.status != "" && len(r.status)+len(badge)+4 <= w {
			badge = " " + r.status + badge
		}
		fmt.Fprintf(&b, "\033[%d;1H%s\033[K%s%s", i+1, color, prefix, clip(clean(r.label), w-2-len(badge)))
		if badge != "" && w > len(badge)+2 {
			fmt.Fprintf(&b, "\033[%dG\033[1;38;5;215m%s", w-len(badge)+1, badge)
		}
		b.WriteString("\033[0m")
	}
	return b.String()
}
func stty(a ...string) (string, error) {
	cmd := exec.Command("stty", a...)
	cmd.Stdin = os.Stdin
	b, e := cmd.Output()
	return strings.TrimSpace(string(b)), e
}

type event struct {
	key  byte
	x, y int
}

func input(ch chan event) {
	r := bufio.NewReader(os.Stdin)
	for {
		c, e := r.ReadByte()
		if e != nil {
			close(ch)
			return
		}
		if c != 27 {
			ch <- event{key: c}
			continue
		}
		if a, _ := r.ReadByte(); a != '[' {
			continue
		}
		if a, _ := r.ReadByte(); a != '<' {
			continue
		}
		var packet []byte
		for len(packet) < 32 {
			a, e := r.ReadByte()
			if e != nil {
				return
			}
			if a == 'm' {
				break
			}
			if a == 'M' {
				var button, x, y int
				if n, _ := fmt.Sscanf(string(packet), "%d;%d;%d", &button, &x, &y); n == 3 && button <= 65 {
					ch <- event{byte(button), x, y}
				}
				break
			}
			packet = append(packet, a)
		}
	}
}
func view(p, client string) error {
	old, e := stty("-g")
	if e != nil {
		return e
	}
	if _, e = stty("raw", "-echo"); e != nil {
		return e
	}
	defer stty(old)
	fmt.Print("\033[?25l\033[?1000h\033[?1006h\033[?7l")
	defer fmt.Print("\033[?7h\033[?1006l\033[?1000l\033[?25h\033[0m")
	if _, e = tm("set-option", "-p", "-t", p, "@stage_view", "1"); e != nil {
		return e
	}
	ch := make(chan event)
	go input(ch)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	fold := map[string]bool{}
	var opts options
	previous := ""
	offset := 0
	last := ""
	for {
		out, e := tm("list-panes", "-a", "-F", "#{session_id}\t#{window_id}\t#{pane_id}\t#{window_index}\t#{window_active}\t#{pane_active}\t#{pane_width}\t#{pane_height}\t#{@stage_close}\t#{@stage_unread}\t#{@stage_view}\t#{@stage_status}\t#{pane_current_command}\t#{session_name}\t#{window_name}", ";", "list-clients", "-F", "client\t#{client_tty}\t#{session_id}\t#{window_id}")
		if e != nil {
			return e
		}
		var sid, wid, cs, cw string
		selected := map[string]bool{}
		var all []row
		w, h, head := 0, 0, -1
		for _, line := range strings.Split(out, "\n") {
			f := strings.SplitN(line, "\t", 15)
			if len(f) == 4 && f[0] == "client" && f[1] == client {
				cs, cw = f[2], f[3]
				continue
			}
			if len(f) != 15 {
				continue
			}
			if f[2] == p {
				if f[8] == "1" {
					return nil
				}
				sid, wid, w, h = f[0], f[1], num(f[6]), num(f[7])
				continue
			}
			if f[10] == "1" {
				continue
			}
			if f[4] == "1" {
				selected[f[1]] = true
			}
			if head < 0 || all[head].sid != f[0] {
				head = len(all)
				all = append(all, row{sid: f[0], label: f[13]})
			}
			status := clean(f[11])
			if status == "" && strings.EqualFold(f[12], "claude") {
				status = "CLI"
			}
			if opts.hideStatus {
				status = ""
			}
			n := num(f[9])
			all[head].count += n
			i := len(all) - 1
			if all[i].wid != f[1] {
				all = append(all, row{f[0], f[1], f[2], f[3] + " " + f[14], n, false, status})
			} else {
				all[i].count += n
				if f[5] == "1" {
					all[i].pane = f[2]
					all[i].status = status
				}
			}
		}
		if h == 0 {
			return nil
		}
		if cw != "" && previous != "" && cw != previous {
			for _, r := range all {
				if r.sid == cs && r.wid == cw && r.count > 0 {
					tm("set-option", "-pu", "-t", r.pane, "@stage_unread")
					break
				}
			}
		}
		previous = cw
		if cw != "" && cw != wid {
			for _, r := range all {
				if r.sid == cs && r.wid == cw {
					if _, e = tm("join-pane", "-bfhd", "-s", p, "-t", r.pane, "-l", strconv.Itoa(w)); e != nil {
						return e
					}
					break
				}
			}
		}
		active := ""
		var rows []row
		for _, r := range all {
			r.active = r.sid == sid && r.wid == wid
			if r.active {
				active = r.pane
			}
			if r.wid == "" || !fold[r.sid] {
				rows = append(rows, r)
			}
		}
		h, footer := opts.footer(h, w, time.Now())
		offset = max(0, min(offset, len(rows)-h))
		rows = rows[offset:min(offset+h, len(rows))]
		screen := render(rows, fold, w) + footer
		if screen != last {
			fmt.Print(screen)
			last = screen
		}
		select {
		case <-tick.C:
		case ev, ok := <-ch:
			if !ok || ev.key == 'q' || ev.key == 3 {
				return nil
			}
			if opts.handle(ev, h, active) {
				continue
			}
			if ev.key == 64 || ev.key == 'k' {
				offset--
			} else if ev.key == 65 || ev.key == 'j' {
				offset++
			} else if ev.key == 0 && ev.y > 0 && ev.y <= len(rows) {
				r := rows[ev.y-1]
				if r.wid == "" && ev.x <= 2 {
					fold[r.sid] = !fold[r.sid]
					continue
				}
				if r.wid == "" {
					for _, candidate := range all {
						if candidate.sid == r.sid && candidate.wid != "" && selected[candidate.wid] {
							r = candidate
							break
						}
					}
				}
				if err := activate(p, client, wid, w, r); err != nil {
					tm("display-message", "StageManager: cannot switch window")
				} else {
					previous = r.wid
				}
			}
		}
	}
}
