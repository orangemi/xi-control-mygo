# Xi Control MyGo

用 Go 和 MyGo Native UI 开发的小米、Redmi 笔记本托盘工具。功能与界面参考 [XiControl v0.21.0](https://github.com/Oksion/XiControl/tree/v0.21.0)。[项目目标和分期验收](docs/GOALS.md)

**M0 · v0.0.1 · Windows x64**　当前版本提供本机只读检测和可交互的模拟面板。不会修改性能模式、充电上限或输入设备。

![Windows 上的 Classic 模拟面板](docs/panel.png)

## 使用

直接运行 `build/xi-control-mygo.exe`。首次打开显示本机快照。左键单击托盘图标开关面板，右键可打开硬件报告、刷新或退出。关闭按钮和点击面板外部会收起到托盘。键盘可用 Tab 进入、方向键移动、空格或回车确认，Esc 从报告返回或收起面板。

- **本机**　读取机型、主板、BIOS、电量、供电与充电状态、HID 触摸设备、内屏、背光、环境光和 ACPI 温区。点右上方刷新图标更新快照。硬件报告支持复制 JSON，系统查询异常可悬停查看。
- **固件权限**　需要查看实际性能模式与充电上限时，请右键 EXE 选择“以管理员身份运行”。应用不会自动请求提权。无权限或接口不可用时，其余检测结果照常显示。
- **模拟**　选择底部场景后，所有变化仅保存在内存。刷新或切换数据源会重置该场景。模拟设备不会访问 WMI。

| 场景 | 可以验证的行为 |
| --- | --- |
| Classic | 预览性能、80% / 100% 和触摸设备切换。虚拟 HID 不参与开关 |
| Echo | 两档性能模式，充电上限显示不支持。固件回显的参数不会被误读为上限 |
| 缺失 | 无 MIFS 和触摸设备，其他信息仍可用 |
| 拒绝 | 能识别固件格式，固件拒绝返回当前档位和上限 |
| 超时 | 短暂等待后显示读取超时，允许立即切换到其他场景 |

### 只导出报告

在 PowerShell 中运行以下任一命令。`--report` 完成后退出，不创建托盘。使用新文件名，已有文件不会被覆盖。报告包含机型和 BIOS 版本，不采集序列号和设备实例 ID。

```powershell
.\build\xi-control-mygo.exe --report .\machine.json
.\build\xi-control-mygo.exe --source echo --report .\echo.json
.\build\xi-control-mygo.exe --source classic
```

命令行数据源为 `live`（默认）、`classic`、`echo`、`missing`、`rejected`、`timeout`。报告中的 `ModeState` 和 `LimitState` 各自标明读取结果。Windows GUI 子系统程序需要等待完成时，可用 PowerShell 的 `Start-Process -Wait`。

## 构建和测试

需要 Go 1.27.5 或兼容版本。下列命令适用于 WSL/Linux。Windows 原生构建可在 PowerShell 中去掉行首三个环境变量，保留 `go build` 及后面的参数。

```sh
go test -tags=mygo_nowebview ./...
go vet -tags=mygo_nowebview ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags=mygo_nowebview -ldflags='-s -w -H=windowsgui' -o build/xi-control-mygo.exe .
```

生成单文件 EXE，使用原生界面，无需 WebView2 或 .NET SDK。M0 的两个固定查询脚本嵌入 EXE，通过系统自带的 Windows PowerShell 5.1 访问 CIM/WMI，各自独立执行，共用 12 秒超时。安全策略限制 PowerShell 时可以切换至模拟模式。固件查询只构造 `0xFA` 读取请求，Go 负责解析 Classic 和 Echo 响应。

Windows 桌面上可额外运行窗口测试。测试打开 Classic 模拟面板，保存面板自身的渲染结果，检查收起后窗口仍存在，然后退出。

```powershell
go test -c -tags=mygo_nowebview -o build/ui-smoke.exe .
$env:XI_SMOKE_CAPTURE = "$PWD\build\panel-windows.png"
try { .\build\ui-smoke.exe } finally { Remove-Item Env:XI_SMOKE_CAPTURE }
```

## 验证范围

已在 Xiaomi Book Pro 14（TM2424）验证普通用户读取部分数据、管理员读取 Classic 性能档和限充值、Windows 模拟窗口启动与关闭至托盘。Echo 机型、其他 BIOS、外接多屏与 Windows 10 尚待实测。M0 只判断传感器接口是否可用，未持续采样。设备写入和重启恢复属于后续阶段。
