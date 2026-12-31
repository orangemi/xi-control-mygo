package hardware

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

//go:embed monitor.ps1
var monitorScript string

// A single cancellable provider per application, shared by both views.
// The owner check in PowerShell also handles unexpected process exit.
func LiveMetrics(ctx context.Context, seconds int, emit func(Metrics)) error {
	script := fmt.Sprintf("$ownerId=%d; $interval=%d\n", os.Getpid(), max(1, min(seconds, 60)))
	cmd, err := powershell(ctx, script+monitorScript)
	if err != nil {
		return err
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	lines := bufio.NewScanner(pipe)
	lines.Buffer(nil, 1024*1024)
	for lines.Scan() {
		var m Metrics
		if json.Unmarshal(lines.Bytes(), &m) != nil {
			continue
		}
		m.At = time.Now()
		emit(m)
	}
	if lines.Err() != nil {
		// A provider with excessive output must not block on a full pipe.
		_ = cmd.Process.Kill()
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	return lines.Err()
}
