package ui

import (
	"math/big"
	"net/netip"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/reflow/wrap"
	"github.com/ppp16bit/subnetting/internal/network"
)

type panelID string

const (
	learningPanel panelID = "learning"
	binaryPanel   panelID = "binary"
	helpPanel     panelID = "help"
	subnetPanel   panelID = "subnets"
)

type Model struct {
	input                textinput.Model
	result               *network.NetworkInfo
	err                  error
	width                int
	height               int
	panels               []panelID
	styles               styleSet
	target               textinput.Model
	devices              textinput.Model
	focus                int
	expanded             bool
	offset               *big.Int
	split                *network.Split
	splitErr             error
	page                 []netip.Prefix
	viewport             viewport.Model
	subnetViewport       viewport.Model
	motion               motion
	selected             int // inspected machine, counted across all LANs
	feedbackRows         int // height the result window opens from
	scrollFrom, scrollTo int
	targetEdited         bool // the user chose the child prefix; stop suggesting one
}

func NewModel() Model {
	return newModel(lipgloss.DefaultRenderer())
}

func newModel(renderer *lipgloss.Renderer) Model {
	styles := newStyles(renderer)
	ti := textinput.New()
	ti.Placeholder = "IPv4 or IPv6 CIDR, e.g. 192.168.1.0/24 or fd00:1::/64"
	ti.Focus()
	ti.CharLimit = 128
	ti.Width = 32
	ti.Prompt = ""
	ti.TextStyle = styles.inputTextStyle
	ti.PlaceholderStyle = styles.placeholderStyle
	ti.Cursor.Style = styles.cursorStyle

	target := textinput.New()
	target.Placeholder = "/64"
	target.CharLimit = 4
	target.Width = 6
	target.Prompt = "› "
	target.TextStyle = styles.inputTextStyle
	target.Cursor.Style = styles.cursorStyle
	devices := textinput.New()
	devices.Placeholder = "pc1=192.168.1.10/26, srv=192.168.1.70/26"
	devices.CharLimit = 2048
	devices.Prompt = "› "
	devices.TextStyle = styles.inputTextStyle
	devices.PlaceholderStyle = styles.placeholderStyle
	devices.Cursor.Style = styles.cursorStyle
	return Model{input: ti, target: target, devices: devices, styles: styles, offset: new(big.Int), viewport: viewport.New(78, 20), subnetViewport: viewport.New(72, 8)}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.motion.tick())
}

func (m Model) calculate() Model {
	val := strings.TrimSpace(m.input.Value())
	if val == "" {
		m.result = nil
		m.err = nil
		return m
	}

	res, err := network.ParseNetwork(val)
	if err != nil {
		m.result = nil
		m.err = err
		return m
	}

	m.result = res
	m.err = nil
	return m
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if tick, ok := msg.(motionTick); ok {
		if !m.motion.enabled || tick.loop != m.motion.loop {
			return m, nil
		}
		_, scrolling := m.motion.running(scrollTransition)
		m.motion = m.motion.advance(tick.elapsed)
		if scrolling {
			m = m.refreshViewport()
			m.viewport.SetYOffset(lerp(m.scrollFrom, m.scrollTo, m.progress(scrollTransition)))
		}
		return m, m.motion.tick()
	}
	var cmd tea.Cmd
	if _, ok := msg.(tea.KeyMsg); ok {
		m.motion.transitions = m.motion.liveTransitions(scrollTransition) // Keys take over scrolling.
	}
	before := m
	oldFocus := m.focus
	oldInput, oldTarget := m.input.Value(), m.target.Value()
	handled := false
	var reveal panelID
	resized := false
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		resized = true
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC:
			return m, tea.Quit
		case tea.KeyEsc, tea.KeyEnter:
			// Letters are text in the device list, so it needs a way out.
			if m.focus == focusDevices || m.focus == focusInspect {
				m.focus = 0
				m, cmd = m.applyFocus()
				handled = true
			} else if msg.Type == tea.KeyEsc {
				return m, tea.Quit
			}
		case tea.KeyCtrlB:
			m.panels = togglePanel(m.panels, binaryPanel)
			handled = true
		case tea.KeyTab, tea.KeyShiftTab:
			step := 1
			if msg.Type == tea.KeyShiftTab {
				step = -1
			}
			if next := m.moveFocus(step); next != m.focus {
				m.focus = next
				m, cmd = m.applyFocus()
				if m.inspecting() {
					reveal = mapPanel
				}
			}
			handled = true
		case tea.KeyPgUp, tea.KeyPgDown:
			if m.focus == 2 && m.split != nil && m.splitErr == nil {
				m = m.turnPage(msg.Type == tea.KeyPgDown)
			} else {
				m = m.refreshViewport()
				if msg.Type == tea.KeyPgDown {
					m.viewport.ViewDown()
				} else {
					m.viewport.ViewUp()
				}
			}
			handled = true
		case tea.KeyLeft, tea.KeyRight:
			if m.inspecting() {
				step := 1
				if msg.Type == tea.KeyLeft {
					step = -1
				}
				m = m.moveSelection(step, true)
				handled = true
			}
		case tea.KeyUp, tea.KeyDown:
			if m.inspecting() {
				step := 1
				if msg.Type == tea.KeyUp {
					step = -1
				}
				m = m.moveSelection(step, false)
				handled = true
			}
			if m.focus == 2 {
				m = m.refreshSubnetViewport(m.contentWidth())
				if msg.Type == tea.KeyDown {
					m.subnetViewport.LineDown(1)
				} else {
					m.subnetViewport.LineUp(1)
				}
				handled = true
			}
		case tea.KeyHome, tea.KeyEnd:
			if m.focus == 2 && m.split != nil && m.splitErr == nil {
				m.offset = new(big.Int)
				m.subnetViewport.GotoTop()
				if msg.Type == tea.KeyEnd {
					last := new(big.Int).Sub(m.split.Count(), big.NewInt(1))
					m.offset.Mul(last.Quo(last, big.NewInt(subnetPageSize)), big.NewInt(subnetPageSize))
				}
				handled = true
			}
		case tea.KeyCtrlUp, tea.KeyCtrlDown:
			m = m.refreshViewport()
			if msg.Type == tea.KeyCtrlDown {
				m.viewport.LineDown(1)
			} else {
				m.viewport.LineUp(1)
			}
			handled = true
		case tea.KeyRunes:
			if len(msg.Runes) == 1 && m.focus != focusDevices {
				switch msg.Runes[0] {
				case 'l', 'L':
					m.panels = togglePanel(m.panels, learningPanel)
					handled = true
				case 'b', 'B':
					address, _, _ := strings.Cut(m.input.Value(), "/")
					if addr, err := netip.ParseAddr(address); err == nil && addr.Is4() {
						m.panels = togglePanel(m.panels, binaryPanel)
						handled = true
					}
				case 's', 'S':
					m.panels = togglePanel(m.panels, subnetPanel)
					if panelEnabled(m.panels, subnetPanel) {
						reveal = subnetPanel
					}
					handled = true
					if !panelEnabled(m.panels, subnetPanel) {
						m.focus = 0
						m, cmd = m.applyFocus()
					}
					if m.target.Value() == "" {
						m.targetEdited = false
					}
					m = m.suggestTarget()
				case 'm', 'M':
					m.motion = m.motion.toggle()
					cmd = m.motion.tick()
					handled = true
				case 't', 'T':
					m.panels = togglePanel(m.panels, mapPanel)
					if panelEnabled(m.panels, mapPanel) {
						reveal = mapPanel
					} else if m.focus == focusInspect {
						m.focus = 0
						m, cmd = m.applyFocus()
					}
					handled = true
				case 'i', 'I':
					if m.inspecting() {
						m.focus = 0
					} else {
						if !panelEnabled(m.panels, mapPanel) {
							m.panels = togglePanel(m.panels, mapPanel)
						}
						reveal = mapPanel
						if len(m.topology().lans) > 0 {
							m.focus = focusInspect
						}
					}
					m, cmd = m.applyFocus()
					handled = true
				case 'x', 'X':
					m.expanded = !m.expanded
					if m.expanded && m.result != nil && m.result.IPv4 == nil {
						if !panelEnabled(m.panels, learningPanel) {
							m.panels = togglePanel(m.panels, learningPanel)
						}
						reveal = learningPanel
					}
					handled = true
				case '?':
					m.panels = togglePanel(m.panels, helpPanel)
					if panelEnabled(m.panels, helpPanel) {
						reveal = helpPanel
					} else {
						m.viewport.GotoTop()
					}
					handled = true
				case 'q', 'Q':
					return m, tea.Quit
				}
			}
		}
	}
	if !handled {
		switch m.focus {
		case 0:
			m.input, cmd = m.input.Update(msg)
		case 1:
			m.target, cmd = m.target.Update(msg)
		case focusDevices:
			m.devices, cmd = m.devices.Update(msg)
		}
	}
	if m.target.Value() != oldTarget && m.focus == 1 {
		m.targetEdited = true
	}
	if m.input.Value() != oldInput {
		m = m.calculate()
		m = m.suggestTarget()
		m.motion = m.motion.emit(m.result != nil)
		m.offset = new(big.Int)
		m.viewport.GotoTop()
		m.subnetViewport.GotoTop()
	}
	if m.target.Value() != oldTarget {
		m.offset = new(big.Int)
		m.subnetViewport.GotoTop()
	}
	m = m.animateFrom(before)
	m = m.calculateSplit()
	m = m.refreshViewport()

	// Choose the scroll position from the final layout, then move there together
	// with any window that is opening or closing.
	final := m.settled().refreshViewport()
	width := final.contentWidth()
	if (m.focus != oldFocus || resized) && m.focus != 0 {
		top := lipgloss.Height(final.renderWorkspace(width))
		if m.focus == 2 {
			_, _, header, _ := final.subnetChrome(width)
			top += lipgloss.Height(header) + 1
		} else if m.focus >= focusDevices && panelEnabled(m.panels, subnetPanel) {
			top += lipgloss.Height(final.renderSubnets(width))
		}
		if top < final.viewport.YOffset || top >= final.viewport.YOffset+final.viewport.Height {
			final.viewport.SetYOffset(top)
		}
	}
	if reveal != "" {
		top := lipgloss.Height(final.renderWorkspace(width))
		if (reveal == helpPanel || reveal == mapPanel) && panelEnabled(m.panels, subnetPanel) {
			top += lipgloss.Height(final.renderSubnets(width))
		}
		if reveal == helpPanel && panelEnabled(m.panels, mapPanel) {
			top += lipgloss.Height(final.renderMap(width))
		}
		if reveal == learningPanel {
			top = 0
			if width < m.sidePanelThreshold() {
				top = lipgloss.Height(final.renderFeedback(width))
			}
		}
		final.viewport.SetYOffset(top)
	}
	if target := final.viewport.YOffset; target != m.viewport.YOffset {
		if m.motion.enabled {
			m.scrollFrom, m.scrollTo = m.viewport.YOffset, target
			m.motion = m.motion.begin(scrollTransition, 0, 1)
		} else {
			m.viewport.SetYOffset(target)
		}
	}
	if len(m.motion.transitions) > len(before.motion.transitions) {
		m.motion.loop++ // Start the faster frames now instead of after the next slow one.
		cmd = tea.Batch(cmd, m.motion.tick())
	}
	return m, cmd
}

// suggestTarget keeps the child prefix valid for the current network until the
// user types one.
func (m Model) suggestTarget() Model {
	if m.targetEdited || m.result == nil || !panelEnabled(m.panels, subnetPanel) {
		return m
	}
	bits := m.result.Prefix.Bits()
	target := min(bits+1, m.result.Input.BitLen())
	if m.result.IPv4 == nil && bits < 64 {
		target = 64
	}
	m.target.SetValue("/" + strconv.Itoa(target))
	m.target.CursorEnd()
	return m
}

func (m Model) applyFocus() (Model, tea.Cmd) {
	m.input.Blur()
	m.target.Blur()
	m.devices.Blur()
	if m.focus == 0 {
		m.viewport.GotoTop()
		return m, m.input.Focus()
	}
	if m.focus == 1 {
		return m, m.target.Focus()
	}
	if m.focus == focusDevices {
		return m, m.devices.Focus()
	}
	return m, nil
}

func (m Model) family() string {
	if m.result != nil {
		if m.result.IPv4 != nil {
			return "IPv4"
		}
		return "IPv6"
	}
	return "IPv4 / IPv6"
}

func (m Model) topView() string {
	return lipgloss.JoinVertical(lipgloss.Left,
		renderHeader(m.styles, m.contentWidth(), m.height > 0 && m.height < 27, m.family(), m.motion),
		m.renderInput(m.contentWidth()))
}

func (m Model) bodyView() string {
	parts := []string{m.renderWorkspace(m.contentWidth())}
	if m.visible(subnetPanel) {
		parts = append(parts, unfold(m.renderSubnets(m.contentWidth()), 0, m.progress(subnetPanel)))
	}
	if m.visible(mapPanel) {
		parts = append(parts, unfold(m.renderMap(m.contentWidth()), 0, m.progress(mapPanel)))
	}
	if m.visible(helpPanel) {
		parts = append(parts, unfold(renderHelp(m.styles, m.contentWidth()), 0, m.progress(helpPanel)))
	}
	body := lipgloss.JoinVertical(lipgloss.Left, parts...)
	// Particles only use rows that would be blank, so they never cause scrolling.
	if m.motion.enabled && m.height > 0 {
		if rows := min(maxFieldRows, m.workspaceHeight()-lipgloss.Height(body)); rows >= minFieldRows {
			body = lipgloss.JoinVertical(lipgloss.Left, body, m.motion.field(m.styles, m.contentWidth(), rows))
		}
	}
	return body
}

const footerKeys = "L learn  Ctrl+B bits  S subnets  T map  I inspect  X explain  ? help  Q quit"

func (m Model) footerView() string {
	text := footerKeys
	if m.contentWidth() < lipgloss.Width(footerKeys) {
		text = "L Ctrl+B S T I X ? Q | PgUp/Dn"
	}
	if m.contentWidth() < 38 {
		text = "? help · Q quit"
	}
	if m.focus == focusDevices {
		text = "Enter done"
	} else if m.inspecting() {
		text = "↑/↓ machine · ←/→ LAN · Esc back"
	}
	if m.viewport.TotalLineCount() > m.viewport.Height {
		text += " · Ctrl+↑/↓ scroll"
	}
	return wrap.String(m.styles.footerStyle.Render(text), m.contentWidth())
}

func (m Model) refreshViewport() Model {
	m.input = m.sizedInput(m.contentWidth())
	m = m.refreshSubnetViewport(m.contentWidth())
	m.viewport.Width = m.contentWidth()
	m.viewport.SetContent(m.bodyView())
	m.viewport.Height = m.viewport.TotalLineCount()
	if m.height > 0 {
		m.viewport.Height = m.workspaceHeight()
	}
	m.viewport.SetYOffset(m.viewport.YOffset)
	return m
}

func (m Model) View() string {
	if m.width > 0 && (m.width < 18 || (m.height > 0 && m.height < 12)) {
		lines := strings.Split(wrap.String("Resize terminal (18×12 minimum). Q quits.", max(1, m.width)), "\n")
		if m.height > 0 {
			lines = lines[:min(len(lines), m.height)]
		}
		return strings.Join(lines, "\n")
	}
	m = m.refreshViewport()
	app := lipgloss.JoinVertical(lipgloss.Left, m.topView(), m.viewport.View(), m.footerView())
	if m.width <= 0 {
		return app
	}
	return m.styles.renderer.NewStyle().MarginLeft(max(0, (m.width-lipgloss.Width(app))/2)).Render(app)
}

const (
	singleColumnWidth = 78
	twoColumnWidth    = 112
)

func (m Model) fitWidth(preferred int) int {
	if m.width <= 0 {
		return preferred
	}
	return max(18, min(m.width-2, preferred))
}

// contentWidth grows and shrinks together with the side windows.
func (m Model) contentWidth() int {
	return lerp(m.fitWidth(singleColumnWidth), m.fitWidth(twoColumnWidth), max(m.sideProgress(), m.progress(mapPanel)))
}

func (m Model) sideProgress() float64 {
	return max(m.progress(learningPanel), m.progress(binaryPanel))
}

func renderHeader(styles styleSet, width int, compact bool, family string, mo motion) string {
	brand := styles.logoStyle.Render("◈") + "  " + styles.wordmarkStyle.Render("SUBNET")
	if width < 28 && family == "IPv4 / IPv6" {
		family = "IP"
	}
	badge := styles.badgeStyle.Render(family)
	gap := max(1, width-lipgloss.Width(brand)-lipgloss.Width(badge))
	top := brand + strings.Repeat(" ", gap) + badge
	if compact || width < 44 {
		if cols := gap - 3; mo.enabled && cols >= minStripWidth {
			top = brand + "  " + mo.strip(styles, cols, 1)[0] + " " + badge
		}
		return top
	}

	subtitle := styles.subtitleStyle.Render("Turn an address into a clear network map.")
	start := lipgloss.Width(subtitle) + 2
	if cols := width - start - lipgloss.Width(badge) - 1; mo.enabled && cols >= minStripWidth {
		strip := mo.strip(styles, cols, 2)
		top = brand + strings.Repeat(" ", start-lipgloss.Width(brand)) + strip[0] + " " + badge
		subtitle += "  " + strip[1]
	}

	return lipgloss.JoinVertical(lipgloss.Left, top, subtitle)
}

func (m Model) compactInput(width int) bool { return width < 40 || (m.height > 0 && m.height < 27) }

func (m Model) sizedInput(width int) textinput.Model {
	field := m.input
	available := width - m.styles.inputFrameStyle.GetHorizontalFrameSize() - 3 // prompt and cursor
	if !m.compactInput(width) {
		available -= m.styles.panelStyle.GetHorizontalFrameSize()
	}
	field.Width = max(1, available)
	field.SetCursor(field.Position()) // Recompute horizontal scrolling after resize.
	return field
}

func (m Model) renderInput(width int) string {
	field := m.sizedInput(width)
	content := m.styles.promptStyle.Render("› ") + field.View()
	if m.compactInput(width) {
		return renderFrame(m.styles.inputFrameStyle, width, content)
	}
	innerWidth := max(1, width-m.styles.panelStyle.GetHorizontalFrameSize())
	label := m.styles.eyebrowStyle.Render("NETWORK INPUT")
	live := m.styles.badgeStyle.Render("LIVE")
	heading := label + strings.Repeat(" ", max(1, innerWidth-lipgloss.Width(label)-lipgloss.Width(live))) + live
	input := renderFrame(m.styles.inputFrameStyle, innerWidth, content)
	parts := []string{heading, "", input}
	if m.useCombinedLearningPanels() {
		parts = []string{heading, input}
	}
	return renderFrame(m.styles.panelStyle, width, lipgloss.JoinVertical(lipgloss.Left, parts...))
}

func (m Model) renderWorkspace(width int) string {
	primary := m.renderFeedback(width)
	if !m.hasSidePanels() {
		return primary
	}

	const gap = 2
	opening := m.sideProgress()
	fullWidth := width
	if opening < 1 {
		fullWidth = m.fitWidth(twoColumnWidth)
	}
	if fullWidth < m.sidePanelThreshold() {
		panels := []string{primary}
		for _, id := range []panelID{learningPanel, binaryPanel} {
			if m.visible(id) {
				panels = append(panels, unfold(m.renderSidePanel(id, width), 0, m.progress(id)))
			}
		}
		return lipgloss.JoinVertical(lipgloss.Left, panels...)
	}

	// Side windows keep their final width while they slide open, so their text
	// does not wrap again on every frame.
	primaryWidth := max(44, fullWidth*48/100)
	railWidth := fullWidth - primaryWidth - gap
	closedWidth := lerp(m.fitWidth(singleColumnWidth), fullWidth, m.progress(mapPanel))
	primaryWidth = lerp(closedWidth, primaryWidth, opening)
	if opening == 1 {
		primaryWidth = max(44, fullWidth*48/100)
	}
	shownRail := width - primaryWidth - gap
	if shownRail < 4 {
		return primary
	}
	primary = m.renderFeedback(primaryWidth)

	var rail string
	if m.useCombinedLearningPanels() && m.result != nil {
		// One of the two is already showing here, so open from halfway.
		both := min(m.progress(learningPanel), m.progress(binaryPanel))
		rail = unfold(renderCombinedLearningBinary(m.styles, m.result, railWidth, m.expanded), 0, 0.5+0.5*both)
	} else {
		var panels []string
		for _, id := range []panelID{learningPanel, binaryPanel} {
			if m.visible(id) {
				panels = append(panels, unfold(m.renderSidePanel(id, railWidth), 0, m.progress(id)))
			}
		}
		rail = lipgloss.JoinVertical(lipgloss.Left, panels...)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, primary, strings.Repeat(" ", gap), clipFrame(rail, shownRail))
}

func (m Model) renderFeedback(width int) string {
	if m.err != nil && !incompleteInput(m.input.Value()) {
		message := "Check the address and use IP/CIDR format, for example 10.0.0.1/8."
		if width < 54 {
			message = "Use IP/CIDR, for example 10.0.0.1/8."
		}
		detail := m.styles.errorDetailStyle.Render(m.err.Error())
		return renderFrame(m.styles.errorStyle, width,
			lipgloss.JoinVertical(
				lipgloss.Left,
				m.styles.errorTitleStyle.Render("Invalid network"),
				message,
				detail,
			),
		)
	}

	if m.result != nil {
		return unfold(renderResult(m.styles, m.result, width), m.feedbackRows, m.progress(resultTransition))
	}

	empty := m.styles.hintStyle.Render("Enter an IPv4 or IPv6 address with a CIDR prefix to see its complete range.")
	if width < 60 {
		empty = m.styles.hintStyle.Render("Enter IP/CIDR to calculate.")
	}
	marker := "○  "
	if m.err != nil {
		marker = m.styles.promptStyle.Render("◌") + "  "
		empty = m.styles.hintStyle.Render("Keep typing: address, then / and the prefix length.")
		if width < 60 {
			empty = m.styles.hintStyle.Render("Keep typing: IP/CIDR.")
		}
	}
	return renderFrame(m.styles.emptyPanelStyle, width, marker+empty)
}

func (m Model) renderSidePanel(id panelID, width int) string {
	if m.result == nil {
		title := "LEARNING"
		if id == binaryPanel {
			title = "BINARY"
		}
		message := "Waiting for a valid IP/CIDR address."
		if m.err != nil {
			message = "Complete the input to resume the live explanation."
		}
		content := lipgloss.JoinVertical(
			lipgloss.Left,
			m.styles.eyebrowStyle.Render(title),
			"",
			m.styles.hintStyle.Render(message),
		)
		return renderFrame(m.styles.resultPanelStyle, width, content)
	}

	switch id {
	case learningPanel:
		compact := m.height > 0 && (m.height < 34 || m.visible(binaryPanel))
		return renderLearning(m.styles, m.result, width, compact, m.expanded)
	case binaryPanel:
		return renderBinary(m.styles, m.result, width)
	default:
		return ""
	}
}

func (m Model) hasSidePanels() bool {
	return m.visible(learningPanel) || m.visible(binaryPanel)
}

func (m Model) useCombinedLearningPanels() bool {
	return m.height > 0 && m.height < 36 &&
		m.visible(learningPanel) && m.visible(binaryPanel)
}

func renderHelp(styles styleSet, width int) string {
	items := []string{
		styles.keyStyle.Render("L") + styles.hintStyle.Render(" toggle learning"),
		styles.keyStyle.Render("Ctrl+B") + styles.hintStyle.Render(" toggle binary"),
		styles.keyStyle.Render("S") + styles.hintStyle.Render(" toggle subnets"),
		styles.keyStyle.Render("T") + styles.hintStyle.Render(" toggle network map"),
		styles.keyStyle.Render("I") + styles.hintStyle.Render(" inspect a machine on the map"),
		styles.keyStyle.Render("X") + styles.hintStyle.Render(" expanded IPv6 in learning"),
		styles.keyStyle.Render("Tab / Shift+Tab") + styles.hintStyle.Render(" next field in subnets and map"),
		styles.keyStyle.Render("PgUp / PgDn") + styles.hintStyle.Render(" scroll; change page in subnet results"),
		styles.keyStyle.Render("↑ / ↓") + styles.hintStyle.Render(" scroll rows in subnet results"),
		styles.keyStyle.Render("Home / End") + styles.hintStyle.Render(" first/last subnet page in results"),
		styles.keyStyle.Render("Ctrl+↑ / Ctrl+↓") + styles.hintStyle.Render(" scroll one line"),
		styles.keyStyle.Render("M") + styles.hintStyle.Render(" toggle animation"),
		styles.keyStyle.Render("?") + styles.hintStyle.Render(" close help"),
		styles.keyStyle.Render("Q") + styles.hintStyle.Render(" quit"),
	}
	content := lipgloss.JoinVertical(lipgloss.Left, items...)
	return renderFrame(styles.panelStyle, width, lipgloss.JoinVertical(
		lipgloss.Left,
		styles.eyebrowStyle.Render("KEYBOARD HELP"),
		"",
		content,
		styles.hintStyle.Render("Learning and binary panels keep input focused. B remains an alias with IPv4 input."),
	))
}

func togglePanel(panels []panelID, target panelID) []panelID {
	next := make([]panelID, 0, len(panels)+1)
	found := false
	for _, panel := range panels {
		if panel == target {
			found = true
			continue
		}
		next = append(next, panel)
	}
	if !found {
		next = append(next, target)
	}
	return next
}

func panelEnabled(panels []panelID, target panelID) bool {
	for _, panel := range panels {
		if panel == target {
			return true
		}
	}
	return false
}
