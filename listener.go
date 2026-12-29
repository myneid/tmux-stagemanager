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
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type notice struct{ title, msg string }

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
	if f["app"] != "ClawChat" || f["state"] != "done" {
		return notice{}, false
	}
	title, ok := decode(f["title"], 48)
	if !ok {
		return notice{}, false
	}
	if title == "" {
		title = "Claw Chat"
	}
	msg, ok := decode(f["msg"], 120)
	return notice{title, msg}, ok && strings.TrimSpace(msg) != ""
}

// Read incrementally; never retain the pane transcript. Ignore escaped OSC
// inside tmux DCS passthrough, which already has a terminal recipient.
func scan(in io.Reader, emit func(notice)) {
	r := bufio.NewReader(in)
	const prefix = "\033]7501;"
	var b []byte
	for {
		c, err := r.ReadByte()
		if err != nil {
			return
		}
		if c == 27 {
			if len(b) >= len(prefix) {
				if next, _ := r.Peek(1); len(next) > 0 && next[0] == '\\' {
					r.Discard(1)
					c = 7
				}
			}
			if c == 27 {
				b = b[:0]
				if next, _ := r.Peek(1); len(next) > 0 && next[0] == 27 {
					r.Discard(1)
					continue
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
			if n, ok := parse(string(b[len(prefix):])); ok {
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
			tm("set-option", "-pF", "-t", p, "@stage_unread", "#{e|+|:#{?@stage_unread,#{@stage_unread},0},1}")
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
	scan(os.Stdin, func(n notice) {
		select {
		case q <- n:
		default:
		}
	})
	close(q)
	<-done
	return nil
}
