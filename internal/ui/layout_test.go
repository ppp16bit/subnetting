package ui

import (
	"io"
	"math/big"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var styleEscape = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func assertFrame(t *testing.T, frame string, width int) {
	t.Helper()
	lines := strings.Split(styleEscape.ReplaceAllString(frame, ""), "\n")
	for i, line := range lines {
		if lipgloss.Width(line) != width {
			t.Fatalf("line %d has width %d, want %d: %q", i, lipgloss.Width(line), width, line)
		}
		right := "│"
		if i == 0 {
			right = "╮"
		}
		if i == len(lines)-1 {
			right = "╯"
		}
		if !strings.HasSuffix(line, right) {
			t.Fatalf("line %d lost its right border: %q", i, line)
		}
	}
}

func TestWorkingViewsStayCompressed(t *testing.T) {
	m := typeInput(testModel(), "2001:db8:1234::1/48")
	m = key(m, 's')
	details, rows := m.renderFeedback(78), m.subnetRows(72)
	m = key(m, 'x')
	if m.renderFeedback(78) != details || m.subnetRows(72) != rows {
		t.Fatal("expanded explanation changed working views")
	}
	learning := renderLearning(m.styles, m.result, 100, false, m.expanded)
	if !strings.Contains(learning, m.result.Input.StringExpanded()) {
		t.Fatal("expanded address missing from learning")
	}
	if strings.Contains(details, m.result.Input.StringExpanded()) {
		t.Fatal("details expanded address")
	}
	if !panelEnabled(m.panels, learningPanel) {
		t.Fatal("expanded explanation not opened")
	}
}

func TestSubnetViewportHasBoundedHeight(t *testing.T) {
	for _, mode := range []ColorMode{ColorNever, ColorAlways} {
		for _, size := range [][2]int{{24, 20}, {40, 24}, {80, 24}, {100, 40}, {140, 60}} {
			m := newModel(newRenderer(io.Discard, mode, false))
			m.input.SetValue("::/0")
			m = m.calculate()
			m = key(m, 's')
			m.target.SetValue("/128")
			m = updateModel(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			frame := m.renderSubnets(m.contentWidth())
			height := lipgloss.Height(frame)
			if height > min(18, m.workspaceHeight()) {
				t.Fatal("subnet panel exceeded its terminal height budget")
			}
			assertFrame(t, frame, m.contentWidth())
			if m.subnetViewport.TotalLineCount() <= m.subnetViewport.Height {
				t.Fatal("page not inside a scrolling viewport")
			}
			// The last page has large indices and long addresses, but the same dimensions.
			m.focus = 2
			m = updateModel(m, tea.KeyMsg{Type: tea.KeyEnd})
			frame = m.renderSubnets(m.contentWidth())
			assertFrame(t, frame, m.contentWidth())
			if lipgloss.Height(frame) != height {
				t.Fatal("last page changed panel height")
			}
			compact := strings.NewReplacer("\n", "", " ", "").Replace(m.subnetRows(m.subnetViewport.Width))
			if !strings.Contains(compact, "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128") {
				t.Fatal("last subnet was truncated")
			}
			// A single-child split and an invalid target do not collapse the panel.
			for _, target := range []string{"/0", "/129"} {
				m.target.SetValue(target)
				m.offset = new(big.Int)
				m = m.calculateSplit()
				if lipgloss.Height(m.renderSubnets(m.contentWidth())) != height {
					t.Fatalf("%s changed panel height", target)
				}
			}
		}
	}
}

func TestSubnetScrollingAndResize(t *testing.T) {
	m := typeInput(testModel(), "2001:db8:1234::/48")
	m = key(m, 's')
	m = updateModel(m, tea.WindowSizeMsg{Width: 100, Height: 40})
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyTab})
	outer := m.viewport.YOffset
	before := m.subnetViewport.View()
	for i := 0; i < 8; i++ {
		m = updateModel(m, tea.KeyMsg{Type: tea.KeyDown})
	}
	if m.subnetViewport.YOffset == 0 || m.subnetViewport.View() == before || m.viewport.YOffset != outer {
		t.Fatal("arrows did not scroll only the subnet list")
	}
	originalHeight := m.subnetViewport.Height
	for _, size := range [][2]int{{40, 20}, {120, 50}, {60, 24}, {100, 40}} {
		m = updateModel(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		if m.subnetViewport.Width != m.contentWidth()-m.styles.resultPanelStyle.GetHorizontalFrameSize() {
			t.Fatal("stale list width")
		}
		if m.subnetViewport.YOffset < 0 || m.subnetViewport.PastBottom() {
			t.Fatal("scroll offset not clamped on resize")
		}
		assertFrame(t, m.renderSubnets(m.contentWidth()), m.contentWidth())
		if view := m.View(); lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
			t.Fatal("resize overflow", size)
		}
		if size[1] == 20 && m.subnetViewport.Height >= originalHeight {
			t.Fatal("height not adapted to shorter terminal")
		}
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyPgDown})
	if m.offset.String() != "20" || m.subnetViewport.YOffset != 0 {
		t.Fatal("pagination did not reset the list scroll")
	}
	// Editing the parent preserves the same reset behavior.
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyTab})
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	m = typeInput(m, "192.168.1.1/24")
	if m.subnetViewport.YOffset != 0 || m.offset.Sign() != 0 {
		t.Fatal("parent edit did not reset list")
	}
}

func TestPanelBordersWithLongContent(t *testing.T) {
	for _, mode := range []ColorMode{ColorNever, ColorAlways} {
		m := newModel(newRenderer(io.Discard, mode, false))
		for _, input := range []string{"ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128", "::/0", "192.168.1.1/24"} {
			m.input.SetValue(input)
			m = m.calculate()
			for _, width := range []int{18, 24, 32, 44, 60, 78, 100} {
				assertFrame(t, m.renderFeedback(width), width)
				assertFrame(t, renderLearning(m.styles, m.result, width, false, true), width)
				assertFrame(t, renderBinary(m.styles, m.result, width), width)
			}
		}
	}
}

func TestRenderingDoesNotMutateSharedStyles(t *testing.T) {
	m := typeInput(testModel(), "2001:db8::/32")
	m = key(m, 's')
	m = updateModel(m, tea.WindowSizeMsg{Width: 100, Height: 40})
	before := m.renderFeedback(78)
	for _, width := range []int{24, 100, 40, 78} {
		m.renderSubnets(width)
		m.renderSidePanel(learningPanel, width)
		m.renderSidePanel(binaryPanel, width)
	}
	if after := m.renderFeedback(78); after != before {
		t.Fatal("render order changed network details")
	}
	for _, style := range []lipgloss.Style{m.styles.resultPanelStyle, m.styles.panelStyle, m.styles.inputFrameStyle, m.styles.statStyle} {
		if style.GetWidth() != 0 || style.GetMaxWidth() != 0 || style.GetHeight() != 0 || style.GetMaxHeight() != 0 {
			t.Fatal("rendering leaked panel dimensions into shared styles")
		}
	}
	if m.styles.resultPanelStyle.GetVerticalPadding() != 2 {
		t.Fatal("subnet panel changed other panels' padding")
	}
}

func TestIPv6LearningKeepsWordsWhole(t *testing.T) {
	m := typeInput(testModel(), "fd00:1::/64")
	for _, width := range []int{40, 56, 57, 78} {
		text := renderLearning(m.styles, m.result, width, false, true)
		assertFrame(t, text, width)
		words := strings.Fields(strings.ReplaceAll(text, "│", " "))
		joined := " " + strings.Join(words, " ") + " "
		for _, word := range []string{" zero. ", " broadcast. ", " assignable "} {
			if !strings.Contains(joined, word) {
				t.Fatalf("width %d split%q:\n%s", width, word, text)
			}
		}
	}
}
