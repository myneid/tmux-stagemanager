package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type notice struct {
	title, msg, status string
	update             bool
}

func decode(s string, n int) (string, bool) {
	b, e := base64.StdEncoding.Strict().DecodeString(s)
	v := string(b)
	return v, e == nil && utf8.Valid(b) && utf8.RuneCount(b) <= n && strings.IndexFunc(v, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}
func parse(s string) (notice, bool) {
	f := map[string]string{}
	for _, p := range strings.Split(s, ":") {
		k, v, ok := strings.Cut(p, "=")
		if _, dup := f[k]; dup || !ok {
			return notice{}, false
		}
		f[k] = v
	}
	// Absolute unread totals are independent of transient done/clear alerts.
	if f["id"] == "elitemail" && (f["state"] == "clear" || f["state"] == "done") {
		return notice{}, false
	}
	if f["state"] == "count" {
		n, e := strconv.ParseUint(f["count"], 10, 32)
		mail := f["app"] == "EliteMail" && f["id"] == "elitemail-primary"
		news := f["app"] == "nnw" && f["id"] == "nnw-unread"
		if e != nil || (!mail && !news) {
			return notice{}, false
		}
		v := ""
		if n > 0 {
			v = strconv.FormatUint(n, 10)
		}
		return notice{status: v, update: true}, true
	}
	if f["app"] != "ClawChat" || f["state"] != "done" {
		var v string
		switch f["state"] {
		case "working":
			v = "work"
			if n, e := strconv.Atoi(f["progress"]); e == nil && n >= 0 && n <= 100 {
				v = strconv.Itoa(n) + "%"
			}
		case "blocked":
			v = "wait"
		case "done":
			v = "done"
		case "error":
			v = "err"
		case "idle", "clear":
		default:
			return notice{}, false
		}
		return notice{status: v, update: true}, true
	}
	title, ok := decode(f["title"], 48)
	if !ok {
		return notice{}, false
	}
	if title == "" {
		title = "Claw Chat"
	}
	msg, ok := decode(f["msg"], 120)
	return notice{title: title, msg: msg}, ok && strings.TrimSpace(msg) != ""
}

// Read incrementally; never retain the pane transcript. Ignore escaped OSC
// for notification delivery, but observe wrapped status changes locally.
func scan(in io.Reader, emit func(notice)) {
	r := bufio.NewReader(in)
	const prefix = "\033]7501;"
	wrapped := false
	var b []byte
	for {
		c, err := r.ReadByte()
		if err != nil {
			return
		}
		if c == 27 {
			if len(b) >= len(prefix) {
				if wrapped {
					if pair, _ := r.Peek(2); len(pair) == 2 && pair[0] == 27 && pair[1] == '\\' {
						r.Discard(1)
					}
				}
				if next, _ := r.Peek(1); len(next) > 0 && next[0] == '\\' {
					r.Discard(1)
					c = 7
				}
			}
			if c == 27 {
				b = b[:0]
				wrapped = false
				if next, _ := r.Peek(1); len(next) > 0 && next[0] == 27 {
					r.Discard(1)
					wrapped = true
				}
			}
		}
		if len(b) < len(prefix) {
			if c == prefix[len(b)] {
				b = append(b, c)
			} else {
				b = b[:0]
			}
		} else if c == 7 {
			if n, ok := parse(string(b[len(prefix):])); ok && (!wrapped || n.update) {
				emit(n)
			}
			b = b[:0]
		} else if len(b) < 4096 {
			b = append(b, c)
		} else {
			b = b[:0]
		}
	}
}
func listen(p, ring string) error {
	if ring != "" && !filepath.IsAbs(ring) {
		return errors.New("use an absolute ring path")
	}
	busy, err := tm("display-message", "-p", "-t", p, "#{pane_pipe}")
	if err != nil {
		return err
	}
	if busy != "0" {
		return errors.New("pane already piped; left untouched")
	}
	// Recheck within the server's command queue.
	cmd := "exec " + quote(self) + " receive " + quote(p[1:]) + " " + quote(ring) + " " + quote(socket)
	_, err = tm("if-shell", "-F", "-t", p, "#{pane_pipe}", "display-message 'StageManager: pipe busy'", "pipe-pane -O -t "+p+" "+quote(cmd))
	return err
}
func receive(p, ring string) error {
	os.Setenv("TMUX_PANE", p)
	if ring != "" {
		old, e := tm("display-message", "-p", "-t", p, "#{@osc7501_bell}")
		if e != nil {
			return e
		}
		if old != "on" {
			if _, e = tm("set-option", "-p", "-t", p, "@osc7501_bell", "on"); e != nil {
				return e
			}
			defer func() {
				if old == "" {
					tm("set-option", "-pu", "-t", p, "@osc7501_bell")
				} else {
					tm("set-option", "-p", "-t", p, "@osc7501_bell", old)
				}
			}()
		}
	}
	q := make(chan notice, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for n := range q {

			if ring != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				cmd := exec.CommandContext(ctx, ring, "-state", "attention", "-title", n.title, "--", n.msg)
				if cmd.Run() != nil {
					tm("display-message", "StageManager: ring failed")
				}
				cancel()
				time.Sleep(time.Second)
			}
		}
	}()
	defer tm("set-option", "-pu", "-t", p, "@stage_status")
	scan(os.Stdin, func(n notice) {
		if n.update {
			tm("set-option", "-p", "-t", p, "@stage_status", n.status)
			return
		}
		tm("set-option", "-pF", "-t", p, "@stage_unread", "#{e|+|:#{?@stage_unread,#{@stage_unread},0},1}")
		if ring == "" {
			return
		}
		select {
		case q <- n:
		default:
		}
	})
	close(q)
	<-done
	return nil
}
