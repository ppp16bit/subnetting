package cli

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/ppp16bit/subnetting/internal/ui"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		text string
		tui  bool
	}{
		{nil, 0, "", true},
		{[]string{"--color=never"}, 0, "", true},
		{[]string{"--help"}, 0, "IPv4 and IPv6", false},
		{[]string{"2001:db8::/32"}, 0, "79228162514264337593543950336", false},
		{[]string{"fd00::/8"}, 0, "1329227995784915872903807060280344576", false},
		{[]string{"2001:db8::1/64", "--expanded"}, 0, "2001:0db8:0000:0000:0000:0000:0000:0001", false},
		{[]string{"192.168.1.1/24"}, 0, "254", false},
		{[]string{"192.168.1.1/31"}, 0, "Broadcast:           N/A", false},
		{[]string{"192.168.1.1/24", "--color=always"}, 0, "NETWORK DETAILS", false},
		{[]string{"192.168.1.1/24", "--color=always", "--plain"}, 0, "Address family:", false},
		{[]string{"::/64", "--color=always", "--split=65", "--limit=1"}, 0, "--offset 1", false},
		{[]string{"--no-motion"}, 0, "", true},
		{[]string{"--plain"}, 2, "", false},
		{[]string{"2001:db8:1234::/48", "--split", "/64", "--limit=1"}, 0, "--offset 1", false},
		{[]string{"::/0", "--split=128", "--offset=340282366920938463463374607431768211455"}, 0, "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128", false},
		{[]string{"::/129"}, 2, "", false},
		{[]string{"--nope"}, 2, "", false},
		{[]string{"--color=wrong"}, 2, "", false},
		{[]string{"--color"}, 2, "", false},
		{[]string{"--split", "/64"}, 2, "", false},
		{[]string{"::/64", "--offset=0"}, 2, "", false},
		{[]string{"::/64", "--split=32"}, 2, "", false},
		{[]string{"::/64", "--split=129"}, 2, "", false},
		{[]string{"::/64", "--split=a"}, 2, "", false},
		{[]string{"::/64", "--split=65", "--offset=2"}, 2, "", false},
		{[]string{"::/64", "--split=65", "--offset=-1"}, 2, "", false},
		{[]string{"::/64", "--split=65", "--limit=0"}, 2, "", false},
		{[]string{"::/64", "--split=65", "--limit=1001"}, 2, "", false},
		{[]string{"::/64", "192.0.2.1/24"}, 2, "", false},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var out, stderr bytes.Buffer
			launched := false
			code := run(tc.args, &out, &stderr, func(config ui.Config) error { launched = true; return nil })
			if code != tc.code || launched != tc.tui || !strings.Contains(out.String(), tc.text) {
				t.Fatalf("code=%d launched=%v out=%q err=%q", code, launched, out.String(), stderr.String())
			}
			if code == 2 && stderr.Len() == 0 {
				t.Fatal("missing error")
			}
			if len(tc.args) > 0 && strings.Contains(tc.args[0], ":") && code == 0 {
				for _, label := range []string{"Broadcast:", "Usable hosts:", "First usable:"} {
					if strings.Contains(out.String(), label) {
						t.Fatal(out.String())
					}
				}
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }
func TestFailures(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"::/0"}} {
		if code := run(args, failingWriter{}, io.Discard, func(ui.Config) error { return nil }); code != 1 {
			t.Fatal(code)
		}
	}
	if code := run(nil, io.Discard, io.Discard, func(ui.Config) error { return errors.New("terminal failed") }); code != 1 {
		t.Fatal(code)
	}
}

func TestMotionFlag(t *testing.T) {
	for _, args := range [][]string{nil, {"--no-motion"}} {
		var got ui.Config
		run(args, io.Discard, io.Discard, func(config ui.Config) error { got = config; return nil })
		if got.Motion != (len(args) == 0) {
			t.Fatal(args, got)
		}
	}
}
