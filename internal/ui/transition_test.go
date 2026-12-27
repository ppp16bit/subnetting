package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func settle(t *testing.T, m Model, check func(Model)) Model {
	t.Helper()
	for i := 0; len(m.motion.liveTransitions("")) > 0; i++ {
		if i > 60 {
			t.Fatal("transition never finished")
		}
		if check != nil {
			check(m)
		}
		// Sample the movement; checking all 45 frames per second is slow.
		m = updateModel(m, motionTick{loop: m.motion.loop, elapsed: transitionSeconds / 4.5})
	}
	return m
}

// Every window must stay inside the terminal while moving, and end in exactly
// the layout and scroll position that the TUI shows without animation.
func TestWindowsSettleOnStaticLayout(t *testing.T) {
	for _, input := range []string{"192.168.1.1/24", "fd00:1::/48"} {
		for _, size := range [][2]int{{24, 20}, {60, 30}, {80, 24}, {100, 40}, {130, 34}, {140, 60}} {
			for _, mode := range []ColorMode{ColorNever, ColorAlways} {
				t.Run(input, func(t *testing.T) {
					t.Parallel()
					moving, still := movingModel(mode), movingModel(mode)
					still.motion.enabled = false
					bounds := func(m Model) {
						view := m.View()
						if lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
							t.Fatalf("overflow at %v: %dx%d", size, lipgloss.Width(view), lipgloss.Height(view))
						}
					}
					send := func(msg tea.Msg) {
						moving, still = settle(t, updateModel(moving, msg), bounds), updateModel(still, msg)
						static := moving
						static.motion.enabled = false
						if static.View() != still.View() {
							t.Fatalf("size=%v msg=%v settled on another layout\n%s\n---\n%s", size, msg, static.View(), still.View())
						}
					}
					send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
					send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(input)})
					for _, r := range "tilsl?s?iit" {
						send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
					}
					for _, k := range []tea.KeyType{tea.KeyCtrlB, tea.KeyCtrlB} {
						send(tea.KeyMsg{Type: k})
					}
				})
			}
		}
	}
}

func TestWindowOpensAndReverses(t *testing.T) {
	m := typeInput(movingModel(ColorNever), "10.0.0.0/8")
	m = settle(t, updateModel(m, tea.WindowSizeMsg{Width: 130, Height: 50}), nil)
	closed := m.contentWidth()
	m = key(m, 'l')
	if m.contentWidth() != closed {
		t.Fatal("window jumped open")
	}
	for i := 0; i < 4; i++ {
		m = updateModel(m, m.motion.nextTick())
	}
	half := m.contentWidth()
	if half <= closed || half >= twoColumnWidth {
		t.Fatalf("no intermediate width: %d", half)
	}
	m = key(m, 'l')
	if m.contentWidth() != half || !m.visible(learningPanel) {
		t.Fatal("reversing jumped")
	}
	m = settle(t, m, nil)
	if m.visible(learningPanel) || m.contentWidth() != closed {
		t.Fatal("window did not close")
	}
}

func TestIncompleteInputIsNotAnError(t *testing.T) {
	for _, tc := range []struct {
		input string
		fails bool
	}{{"1", false}, {"192.168.1.0", false}, {"192.168.1.0/", false}, {"fd00:", false}, {"192.168.1.0/33", true}, {"10.0.0.zz", true}, {"/", true}} {
		m := testModel()
		m.input.SetValue(tc.input)
		m = m.calculate()
		if strings.Contains(m.renderFeedback(78), "Invalid network") != tc.fails {
			t.Fatal(tc.input)
		}
	}
}
