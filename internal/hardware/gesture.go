package hardware

import (
	"math"
	"time"
)

type PadOptions struct {
	Edges, Swap, Pulses      bool
	StripMM, Swipes, PulseMS int
	Heavy                    string
}
type Contact struct {
	ID       uint32
	X, Y     float64 // normalized to [0,1], origin at upper left
	Pressure uint32
	Palm     bool
}
type PadStep struct {
	Axis         string
	Delta, Level int
	Heavy        bool
}

// One decision per contact sequence. After a second finger, palm, ID
// change or horizontal drag, wait until every finger has left the pad.
type PadGesture struct {
	active, blocked bool
	start           Contact
	axis            string
	anchor          float64
	fraction        int
}

func (g *PadGesture) Update(contacts []Contact, opt PadOptions, width int) PadStep {
	var none PadStep
	if len(contacts) == 0 {
		*g = PadGesture{}
		return none
	}
	if len(contacts) != 1 || contacts[0].Palm {
		g.blocked = true
	}
	if g.blocked {
		return none
	}
	p := contacts[0]
	if !g.active {
		g.active = true
		g.start = p
		g.anchor = p.Y
		if opt.Edges && width > 0 {
			margin := min(.35, float64(opt.StripMM)/float64(width))
			if p.X <= margin || p.X >= 1-margin {
				g.axis = "亮度"
				if (p.X > .5) != opt.Swap {
					g.axis = "音量"
				}
			}
		}
	}
	if g.start.ID != p.ID || math.Abs(g.start.X-p.X) > .05 {
		g.blocked = true
		return none
	}
	if g.axis == "" {
		if math.Abs(g.start.Y-p.Y) > .04 {
			g.blocked = true
			return none
		}
		if opt.Heavy != "" && p.Pressure > 500 {
			g.blocked = true
			return PadStep{Heavy: true}
		}
		return none
	}
	steps := int(math.Trunc(math.Round((g.anchor-p.Y)*50e6) / 1e6))
	if steps == 0 {
		return none
	}
	g.anchor -= float64(steps) / 50
	// Preserve partial steps when a full range takes two or three strokes.
	g.fraction += 2 * steps
	quantum := 1
	if g.axis == "音量" {
		quantum = 2
	}
	unit := max(1, opt.Swipes) * quantum
	delta := g.fraction / unit
	g.fraction -= delta * unit
	if delta == 0 {
		return none
	}
	return PadStep{Axis: g.axis, Delta: delta * quantum}
}

func MouseAction(action string) bool {
	return action == "右击" || action == "中击" || action == "双击"
}

// Only a left press with a concurrent single pad contact is eligible.
// Release a pending click to Windows early if it turns into a drag.
type clickGate struct {
	pending, consumed bool
	x, y              int32
	until             time.Time
}

const clickWindow = 130 * time.Millisecond

func (g *clickGate) down(x, y int32, now time.Time) bool {
	if g.pending || g.consumed {
		return false
	}
	*g = clickGate{pending: true, x: x, y: y, until: now.Add(clickWindow)}
	return true
}
func (g *clickGate) drag(x, y int32, now time.Time) bool {
	if !g.pending {
		return false
	}
	if now.Before(g.until) && abs32(x-g.x) < 5 && abs32(y-g.y) < 5 {
		return false
	}
	g.pending = false
	return true
}
func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
func (g *clickGate) heavy(now time.Time) bool {
	if !g.pending || now.After(g.until) {
		return false
	}
	g.pending = false
	g.consumed = true
	return true
}
func (g *clickGate) up() (suppress, click bool) {
	suppress = g.pending || g.consumed
	click = g.pending
	*g = clickGate{}
	return
}
