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
