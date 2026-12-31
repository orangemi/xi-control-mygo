package hardware

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// Replace both CIM commands before executing any PowerShell. The fake
// provider validates the wire format independently of the Go decoder.
func TestPowerShellFirmware(t *testing.T) {
	script := strings.NewReplacer("Get-CimInstance", "FakeInstance", "Invoke-CimMethod", "FakeMethod").Replace(firmwareScript)
	const fake = `
function FakeInstance { return 1 }
function FakeMethod($InputObject,$MethodName,$Arguments){
 $d=$Arguments.InData
 if ($d.Length -ne 32 -or $MethodName -ne 'MiInterface') {throw 'bad request'}
 if ($d[1] -eq 251) {
    if ($d[3] -eq 8 -and $d[4] -eq 3) {$script:mode=3}
    elseif ($d[3] -eq 16 -and $d[4] -eq 2 -and $d[6] -eq 6) {$script:limit=6}
    else {throw 'bad write'}
 } elseif ($d[1] -ne 250) {throw 'bad command'}
 $out=[byte[]]::new(32)
 $out[1]=128
 if ($d[3] -eq 8){$out[4]=$script:mode}
 elseif ($d[3] -eq 16 -and $d[4] -eq 2){$out[6]=$script:limit}
 else {throw 'bad query'}
 return @{OutData=$out}
}
$mode=9
$limit=1
`
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	run := func(prefix string) reply {
		var r reply
		if s := query(ctx, fake+prefix+script, &r); s != OK || r.Status != OK {
			t.Fatal(s, r)
		}
		return r
	}
	raw := run("")
	before := decode(raw)
	if raw.Outcome != "" || before.Mode != "智能" || before.Limit != 80 {
		t.Fatal(raw, before)
	}
	for _, mode := range []string{"高性能", ""} {
		n := 0
		if mode == "" {
			n = 60
		}
		prefix, err := parameters(before, mode, n)
		if err != nil {
			t.Fatal(err)
		}
		result := run(prefix)
		if _, err := verify(before, result, mode, n); err != nil {
			t.Fatal(err, result)
		}
	}
	prefix, _ := parameters(before, "高性能", 0)
	stale := run(prefix + "$mode=2\n")
	if _, err := verify(before, stale, "高性能", 0); !errors.Is(err, ErrChanged) {
		t.Fatal(stale, err)
	}
}

func TestMiEvents(t *testing.T) {
	const fake = `
$ownerId=$PID
function SubscribeMock {}
function UnsubscribeMock {}
function RemoveMock {}
function WaitMock {
 if ($script:index -eq 9) {exit 0}
 if ($script:index -eq 8) {$script:index++;return @{SourceEventArgs=@{NewEvent=@{EventDetail=@(0,0x25)}}}}
 $code=@(0x25,0x10,0x26,0x13,0x1A,0x1B,0x23,0x01)[$script:index++]
 return @{SourceEventArgs=@{NewEvent=@{EventDetail=@(0,$code,0x80)}}}
}
$index=0
`
	script := strings.NewReplacer("Register-WmiEvent", "SubscribeMock", "Wait-Event", "WaitMock", "Unregister-Event", "UnsubscribeMock", "Remove-Event", "RemoveMock").Replace(miScript)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd, err := powershell(ctx, fake+script)
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.CombinedOutput()
	if err != nil || strings.Join(strings.Fields(string(out)), ",") != "ready,2580,1080,2680,1380,1A80,1B80,2380,0180,25" {
		t.Fatal(err, string(out))
	}
}
