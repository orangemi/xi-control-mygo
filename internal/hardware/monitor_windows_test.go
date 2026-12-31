package hardware

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLiveMetrics(t *testing.T) {
	if os.Getenv("XI_READ_METERS") == "" {
		t.Skip("opt-in read-only Windows meters")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	n := 0
	err := LiveMetrics(ctx, 1, func(m Metrics) {
		n++
		t.Logf("sample %d at %s, CPU %t, memory %t, GPU %t, NPU %t, battery %t, temperatures %d", n, m.At.Format("15:04:05.000"), m.CPU != nil, m.Memory != nil, m.GPU != nil, m.NPU != nil, m.BatteryWatts != nil, len(m.Temperatures))
		if m.CPU == nil || m.Memory == nil || *m.Memory > 100 || *m.Memory < 0 {
			t.Error("missing or invalid system readings")
		}
		if n >= 2 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || n < 2 {
		t.Fatal(n, err)
	}
}

func TestMetricProviders(t *testing.T) {
	// Feed the embedded Windows collector two processes on the same engine,
	// a separate copy engine, and optional hardware sensors.
	functions, _, ok := strings.Cut(monitorScript, "while (!$owner.HasExited)")
	if !ok {
		t.Fatal("missing collection loop")
	}
	script := `
 $ownerId=$PID
 function Get-CimClass {}
 function Get-CimInstance {
  if ($args -contains 'Sensor'){
   @{SensorType='Temperature';Name='CPU Package';Identifier='cpu/0';Value=83.5}
   @{SensorType='Clock';Name='GPU Core';Value=750}
   @{SensorType='Power';Name='CPU Package';Value=12.5}
  }else{
   @{Name='pid_1_phys_0_eng_0_engtype_3D';UtilizationPercentage=45}
   @{Name='pid_2_phys_0_eng_0_engtype_3D';UtilizationPercentage=35}
   @{Name='pid_1_phys_0_eng_1_engtype_Copy';UtilizationPercentage=63}
   @{Name='pid_1_phys_1_eng_0_engtype_NPU';UtilizationPercentage=91}
  }
 }
 ` + functions + `
 $m=@{Temperatures=@{}}
 Get-Engines $m
 Get-OptionalSensors $m
 $m | ConvertTo-Json -Depth 3 -Compress
 `
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var m Metrics
	if state := query(ctx, script, &m); state != OK {
		t.Fatal(state)
	}
	if m.GPU == nil || *m.GPU != 80 || m.NPU == nil || *m.NPU != 91 || m.GPUMHz == nil || *m.GPUMHz != 750 || m.CPUWatts == nil || *m.CPUWatts != 12.5 || m.Temperatures["CPU Package · cpu/0"] != 83.5 {
		t.Fatal("unexpected engine aggregation or sensor mapping", m)
	}
}

func TestInputReadOnly(t *testing.T) {
	if os.Getenv("XI_READ_METERS") == "" {
		t.Skip("opt-in read-only Windows inputs")
	}
	info := padInfo()
	_, err := Microphone(nil)
	t.Log("precision pad policy", info.State, "custom bottom", info.Bottom.Exists, "mic readable", err == nil)
	if info.State == "" {
		t.Fatal("missing policy status")
	}
}
