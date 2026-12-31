package hardware

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"
	"time"
)

// BLTP7853 force-feedback collection. Keep all write opcodes private and
// expose only the four user choices with known presets.
type Force struct {
	Vibration, Pressure, Slide, Heavy int
}
type ForceField int

const (
	Vibration ForceField = iota
	ClickPressure
	SlideStrength
	HeavyFeedback
)

type forceSpec struct {
	code    byte
	count   int
	presets []int
}

var forceFields = [...]forceSpec{
	{0x5d, 2, []int{56, 80, 104}},
	{0x5b, 4, []int{100, 125, 140}},
	{0x58, 1, []int{40, 60, 80}},
	{0x59, 1, []int{1, 2}},
}

func (s Force) Value(field ForceField) int {
	return [...]int{s.Vibration, s.Pressure, s.Slide, s.Heavy}[field]
}
func (s *Force) Put(field ForceField, value int) {
	*[...]*int{&s.Vibration, &s.Pressure, &s.Slide, &s.Heavy}[field] = value
}

type packet [33]byte

func (f packet) check() byte {
	var b byte
	for _, n := range f[3:32] {
		b ^= n
	}
	return b + 1
}
func request(spec forceSpec) packet {
	f := packet{13, 7, 0, 1, 0, 1, 0, byte(spec.count * 2), spec.code}
	f[2] = f.check()
	return f
}
func effect(op, code byte) packet {
	f := packet{13, 9, 0, 1, 0, 3, 0, 0, op, code, -code}
	f[2] = f.check()
	return f
}
func values(field ForceField, level int) ([]int, error) {
	if field < 0 || int(field) >= len(forceFields) || !slices.Contains(forceFields[field].presets, level) {
		return nil, ErrRejected
	}
	switch field {
	case Vibration:
		return []int{level, level + 24}, nil
	case ClickPressure:
		return []int{level, level * 33 / 100, 500, 400}, nil
	}
	return []int{level}, nil
}
func setting(spec forceSpec, v []int) packet {
	size := byte(2 * len(v))
	f := packet{13, 7 + size, 0, 0, 0, 1 + size, 0, 0, spec.code}
	for i, n := range v {
		binary.LittleEndian.PutUint16(f[9+2*i:], uint16(n))
	}
	f[2] = f.check()
	return f
}

type forceIO interface {
	send(packet) error
	receive() (packet, error)
	wait(context.Context) error
}

func readForce(ctx context.Context, h forceIO, field ForceField) ([]int, error) {
	spec := forceFields[field]
	for range 3 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := h.send(request(spec)); err != nil {
			return nil, err
		}
		if err := h.wait(ctx); err != nil {
			return nil, err
		}
		f, err := h.receive()
		if err != nil || f[0] != 13 || f[2] != f.check() {
			continue
		}
		v := make([]int, spec.count)
		for i := range v {
			v[i] = int(binary.LittleEndian.Uint16(f[4+i*2:]))
		}
		if v[0] > 0 {
			return v, nil
		}
	}
	return nil, errors.New("触控板未返回有效读数")
}

func readForceState(ctx context.Context, h forceIO) (Force, error) {
	var state Force
	for i := range forceFields {
		field := ForceField(i)
		v, err := readForce(ctx, h, field)
		if err != nil {
			return state, err
		}
		if field == Vibration && v[1] != v[0]+24 {
			return state, ErrChanged
		}
		state.Put(field, v[0])
	}
	return state, nil
}

func changeForce(ctx context.Context, h forceIO, field ForceField, before, level int) error {
	v, err := values(field, level)
	if err != nil {
		return err
	}
	current, err := readForce(ctx, h, field)
	if err != nil {
		return err
	}
	if current[0] != before || field == Vibration && current[1] != before+24 {
		return ErrChanged
	}
	if slices.Equal(current, v) {
		return nil
	}
	spec := forceFields[field]
	for _, cmd := range []packet{setting(spec, v), effect(1, spec.code)} {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := h.send(cmd); err != nil {
			return err
		}
		if err := h.wait(ctx); err != nil {
			return err
		}
	}
	after, err := readForce(ctx, h, field)
	if err != nil || !slices.Equal(v, after) {
		return errors.New("触控板设置回读不一致，请重新读取")
	}
	return nil
}

func settle(ctx context.Context) error {
	select {
	case <-time.After(120 * time.Millisecond):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
