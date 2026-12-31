# Xi Control MyGo

**English** · [简体中文](README.zh-CN.md) · [Project roadmap (Chinese)](docs/GOALS.md)

A Windows tray app for Xiaomi and Redmi laptops. Check the current performance mode, battery charge limit, and touch device status in one panel, or try the controls with simulated hardware.

**v0.3.0-dev · M4 in progress · Windows x64** — Run normally for read-only access, or run as administrator to control supported hardware. The interface supports Simplified Chinese and English. Real hardware writes and reboot recovery still need on-device validation.

<p align="center">
  <a href="docs/panel.png"><img src="docs/panel.png" width="588" alt="Classic simulator on Windows showing Auto mode, an 80% charge limit, and both touch devices enabled"></a>
  <br>
  <em>Classic simulator on Windows. Select the image for the full-resolution screenshot.</em>
</p>

## Quick start

For the new monitor, key bindings and touchpad gestures, build this branch from source. For a published version, download the Windows x64 EXE from [GitHub Releases](https://github.com/orangemi/xi-control-mygo/releases) and double-click it to read your laptop's current state. To explore the panel without querying your hardware, launch it with `--source classic`.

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

Open the sliders icon and choose **常规 → English**. The panel, tray, settings, monitor and notifications switch immediately. Live mode remembers your choice. A demo change stays in memory. See [General](docs/settings-en.png) and [Features](docs/features.png). Hiding a feature also hides its actions without erasing bindings. A red **!** indicates a weak adapter and **?** indicates no PD rating.

1. In **Classic**, select **静音** (Quiet), then **100%**. Open **硬件报告** (Hardware report) to see both values change. Refresh or switch sources to reset the simulation.
2. Select **本机** (This PC) in the bottom row to read the actual hardware. Use the refresh icon to take a new snapshot. The timestamp shows when the scan started.
3. Click outside the panel or press **×** to hide it. Left-click the tray icon to reopen it. Right-click and choose **退出** (Quit) to exit.

Use **Tab** to enter the controls, the **arrow keys** to move, and **Enter** or **Space** to select. **Esc** returns from the report or hides the panel.

## Daily controls

Quit the existing tray instance before switching privileges. Right-click the EXE and choose **Run as administrator**, select **本机** and check for **本机控制**. The sliders icon opens a separate [Settings window](docs/settings.png). Right-click the tray icon for direct actions. The panel hides on blur, and the settings window has its own taskbar button.

| Control | Behavior |
| --- | --- |
| Performance | Choose among six modes, subject to firmware support. Configure the visible modes separately for battery and AC. Keep at least two. A mode rejected on both supplies stays hidden until the BIOS changes. |
| Charging | Choose a preset from 40% to 80% in 10% steps, then select it or 100% in the panel. The 80% default is only a preset. After a confirmed selection, the app checks it at startup, on resume and when AC changes. Changing an active protection preset applies it immediately. |
| Touch devices | Switch the touchscreen and touchpad independently. Keep a mouse or keyboard available. A temporary disable normally ends on reboot. A persistent fallback needs another elevated launch to restore. **重启后保持关闭** asks the app to keep a device it disabled off after reboot. |
| Mi key | Tap to cycle visible modes, double-tap within 300 ms to switch charging, or hold for 400 ms to show the panel. Change or disable the timers in Settings. Requires the vendor’s `HID_EVENT20` events. |

Live preferences and recovery records are normally stored in `%APPDATA%\XiControlMyGo\settings.json`. This file can contain device instance IDs. Re-enable devices before removing it. If needed, use Windows Device Manager to re-enable the specific HID device. Simulators keep changes in memory. The `--report` command always runs read-only and skips restoration.

## Windows integration

In **General**, opt into **Start at login** or **Start menu** separately. The login task runs `--startup` in the tray at standard user privilege, including on battery and session reconnect. The shortcut uses `--settings`. Running the EXE a second time opens the existing Settings window. Quit that tray instance before starting an elevated copy. Mismatched desktop and process accounts require a verified linked user token.

If you move the EXE, start it once from the new folder. The app repairs its own broken links when the old target is gone. It leaves unrelated entries alone. Turn both options off before removing the app.

For portable mode put `portable.txt` or `.portable` beside the EXE before starting. The first run copies existing profile settings if needed, keeping the original. A recognized adjacent `settings.json` also enables portable mode. Use a dedicated folder. To return to your profile, move both the local settings and markers out of that folder after quitting. Check [About](docs/about-en.png) for the active location and any fallback. Avoid sharing configuration files containing custom commands or device IDs.

**Event log** defaults to off. It records only UTC timestamps, event codes and counts beside the active settings file. One previous file is kept after 512 KiB. Simulators and `--report` skip integration and logging.

## Monitor, key bindings and touchpad

Click the graph icon in the panel or choose **监视器** from the tray menu. Double-click a chart to cycle through the full view, [compact strip](docs/compact.png) and [large readout](docs/large.png). Right-click a chart to choose the metric for the large readout and the optional tray icon.

<p align="center">
  <a href="docs/monitor.png"><img src="docs/monitor.png" width="568" alt="Classic simulator showing CPU, memory, GPU, NPU, battery power and temperature histories"></a>
</p>

- In [监控 · Monitor](docs/meters.png), enable **第二托盘图标** to keep a reading visible after closing the monitor. Hover for the value and unit. The icon is off by default. The window and icon share the last 60 samples and stop sampling when both close.
- The default interval is two seconds. Pick 1, 2, 5 or 10 seconds. **热点** shows the highest available temperature. Readings from 85 °C turn red. Missing values appear as dashes and gaps. Windows counters, battery reports and ACPI provide the basic readings. Running LibreHardwareMonitor or OpenHardwareMonitor WMI providers can supply extra sensors.

## Input and on-screen hints

| Settings page | What to try |
| --- | --- |
| [按键 · Keys](docs/keys.png) | Choose from 22 actions for each of the three Mi gestures and the Settings, AI, Projection and Copilot keys. With the panel open, the Settings key toggles charging protection. By default, Windows handles Copilot. A custom binding registers Win + Shift + F23 if available. |
| [提示 · On-screen hints](docs/osd-settings.png) | Pick one of nine positions on the display under the pointer, adjust opacity and duration, or disable the fade. Preview the [overlay](docs/osd.png). Toggle Caps Lock, Num Lock, Fn lock and Windows key lock independently. Classic can simulate backlight, microphone, Caps Lock and weak power events. |
| [触控板 · Touchpad](docs/touchpad.png) | Choose 8, 10, 12, 15 or 20 mm and enable **底部防误触**. This requests a bottom exclusion zone on a supported Precision Touchpad. It defaults to off with 12 mm selected. Highest sensitivity can interfere with rejection. |
| [滑动 · Edge gestures](docs/edges.png) | In Classic, enable **边缘调节** and drag up or down inside either blue strip. The left strip changes brightness and the right changes volume. Try swapping sides, changing the width or sensitivity, and toggling the [level indicator](docs/level.png). |
| [按压 · Pressure](docs/pressure.png) | Choose a click strength and pressure threshold. Map a heavy press to any key action, a right click, a middle click or a double click. Compare **轻按**, **重按** and **拖动** in Classic. |

Try **试用** in Classic first. System actions display a preview. For **自定义启动**, select **编辑目标**, enter the full path or HTTP(S) URL and enter program arguments separately. Spaces and variables such as `%USERPROFILE%` are supported. The app requests a non-elevated launch for the desktop user and stops if it cannot verify that account. Paths and arguments are saved in plain text. Keep secrets out of them.

Physical shortcuts require an elevated live session and compatible hardware. A firmware microphone event can mute or unmute the default Windows recording device. The [key map](events.go) supports model-specific overrides. For example, set `"KeyCodes": {"miDown":"0x18","miUp":"0x19"}` in the settings file while the app is closed. Each override replaces that slot's aliases. The Keys page lets you copy the last 32 unmapped vendor events from the current session.

**Edge gestures and heavy press actions start off.** In an elevated live session, start a vertical stroke at the edge with one finger. A second finger cancels it until you lift both. The app leaves Windows side zones unchanged, so the pointer may also move. For mouse mappings, the app can hold a left click for up to 130 ms while one finger is on the pad. This may also affect an external mouse used at the same time.

On supported BLTP7853 devices, select **读取设置** to read the current values before adjusting click strength, pressure or slide strength. Changing a preset or enabling or disabling heavy press feedback writes to the device and checks the result. To disable feedback, select **无动作**. If the device cannot be read, **仅停止监听** clears the mapping and leaves device settings intact. Live writes and persistence across reboots still need testing.

**Bottom rejection affects all users and survives quitting.** Applying a change requests a restart of the touchpad collection. Keep a mouse handy. Switch the feature off before removing the app or its settings to restore the original value. If another tool changed it, that change is preserved.

## Power and display

In **Classic**, open Settings with the sliders icon. All simulated changes stay in memory. Try these scenarios before enabling real controls.

| Page | What to try |
| --- | --- |
| [性能 · Performance](docs/power.png) | Choose a battery profile and click **插拔电源** to simulate unplugging. You can also keep the current mode fixed or restore your last manual choice. Windows power mode sync is opt-in and pauses if MiDeviceService is running or the active plan is incompatible. |
| [电池 · Battery](docs/battery.png) | Apply a 60% base limit, select 80% for travel, then **开始出行**. Click **电量 +5%** twice. At 79% or above you get a reminder. Unplugging restores 60%. A 100% travel target waits for a full charge. Choose an uncompressed PCM WAV file for custom sound. |
| [屏幕 · Display](docs/screen.png) | Set separate caps or memories for AC and battery. Automatic brightness replaces fixed memory. Windows adaptive brightness pauses both automatic dimming and the cap. Refresh rate control uses the nearest available internal display mode. **保持** keeps the chosen rate, **轮换** cycles through the selected subset. |
| [曲线 · Light curves](docs/curve.png) | Select AC or battery. Drag points, double-click to add and right-click to remove. Use left/right to select, up/down for brightness, Shift + left/right for lux, and Insert/Delete to edit. |

**保持唤醒** keeps the system awake and temporarily changes the AC lid action. Disable it or quit to restore the previous setting. If the process terminates unexpectedly, launch the app again as administrator. The battery lid policy stays unchanged. **关闭屏幕** sends a single display-off request.

Use **拒绝** to test software reminders. A reminder cannot stop charging. Battery power is signed, with positive values for charging and negative values for discharge. PD negotiation is displayed separately. An unavailable reading appears as a dash or an explanatory message.

### Data sources

The bottom row and the `--source` flag select the same six sources. Only `live` queries Windows.

| Panel | `--source` | What to expect |
| --- | --- | --- |
| 本机 | `live` (default) | Read-only unless elevated. Writes require a supported device |
| Classic | `classic` | Five performance modes, 80% and 100% charge limits, and two touch controls. The simulated virtual HID is ignored |
| Echo | `echo` | Quiet and Balanced modes. The firmware echoes the charge request, so the limit is marked unsupported |
| 缺失 | `missing` | No Xiaomi firmware interface or touch devices. Other readings remain available |
| 拒绝 | `rejected` | The firmware rejects both the mode and charge limit queries |
| 超时 | `timeout` | A delayed response followed by a timeout. You can switch sources while waiting |

## Read and export a hardware report

The report includes model, board, BIOS version, power source, battery level, charging state, and touchscreen and touchpad status. It also checks for an active internal display, backlight control, an ambient light sensor, and ACPI thermal zones. The report includes available capacity, power, brightness, illuminance and internal display readings.

**If you see 需要管理员权限 (administrator privileges required)**, quit from the tray and right-click the EXE → **Run as administrator**. Some models require elevation even to read the Xiaomi MIFS firmware interface. Other readings remain available without elevation.

Use the copy icon in **硬件报告** to copy JSON, or run the following from PowerShell to save a snapshot without opening the panel. Choose a new filename each time. Existing files are never overwritten.

```powershell
Start-Process .\build\xi-control-mygo.exe -ArgumentList '--report', '.\machine.json' -Wait
Get-Content .\machine.json -Raw -Encoding UTF8 | ConvertFrom-Json | Select-Object -ExpandProperty Firmware
```

Check `ModeState` and `LimitState` separately. A successful mode query can coexist with an unsupported charge limit. Reports omit serial numbers and device instance IDs. Review the model and BIOS details before sharing.

## Windows builds and releases

Pull requests run Windows x64 tests and Linux race detection in [Verify Windows app](.github/workflows/verify.yml). This workflow never publishes a build.

A tag push or a manual run of [Windows build and release](.github/workflows/build-release.yml) runs `go vet` and the Go tests on Windows. It checks the built EXE with five simulated sources and a read-only probe of the runner before publishing. Use a new tag for each version. See the [release checklist (Chinese)](docs/RELEASE.md) for desktop and hardware checks.

- **Tag push** — Push any tag, for example `git tag v0.1.0` followed by `git push origin v0.1.0`.
- **Manual release** — Open **Actions → Windows build and release → Run workflow** and select a branch. Enter `0.1.0` or `v0.1.0` to create `v0.1.0` at the selected commit. The default `auto` uses `git describe` (for example, `v0.1.0-3-gabcdef12`) or the short commit hash when there is no matching tag. If the tag already exists, enter a new version.

The app does not check for updates in the background or send version notifications. GitHub Releases includes the tested EXE, its `.sha256` checksum and generated release notes. The tray tooltip shows the tag without its leading `v`.

## Development and verification

Two embedded Windows PowerShell 5.1 scripts query CIM/WMI in parallel with a shared 12-second timeout. Go decodes the Classic and Echo firmware replies. The [firmware adapter](internal/hardware/firmware.ps1) reads with `0xFA`, checks the current state before a `0xFB` write and verifies the result. Windows tests substitute a fake CIM provider for device writes.

```sh
go test -tags=mygo_nowebview ./...
go vet -tags=mygo_nowebview ./...
```

<details>
<summary>Run the Windows desktop smoke test</summary>

On an interactive Windows desktop, this test checks a quiet start in the Classic simulator, opens the panel, captures the panel to `build/panel-windows.png`, checks that closing it hides the window, checks the shortcut route, captures all 11 settings pages in both languages, the non-activating overlay and all three monitor layouts, then checks that tray-only sampling stops when the icon is disabled.

```powershell
go test -c -tags=mygo_nowebview -o build/ui-smoke.exe .
$env:XI_SMOKE_CAPTURE = Join-Path (Resolve-Path .\build).ProviderPath 'panel-windows.png'
try { .\build\ui-smoke.exe } finally { Remove-Item Env:XI_SMOKE_CAPTURE }
```

</details>

**Tested on Xiaomi Book Pro 14 (TM2424)** with and without administrator privileges. Classic firmware reads and the Windows panel were verified on this machine. Echo support has been tested with simulated replies. Windows 10, other BIOS versions, and multi-monitor setups still need hardware testing.

The interface and feature roadmap follow [XiControl v0.21.0](https://github.com/Oksion/XiControl/tree/v0.21.0). See the [M2 verification checklist](docs/GOALS.md#m2) and [M3 progress](docs/GOALS.md#m3) for outstanding hardware checks.
