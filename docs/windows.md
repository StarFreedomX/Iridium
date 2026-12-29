# Windows 安装、目录与卸载

Windows 优先用发布页的 `Iridium-Setup-<版本>-<架构>.exe`。安装器只负责放置程序、创建快捷方式和登记卸载；运行的程序仍是 `iridium.exe` 这一个 Go 二进制。

## 依赖

- 构建：Go 1.27.5、Node 24 / npm；Windows 安装器另需 Inno Setup 6.7+（`ISCC.exe`，只在构建时用）。Go 构建不需要 cgo。
- 运行：Windows 10 或更高版本；桌面窗口使用 WebView2 Runtime（Windows 11 自带，旧 Windows 10 若没有需安装 Evergreen Runtime）。
- Agent 是外部程序：Claude Code、Codex、pi、DeepSeek Harness、Antigravity、OpenCode 各自安装并登录。视频缩略图可用 `ffmpeg`；公网访问可用 `cloudflared`。它们不随安装器捆绑，也不由卸载器删除。

## 安装

- 安装器始终以当前用户权限运行（不请求管理员权限或 UAC），默认装到 `%LOCALAPPDATA%\Programs\Iridium`，目录可在向导里修改（如 `D:\Iridium`），用户环境变量 `Path` 写入该目录。程序目录带 `.iridium-setup` 标记。
- 安装器支持 English、简体中文、繁體中文，启动时自动跟随 Windows 显示语言；安装向导和卸载提示都有三套文案。需要强制时仍可用 `/LANG=chinesesimplified` 等命令行参数。
- 开始菜单快捷方式默认勾选，建在 `Iridium` 文件夹里（`Iridium` 和 `卸载 Iridium`）；桌面图标默认勾选，可在任务页取消。卸载入口也在 Windows 设置 › 应用 › Iridium。
- 命令行安装：`Iridium-Setup-<版本>-amd64.exe /VERYSILENT /MERGETASKS=startmenuicon,desktopicon`；ARM64 换对应文件；`/LANG=chinesesimplified` 可强制简体中文。
- `install.ps1` 与单独下载打开的 `iridium-app-windows-<架构>.exe` 会自动复用已有的安装器目录（含自定义目录）原地更新并刷新应用版本号；未用过安装器的机器装到 `%LOCALAPPDATA%\Programs\Iridium`。
- 双击较旧的下载 exe 且本机数据库已由更新版本升级时，不覆盖已安装程序、不改计划任务和注册表，直接拉起已安装程序并退出；若当前程序本身就是较旧版，则进入应用页面提示更新（不反复重启后台）。
- 程序内更新直接原地替换二进制（保留正在跑的 holder），并同步刷新 Windows“已安装的应用”中的版本号（试用失败回滚时也一并回写）。程序仍在后台运行时重跑安装器，安装器会先把原 `iridium.exe` 改名为 `iridium.exe.old.<数字>` 再写入新版，不会用 Restart Manager 结束后台服务或 holder。

## 退出与托盘

- Windows 上点窗口关闭键仍只收起窗口；托盘菜单的“退出”结束窗口进程，但 runtime、本机服务器和已有 Link 继续运行（`docs/app.md`）。正在跑的 Agent holder 也不受影响。
- 退出时删除托盘图标（`NIM_DELETE`）；同一用户的窗口进程由单实例锁保证只有一个，重复启动会唤起已有窗口并立即检查磁盘上的新版程序。

## 文件在哪

| 内容 | 位置 |
|---|---|
| 程序、`ir.cmd`、卸载器 | 安装目录（默认 `%LOCALAPPDATA%\Programs\Iridium`） |
| 配置 `config.json`、desktop 的 `app.json`、设备钥匙 | `%APPDATA%\Iridium` |
| 数据库、holder、上传、密钥 | `%LOCALAPPDATA%\Iridium\state` |
| 接入别的 Iridium 的电脑身份 | `%LOCALAPPDATA%\Iridium\join` |
| Iridium 的缓存 | `%LOCALAPPDATA%\Iridium\cache`（`ir-shadow`、`computer-use`）；桌面 WebView2 数据在同一 Iridium 目录的 `WebView2` |
| 更新事务文件 | 程序旁边的 `iridium.exe.*`、`.iridium-update-*`、`.iridium-restore-*`；更新器清理，卸载时一并删 |

旧版的 `%LOCALAPPDATA%\ir-cu` 和 `%TEMP%\ir-shadow` 会在新程序启动时搬到 `%LOCALAPPDATA%\Iridium\cache`。旧版把程序放在 `%LOCALAPPDATA%\Iridium` 下的，安装器把旧程序改名为 `iridium.exe.old.<数字>`（不结束正在运行的 holder），保留数据；安装助手把已有登录任务改到新程序，旧目录里不再被进程占用的 `.old.*` 和 `.prev` 会在后续启动时自动清理。

## 卸载

- 图形卸载会询问是否删除 Iridium 自己的设置、数据库、凭据和缓存：默认选“否”保留数据以便重装；选“是”删除。静默卸载只移除程序，保留数据。
- `iridium.exe uninstall --app [--quiet] [--purge]` 会静默启动安装器自带的卸载器；`--purge` 明确删除当前用户的 Iridium 数据。`--from-setup` 是卸载器回调主程序的内部接口。
- 删除的只是当前用户下 Iridium 自有的配置、数据库、凭据、缓存、PATH 项、计划任务和快捷方式。各 Agent（如 Claude Code、Codex）自己的对话记录和配置不动。

## 构建安装器

```powershell
# 先在 web 里构建两个前端，再构建带版本的 iridium.exe
powershell -ExecutionPolicy Bypass -File scripts\windows-installer.ps1 -Exe dist\iridium-app-windows-amd64.exe -Version v0.3.1 -Arch amd64
```

发布工作流在主发布完成后，用同一个脚本在 Windows runner 上生成 amd64 和 arm64 安装包并补传到对应 Release（不阻塞主发布，也不计入 `SHA256SUMS`）。安装器图标由 `go run ./internal/desktop/sign ico` 生成。
