package ui

import (
	"io"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/ppp16bit/subnetting/internal/network"
)

func TestColorModes(t *testing.T) {
	for _, tc := range []struct {
		mode           ColorMode
		noColor        bool
		detected, want termenv.Profile
	}{
		{ColorAuto, false, termenv.TrueColor, termenv.TrueColor},
		{ColorAuto, true, termenv.TrueColor, termenv.Ascii},
		{ColorAlways, true, termenv.Ascii, termenv.ANSI},
		{ColorNever, false, termenv.TrueColor, termenv.Ascii},
	} {
		if got := resolveColorProfile(tc.mode, tc.noColor, tc.detected); got != tc.want {
			t.Fatal(got, tc)
		}
	}
	for _, s := range []string{"auto", "always", "never", " AUTO "} {
		if _, err := ParseColorMode(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ParseColorMode("bad"); err == nil {
		t.Fatal("accepted bad mode")
	}
	t.Setenv("NO_COLOR", "1")
	if !noColorRequested() {
		t.Fatal("ignored NO_COLOR")
	}
	t.Setenv("NO_COLOR", "")
	if noColorRequested() {
		t.Fatal("empty NO_COLOR")
	}
	n, _ := network.ParseNetwork("2001:db8::/65")
	for _, mode := range []ColorMode{ColorAlways, ColorNever} {
		styles := newStyles(newRenderer(io.Discard, mode, false))
		for _, width := range []int{18, 40, 80} {
			rendered := renderBinary(styles, n, width)
			if lipgloss.Width(rendered) > width {
				t.Fatal("binary overflow")
			}
			if strings.Contains(rendered, "\x1b[") != (mode == ColorAlways) {
				t.Fatal("wrong color mode")
			}
		}
	}
}
