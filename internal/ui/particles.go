package ui

import (
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	framesPerSecond = 15
	// Windows move for a fraction of a second and need smoother frames.
	transitionFramesPerSecond = 45
	burstLifetime             = 1.6 // seconds
	maxFieldRows              = 14
	minFieldRows              = 3
	minStripWidth             = 6
)

// ink orders what a cell shows when several particles share it: a cell has a
// single color, so the highest value wins.
type ink uint8

const (
	inkNone ink = iota
	inkLink
	inkNode
	inkPacket
	inkSuccess
)

type burst struct {
	born  float64
	large bool // a valid network, as opposed to a single keystroke
}

// motion holds only a clock and recent events. Every particle position is a
// pure function of them, so a Model copy never shares mutable animation state
// and a resize needs no simulation reset.
type motion struct {
	enabled     bool
	loop        int // identifies the live tick loop; stale ticks are dropped
	clock       float64
	bursts      []burst
	transitions []transition
}

type motionTick struct {
	loop    int
	elapsed float64
}

func (mo motion) tick() tea.Cmd {
	if !mo.enabled {
		return nil
	}
	next := mo.nextTick()
	delay := time.Duration(next.elapsed * float64(time.Second))
	return tea.Tick(delay, func(time.Time) tea.Msg { return next })
}

func (mo motion) nextTick() motionTick {
	rate := framesPerSecond
	if len(mo.liveTransitions("")) > 0 {
		rate = transitionFramesPerSecond
	}
	return motionTick{loop: mo.loop, elapsed: 1 / float64(rate)}
}

func (mo motion) toggle() motion {
	mo.enabled = !mo.enabled
	mo.loop++
	mo.bursts = nil
	mo.transitions = nil
	return mo
}

func (mo motion) advance(elapsed float64) motion {
	mo.clock += elapsed
	mo.transitions = mo.liveTransitions("")
	mo.bursts = mo.recentBursts()
	return mo
}

func (mo motion) recentBursts() []burst {
	var live []burst
	for _, b := range mo.bursts {
		if mo.clock-b.born < burstLifetime {
			live = append(live, b)
		}
	}
	return live
}

func (mo motion) emit(large bool) motion {
	if mo.enabled {
		mo.bursts = append(mo.recentBursts(), burst{born: mo.clock, large: large})
	}
	return mo
}

// canvas plots dots on Braille cells: 2 dots wide and 4 dots high per cell.
type canvas struct {
	cols, rows int
	dots       []uint8
	inks       []ink
}

func newCanvas(cols, rows int) *canvas {
	return &canvas{cols: cols, rows: rows, dots: make([]uint8, cols*rows), inks: make([]ink, cols*rows)}
}

var brailleDots = [4][2]uint8{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

func (c *canvas) plot(fx, fy float64, color ink) {
	x, y := int(math.Floor(fx)), int(math.Floor(fy))
	if x < 0 || y < 0 || x >= c.cols*2 || y >= c.rows*4 {
		return
	}
	cell := y/4*c.cols + x/2
	c.dots[cell] |= brailleDots[y%4][x%2]
	c.inks[cell] = max(c.inks[cell], color)
}

// line plots every step-th dot, so a larger step gives a fainter link.
func (c *canvas) line(x0, y0, x1, y1 float64, step int, color ink) {
	length := int(max(math.Abs(x1-x0), math.Abs(y1-y0)))
	for i := 0; i <= length; i += step {
		at := float64(i) / float64(max(1, length))
		c.plot(x0+(x1-x0)*at, y0+(y1-y0)*at, color)
	}
}

func (c *canvas) render(styles styleSet) []string {
	lines := make([]string, c.rows)
	for row := range lines {
		var out, run strings.Builder
		current := inkNone
		flush := func() {
			if current == inkNone {
				out.WriteString(run.String())
			} else {
				out.WriteString(styles.particle(current).Render(run.String()))
			}
			run.Reset()
		}
		for col := 0; col < c.cols; col++ {
			cell := row*c.cols + col
			if c.inks[cell] != current {
				flush()
				current = c.inks[cell]
			}
			if c.dots[cell] == 0 {
				run.WriteByte(' ')
			} else {
				run.WriteRune(rune(0x2800 + int(c.dots[cell])))
			}
		}
		flush()
		lines[row] = out.String()
	}
	return lines
}

func (s styleSet) particle(color ink) lipgloss.Style {
	switch color {
	case inkNode:
		return s.particleNodeStyle
	case inkPacket:
		return s.particlePacketStyle
	case inkSuccess:
		return s.particleSuccessStyle
	default:
		return s.particleLinkStyle
	}
}

// noise returns a repeatable value in [0, 1) for a particle and a property.
func noise(particle, property int) float64 {
	v := math.Sin(float64(particle)*127.1+float64(property)*311.7) * 43758.5453
	return v - math.Floor(v)
}

// spread places consecutive particles evenly over [0, 1) without clumps.
func spread(particle int, ratio float64) float64 {
	v := float64(particle+1) * ratio
	return v - math.Floor(v)
}

// bounce moves back and forth across [0, 1] at a constant speed.
func bounce(v float64) float64 {
	return math.Abs(math.Mod(math.Abs(v), 2) - 1)
}

// drawBursts sends sparks outward from (x, y); they slow down, fall and thin out.
func (mo motion) drawBursts(c *canvas, x, y, reach float64) {
	for n, b := range mo.recentBursts() {
		age := mo.clock - b.born
		count, spread, color := 12, reach*0.35, inkNode
		if b.large {
			count, spread, color = 90, reach, inkSuccess
		}
		for i := 0; i < count; i++ {
			seed := i + n*101
			if age > burstLifetime*(0.35+0.65*noise(seed, 11)) {
				continue
			}
			angle := 2 * math.Pi * noise(seed, 12)
			distance := spread * (0.25 + 0.75*noise(seed, 13)) * (1 - math.Exp(-3*age))
			c.plot(x+math.Cos(angle)*distance, y+math.Sin(angle)*distance*0.6+4*age*age, color)
		}
	}
}

// field draws a drifting network: nodes, links between neighbors, and packets
// traveling along some of the links.
func (mo motion) field(styles styleSet, cols, rows int) string {
	c := newCanvas(cols, rows)
	width, height := float64(cols*2-1), float64(rows*4-1)
	type point struct{ x, y float64 }
	count := min(30, max(5, cols*rows/30))
	// Nodes join one by one during the first two seconds.
	count = min(count, 1+int(mo.clock/2*float64(count)))
	nodes := make([]point, count)
	for i := range nodes {
		nodes[i] = point{
			x: width * bounce(2*spread(i, 0.6180)+mo.clock*(0.015+0.03*noise(i, 2))),
			y: height * bounce(2*spread(i, 0.7549)+mo.clock*(0.02+0.05*noise(i, 4))),
		}
	}
	const near, far, maxLinks = 18.0, 34.0, 2
	for i, a := range nodes {
		links := 0
		for j := i + 1; j < len(nodes) && links < maxLinks; j++ {
			b := nodes[j]
			distance := math.Hypot(a.x-b.x, a.y-b.y)
			if distance > far {
				continue
			}
			links++
			step := 2
			if distance > near {
				step = 4
			}
			c.line(a.x, a.y, b.x, b.y, step, inkLink)
			if (i*7+j*13)%4 == 0 {
				at := math.Mod(mo.clock*0.7+noise(i, j), 1)
				x, y := a.x+(b.x-a.x)*at, a.y+(b.y-a.y)*at
				c.plot(x, y, inkPacket)
				c.plot(x+1, y, inkPacket)
			}
		}
		for _, d := range [][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
			c.plot(a.x+d[0], a.y+d[1], inkNode)
		}
	}
	mo.drawBursts(c, width/2, height*0.4, min(width/2, height*1.6))
	return strings.Join(c.render(styles), "\n")
}

// strip draws the particle stream shown in the header.
func (mo motion) strip(styles styleSet, cols, rows int) []string {
	c := newCanvas(cols, rows)
	width, height := float64(cols*2-1), float64(rows*4-1)
	for i := 0; i < max(6, cols*2/3); i++ {
		speed := 0.08 + 0.14*noise(i, 5)
		at := math.Mod(noise(i, 6)+mo.clock*speed, 1)
		color := inkLink
		if i%3 == 0 {
			color = inkNode
		} else if i%7 == 0 {
			color = inkPacket
		}
		for tail := 0; tail < 3; tail++ {
			x := at*width - float64(tail)
			wave := 0.5 + 0.35*math.Sin(x/width*2*math.Pi+mo.clock*1.4) + 0.3*(noise(i, 7)-0.5)
			c.plot(x, height*wave, color)
		}
	}
	mo.drawBursts(c, width/2, height/2, width/2)
	return c.render(styles)
}
