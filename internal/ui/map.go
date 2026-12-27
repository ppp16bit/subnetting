package ui

import (
	"fmt"
	"math"
	"math/big"
	"net/netip"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/reflow/wordwrap"
	"github.com/ppp16bit/subnetting/internal/network"
)

const (
	mapPanel     panelID = "map"
	focusDevices         = 3
	maxMapLANs           = 12
	exampleLANs          = 4
	mapIndent            = 4 // columns for the line that comes down from the router
	mapColumnGap         = 2
)

type topology struct {
	lans     []network.LAN
	failures []network.DeviceError
	example  bool
	hidden   string // number of LANs not drawn, or empty
}

// mapSplit is the split that the map follows: only one the user can see.
func (m Model) mapSplit() *network.Split {
	if panelEnabled(m.panels, subnetPanel) && m.result != nil && m.splitErr == nil {
		return m.split
	}
	return nil
}

func (m Model) topology() topology {
	var parent netip.Prefix
	bits := 0
	split := m.mapSplit()
	if m.result != nil {
		parent, bits = m.result.Prefix, m.result.Prefix.Bits()
		if split != nil && len(m.page) > 0 {
			bits = m.page[0].Bits()
		}
	}
	text := m.devices.Value()
	if strings.TrimSpace(text) == "" {
		if m.result == nil {
			return topology{}
		}
		if split == nil {
			return topology{example: true, lans: []network.LAN{network.ExampleLAN(parent, 4)}}
		}
		result := topology{example: true}
		for _, child := range m.page[:min(len(m.page), exampleLANs)] {
			result.lans = append(result.lans, network.ExampleLAN(child, 2))
		}
		if rest := new(big.Int).Sub(split.Count(), big.NewInt(int64(len(result.lans)))); rest.Sign() > 0 {
			result.hidden = formatDecimal(rest.String())
		}
		return result
	}
	devices, failures := network.ParseDevices(text, parent, bits)
	// The last entry is still being typed, so it is not wrong yet.
	if n := len(failures); n > 0 && m.focus == focusDevices && strings.HasSuffix(text, failures[n-1].Token) {
		failures = failures[:n-1]
	}
	result := topology{lans: network.GroupDevices(devices), failures: failures}
	if extra := len(result.lans) - maxMapLANs; extra > 0 {
		result.lans, result.hidden = result.lans[:maxMapLANs], fmt.Sprint(extra)
	}
	return result
}

func (m Model) devicesField(width int) textinput.Model {
	field := m.devices
	field.Width = max(1, width-lipgloss.Width(field.Prompt)-1)
	field.SetCursor(field.Position())
	return field
}

func (m Model) renderMap(width int) string {
	style := m.styles.resultPanelStyle
	inner := max(1, width-style.GetHorizontalFrameSize())
	title := "NETWORK MAP"
	if m.focus == focusDevices || m.inspecting() {
		title += " [*]"
	}
	hint := func(text string) string { return m.styles.hintStyle.Render(wordwrap.String(text, inner)) }
	failure := func(text string) string { return m.styles.problemStyle.Render(wordwrap.String(text, inner)) }

	t := m.topology()
	rows := []string{m.styles.eyebrowStyle.Render(title), "DEVICES", m.devicesField(inner).View()}
	for _, f := range t.failures {
		rows = append(rows, failure("! "+f.Token+": "+f.Err.Error()))
	}
	switch {
	case len(t.lans) == 0:
		rows = append(rows, "", hint("Type a network above, or press Tab and list machines such as pc1=192.168.1.10/26, srv=192.168.1.70/26."))
	default:
		if t.example {
			rows = append(rows, hint("Example machines. Press Tab to enter your own, such as pc1="+t.lans[0].Devices[0].Addr.String()+"."))
		}
		if m.visible(inspectorWindow) {
			rows = append(rows, unfold(m.renderInspector(t, inner), 0, m.progress(inspectorWindow)))
		} else {
			rows = append(rows, hint("Press I to inspect a machine."))
		}
		rows = append(rows, "", m.renderTopology(t, inner), "")
		if t.hidden != "" {
			rows = append(rows, hint("+ "+t.hidden+" more networks not drawn"))
		}
		if len(t.lans) > 1 {
			rows = append(rows, hint("Same box: machines talk directly. Different boxes: traffic goes through the router."))
		}
	}
	return renderFrame(style, width, strings.Join(rows, "\n"))
}

// renderTopology draws the router, a line down from it, and rows of LAN boxes
// that hang from that line.
func (m Model) renderTopology(t topology, width int) string {
	lans := t.lans
	selectedLAN, selectedDevice, _ := m.selection(t)
	available := max(1, width-mapIndent)
	contents := make([]string, len(lans))
	cardWidth := 0
	for i, lan := range lans {
		selected := -1
		if m.inspecting() && i == selectedLAN {
			selected = selectedDevice
		}
		contents[i] = m.lanContent(i, lan, selected)
		cardWidth = max(cardWidth, lipgloss.Width(contents[i])+m.styles.mapBoxStyle.GetHorizontalFrameSize())
	}
	cardWidth = min(cardWidth, available)
	columns := min(len(lans), max(1, (available+mapColumnGap)/(cardWidth+mapColumnGap)))

	lines := strings.Split(m.styles.mapBoxStyle.Render(m.styles.stepStyle.Render("◆ ROUTER")), "\n")
	lines[len(lines)-1] = replaceRune(lines[len(lines)-1], 2, '┬')
	rowCount := (len(lans) + columns - 1) / columns
	for row := 0; row < rowCount; row++ {
		first := row * columns
		count := min(columns, len(lans)-first)
		trunk := "  │ "
		if row == rowCount-1 {
			trunk = "    "
		}
		var cards []string
		height := 0
		for i := first; i < first+count; i++ {
			card := renderFrame(m.styles.mapBoxStyle, cardWidth, contents[i])
			card = replaceRune(card, cardWidth/2, '┴')
			height = max(height, lipgloss.Height(card))
			if len(cards) > 0 {
				cards = append(cards, strings.Repeat(" ", mapColumnGap))
			}
			cards = append(cards, card)
		}
		lines = append(lines, "  │", m.renderBus(row, count, cardWidth, row == rowCount-1))
		for _, line := range strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, cards...), "\n") {
			lines = append(lines, trunk+line)
		}
	}
	return strings.Join(lines, "\n")
}

// renderBus draws the line that joins one row of LANs to the router. A packet
// travels along it while animation is on.
func (m Model) renderBus(row, count, cardWidth int, last bool) string {
	center := func(i int) int { return mapIndent + i*(cardWidth+mapColumnGap) + cardWidth/2 }
	bus := []rune("  " + strings.Repeat("─", center(count-1)-1))
	bus[2] = '├'
	if last {
		bus[2] = '└'
	}
	for i := 0; i < count; i++ {
		bus[center(i)] = '┬'
	}
	bus[center(count-1)] = '┐'
	if !m.motion.enabled {
		return string(bus)
	}
	travel := bounce(m.motion.clock*0.45 + float64(row)*0.6)
	at := 2 + int(math.Round(travel*float64(len(bus)-3)))
	return string(bus[:at]) + m.styles.particlePacketStyle.Render("●") + string(bus[at+1:])
}

// replaceRune changes one character of the first line, which must be unstyled.
func replaceRune(text string, at int, replacement rune) string {
	runes := []rune(text)
	if at < len(runes) && runes[at] == '─' {
		runes[at] = replacement
	}
	return string(runes)
}

func (m Model) lanContent(index int, lan network.LAN, selected int) string {
	color := m.styles.lanStyle(index)
	rows := []string{color.Render(fmt.Sprintf("LAN %d", index+1)) + "  " + m.styles.statValueStyle.Render(lan.Prefix.String())}
	nameWidth, valid := 0, uint64(0)
	for _, device := range lan.Devices {
		nameWidth = max(nameWidth, lipgloss.Width(device.Name))
		if device.Issue == "" {
			valid++
		}
	}
	for i, device := range lan.Devices {
		branch, below := "├─ ", "│  "
		if i == len(lan.Devices)-1 {
			branch, below = "└─ ", "   "
		}
		name := device.Name + strings.Repeat(" ", nameWidth-lipgloss.Width(device.Name))
		icon := color
		if device.Issue != "" {
			icon = m.styles.problemStyle
		}
		step := m.motion.deviceStep(index*5 + i)
		if i == selected {
			branch = color.Render([]string{"▶", "▷"}[step/2%2]) + "─ "
			name = color.Copy().Reverse(true).Render(name)
		}
		rows = append(rows, branch+icon.Render(kindOf(device.Name).icon(step))+" "+name+"  "+m.styles.statValueStyle.Render(device.Addr.String()))
		if device.Issue != "" {
			rows = append(rows, below+m.styles.problemStyle.Render("! "+device.Issue))
		}
	}
	for _, other := range lan.Overlaps {
		rows = append(rows, m.styles.problemStyle.Render("! overlaps "+other.String()))
	}
	if info, err := network.CalculateNetwork(lan.Prefix); err == nil && info.IPv4 != nil {
		rows = append(rows, m.styles.hintStyle.Render(fmt.Sprintf("%d of %s hosts in use", valid, formatDecimal(fmt.Sprint(info.IPv4.UsableHosts)))))
	}
	return strings.Join(rows, "\n")
}

func (s styleSet) lanStyle(index int) lipgloss.Style {
	colors := []string{"6", "2", "5", "3", "4"}
	return s.renderer.NewStyle().Bold(true).Foreground(lipgloss.Color(colors[index%len(colors)]))
}

// focusOrder lists the fields that Tab visits in the open windows.
func (m Model) focusOrder() []int {
	order := []int{0}
	if panelEnabled(m.panels, subnetPanel) {
		order = append(order, 1, 2)
	}
	if panelEnabled(m.panels, mapPanel) {
		order = append(order, focusDevices)
		if len(m.topology().lans) > 0 {
			order = append(order, focusInspect)
		}
	}
	return order
}

func (m Model) moveFocus(step int) int {
	order := m.focusOrder()
	for i, focus := range order {
		if focus == m.focus {
			return order[(i+step+len(order))%len(order)]
		}
	}
	return 0
}
