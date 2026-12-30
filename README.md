# Xi Control MyGo

**English** · [简体中文](README.zh-CN.md) · [Project roadmap (Chinese)](docs/GOALS.md)

A Windows tray app for Xiaomi and Redmi laptops. Check the current performance mode, battery charge limit, and touch device status in one panel, or try the controls with simulated hardware.

**v0.0.1 · M0 · Windows x64** — The app reads your hardware without changing it. Only the simulator lets you switch modes, change the charge limit, or toggle a touch device. The current interface is in Simplified Chinese.

<p align="center">
  <a href="docs/panel.png"><img src="docs/panel.png" width="588" alt="Classic simulator on Windows showing Auto mode, an 80% charge limit, and both touch devices enabled"></a>
  <br>
  <em>Classic simulator on Windows. Select the image for the full-resolution screenshot.</em>
</p>

## Quick start

If you already have the EXE, launch it to read your laptop's current state. To explore the panel without querying your hardware, launch it with `--source classic`.

To build from source, install [Go](https://go.dev/dl/) 1.27.5 or later and open a terminal at the repository root. Each setup below builds a single Windows executable with [MyGo Native UI](https://github.com/egoist/mygo). The app runs without WebView2 or a separate .NET installation.

### Windows x64 · PowerShell

```powershell
go build -trimpath -tags=mygo_nowebview -ldflags='-s -w -H=windowsgui' -o build/xi-control-mygo.exe .
.\build\xi-control-mygo.exe --source classic
```

### WSL · Bash

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags=mygo_nowebview \
  -ldflags='-s -w -H=windowsgui' -o build/xi-control-mygo.exe .
./build/xi-control-mygo.exe --source classic
```

On Linux outside WSL, run just the build command and copy `build/xi-control-mygo.exe` to Windows.

## Explore the panel

1. In **Classic**, select **静音** (Quiet), then **100%**. Open **硬件报告** (Hardware report) to see both values change. Refresh or switch sources to reset the simulation.
2. Select **本机** (This PC) in the bottom row to read the actual hardware. Use the refresh icon to take a new snapshot. The timestamp shows when the scan started.
3. Click outside the panel or press **×** to hide it. Left-click the tray icon to reopen it. Right-click and choose **退出** (Quit) to exit.

Use **Tab** to enter the controls, the **arrow keys** to move, and **Enter** or **Space** to select. **Esc** returns from the report or hides the panel.

### Data sources

The bottom row and the `--source` flag select the same six sources. Only `live` queries Windows.

| Panel | `--source` | What to expect |
| --- | --- | --- |
| 本机 | `live` (default) | A read-only snapshot of your laptop |
| Classic | `classic` | Five performance modes, 80% and 100% charge limits, and two touch controls. The simulated virtual HID is ignored |
| Echo | `echo` | Quiet and Balanced modes. The firmware echoes the charge request, so the limit is marked unsupported |
| 缺失 | `missing` | No Xiaomi firmware interface or touch devices. Other readings remain available |
| 拒绝 | `rejected` | The firmware rejects both the mode and charge limit queries |
| 超时 | `timeout` | A delayed response followed by a timeout. You can switch sources while waiting |

## Read and export a hardware report

The report includes model, board, BIOS version, power source, battery level, charging state, and touchscreen and touchpad status. It also checks for an active internal display, backlight control, an ambient light sensor, and ACPI thermal zones. Sensor checks report availability only.

**If you see 需要管理员权限 (administrator privileges required)**, quit from the tray and right-click the EXE → **Run as administrator**. Some models require elevation even to read the Xiaomi MIFS firmware interface. Other readings remain available without elevation.

Use the copy icon in **硬件报告** to copy JSON, or run the following from PowerShell to save a snapshot without opening the panel. Choose a new filename each time. Existing files are never overwritten.

```powershell
Start-Process .\build\xi-control-mygo.exe -ArgumentList '--report', '.\machine.json' -Wait
Get-Content .\machine.json -Raw -Encoding UTF8 | ConvertFrom-Json | Select-Object -ExpandProperty Firmware
```

Check `ModeState` and `LimitState` separately. A successful mode query can coexist with an unsupported charge limit. Reports omit serial numbers and device instance IDs. Review the model and BIOS details before sharing.

## Development and verification

Two embedded Windows PowerShell 5.1 scripts query CIM/WMI in parallel with a shared 12-second timeout. Go decodes the Classic and Echo firmware replies. The [firmware probe](internal/hardware/firmware.ps1) sends only `0xFA` read requests.

```sh
go test -tags=mygo_nowebview ./...
go vet -tags=mygo_nowebview ./...
```

<details>
<summary>Run the Windows desktop smoke test</summary>

On an interactive Windows desktop, this test opens the Classic simulator, captures the panel to `build/panel-windows.png`, checks that closing it hides the window, and exits.

```powershell
go test -c -tags=mygo_nowebview -o build/ui-smoke.exe .
$env:XI_SMOKE_CAPTURE = Join-Path (Resolve-Path .\build).ProviderPath 'panel-windows.png'
try { .\build\ui-smoke.exe } finally { Remove-Item Env:XI_SMOKE_CAPTURE }
```

</details>

**Tested on Xiaomi Book Pro 14 (TM2424)** with and without administrator privileges. Classic firmware reads and the Windows panel were verified on this machine. Echo support has been tested with simulated replies. Windows 10, other BIOS versions, and multi-monitor setups still need hardware testing.

The interface and feature roadmap follow [XiControl v0.21.0](https://github.com/Oksion/XiControl/tree/v0.21.0). Hardware changes and restoring device state after a reboot are planned for M1.
