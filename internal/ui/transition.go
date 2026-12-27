package ui

import (
	"math"
	"strings"

	"github.com/muesli/reflow/ansi"
	"github.com/muesli/reflow/truncate"
)

const transitionSeconds = 0.3

// These are not toggled panels, but they animate in the same way.
const (
	resultTransition panelID = "result"
	scrollTransition panelID = "scroll"
)

var animatedWindows = []panelID{learningPanel, binaryPanel, helpPanel, subnetPanel, mapPanel, inspectorWindow}

// transition moves a window between closed (0) and open (1).
type transition struct {
	id       panelID
	from, to float64
	start    float64
}

func (t transition) at(clock float64) float64 {
	elapsed := min(1, max(0, (clock-t.start)/transitionSeconds))
	eased := 1 - math.Pow(1-elapsed, 3)
	return t.from + (t.to-t.from)*eased
}

func (mo motion) running(id panelID) (transition, bool) {
	if mo.enabled {
		for _, t := range mo.transitions {
			if t.id == id && mo.clock-t.start < transitionSeconds {
				return t, true
			}
		}
	}
	return transition{}, false
}

// liveTransitions returns a new slice, so Model copies stay independent.
func (mo motion) liveTransitions(except panelID) []transition {
	var live []transition
	for _, t := range mo.transitions {
		if _, ok := mo.running(t.id); ok && t.id != except {
			live = append(live, t)
		}
	}
	return live
}

// begin starts from the current position, so a window can reverse midway.
func (mo motion) begin(id panelID, from, to float64) motion {
	if !mo.enabled {
		return mo
	}
	if current, ok := mo.running(id); ok {
		from = current.at(mo.clock)
	}
	mo.transitions = append(mo.liveTransitions(id), transition{id: id, from: from, to: to, start: mo.clock})
	return mo
}

func (m Model) open(id panelID) bool {
	if id == inspectorWindow {
		return m.inspecting()
	}
	return panelEnabled(m.panels, id)
}

// progress is how far a window is open, from 0 to 1.
func (m Model) progress(id panelID) float64 {
	if t, ok := m.motion.running(id); ok {
		return t.at(m.motion.clock)
	}
	if id == resultTransition || id == scrollTransition || m.open(id) {
		return 1
	}
	return 0
}

// visible includes windows that are still closing.
func (m Model) visible(id panelID) bool {
	_, moving := m.motion.running(id)
	return moving || m.open(id)
}

// settled is the layout after all windows finish moving.
func (m Model) settled() Model {
	m.motion.transitions = nil
	return m
}

// animateFrom starts a transition for every window that differs from before.
func (m Model) animateFrom(before Model) Model {
	for _, id := range animatedWindows {
		was, now := before.open(id), m.open(id)
		if was && !now {
			m.motion = m.motion.begin(id, 1, 0)
		} else if now && !was {
			m.motion = m.motion.begin(id, 0, 1)
		}
	}
	if before.result == nil && m.result != nil {
		m.feedbackRows = strings.Count(before.renderFeedback(before.contentWidth()), "\n") + 1
		m.motion = m.motion.begin(resultTransition, 0, 1)
	}
	return m
}

func lerp(from, to int, at float64) int {
	return from + int(math.Round(float64(to-from)*at))
}

// unfold shows a frame partly open: its bottom border moves down from the
// given number of rows as the content appears.
func unfold(frame string, from int, progress float64) string {
	if progress >= 1 {
		return frame
	}
	lines := strings.Split(frame, "\n")
	rows := max(min(2, len(lines)), min(len(lines), lerp(from, len(lines), progress)))
	return strings.Join(append(lines[:rows-1:rows-1], lines[len(lines)-1]), "\n")
}

// clipFrame narrows a frame without wrapping its content again, and keeps the
// right border in view.
func clipFrame(frame string, width int) string {
	lines := strings.Split(frame, "\n")
	for i, line := range lines {
		if ansi.PrintableRuneWidth(line) <= width {
			continue
		}
		border := "│"
		for _, corner := range []string{"╮", "╯"} {
			if strings.Contains(line, corner) {
				border = corner
			}
		}
		clipped := truncate.String(line, uint(width-1))
		if strings.Contains(clipped, "\x1b[") {
			clipped += "\x1b[0m"
		}
		lines[i] = clipped + border
	}
	return strings.Join(lines, "\n")
}

// incompleteInput reports whether the text could still become a valid network,
// so that typing does not flash an error on every key.
func incompleteInput(input string) bool {
	input = strings.TrimSpace(input)
	address, prefix, hasPrefix := strings.Cut(input, "/")
	if hasPrefix {
		return prefix == "" && address != ""
	}
	return strings.Trim(address, "0123456789abcdefABCDEF.:") == ""
}
