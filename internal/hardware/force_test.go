package hardware

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"
	"testing"
)

type fakeForce struct{ sent, replies []packet }

func (h *fakeForce) send(f packet) error { h.sent = append(h.sent, f); return nil }
func (h *fakeForce) receive() (packet, error) {
	if len(h.replies) == 0 {
		return packet{}, errors.New("no reply")
	}
	f := h.replies[0]
	h.replies = h.replies[1:]
	return f, nil
}
func (*fakeForce) wait(ctx context.Context) error { return ctx.Err() }
func forceReply(vals ...int) packet {
	f := packet{13}
	for i, v := range vals {
		binary.LittleEndian.PutUint16(f[4+2*i:], uint16(v))
	}
	f[2] = f.check()
	return f
}

func TestForcePackets(t *testing.T) {
	h := &fakeForce{replies: []packet{forceReply(125, 41, 500, 400), forceReply(140, 46, 500, 400)}}
	if err := changeForce(t.Context(), h, ClickPressure, 125, 140); err != nil {
		t.Fatal(err)
	}
	read := packet{13, 7, 84, 1, 0, 1, 0, 8, 0x5b}
	want := []packet{read,
		{13, 15, 149, 0, 0, 9, 0, 0, 0x5b, 140, 0, 46, 0, 244, 1, 144, 1},
		{13, 9, 254, 1, 0, 3, 0, 0, 1, 0x5b, 165}, read}
	if !slices.Equal(h.sent, want) {
		t.Fatal(h.sent)
	}
	if effect(2, 50) != (packet{13, 9, 253, 1, 0, 3, 0, 0, 2, 50, 206}) {
		t.Fatal("pulse")
	}
}
func TestForceChecks(t *testing.T) {
	h := &fakeForce{replies: []packet{forceReply(80, 104), forceReply(125, 41, 500, 400), forceReply(60), forceReply(2)}}
	if got, err := readForceState(t.Context(), h); err != nil || got != (Force{80, 125, 60, 2}) {
		t.Fatal(got, err)
	}
	for _, f := range []ForceField{-1, Vibration, ClickPressure, SlideStrength, HeavyFeedback, 4} {
		h := &fakeForce{}
		if err := changeForce(t.Context(), h, f, 80, 99); !errors.Is(err, ErrRejected) || len(h.sent) != 0 {
			t.Fatal(f, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	h = &fakeForce{}
	if err := changeForce(ctx, h, SlideStrength, 60, 80); !errors.Is(err, context.Canceled) || len(h.sent) != 0 {
		t.Fatal(err)
	}
	bad := forceReply(80, 104)
	bad[2]++
	for _, f := range []packet{bad, forceReply(56, 80), forceReply(80, 128)} {
		h := &fakeForce{replies: []packet{f, f, f}}
		if err := changeForce(t.Context(), h, Vibration, 80, 104); err == nil {
			t.Fatal("accepted invalid or stale report", f)
		}
		for _, cmd := range h.sent {
			if cmd != request(forceFields[Vibration]) {
				t.Fatal("unexpected write", cmd)
			}
		}
	}
	h = &fakeForce{replies: []packet{forceReply(2), forceReply(2)}}
	if err := changeForce(t.Context(), h, HeavyFeedback, 2, 1); err == nil {
		t.Fatal("ignored readback mismatch")
	}
	h = &fakeForce{replies: []packet{forceReply(60)}}
	if err := changeForce(t.Context(), h, SlideStrength, 60, 60); err != nil || len(h.sent) != 1 {
		t.Fatal("rewrote unchanged setting")
	}
}
