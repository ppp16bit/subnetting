package ui

import "strings"

const (
	deviceArtWidth       = 11
	deviceStepsPerSecond = 4
)

// deviceKind draws one type of machine: a one-cell icon for the map and a
// larger drawing for the inspector. The first frame is shown without animation.
type deviceKind struct {
	label    string
	icons    []string
	prefixes []string // names that select this kind
	art      func(step int) []string
}

var computer = deviceKind{label: "Computer", icons: []string{"▣", "▣", "▣", "▢"}, art: computerArt}

var deviceKinds = []deviceKind{
	{label: "Router", icons: []string{"◆", "◆", "◈", "◇", "◈"}, prefixes: []string{"router", "gateway", "gw", "roteador"}, art: routerArt},
	{label: "Server", icons: []string{"▤", "▤", "▥", "▦"}, prefixes: []string{"server", "srv", "servidor", "web", "dns", "db"}, art: serverArt},
	{label: "Printer", icons: []string{"▭", "▭", "▭", "▬"}, prefixes: []string{"printer", "impressora"}, art: printerArt},
	{label: "Phone", icons: []string{"▯", "▯", "▯", "▮"}, prefixes: []string{"phone", "cel"}, art: phoneArt},
	{label: "Access point", icons: []string{"◉", "◎", "○", "◎"}, prefixes: []string{"ap", "wifi"}, art: accessPointArt},
}

func kindOf(name string) deviceKind {
	name = strings.ToLower(name)
	for _, kind := range deviceKinds {
		for _, prefix := range kind.prefixes {
			if strings.HasPrefix(name, prefix) {
				return kind
			}
		}
	}
	return computer
}

func (k deviceKind) icon(step int) string { return k.icons[step%len(k.icons)] }

// deviceStep is the animation frame. Machines start at different frames so
// that they do not blink together.
func (mo motion) deviceStep(machine int) int {
	if !mo.enabled {
		return 0
	}
	return int(mo.clock*deviceStepsPerSecond) + machine*3
}

// lights returns count lamps, of which some are on in each step.
func lights(step, count int) string {
	lamps := make([]string, count)
	for i := range lamps {
		lamps[i] = "○"
		if (step*(i+2)+i)%3 != 1 {
			lamps[i] = "●"
		}
	}
	return strings.Join(lamps, " ")
}

func computerArt(step int) []string {
	wave := []rune("▁▂▃▅▆▅▃▂")
	screen := make([]rune, 7)
	for i := range screen {
		screen[i] = wave[(i+step)%len(wave)]
	}
	prompt := ">_     "
	if step%4 >= 2 {
		prompt = ">      "
	}
	return []string{
		"╭─────────╮",
		"│ " + string(screen) + " │",
		"│ " + prompt + " │",
		"╰────┬────╯",
		"  ━━━┷━━━  ",
	}
}

func serverArt(step int) []string {
	return []string{
		"╭─────────╮",
		"│ ▬▬  " + lights(step, 2) + " │",
		"├─────────┤",
		"│ ▬▬  " + lights(step+1, 2) + " │",
		"╰─────────╯",
	}
}

func routerArt(step int) []string {
	signal := []string{"     •     ", "    (•)    ", "   ((•))   ", "  (((•)))  "}
	return []string{
		signal[(step+2)%len(signal)],
		"  │     │  ",
		"╭─┴─────┴─╮",
		"│ " + lights(step, 4) + " │",
		"╰─────────╯",
	}
}

func printerArt(step int) []string {
	paper := []string{"≡≡≡≡≡", "     ", "≡    ", "≡≡   ", "≡≡≡  ", "≡≡≡≡ "}
	return []string{
		"  ╭─────╮  ",
		"╭─┴─────┴─╮",
		"│ ▬▬▬   " + lights(step, 1) + " │",
		"╰─┬─────┬─╯",
		"  │" + paper[step%len(paper)] + "│  ",
	}
}

func phoneArt(step int) []string {
	bars := []string{"▂▄▆", "▂▄ ", "▂  ", "▂▄ "}
	return []string{
		"  ╭─────╮  ",
		"  │ " + bars[step%len(bars)] + " │  ",
		"  │     │  ",
		"  │  " + lights(step, 1) + "  │  ",
		"  ╰─────╯  ",
	}
}

func accessPointArt(step int) []string {
	signal := []string{"     •     ", "   ( • )   ", " ( ( • ) ) ", "(  ( • )  )"}
	return []string{
		signal[(step+2)%len(signal)],
		"     │     ",
		"╭────┴────╮",
		"│  " + lights(step, 3) + "  │",
		"╰─────────╯",
	}
}
