package ui

import (
	"fmt"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ppp16bit/subnetting/internal/network"
)

func testModel() Model                       { return newModel(newRenderer(io.Discard, ColorNever, false)) }
func updateModel(m Model, msg tea.Msg) Model { next, _ := m.Update(msg); return next.(Model) }
func typeInput(m Model, s string) Model {
	for _, r := range s {
		m = updateModel(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}
func key(m Model, r rune) Model {
	return updateModel(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
}

func TestIPv6TypingAndShortcuts(t *testing.T) {
	for _, input := range []string{"2001:db8::/32", "2001:DB8:1234::/48", "fd00::/8", "b::/128", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128", "2001:db8::192.0.2.1/96"} {
		m := typeInput(testModel(), input)
		if m.err != nil || m.result == nil || m.input.Value() != input || panelEnabled(m.panels, binaryPanel) {
			t.Fatalf("%s: value=%q err=%v panels=%v", input, m.input.Value(), m.err, m.panels)
		}
		if m.family() != "IPv6" {
			t.Fatal(m.family())
		}
		m = updateModel(m, tea.KeyMsg{Type: tea.KeyCtrlB})
		if !panelEnabled(m.panels, binaryPanel) || !m.input.Focused() {
			t.Fatal("binary shortcut lost focus")
		}
	}
	m := typeInput(testModel(), "192.168.1.1/24")
	m = key(m, 'B')
	if !panelEnabled(m.panels, binaryPanel) || m.input.Value() != "192.168.1.1/24" {
		t.Fatal("lost IPv4 alias")
	}
	m = updateModel(testModel(), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2001:db8::/32")})
	if m.result == nil {
		t.Fatal("paste failed")
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	if m.result != nil || m.err != nil {
		t.Fatal("clear retained stale result")
	}
	m = typeInput(m, "::/129")
	if m.result != nil || m.err == nil {
		t.Fatal("invalid prefix not shown")
	}
}

func TestSubnetControls(t *testing.T) {
	m := typeInput(testModel(), "2001:db8:1234::/48")
	m = updateModel(m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m = key(m, 's')
	if m.target.Value() != "/64" || m.splitErr != nil || len(m.page) != 20 || !m.input.Focused() {
		t.Fatalf("target=%s err=%v page=%v", m.target.Value(), m.splitErr, m.page)
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyTab})
	if !m.target.Focused() || m.input.Focused() {
		t.Fatal("target not focused")
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.focus != 2 || m.target.Focused() {
		t.Fatal("results not focused")
	}
	previous := m
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyPgDown})
	if m.offset.String() != "20" || previous.offset.Sign() != 0 {
		t.Fatal("page or value semantics")
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyPgUp})
	if m.offset.Sign() != 0 {
		t.Fatal("previous page")
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyShiftTab})
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typeInput(m, "/129")
	if m.result == nil || m.splitErr == nil || len(m.page) != 0 {
		t.Fatal("split error erased network or retained page")
	}
	m = key(m, 's')
	if m.focus != 0 || !m.input.Focused() {
		t.Fatal("closing subnets lost input")
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typeInput(m, "192.168.1.1/24")
	if m.result.IPv4 == nil || m.offset.Sign() != 0 {
		t.Fatal("family transition")
	}
}

func TestRenderFamiliesAndSizes(t *testing.T) {
	for _, input := range []string{"192.168.1.1/24", "::/0", "2001:db8::1/65", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			base := testModel()
			base.input.SetValue(input)
			base = base.calculate()
			for _, size := range [][2]int{{18, 12}, {24, 20}, {40, 24}, {60, 30}, {80, 24}, {100, 40}, {140, 50}} {
				for mask := 0; mask < 16; mask++ {
					m := base
					for i, p := range []panelID{learningPanel, binaryPanel, helpPanel, subnetPanel} {
						if mask&(1<<i) != 0 {
							m.panels = append(m.panels, p)
						}
					}
					m.target.SetValue("/128")
					m.expanded = true
					m = updateModel(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
					if body := m.bodyView(); lipgloss.Width(body) > m.contentWidth() {
						t.Fatalf("body overflow %s size=%v panels=%d width=%d", input, size, mask, lipgloss.Width(body))
					}
					view := m.View()
					if lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
						t.Fatalf("%s size=%v panels=%d got=%dx%d\n%s", input, size, mask, lipgloss.Width(view), lipgloss.Height(view), view)
					}
					details := renderResult(m.styles, m.result, 100)
					if m.result.IPv4 == nil {
						for _, word := range []string{"BROADCAST", "USABLE", "SUBNET MASK"} {
							if strings.Contains(details, word) {
								t.Fatal(details)
							}
						}
						if !strings.Contains(details, "TOTAL ADDRESSES") || !strings.Contains(details, m.result.Input.String()) {
							t.Fatal(details)
						}
					} else if !strings.Contains(details, "BROADCAST") {
						t.Fatal(details)
					}
				}
			}
		})
	}
}

func TestScrollAndOddGrid(t *testing.T) {
	m := typeInput(testModel(), "::/0")
	m = key(m, 'l')
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyCtrlB})
	m = updateModel(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	before := m.View()
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyPgDown})
	if m.viewport.YOffset == 0 || m.View() == before {
		t.Fatal("workspace did not scroll")
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyPgUp})
	if m.viewport.YOffset != 0 {
		t.Fatal("did not return to top")
	}
	s := renderStatGrid(m.styles, []stat{{"A", "1"}, {"B", "2"}, {"C", "3"}}, 70, true)
	if !strings.Contains(s, "C") {
		t.Fatal(s)
	}
	n, _ := network.ParseNetwork("::/0")
	if !strings.Contains(renderResult(m.styles, n, 100), "340,282,366,920,938,463,463,374,607,431,768,211,456") {
		t.Fatal("lost exact count")
	}
}

func TestBinaryMaskAtEveryIPv6Prefix(t *testing.T) {
	styles := testModel().styles
	for bits := 0; bits <= 128; bits++ {
		n, err := network.ParseNetwork(fmt.Sprintf("fedc:ba98:7654:3210:fedc:ba98:7654:3210/%d", bits))
		if err != nil {
			t.Fatal(err)
		}
		rendered := renderBinary(styles, n, 80)
		var masks, ips, networks strings.Builder
		for _, line := range strings.Split(rendered, "\n") {
			for label, dst := range map[string]*strings.Builder{"IP   ": &ips, "MASK ": &masks, "AND  ": &networks} {
				_, value, ok := strings.Cut(line, label)
				if !ok {
					continue
				}
				for _, r := range value {
					if r == '0' || r == '1' {
						dst.WriteRune(r)
					}
				}
			}
		}
		if masks.String() != strings.Repeat("1", bits)+strings.Repeat("0", 128-bits) || ips.Len() != 128 || networks.Len() != 128 {
			t.Fatalf("/%d: mask=%s IP=%d AND=%d", bits, masks.String(), ips.Len(), networks.Len())
		}
	}
}

func TestHugeSubnetLastPage(t *testing.T) {
	m := typeInput(testModel(), "::/0")
	m = key(m, 's')
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typeInput(m, "/128")
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyEnd})
	if m.splitErr != nil || len(m.page) == 0 || m.page[len(m.page)-1].String() != "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128" {
		t.Fatalf("%v %v", m.page, m.splitErr)
	}
	if m.offset.BitLen() <= 64 {
		t.Fatal("lost large offset")
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyHome})
	if m.offset.Sign() != 0 {
		t.Fatal("home failed")
	}
}

func TestTinyTerminal(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {10, 4}, {17, 10}, {18, 11}} {
		m := updateModel(testModel(), tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		if s := m.View(); lipgloss.Width(s) > size[0] || lipgloss.Height(s) > size[1] {
			t.Fatal(size, s)
		}
	}
}

func TestNewPanelsAreRevealed(t *testing.T) {
	m := typeInput(testModel(), "2001:db8::/32")
	m = updateModel(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = key(m, 's')
	if !strings.Contains(m.View(), "CHILD PREFIX") || !m.input.Focused() {
		t.Fatal("subnet controls not visible")
	}
	m = key(m, '?')
	if !strings.Contains(m.View(), "KEYBOARD HELP") {
		t.Fatal("help not visible")
	}
	m = key(m, '?')
	if m.viewport.YOffset != 0 {
		t.Fatal("closing help did not restore details")
	}
}
