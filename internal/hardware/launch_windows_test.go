package hardware

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Exercise the real input pipe and PowerShell parser. Replace only
// Process.Start, so no associated program or browser can be opened.
func TestLaunchArguments(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XI_TARGET", dir)
	name := "含 空格.txt"
	if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{`%XI_TARGET%\` + name, "https://example.org/a?x=1&y=2"} {
		target := LaunchTarget{Path: path, Arguments: `--title "两个 词" $env:USERPROFILE`}
		input, _ := json.Marshal(target)
		ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
		cmd, err := powershell(ctx, launchScript+`
 @{Path=$info.FileName; Arguments=$info.Arguments} | ConvertTo-Json -Compress
 `)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		cmd.Stdin = bytes.NewReader(input)
		data, err := cmd.CombinedOutput()
		cancel()
		var got LaunchTarget
		if path[0] == '%' {
			target.Path = filepath.Join(dir, name)
		}
		if err != nil || json.Unmarshal(data, &got) != nil || got != target {
			t.Fatal(err, string(data), got, target)
		}
	}
}
