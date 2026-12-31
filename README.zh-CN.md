# Xi Control MyGo

[English](README.md) · **简体中文** · [项目目标与开发计划](docs/GOALS.md)

面向小米和 Redmi 笔记本的 Windows 托盘工具。打开快捷面板，就能查看当前性能模式、充电上限、触摸屏和触控板状态。没有对应机型，也可以用模拟设备体验操作。

**v0.3.0-dev · M4 开发中 · Windows x64**　普通权限下只读，以管理员身份运行可控制支持的硬件。支持简体中文和英文。真实硬件写入和重启恢复仍待真机验收。

<p align="center">
  <a href="docs/panel.png"><img src="docs/panel.png" width="588" alt="Windows 上的 Classic 模拟面板，当前为智能模式，充电上限为 80%，触摸屏和触控板均已开启"></a>
  <br>
  <em>Windows 上的 Classic 模拟面板，点击图片查看原图。</em>
</p>

## 快速开始

体验新增监视器、按键映射和触控板手势，请按下方步骤从当前分支构建。使用已发布版本，可以从 [GitHub Releases](https://github.com/orangemi/xi-control-mygo/releases) 下载 Windows x64 EXE，双击即可查看本机状态。想先体验界面、跳过本机检测，可以带上 `--source classic` 参数启动。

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

## 日常控制

在 **设置 → 常规 → 界面语言** 中切换[英文](docs/settings-en.png)或简体中文。托盘、面板、监视器和提示同步切换。本机模式保存语言，模拟模式仅本次有效。在[功能页](docs/features.png)隐藏功能后，按键和重按菜单也会隐藏对应动作，保留原有绑定。充电区的红色 **!** 表示弱充，**?** 表示没有 PD 协商功率。

切换权限前，先从托盘退出已有实例。右键单击 EXE，选择 **以管理员身份运行**，在 **本机** 下确认出现 **本机控制**。点击面板顶部的滑杆图标打开[独立设置窗口](docs/settings.png)，也可以通过托盘右键菜单直接操作。快捷面板失焦收起，设置窗口有独立的任务栏按钮。

| 项目 | 使用方式 |
| --- | --- |
| 性能 | 六档模式以固件支持为准。电池和接电分别选择可见项，每组至少保留两档。两种供电下均被拒绝的档位自动隐藏，BIOS 更新后重新判断。 |
| 限充 | 在设置中选择 40% 至 80% 的保护阈值，每档相差 10%。在面板选择该阈值或 100%。默认的 80% 仅为预设。用户首次切换并回读成功后，程序会在启动、唤醒和插拔电源时核对并按需恢复。保护生效期间修改预设会立即尝试写入。 |
| 触摸设备 | 触摸屏与触控板分别开关。操作前请保留可用的鼠标或键盘。临时禁用通常会在系统重启后解除。若回退到持久禁用，系统重启后需再次以管理员身份启动应用才能恢复。可分别勾选 **重启后保持关闭**，仅针对本应用关闭的设备。 |
| Mi 键 | 单击循环可见模式，300 毫秒内双击切换限充，长按 400 毫秒打开面板。双击和长按可独立调整或关闭，依赖厂商提供的 `HID_EVENT20` 事件。 |

本机偏好和恢复记录默认保存在 `%APPDATA%\XiControlMyGo\settings.json`，其中可能包含设备实例 ID。清理配置前请先重新启用设备。必要时可在 Windows 设备管理器中启用对应的 HID 设备。模拟操作只保留在内存中。`--report` 始终只读，跳过自动恢复。

## Windows 系统集成

在 **常规** 中分别开启 **登录启动** 和 **开始菜单**，两项默认关闭。登录任务通过 `--startup` 以普通权限静默常驻托盘，支持电池供电和会话重连。快捷方式通过 `--settings` 打开设置。再次运行 EXE 会聚焦已有设置窗口。需要控制硬件时，先退出托盘实例，再以管理员身份启动。桌面与进程用户不同时需验证关联的普通用户令牌。

移动 EXE 后从新目录运行一次。旧目标不存在时，应用会修复属于自己的快捷方式和登录任务，保留其他程序的同名项目。删除应用前请先关闭这两项。

如需便携模式，请使用独立目录，在 EXE 旁放置 `portable.txt` 或 `.portable`。首次启动会按需复制已有用户配置并保留原文件。程序旁存在可识别的 `settings.json` 时也会启用便携模式。恢复用户配置时，退出程序并移走本地配置和标记文件。[关于页](docs/about.png)显示实际路径和回退原因。配置中可能包含自定义启动命令和设备 ID，请勿直接分享。

**记录日志** 默认关闭。开启后在配置旁记录 UTC 时间、事件类别与计数，达到 512 KiB 时轮转，保留一份旧文件。模拟模式和 `--report` 不执行系统集成或记录日志。

## 监视器、按键与触控板

点击快捷面板顶部的折线图标，或右键托盘选择 **监视器**。双击图表可以在曲线、[紧凑横条](docs/compact.png)和[单指标大字](docs/large.png)之间切换。右键图表可选择大字视图和第二托盘图标共用的指标。

<p align="center">
  <a href="docs/monitor.png"><img src="docs/monitor.png" width="568" alt="Classic 模拟源中的 CPU、内存、GPU、NPU、电池功率与温度曲线"></a>
</p>

- 在[监控](docs/meters.png)页打开 **第二托盘图标**，关闭窗口后仍可查看读数，悬停显示精确值与单位。图标默认关闭。窗口和图标共享最近 60 个采样点，两者都关闭后停止监视器采样。
- 默认每 2 秒采样一次，可选 1、2、5 或 10 秒。**热点** 显示可用传感器中的最高温度，达到 85 °C 时标红。缺失值显示短横线，曲线留空。基础数据来自 Windows 性能计数器、电池报告和 ACPI，运行中的 LibreHardwareMonitor 或 OpenHardwareMonitor WMI 服务可提供额外读数。

## 输入与屏幕提示

| 设置页 | 试用方法 |
| --- | --- |
| [按键](docs/keys.png) | 为 Mi 三种手势和设置、AI、投影、Copilot 四个专用键分别选择 22 种动作。快捷面板打开时，设置键固定切换限充。Copilot 键默认交给系统，指定动作后尝试注册 Win + Shift + F23。 |
| [提示](docs/osd-settings.png) | 在鼠标所在屏幕选择九宫格位置，设置不透明度、时间和淡出，点击预览查看[浮层](docs/osd.png)。Caps Lock、Num Lock、Fn 锁和 Windows 键锁可独立开关。Classic 可模拟背光、麦克风、大小写锁定和弱供电事件。 |
| [触控板](docs/touchpad.png) | 选择 8、10、12、15 或 20 mm，启用 **底部防误触**。支持精确式触控板，默认关闭，预选 12 mm。最高灵敏度可能影响防误触效果。 |
| [滑动](docs/edges.png) | 在 Classic 启用 **边缘调节**，用鼠标按住蓝色区域上下拖动。左侧调亮度，右侧调音量。可以交换左右、调整宽度与灵敏度，或关闭[级别浮层](docs/level.png)。 |
| [按压](docs/pressure.png) | 分别设置点击振感和按压力度。单指重按支持按键页的全部动作，另可选右击、中击或双击。在 Classic 对比 **轻按**、**重按** 和 **拖动**。 |

先在 Classic 点击 **试用**，系统动作只显示提示。选择 **自定义启动** 后，点击 **编辑目标**，填写完整文件路径或 HTTP(S) 地址，程序参数单独填写。路径支持空格和 `%USERPROFILE%` 等环境变量。应用会尝试以桌面用户的普通权限启动目标，无法确认账户时停止。路径和参数明文保存，请勿填入密钥。

实体键需要管理员权限及机型支持。麦克风键会根据固件事件静音或开启 Windows 默认录音设备。可退出应用后编辑设置文件，按[键码表](events.go)覆盖机型差异。例如 `"KeyCodes": {"miDown":"0x18","miUp":"0x19"}` 会替换 Mi 按下和松开的原有键码。按键页可复制本次会话最近 32 条未映射的厂商事件。

**边缘滑动和重按动作默认关闭。** 在本机以管理员身份启用后，单指从边缘上下滑动即可调节。第二根手指接触时停止调节，全部抬起后才能再次触发。应用保留 Windows 两侧触摸区域的原设置，滑动时指针可能跟着移动。重按映射为鼠标动作时，只要有单指接触，左击就可能延迟最多 130 毫秒，同时使用的外接鼠标也可能受影响。

支持 BLTP7853 的机型可先点 **读取设置**，再调整点击振感、按压力度或滑动强度。修改档位、开启或关闭重按反馈时，应用会写入设备并回读确认。选择 **无动作** 可关闭重按反馈。设备读取失败时，**仅停止监听** 可清除映射并保留设备设置。实机写入效果和重启后的保留情况仍待验证。

**本机防误触设置影响所有用户，退出应用后仍生效。** 调整时会请求重启触控板设备，建议备好鼠标。移除应用或配置文件前，先关闭此功能以恢复原值。如果其他工具已修改底部区域，应用会保留外部修改。

## 电源与屏幕

在 **Classic** 模拟场景中点击顶部滑杆图标打开设置。以下操作都可以在模拟设备上体验。

| 设置页 | 试用步骤 |
| --- | --- |
| [性能](docs/power.png) | 为电池供电选择静音，点击 **插拔电源** 观察切换。也可固定当前模式或恢复上次手动选择。Windows 电源模式联动默认关闭，MiDeviceService 运行中或电源计划不兼容时会暂停。 |
| [电池](docs/battery.png) | 将基础保护设为 60% 并应用，出行上限选 80%，点击 **开始出行**，再点两次 **电量 +5%**。达到 79% 后提醒，模拟拔电恢复 60%。出行目标为 100% 时等到充满。自定义声音支持未压缩的 PCM WAV 文件。 |
| [屏幕](docs/screen.png) | 接电和电池可分别记忆亮度和设限。开启感光调节会停用固定记忆。Windows 自适应亮度开启时暂停感光调节与限亮。自动刷新率选取内屏最近档，**保持** 会记住当前供电下的轮换选择。 |
| [曲线](docs/curve.png) | 先选择接电或电池曲线。拖动调整，双击添加，右键删除。也可用左右键选择，上下键调亮度，Shift 加左右键调光照，Insert 和 Delete 增删。 |

**保持唤醒** 会临时调整接电合盖动作，停用或退出时恢复。若应用异常中断，请再次以管理员身份运行进行恢复。电池合盖策略保持不变。**关闭屏幕** 只发送一次熄屏请求。

选择 **拒绝** 场景可以体验软件提醒。提醒无法停止充电。电池实时功率正值为充电，负值为放电，PD 协商功率单独显示。缺失读数以短横线或说明文字标注。

### 数据源

面板底部和命令行参数 `--source` 提供相同的六种选择。只有 `live` 会查询 Windows 设备。

| 面板选项 | `--source` | 可以看到什么 |
| --- | --- | --- |
| 本机 | `live`（默认） | 普通权限只读，管理员权限可控制支持的硬件 |
| Classic | `classic` | 五种性能模式、80% 和 100% 两档充电上限，以及触摸屏和触控板开关。模拟的虚拟 HID 设备会被排除 |
| Echo | `echo` | 静音和均衡两种模式。固件仅回显充电查询参数，因此上限显示为不支持 |
| 缺失 | `missing` | 缺少小米固件接口和触摸设备，仍可查看其他信息 |
| 拒绝 | `rejected` | 固件拒绝返回性能模式和充电上限 |
| 超时 | `timeout` | 短暂等待后显示读取超时，等待期间也能切换数据源 |

## 查看和导出硬件报告

报告包含机型、主板、BIOS 版本、供电来源、电量、充电状态，以及触摸屏和触控板状态。还会检查内屏是否启用、背光是否可调，以及环境光传感器和 ACPI 温区是否可用。还会显示能读取到的电池容量、功率、亮度、照度和内屏刷新率。

**如果看到“需要管理员权限”**，请从托盘退出程序，再右键单击 EXE，选择 **以管理员身份运行**。部分机型读取小米 MIFS 固件接口也需要提权。普通权限下仍可查看其他可读取的项目。

点击 **硬件报告** 中的复制图标可复制 JSON。也可以在 PowerShell 中运行以下命令，直接保存快照并查看固件信息，全程不打开面板。每次导出请使用新文件名，程序不会覆盖已有文件。

```powershell
Start-Process .\build\xi-control-mygo.exe -ArgumentList '--report', '.\machine.json' -Wait
Get-Content .\machine.json -Raw -Encoding UTF8 | ConvertFrom-Json | Select-Object -ExpandProperty Firmware
```

请分别查看 `ModeState` 和 `LimitState`。有些机型能读取性能模式，但不支持读取充电上限。报告不含序列号和设备实例 ID，分享前仍建议检查机型与 BIOS 信息。

## Windows 构建与发布

应用不在后台检查新版本，也不推送版本通知。

每个 PR 都会运行 [Windows x64 测试和 Linux 竞态检测](.github/workflows/verify.yml)，不会发布版本。

推送标签或手动运行[发布工作流](.github/workflows/build-release.yml)时，GitHub Actions 会在 Windows 上运行 `go vet` 和 Go 测试，构建 EXE，用五种模拟源及运行器本机只读报告验证成品。每次发布请使用新标签。发布前请核对[实机验收清单](docs/RELEASE.md)。

- **推送标签**　任意标签都会触发发布。例如先执行 `git tag v0.1.0`，再执行 `git push origin v0.1.0`。
- **手动发布**　打开 **Actions → Windows build and release → Run workflow**，选择分支。输入 `0.1.0` 或 `v0.1.0`，即可在选定的提交上创建 `v0.1.0`。默认的 `auto` 使用 `git describe` 生成标签，例如 `v0.1.0-3-gabcdef12`。没有匹配标签时使用提交哈希短码。若标签已存在，请指定新版本。

GitHub Release 提供通过验证的 EXE、对应的 `.sha256` 校验文件和自动生成的发布说明。托盘提示显示去掉开头 `v` 的版本号。

## 开发与验证

程序通过 Windows PowerShell 5.1 并行执行两个内嵌的 CIM/WMI 查询脚本，共用 12 秒超时。Go 负责解析 Classic 和 Echo 两种固件响应。[固件适配脚本](internal/hardware/firmware.ps1) 用 `0xFA` 读取数据，在 `0xFB` 写入前核对当前状态，写入后回读。Windows 自动化测试使用模拟 CIM 接口验证写入。

```sh
go test -tags=mygo_nowebview ./...
go vet -tags=mygo_nowebview ./...
```

<details>
<summary>运行 Windows 桌面窗口测试</summary>

在有图形界面的 Windows 会话中运行。测试先验证 Classic 静默启动，再打开模拟面板，将面板截图保存至 `build/panel-windows.png`，确认关闭后窗口已收起，验证快捷方式打开设置，再记录中英文各 11 个设置页、无焦点提示浮层和三种监视器布局的截图。最后检查关闭监视器后仅托盘采样，以及关闭图标后采样停止。

```powershell
go test -c -tags=mygo_nowebview -o build/ui-smoke.exe .
$env:XI_SMOKE_CAPTURE = Join-Path (Resolve-Path .\build).ProviderPath 'panel-windows.png'
try { .\build\ui-smoke.exe } finally { Remove-Item Env:XI_SMOKE_CAPTURE }
```

</details>

**已在 Xiaomi Book Pro 14（TM2424）上实测**普通权限和管理员权限下的读取行为，并验证了 Classic 固件读取和 Windows 快捷面板。Echo 已通过模拟数据验证。Windows 10、其他 BIOS 版本和多显示器环境仍待真机测试。

界面与功能规划参考 [XiControl v0.21.0](https://github.com/Oksion/XiControl/tree/v0.21.0)。验收范围见 [M2 检查清单](docs/GOALS.md#m2)和 [M3 进展](docs/GOALS.md#m3)。
