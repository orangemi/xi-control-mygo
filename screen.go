package main

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"
)

type point struct{ Lux, Level int }
type curve struct {
	N      int
	Points [12]point
}

func standardCurve() curve {
	return curve{6, [12]point{{0, 12}, {20, 24}, {100, 40}, {400, 62}, {1200, 82}, {5000, 100}}}
}
func (q curve) valid() bool {
	if q.N < 2 || q.N > 12 {
		return false
	}
	for i, p := range q.Points[:q.N] {
		if p.Lux < 0 || p.Lux > 100000 || p.Level < 0 || p.Level > 100 {
			return false
		}
		if i > 0 && (p.Lux <= q.Points[i-1].Lux || p.Level < q.Points[i-1].Level) {
			return false
		}
	}
	return true
}
func bound(n, lo, hi int) int { return min(hi, max(lo, n)) }
func (q *curve) move(i int, p point) {
	if i < 0 || i >= q.N {
		return
	}
	lo, hi := point{-1, 0}, point{100001, 100}
	if i > 0 {
		lo = q.Points[i-1]
	}
	if i+1 < q.N {
		hi = q.Points[i+1]
	}
	q.Points[i] = point{bound(p.Lux, lo.Lux+1, hi.Lux-1), bound(p.Level, lo.Level, hi.Level)}
}
func (q *curve) insert(p point) int {
	if q.N == len(q.Points) || p.Lux < 0 || p.Lux > 100000 {
		return -1
	}
	i := 0
	for i < q.N && q.Points[i].Lux < p.Lux {
		i++
	}
	if i < q.N && q.Points[i].Lux == p.Lux {
		return -1
	}
	copy(q.Points[i+1:], q.Points[i:q.N])
	q.N++
	q.move(i, p)
	return i
}
func (q *curve) remove(i int) {
	if q.N <= 2 || i < 0 || i >= q.N {
		return
	}
	copy(q.Points[i:], q.Points[i+1:q.N])
	q.N--
	q.Points[q.N] = point{}
}
func (q curve) nearest(lux int) int {
	best := 0
	for i, p := range q.Points[:q.N] {
		if math.Abs(float64(p.Lux-lux)) < math.Abs(float64(q.Points[best].Lux-lux)) {
			best = i
		}
	}
	return best
}
func (q curve) at(lux int) int { return int(math.Round(q.interpolate(float64(lux)))) }
func (q curve) interpolate(lux float64) float64 {
	a := q.Points[0]
	if lux <= float64(a.Lux) {
		return float64(a.Level)
	}
	for _, b := range q.Points[1:q.N] {
		if lux <= float64(b.Lux) {
			return float64(a.Level) + (lux-float64(a.Lux))*float64(b.Level-a.Level)/float64(b.Lux-a.Lux)
		}
		a = b
	}
	return float64(a.Level)
}
func (q *curve) train(lux, level int) {
	lux = bound(lux, 0, 100000)
	i := q.nearest(lux)
	if q.N < 12 && q.Points[i].Lux != lux {
		i = q.insert(point{lux, level})
	}
	// Retain monotonicity even if the new observation lies outside the two
	// neighbors. Only the selected supply's curve is edited.
	q.Points[i].Level = level
	for j := 0; j < i; j++ {
		q.Points[j].Level = min(q.Points[j].Level, level)
	}
	for j := i + 1; j < q.N; j++ {
		q.Points[j].Level = max(q.Points[j].Level, level)
	}
}

type sample struct {
	At  time.Time
	Lux int
}
type lightState struct {
	Samples               []sample
	Known                 bool
	Last                  int
	Pause, Step, ReturnAt time.Time
	Override              bool
}

func (s *lightState) median(now time.Time, value int, seconds int) int {
	cut := now.Add(-time.Duration(seconds) * time.Second)
	for len(s.Samples) > 0 && !s.Samples[0].At.After(cut) {
		s.Samples = s.Samples[1:]
	}
	s.Samples = append(s.Samples, sample{now, value})
	values := make([]int, len(s.Samples))
	for i, v := range s.Samples {
		values[i] = v.Lux
	}
	slices.Sort(values)
	n := len(values)
	return (values[n/2] + values[(n-1)/2]) / 2
}

func (c *control) light(ctx context.Context, now time.Time, transition bool) error {
	r, cfg, s := &c.r, &c.cfg, &c.state.Light
	if transition {
		*s = lightState{}
	}
	if r.Online == nil || r.Bright == nil || (!cfg.Remember && !cfg.AutoLight && !cfg.Cap) {
		return nil
	}
	src := supply(r)
	actual := *r.Bright
	if r.Policy.Adaptive != nil && *r.Policy.Adaptive && (cfg.AutoLight || cfg.Cap) {
		*s = lightState{}
		return nil
	}
	manual := s.Known && actual != s.Last
	cap := 100
	if cfg.Cap {
		cap = cfg.Caps[src]
	}
	prev := *cfg
	target := actual
	if manual && actual > s.Last && actual > cap {
		s.Pause = now.Add(2 * time.Hour)
		s.Step = s.Pause
	}
	if cfg.AutoLight && r.Lux != nil {
		lux := s.median(now, int(math.Round(*r.Lux)), cfg.MedianSec)
		q := &cfg.Curves[src]
		if manual {
			if cfg.Learn {
				q.train(lux, actual)
			} else {
				s.Override = true
				s.ReturnAt = now.Add(time.Minute)
			}
		}
		if s.Override && !now.Before(s.ReturnAt) && (cfg.Return == "始终" || cfg.Return == "仅电池" && src == 0) {
			s.Override = false
		}
		if !manual && !s.Override && !now.Before(s.Pause) {
			target = min(q.at(lux), cap)
			if target >= actual-2 && target <= actual+2 {
				target = actual
			}
		}
	} else if !cfg.AutoLight && cfg.Remember {
		if transition && cfg.Memory[src] >= 0 {
			target = min(cap, cfg.Memory[src])
		} else if actual <= cap && (!s.Known || manual) {
			cfg.Memory[src] = actual
		}
	}
	if actual > cap && target >= actual && !now.Before(s.Pause) {
		if s.Step.IsZero() {
			s.Step = now.Add(time.Minute)
		}
		if !now.Before(s.Step) {
			target = cap + (actual-cap)/2
			if actual-cap <= 2 {
				target = cap
			}
			s.Step = now.Add(time.Minute)
		}
	} else if actual <= cap {
		s.Step = time.Time{}
	}
	s.Last, s.Known = actual, true
	if prev != *cfg {
		if err := c.persist(); err != nil {
			return err
		}
	}
	if target != actual {
		if err := c.sys.SetBrightness(ctx, actual, target); err != nil {
			return err
		}
		r.Bright = &target
		s.Last = target
	}
	return nil
}

func closest(rates []int, want int) int {
	best := 0
	for _, hz := range rates {
		delta := math.Abs(float64(hz - want))
		if best == 0 || delta < math.Abs(float64(best-want)) || delta == math.Abs(float64(best-want)) && hz > best {
			best = hz
		}
	}
	return best
}
func (c automation) cycleRates(all []int) []int {
	var options []int
	for _, hz := range all {
		if slices.Contains(c.Cycle[:], hz) {
			options = append(options, hz)
		}
	}
	if len(options) < 2 {
		return all
	}
	return options
}
func (c *control) rate(cycle bool) error {
	d, cfg := &c.r.Display, &c.cfg
	if cfg.HideRate || (!cycle && !cfg.AutoRate && !cfg.HoldRate) {
		return nil
	}
	if len(d.Rates) < 2 || d.Name == "" || c.r.Online == nil {
		return errors.New("无法确认多档活动内屏或供电")
	}
	src := supply(&c.r)
	target := closest(d.Rates, cfg.Rates[src])
	if cycle {
		options := cfg.cycleRates(d.Rates)
		target = options[0]
		for _, hz := range options {
			if hz > d.Hz {
				target = hz
				break
			}
		}
	}
	if target != d.Hz {
		if err := c.sys.SetRate(*d, target); err != nil {
			return err
		}
		d.Hz = target
	}
	if cfg.HoldRate && cycle {
		cfg.Rates[src] = target
		return c.persist()
	}
	return nil
}
