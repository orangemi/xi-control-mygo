# Windows x64 发布前验收

发布前记录提交、Windows 版本、机型、BIOS、启动权限和测试结果。每项标出通过、失败、未验证或设备不支持。硬件异常或无法恢复原值时停止该项测试，记录结果，暂缓发布。详细标准见[功能目标](GOALS.md#features)。

## 自动检查

[Verify Windows app](../.github/workflows/verify.yml) 在 PR 或手动运行时只做验证，没有发布权限。

- Windows Server 2022 和 2025 上运行 `go vet`、单元测试，构建无 WebView 的 x64 GUI，再测试成品 EXE。
- Linux 上启用 Go 竞态检测，重复三次。五种模拟源分别组合中英文及明暗主题，检查快捷面板和硬件报告的标题、控件位置及英文翻译。
- 成品测试将 EXE 单独复制到临时目录，文件名包含中文和空格。通过 `--report` 检查下表中的数据源，同时验证无效参数、拒绝覆盖已有文件、敏感字段过滤及导出时不生成配置。测试不打印报告。

| 数据源 | 预期结果 |
| --- | --- |
| `classic` | 正常读取性能模式、80% 限充和触控板振感能力 |
| `echo` | 能读取性能模式，回显的值不会被当作实际限充 |
| `missing`、`rejected`、`timeout` | 分别报告未检测到、固件拒绝、超时 |
| `live` | 只读探测当前系统，允许缺少厂商接口，报告必须有时间及状态 |

在 Windows PowerShell 中从仓库根目录复现成品检查，使用 [go.mod](../go.mod) 指定的 Go 版本。

```powershell
go build -trimpath -tags=mygo_nowebview -ldflags="-s -w -H=windowsgui" -o build/xi-control-mygo.exe .
if ($LASTEXITCODE -ne 0) { throw "Build failed" }
$env:XI_CHECK_EXE = 'build/xi-control-mygo.exe'
try {
    go test -count=1 -tags=mygo_nowebview -run '^TestReleaseBinary$' -v .
    if ($LASTEXITCODE -ne 0) { throw "EXE verification failed" }
} finally {
    Remove-Item Env:XI_CHECK_EXE
}
```

## 桌面和实机

Windows 11 x64 的 TM2424 已做只读检测。可读取内屏亮度、60/120 Hz、CPU、内存、GPU、电池功率和 139 mm 触控板。此次普通权限采样没有 NPU 和温度数据。Windows 上的 Classic 窗口测试检查了静默启动、设置路由、收起、双语截图、浮层焦点和监视器。快捷方式测试使用临时目录，计划任务仅创建内存定义。

以下项目仍需在实际环境验收。每次硬件写入前记录原值，逐项回读并恢复。测试触控设备前备好外接鼠标。

- [ ] 在 Windows 10 和 11 客户端复验托盘、首次提示、11 个设置页、中英文切换、明暗主题、不同 DPI 与多屏定位。检查重新启动后语言和隐藏项保留。
- [ ] 在 TM2424 和 TM2113 上分别核对 [M1](GOALS.md#m1) 控制、[M2](GOALS.md#m2) 插拔和休眠策略、[M3](GOALS.md#m3) 快捷键、振感与手势，记录弱充、空值、拒绝、重启及恢复原值的结果。TM2113 目前只有 Echo 模拟证据。
- [ ] 按 [M4](GOALS.md#m4) 在测试账户启用登录启动和快捷方式。重新登录、电池供电及会话重连时只保留一个普通权限托盘实例。快捷方式打开已有设置。移动 EXE 后核对修复，关闭两项后检查任务和链接已移除，其他同名项保持不变。
- [ ] 验证跨账户提权时的保护行为，移动存储、只读路径、便携模式与用户配置间切换，检查原件保留、回退提示及日志轮转。

## GitHub Releases

验收完成后再按[发布说明](../README.zh-CN.md#windows-构建与发布)操作。推送标签或手动运行 [Windows build and release](../.github/workflows/build-release.yml) 会发布版本。该工作流在上传前再次检查实际构建的 EXE。下载后用 `Get-FileHash -Algorithm SHA256` 与同名 `.sha256` 中的值比对，核对托盘和关于页的版本。应用只提供手动访问发布页的链接。

## 后续 WinGet 分发

包标识 `orangemi.XiControlMyGo` 仅为示例。发布前确定包名、发布者及许可证。WinGet 的 `portable` 表示直接分发 EXE，应用仍按[配置规则](../README.zh-CN.md)选择存储位置。

1. 选择正式 Release 中含版本号的 x64 EXE 下载地址，使用 [WinGetCreate](https://github.com/microsoft/winget-create) 的 `wingetcreate new <URL>` 生成清单。核对 `InstallerType: portable`、`Architecture: x64`、命令别名和 `InstallerSha256`，后者应与 Release 校验值一致。
2. 执行 `winget validate <清单目录>`，在测试机验证安装、启动、升级保留配置及卸载。按[微软提交流程](https://learn.microsoft.com/en-us/windows/package-manager/package/winget-validation)向 `microsoft/winget-pkgs` 提交清单 PR。
3. 收录后可用 `winget install --id orangemi.XiControlMyGo -e` 安装。后续版本发布后[更新清单](https://github.com/microsoft/winget-create/blob/main/doc/update.md)，等待收录，再用 `winget upgrade --id orangemi.XiControlMyGo -e` 升级。
