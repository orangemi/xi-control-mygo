package hardware

import (
	"math"
	"time"
)

// A zero is a real reading (including idle GPU engines). Leave unsupported
// meters unset so a provider failure never paints a drop to zero.
type Metrics struct {
	At                                 time.Time `json:"-"`
	CPU, Memory, GPU, NPU              *float64
	CPUMHz, GPUMHz, CPUWatts, GPUWatts *float64
	BatteryWatts                       *float64
	Temperatures                       map[string]float64
}

func (m Metrics) Temperature(sensor string) *float64 {
	var hottest *float64
	for name, value := range m.Temperatures {
		if sensor != "" && name != sensor || value < -40 || value > 150 {
			continue
		}
		if hottest == nil || value > *hottest {
			hottest = &value
		}
	}
	return hottest
}

func DemoMetrics(sc Scenario, index int) Metrics {
	if sc == Absent || sc == Slow {
		return Metrics{}
	}
	t := float64(index)
	wave := func(base, amplitude, period float64) *float64 {
		n := base + amplitude*(.6*math.Sin(t/period)+.28*math.Cos(t*.98)+.12*math.Sin(t*1.63))
		return &n
	}
	m := Metrics{
		CPU: wave(26, 22, 3.7), Memory: wave(57, 4, 8.5), GPU: wave(34, 30, 5.5),
		CPUMHz: wave(2700, 1500, 3.7), GPUMHz: wave(1000, 480, 5.5),
		CPUWatts: wave(12, 10, 3.7), GPUWatts: wave(8, 7, 5.5),
		BatteryWatts: wave(18.4, 6, 6),
		Temperatures: map[string]float64{"CPU Package": *wave(63, 12, 4.5), "GPU Core": *wave(47, 7, 5.5)},
	}
	if sc == Classic {
		m.NPU = wave(12, 11, 2.7)
	}
	return m
}
