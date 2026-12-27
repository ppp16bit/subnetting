package ui

import (
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func movingModel(mode ColorMode) Model {
	m := newModel(newRenderer(io.Discard, mode, false))
	m.motion.enabled = true
	return m
}

func TestMotionNeverChangesLayoutBounds(t *testing.T) {
	for _, input := range []string{"", "192.168", "192.168.1.1/24", "2001:db8::1/65"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			for _, size := range [][2]int{{18, 12}, {24, 20}, {40, 24}, {44, 30}, {80, 24}, {100, 40}, {200, 70}} {
				for _, keys := range []string{"", "l", "ls", "?"} {
					checkMotionLayout(t, input, size, keys)
				}
			}
		})
	}
}

func checkMotionLayout(t *testing.T, input string, size [2]int, keys string) {
	t.Helper()
	m := movingModel(ColorNever)
	m.input.SetValue(input)
	m = m.calculate()
	m.motion = m.motion.emit(true)
	for _, r := range keys {
		m = key(m, r)
	}
	m = updateModel(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
	still := m
	still.motion.enabled = false
	still = still.refreshViewport()
	overflows := still.viewport.TotalLineCount() > still.viewport.Height
	for _, clock := range []float64{0, 0.02, 0.1, 0.2, 0.5, 3} {
		m.motion.clock = clock
		if view := m.View(); lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
			t.Fatalf("overflow size=%v keys=%q", size, keys)
		}
		moving := m.refreshViewport()
		if clock > transitionSeconds && (moving.viewport.TotalLineCount() > moving.viewport.Height) != overflows {
			t.Fatalf("particles changed scrolling size=%v keys=%q", size, keys)
		}
		if size[0] > 40 && !strings.Contains(m.topView(), m.family()) {
			t.Fatal("strip displaced the family badge")
		}
	}
}

func TestMotionLoop(t *testing.T) {
	m := updateModel(movingModel(ColorNever), tea.WindowSizeMsg{Width: 80, Height: 40})
	before := m.View()
	next, cmd := m.Update(m.motion.nextTick())
	m = next.(Model)
	for i := 0; i < 10; i++ {
		m = updateModel(m, m.motion.nextTick())
	}
	if cmd == nil || m.View() == before {
		t.Fatal("animation did not advance")
	}
	m = key(m, 'm')
	if m.motion.enabled || m.input.Value() != "" {
		t.Fatal("M did not stop the animation")
	}
	if _, cmd := m.Update(motionTick{}); cmd != nil {
		t.Fatal("stopped animation kept ticking")
	}
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	m = next.(Model)
	if !m.motion.enabled || cmd == nil {
		t.Fatal("M did not restart the animation")
	}
	if _, cmd := m.Update(motionTick{loop: m.motion.loop - 1}); cmd != nil {
		t.Fatal("stale tick started a second loop")
	}
}

func TestBurstsExpire(t *testing.T) {
	m := typeInput(movingModel(ColorNever), "10.0.0.0/8")
	if n := len(m.motion.bursts); n == 0 || !m.motion.bursts[n-1].large {
		t.Fatal("valid network did not emit a large burst")
	}
	for i := 0; i < 3*framesPerSecond; i++ {
		m = updateModel(m, m.motion.nextTick())
	}
	if len(m.motion.bursts) != 0 {
		t.Fatal("bursts accumulated")
	}
}

func TestSuggestedChildPrefixFollowsNetwork(t *testing.T) {
	m := key(typeInput(testModel(), "fd00::/48"), 's')
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typeInput(m, "10.0.0.0/24")
	if m.target.Value() != "/25" || m.splitErr != nil {
		t.Fatalf("stale suggestion %s: %v", m.target.Value(), m.splitErr)
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typeInput(m, "/28")
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyShiftTab})
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typeInput(m, "10.0.0.0/16")
	if m.target.Value() != "/28" {
		t.Fatal("replaced the prefix chosen by the user")
	}
}

func BenchmarkAnimatedView(b *testing.B) {
	m := typeInput(movingModel(ColorAlways), "10.0.0.0/24")
	m = updateModel(m, tea.WindowSizeMsg{Width: 120, Height: 50})
	m.motion.clock = 5
	for i := 0; i < b.N; i++ {
		_ = m.View()
	}
}
