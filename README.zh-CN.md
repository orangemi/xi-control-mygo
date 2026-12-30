# Xi Control MyGo

[English](README.md) · **简体中文** · [项目目标与开发计划](docs/GOALS.md)

面向小米和 Redmi 笔记本的 Windows 托盘工具。打开快捷面板，就能查看当前性能模式、充电上限、触摸屏和触控板状态。没有对应机型，也可以用模拟设备体验操作。

**v0.0.1 · M0 · Windows x64**　当前版本对本机硬件只读。切换性能模式、调整充电上限和开关触摸设备仅在模拟场景中生效。界面语言为简体中文。

<p align="center">
  <a href="docs/panel.png"><img src="docs/panel.png" width="588" alt="Windows 上的 Classic 模拟面板，当前为智能模式，充电上限为 80%，触摸屏和触控板均已开启"></a>
  <br>
  <em>Windows 上的 Classic 模拟面板，点击图片查看原图。</em>
</p>

## 快速开始

已有 EXE 时，双击即可查看本机状态。想先体验界面、跳过本机检测，可以带上 `--source classic` 参数启动。

从源码构建需要安装 [Go](https://go.dev/dl/) 1.27.5 或更高版本。进入项目根目录，按开发环境选择下面一组命令。两种方式都会生成单个 Windows EXE，界面使用 [MyGo Native UI](https://github.com/egoist/mygo)，运行时无需 WebView2 或额外安装 .NET。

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

如果使用独立的 Linux 系统，仅执行构建命令，再将 `build/xi-control-mygo.exe` 复制到 Windows 上运行。

## 体验快捷面板

1. 在 **Classic** 场景下，依次选择 **静音** 和 **100%**，再打开 **硬件报告** 查看两项数值的变化。刷新或切换数据源即可重置模拟状态。
2. 在底部选择 **本机**，读取真实硬件状态。点击右上角刷新图标可重新检测，面板上的时间表示本次检测的开始时间。
3. 点击面板外部或 **×**，将面板收起到托盘。左键单击托盘图标可重新打开，右键选择 **退出** 可结束程序。

使用 **Tab** 进入控件区，**方向键** 移动焦点，**回车** 或 **空格** 确认。按 **Esc** 从报告返回，或收起快捷面板。

### 数据源

面板底部和命令行参数 `--source` 提供相同的六种选择。只有 `live` 会查询 Windows 设备。

| 面板选项 | `--source` | 可以看到什么 |
| --- | --- | --- |
| 本机 | `live`（默认） | 当前笔记本的只读硬件快照 |
| Classic | `classic` | 五种性能模式、80% 和 100% 两档充电上限，以及触摸屏和触控板开关。模拟的虚拟 HID 设备会被排除 |
| Echo | `echo` | 静音和均衡两种模式。固件仅回显充电查询参数，因此上限显示为不支持 |
| 缺失 | `missing` | 缺少小米固件接口和触摸设备，仍可查看其他信息 |
| 拒绝 | `rejected` | 固件拒绝返回性能模式和充电上限 |
| 超时 | `timeout` | 短暂等待后显示读取超时，等待期间也能切换数据源 |

## 查看和导出硬件报告

报告包含机型、主板、BIOS 版本、供电来源、电量、充电状态，以及触摸屏和触控板状态。还会检查内屏是否启用、背光是否可调，以及环境光传感器和 ACPI 温区是否可用。当前版本仅检测传感器接口的可用性。

**如果看到“需要管理员权限”**，请从托盘退出程序，再右键单击 EXE，选择 **以管理员身份运行**。部分机型读取小米 MIFS 固件接口也需要提权。普通权限下仍可查看其他可读取的项目。

点击 **硬件报告** 中的复制图标可复制 JSON。也可以在 PowerShell 中运行以下命令，直接保存快照并查看固件信息，全程不打开面板。每次导出请使用新文件名，程序不会覆盖已有文件。

```powershell
Start-Process .\build\xi-control-mygo.exe -ArgumentList '--report', '.\machine.json' -Wait
Get-Content .\machine.json -Raw -Encoding UTF8 | ConvertFrom-Json | Select-Object -ExpandProperty Firmware
```

请分别查看 `ModeState` 和 `LimitState`。有些机型能读取性能模式，但不支持读取充电上限。报告不含序列号和设备实例 ID，分享前仍建议检查机型与 BIOS 信息。

## 开发与验证

程序通过 Windows PowerShell 5.1 并行执行两个内嵌的 CIM/WMI 查询脚本，共用 12 秒超时。Go 负责解析 Classic 和 Echo 两种固件响应。[固件探测脚本](internal/hardware/firmware.ps1) 只发送 `0xFA` 读取请求。

```sh
go test -tags=mygo_nowebview ./...
go vet -tags=mygo_nowebview ./...
```

<details>
<summary>运行 Windows 桌面窗口测试</summary>

在有图形界面的 Windows 会话中运行。测试会打开 Classic 模拟面板，将面板截图保存至 `build/panel-windows.png`，确认关闭后窗口已收起，再自动退出。

```powershell
go test -c -tags=mygo_nowebview -o build/ui-smoke.exe .
$env:XI_SMOKE_CAPTURE = Join-Path (Resolve-Path .\build).ProviderPath 'panel-windows.png'
try { .\build\ui-smoke.exe } finally { Remove-Item Env:XI_SMOKE_CAPTURE }
```

</details>

**已在 Xiaomi Book Pro 14（TM2424）上实测**普通权限和管理员权限下的读取行为，并验证了 Classic 固件读取和 Windows 快捷面板。Echo 已通过模拟数据验证。Windows 10、其他 BIOS 版本和多显示器环境仍待真机测试。

界面与功能规划参考 [XiControl v0.21.0](https://github.com/Oksion/XiControl/tree/v0.21.0)。实际修改硬件设置和重启后恢复设备状态计划在 M1 实现。
