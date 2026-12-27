package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/reflow/wordwrap"
	"github.com/ppp16bit/subnetting/internal/network"
)

const (
	focusInspect            = 4
	inspectorWindow panelID = "inspector" // part of the map, open while inspecting
)

func (m Model) inspecting() bool {
	return m.focus == focusInspect && panelEnabled(m.panels, mapPanel)
}

// selection finds the inspected machine: its LAN and its position in that LAN.
func (m Model) selection(t topology) (lan, device int, ok bool) {
	total := 0
	for _, l := range t.lans {
		total += len(l.Devices)
	}
	if total == 0 {
		return 0, 0, false
	}
	at := min(max(0, m.selected), total-1)
	for lan = range t.lans {
		if at < len(t.lans[lan].Devices) {
			break
		}
		at -= len(t.lans[lan].Devices)
	}
	return lan, at, true
}

// moveSelection goes to the next machine, or to the first one of the next LAN.
func (m Model) moveSelection(step int, byLAN bool) Model {
	t := m.topology()
	lan, device, ok := m.selection(t)
	if !ok {
		return m
	}
	var starts []int
	total := 0
	for _, l := range t.lans {
		starts = append(starts, total)
		total += len(l.Devices)
	}
	if byLAN {
		m.selected = starts[(lan+step+len(starts))%len(starts)]
	} else {
		m.selected = (starts[lan] + device + step + total) % total
	}
	return m
}

func (m Model) renderInspector(t topology, width int) string {
	lan, at, ok := m.selection(t)
	if !ok {
		return ""
	}
	device := t.lans[lan].Devices[at]
	kind := kindOf(device.Name)
	color := m.styles.lanStyle(lan)
	artColor := color
	if device.Issue != "" {
		artColor = m.styles.problemStyle
	}
	art := artColor.Render(strings.Join(kind.art(m.motion.deviceStep(0)), "\n"))

	style := m.styles.mapBoxStyle.Copy().BorderForeground(color.GetForeground())
	inner := max(1, width-style.GetHorizontalFrameSize())
	const gap = 3
	detailWidth := inner - deviceArtWidth - gap
	stacked := detailWidth < 34
	if stacked {
		detailWidth = inner
	}
	rows := []string{color.Render(device.Name) + m.styles.hintStyle.Render(fmt.Sprintf("  %s · LAN %d", kind.label, lan+1))}
	for _, item := range m.deviceFacts(t, lan, device) {
		value := m.styles.statValueStyle
		if item.label == "PROBLEM" {
			value = m.styles.problemStyle
		}
		rows = append(rows, renderFact(m.styles, item, value, detailWidth))
	}
	details := strings.Join(rows, "\n")
	if stacked {
		return renderFrame(style, width, art+"\n"+details)
	}
	return renderFrame(style, width, lipgloss.JoinHorizontal(lipgloss.Top, art, strings.Repeat(" ", gap), details))
}

func renderFact(styles styleSet, item stat, value lipgloss.Style, width int) string {
	const labelWidth = 12
	label := styles.statLabelStyle.Render(fmt.Sprintf("%-*s", labelWidth, item.label))
	if width < labelWidth+16 {
		return label + "\n" + value.Render(wordwrap.String(item.value, width))
	}
	text := value.Render(wordwrap.String(item.value, width-labelWidth))
	return lipgloss.JoinHorizontal(lipgloss.Top, label, text)
}

func (m Model) deviceFacts(t topology, lan int, device network.Device) []stat {
	facts := []stat{{"ADDRESS", fmt.Sprintf("%s/%d", device.Addr, device.Prefix.Bits())}}
	info, err := network.CalculateNetwork(device.Prefix)
	if err != nil {
		return facts
	}
	facts = append(facts, stat{"NETWORK", device.Prefix.String()})
	if v4 := info.IPv4; v4 != nil {
		facts = append(facts, stat{"MASK", v4.Mask}, stat{"USABLE", v4.FirstUsable + " – " + v4.LastUsable}, stat{"BROADCAST", v4.Broadcast})
	} else {
		facts = append(facts, stat{"RANGE", info.First.String() + " – " + info.Last.String()})
	}
	if device.Issue != "" {
		return append(facts, stat{"PROBLEM", explainIssue(device)})
	}

	const noGateway = "none listed; needed to leave this LAN"
	gateway := noGateway
	var direct, routed []string
	for i, l := range t.lans {
		for _, other := range l.Devices {
			switch {
			case other.Issue != "" || other.Addr == device.Addr:
			case i != lan:
				routed = append(routed, other.Name)
			default:
				direct = append(direct, other.Name)
				if kindOf(other.Name).label == "Router" && gateway == noGateway {
					gateway = fmt.Sprintf("%s (%s)", other.Addr, other.Name)
				}
			}
		}
	}
	if kindOf(device.Name).label == "Router" {
		gateway = "this device"
	}
	return append(facts, stat{"GATEWAY", gateway}, stat{"DIRECT", nameList(direct)}, stat{"VIA ROUTER", nameList(routed)})
}

func nameList(names []string) string {
	const shown = 6
	if len(names) == 0 {
		return "–"
	}
	if extra := len(names) - shown; extra > 0 {
		return strings.Join(names[:shown], ", ") + fmt.Sprintf(" +%d", extra)
	}
	return strings.Join(names, ", ")
}

func explainIssue(device network.Device) string {
	switch device.Issue {
	case "network address":
		return "This is the network address. It names the whole subnet, so no machine can use it."
	case "broadcast address":
		return "This is the broadcast address. It reaches every machine in the subnet, so no machine can use it."
	}
	if strings.HasPrefix(device.Issue, "same IP") {
		return "It has the " + device.Issue + ". Every machine needs its own address."
	}
	return "It is " + device.Issue + ". Change the address, or give it its own prefix length."
}
