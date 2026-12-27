package ui

import (
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func mapModel(network, devices string) Model {
	m := testModel()
	m = typeInput(m, network)
	m = updateModel(m, tea.WindowSizeMsg{Width: 120, Height: 60})
	m = key(m, 't')
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyTab})
	return typeInput(m, devices)
}

func TestMapAcceptsNamesWithShortcutLetters(t *testing.T) {
	const devices = "server=192.168.1.70,laptop=192.168.1.10/26,box=192.168.1.70/26"
	m := mapModel("192.168.1.0/24", devices)
	if m.devices.Value() != devices || m.input.Value() != "192.168.1.0/24" {
		t.Fatalf("devices=%q input=%q", m.devices.Value(), m.input.Value())
	}
	view := m.renderMap(112)
	for _, want := range []string{"ROUTER", "192.168.1.0/24", "192.168.1.64/26", "laptop", "same IP as server", "overlaps"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q\n%s", want, view)
		}
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.focus != 0 || !m.input.Focused() || m.devices.Focused() {
		t.Fatal("Esc did not leave the device list")
	}
	if m = key(m, 't'); panelEnabled(m.panels, mapPanel) || m.devices.Value() != devices {
		t.Fatal("closing the map lost the devices")
	}
}

func TestMapFollowsVisibleSplit(t *testing.T) {
	m := key(typeInput(testModel(), "192.168.1.0/24"), 't')
	if view := m.renderMap(112); !strings.Contains(view, "gateway") || strings.Contains(view, "LAN 2") {
		t.Fatal(view)
	}
	m = key(m, 's')
	if view := m.renderMap(112); !strings.Contains(view, "192.168.1.128/25") {
		t.Fatal(view)
	}
	for _, want := range []int{1, 2, focusDevices, focusInspect, 0} {
		m = updateModel(m, tea.KeyMsg{Type: tea.KeyTab})
		if m.focus != want {
			t.Fatalf("focus %d, want %d", m.focus, want)
		}
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyShiftTab})
	if m.focus != focusInspect {
		t.Fatal("Shift+Tab did not go back")
	}
}

func TestMapReportsOnlyFinishedEntries(t *testing.T) {
	m := mapModel("", "pc1=10.0")
	if len(m.topology().failures) != 0 {
		t.Fatal("complained while typing")
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.topology().failures) != 1 {
		t.Fatal("hid an invalid entry")
	}
}

func TestMapFitsEveryWidth(t *testing.T) {
	const devices = "router=10.0.0.1/8 a-very-long-machine-name=fd00:1111:2222:3333:4444:5555:6666:7777/64 x=10.0.0.0/8 1.1.1.1/30 2.2.2.2/30 3.3.3.3/32 bad"
	for _, mode := range []ColorMode{ColorNever, ColorAlways} {
		for _, moving := range []bool{false, true} {
			for _, text := range []string{"", devices} {
				m := typeInput(newModel(newRenderer(io.Discard, mode, false)), "fd00::/48")
				m.motion.enabled = moving
				inspecting := m
				inspecting.panels, inspecting.focus = []panelID{mapPanel}, focusInspect
				m.devices.SetValue(text)
				for _, width := range []int{18, 24, 32, 44, 60, 78, 112} {
					for _, clock := range []float64{0, 1.3, 2.2} {
						m.motion.clock = clock
						assertFrame(t, m.renderMap(width), width)
						inspecting.motion.clock = clock
						inspecting.selected = int(clock * 2)
						assertFrame(t, inspecting.renderMap(width), width)
					}
				}
				for _, size := range [][2]int{{18, 12}, {40, 24}, {80, 24}, {140, 50}} {
					sized := updateModel(key(m, 't'), tea.WindowSizeMsg{Width: size[0], Height: size[1]})
					if view := sized.View(); lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
						t.Fatal("overflow", size)
					}
				}
			}
		}
	}
}

func TestDeviceDrawingsKeepTheirSize(t *testing.T) {
	for _, kind := range append([]deviceKind{computer}, deviceKinds...) {
		for step := 0; step < 24; step++ {
			if art := kind.art(step); len(art) != 5 {
				t.Fatal(kind.label, "changed height")
			} else {
				for _, line := range art {
					if lipgloss.Width(line) != deviceArtWidth {
						t.Fatalf("%s step %d: %q", kind.label, step, line)
					}
				}
			}
			if lipgloss.Width(kind.icon(step)) != 1 {
				t.Fatal(kind.label, "icon width")
			}
		}
	}
}

func TestInspectMachines(t *testing.T) {
	m := mapModel("192.168.1.0/24", "router=192.168.1.1/26 pc1=192.168.1.10/26 pc2=192.168.1.63/26 srv=192.168.1.70/26")
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyEnter})
	m = key(m, 'i')
	inspect := func() string {
		return strings.Join(strings.Fields(m.renderInspector(m.topology(), 100)), " ")
	}
	expect := func(parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(inspect(), part) {
				t.Fatalf("missing %q in %s", part, inspect())
			}
		}
	}
	expect("router Router · LAN 1", "this device")
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyDown})
	expect("192.168.1.10/26", "255.255.255.192", "192.168.1.1 (router)", "DIRECT router", "VIA ROUTER srv")
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyDown})
	expect("PROBLEM This is the broadcast address")
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyRight})
	expect("srv Server · LAN 2", "none listed", "VIA ROUTER router, pc1")
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyDown})
	expect("router Router")
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyLeft})
	expect("srv Server")
	if !strings.Contains(m.View(), "ADDRESS") {
		t.Fatal("inspector not in view")
	}
	m = updateModel(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.focus != 0 || !m.input.Focused() || m.visible(inspectorWindow) {
		t.Fatal("Esc did not leave the inspector")
	}
	m = key(key(m, 'i'), 't')
	if m.focus != 0 || !m.input.Focused() {
		t.Fatal("closing the map kept the inspector focused")
	}
	if empty := key(testModel(), 'i'); empty.focus != 0 || !panelEnabled(empty.panels, mapPanel) {
		t.Fatal("inspected an empty map")
	}
}
