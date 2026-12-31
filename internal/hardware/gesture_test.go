package hardware

import (
	"testing"
	"time"
)

func TestEdgeTravel(t *testing.T) {
	for _, tt := range []struct {
		start  float64
		swap   bool
		swipes int
		axis   string
		delta  int
	}{
		{.06, false, 1, "亮度", 60}, {.94, false, 2, "音量", 30},
		{.06, true, 3, "音量", 20}, {.94, true, 2, "亮度", 30},
		{.09, false, 1, "", 0}, {.91, true, 3, "", 0},
	} {
		opt := PadOptions{Edges: true, StripMM: 12, Swap: tt.swap, Swipes: tt.swipes}
		var g PadGesture
		sum := 0
		// Send 1% increments, smaller than one step.
		for i := 0; i <= 120; i++ {
			p := Contact{X: tt.start, Y: float64(20+abs32(int32(i-60))) / 100, Pressure: 600}
			step := g.Update([]Contact{p}, opt, 139)
			if step.Heavy || step.Delta != 0 && step.Axis != tt.axis || step.Axis == "音量" && step.Delta%2 != 0 {
				t.Fatalf("%+v: %+v", tt, step)
			}
			sum += step.Delta
			if i == 60 && sum != tt.delta {
				t.Fatalf("%+v: total %d", tt, sum)
			}
		}
		if sum != 0 {
			t.Fatal("drift after reversal", sum)
		}
	}
}

func TestGestureCancellation(t *testing.T) {
	opt := PadOptions{Edges: true, StripMM: 12, Swipes: 1, Heavy: "右击"}
	start := Contact{ID: 1, X: .06, Y: .7}
	end := Contact{ID: 1, X: .06, Y: .3}
	for name, interruption := range map[string][]Contact{
		"second finger":   {start, end},
		"palm":            {{ID: 1, X: .06, Y: .6, Palm: true}},
		"replacement":     {{ID: 2, X: .06, Y: .6}},
		"horizontal drag": {{ID: 1, X: .2, Y: .6}},
	} {
		t.Run(name, func(t *testing.T) {
			var g PadGesture
			for _, frame := range [][]Contact{{start}, interruption, {start}, {end}, nil, {start}} {
				if got := g.Update(frame, opt, 139); got != (PadStep{}) {
					t.Fatal(got)
				}
			}
			if got := g.Update([]Contact{end}, opt, 139); got.Delta != 40 {
				t.Fatal(got)
			}
		})
	}
	var g PadGesture
	for _, x := range []float64{.09, .07, .06} {
		if got := g.Update([]Contact{{X: x, Y: x * 7}}, opt, 139); got != (PadStep{}) {
			t.Fatal("moved in from center", got)
		}
	}
}
func TestPressureOnce(t *testing.T) {
	var g PadGesture
	opt := PadOptions{Heavy: "计算器"}
	press := func(y float64, pressure uint32) bool {
		return g.Update([]Contact{{X: .5, Y: y, Pressure: pressure}}, opt, 139).Heavy
	}
	if press(.4, 500) || !press(.4, 501) || press(.4, 600) || press(.4, 100) || press(.4, 600) {
		t.Fatal("threshold or long press")
	}
	g.Update(nil, opt, 139)
	if press(.4, 100) || press(.5, 550) {
		t.Fatal("drag")
	}
	g.Update(nil, opt, 139)
	if !press(.4, 600) {
		t.Fatal("new touch")
	}
	g.Update(nil, opt, 139)
	opt.Heavy = ""
	if press(.4, 600) {
		t.Fatal("disabled")
	}
}
func TestClickGate(t *testing.T) {
	var g clickGate
	now := time.Unix(100, 0)
	if !g.down(10, 10, now) || g.drag(11, 11, now) {
		t.Fatal("jitter")
	}
	if suppress, click := g.up(); !suppress || !click {
		t.Fatal("light click must be replayed")
	}
	g.down(0, 0, now)
	if !g.heavy(now.Add(100*time.Millisecond)) || g.heavy(now) {
		t.Fatal("replace exactly once")
	}
	if suppress, click := g.up(); !suppress || click {
		t.Fatal("extra left click")
	}
	for _, v := range []struct {
		x     int32
		delay time.Duration
	}{{5, 0}, {0, clickWindow + 1}} {
		g.down(0, 0, now)
		if !g.drag(v.x, 0, now.Add(v.delay)) || g.heavy(now.Add(v.delay)) {
			t.Fatal("long press or drag")
		}
		if suppress, click := g.up(); suppress || click {
			t.Fatal("release must pass through")
		}
	}
}
