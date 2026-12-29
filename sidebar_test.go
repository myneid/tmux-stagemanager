package main

import (
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestStatus(t *testing.T) {
	for state, want := range map[string]string{"working:progress=34": "34%", "working": "work", "blocked:kind=permission": "wait", "done": "done", "error": "err", "idle": "", "clear": ""} {
		packet := "\033]7501;app=claude:state=" + state + "\033\\"
		wrapped := "\033Ptmux;" + strings.ReplaceAll(packet, "\033", "\033\033") + "\033\\"
		var results []notice
		scan(iotest.OneByteReader(strings.NewReader(packet+wrapped)), func(n notice) { results = append(results, n) })
		if len(results) != 2 {
			t.Fatal(state, results)
		}
		for _, n := range results {
			if !n.update || n.status != want || n.msg != "" {
				t.Fatal(state, n)
			}
		}
	}
}
func TestFooter(t *testing.T) {
	now := time.Date(2026, 12, 29, 17, 22, 0, 0, time.UTC)
	var o options
	n, s := o.footer(24, 18, now)
	if n != 21 || !strings.Contains(s, "17:22") || !strings.Contains(s, "Tue Dec 29") {
		t.Fatal(s)
	}
	o.handle(event{y: 22}, n, "")
	n, s = o.footer(24, 18, now)
	if !strings.Contains(s, "Clock on") {
		t.Fatal(s)
	}
	o.handle(event{key: 't'}, n, "")
	o.handle(event{key: '?'}, n, "")
	_, s = o.footer(24, 18, now)
	if !strings.Contains(s, "5:22 PM") {
		t.Fatal(s)
	}
}
