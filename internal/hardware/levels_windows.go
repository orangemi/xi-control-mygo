package hardware

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync/atomic"
	"time"
)

// Pass integer deltas over stdin and read back the active panel after
// applying a change. Zero is used for the read-only integration test.
const levelScript = `
while ($null -ne ($line=[Console]::ReadLine())) {
 try {
  $delta=[int]$line
  $items=@(Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightness | Where-Object Active)
  if ($items.Count -ne 1) {throw 'ambiguous'}
  $id=$items[0].InstanceName
  $value=[int]$items[0].CurrentBrightness
  $want=[Math]::Max(0,[Math]::Min(100,$value+$delta))
  if ($value -ne $want) {
   $method=@(Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightnessMethods | Where-Object { $_.InstanceName -eq $id })
   if ($method.Count -ne 1) {throw 'ambiguous'}
   $null=Invoke-CimMethod -InputObject $method[0] -MethodName WmiSetBrightness -Arguments @{Timeout=[uint32]0;Brightness=[byte]$want}
   for($i=0;$i -lt 6;$i++){
    $got=Get-CimInstance -Namespace root/wmi -ClassName WmiMonitorBrightness | Where-Object { $_.Active -and $_.InstanceName -eq $id }
    if ($null -eq $got) {throw 'disconnected'}
    $value=[int]$got.CurrentBrightness
    if ($value -eq $want) {break}
    Start-Sleep -Milliseconds 30
   }
  }
  [Console]::WriteLine($value)
 }catch{ [Console]::WriteLine(-1) }
}
`

type levelStream struct {
	in     io.WriteCloser
	out    *bufio.Scanner
	stop   func()
	cancel context.CancelFunc
}

func (s *levelStream) close() {
	if s.stop != nil {
		s.stop()
		*s = levelStream{}
	}
}
func (s *levelStream) start(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	cmd, err := powershell(ctx, levelScript)
	if err != nil {
		cancel()
		return err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		cancel()
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		cancel()
		return err
	}
	s.cancel = cancel
	s.in = in
	s.out = bufio.NewScanner(out)
	s.stop = func() { in.Close(); cancel(); cmd.Wait() }
	return nil
}
func (s *levelStream) step(ctx context.Context, delta int) (int, error) {
	if s.stop == nil {
		if panelName() == "" {
			return 0, ErrChanged
		}
		if err := s.start(ctx); err != nil {
			return 0, err
		}
	}
	watchdog := time.AfterFunc(6*time.Second, s.cancel)
	defer watchdog.Stop()
	if _, err := fmt.Fprintln(s.in, delta); err == nil && s.out.Scan() {
		if n, err := strconv.Atoi(s.out.Text()); err == nil && n >= 0 && n <= 100 {
			return n, nil
		}
	}
	s.close()
	return 0, errors.New("内屏亮度读取或调节失败")
}

// Keep raw input and the mouse callback independent of WMI and HID
// latency. Accumulate motion, never queue stale absolute positions.
func WatchPad(parent context.Context, d Device, opt PadOptions, emit func(PadStep, error)) error {
	if !Elevated() {
		return ErrAccess
	}
	if !opt.Edges {
		return readPad(parent, d, opt, func(step PadStep) { emit(step, nil) })
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var pending [2]atomic.Int32
	motion := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		err := readPad(ctx, d, opt, func(step PadStep) {
			if step.Heavy {
				emit(step, nil)
				return
			}
			i := 0
			if step.Axis == "音量" {
				i = 1
			}
			pending[i].Add(int32(step.Delta))
			select {
			case motion <- struct{}{}:
			default:
			}
		})
		cancel()
		done <- err
	}()
	var pulseHandle vendorHandle
	if opt.Pulses {
		h, err := forceOpen(d)
		if err == nil {
			pulseHandle = h
			defer h.close()
		} else {
			emit(PadStep{}, errors.New("滑动振感不可用"))
		}
	}
	var brightness levelStream
	defer brightness.close()
	var lastPulse time.Time
	var idle <-chan time.Time
	for {
		select {
		case err := <-done:
			return err
		case <-idle:
			brightness.close()
			idle = nil
		case <-motion:
			// Group adjacent reports without waking the app between gestures.
			select {
			case err := <-done:
				return err
			case <-time.After(50 * time.Millisecond):
			}
			for i, axis := range []string{"亮度", "音量"} {
				delta := int(pending[i].Swap(0))
				if delta == 0 || ctx.Err() != nil {
					continue
				}
				var n int
				var err error
				if i == 0 {
					n, err = brightness.step(ctx, delta)
					idle = time.After(15 * time.Second)
				} else {
					n, err = volumeStep(delta)
				}
				if ctx.Err() != nil {
					continue
				}
				emit(PadStep{Axis: axis, Level: n, Delta: delta}, err)
				now := time.Now()
				if err == nil && pulseHandle != 0 && now.Sub(lastPulse) >= time.Duration(opt.PulseMS)*time.Millisecond {
					lastPulse = now
					if pulse(pulseHandle) != nil {
						pulseHandle = 0
						emit(PadStep{}, errors.New("滑动振感失败"))
					}
				}
			}
		}
	}
}
