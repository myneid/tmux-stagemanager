package main

import (
	"strings"
	"testing"
	"testing/iotest"
)

func TestOSC(t *testing.T) {
	const start = "\033]7501;state=done:app=ClawChat:"
	const msg = "msg=SGVsbG8g4pyT"
	for _, end := range []string{"\007", "\033\\"} {
		valid := start + msg + end
		input := "noise\033Ptmux;\033" + valid + "\033\\" + start + "msg=AA==" + end + start + "msg=@@" + end + start + "state=done:" + msg + end + start + strings.Repeat("x", 8192) + end + valid + valid
		var got []notice
		scan(iotest.OneByteReader(strings.NewReader(input)), func(n notice) { got = append(got, n) })
		if len(got) != 2 || got[0].msg != "Hello ✓" || got[1].title != "Claw Chat" {
			t.Fatal(got)
		}
	}
}
func TestLabel(t *testing.T) {
	if strings.Contains(render([]row{{label: "demo\033]0;evil\a"}}, nil, 18), "\033]") {
		t.Fatal("unsafe label")
	}
}

func TestPrimaryCount(t *testing.T) {
	prefix := "\033]7501;state=count:id=elitemail-primary:app=EliteMail:count="
	wrap := func(s string) string { return "\033Ptmux;" + strings.ReplaceAll(s, "\033", "\033\033") + "\033\\" }
	packet := func(n string) string { return prefix + n + "\033\\" }
	var got []notice
	scan(strings.NewReader(wrap(packet("123"))+"\033]7501;state=done:id=elitemail:app=EliteMail\a\033]7501;state=clear:id=elitemail\a"+packet("-1")+packet("0")), func(n notice) { got = append(got, n) })
	if len(got) != 2 || !got[0].update || got[0].status != "123" || !got[1].update || got[1].status != "" {
		t.Fatal(got)
	}
}

func TestNewsCount(t *testing.T) {
	prefix := "state=count:id=nnw-unread:app=nnw:count="
	for n, want := range map[string]string{"0": "", "103": "103"} {
		v, ok := parse(prefix + n)
		if !ok || !v.update || v.status != want {
			t.Fatal(v)
		}
	}
	if _, ok := parse("state=count:id=elitemail-primary:app=nnw:count=9"); ok {
		t.Fatal("mixed identity")
	}
}
