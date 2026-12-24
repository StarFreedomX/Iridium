# 新用户上手与 Link 配对指南

本文说明如何从零启动 Iridium、认领本机 Master、完成多端登录，以及用 Link 连接另一台 Iridium。权限细则见 [权限与单向 Link](access.md)。

## 1. 安装与首次启动

### 安装

**macOS / Linux**

```sh
curl -fsSL https://github.com/kumoSleeping/Iridium/releases/latest/download/install.sh | sh
```

**Windows**（WindowsSov8 #1045、#1059、#1065）

下载发布页的 `Iridium-Setup-<版本>-amd64.exe`（ARM64 用 `-arm64`）安装。在 Windows「设置 › 应用」里卸载，默认保留数据，见[卸载说明](windows.md)。也可使用 PowerShell 安装

```powershell
irm https://github.com/kumoSleeping/Iridium/releases/latest/download/install.ps1 | iex
```

### 启动方式

| 场景 | 命令 | 说明 |
|---|---|---|
| 桌面日常使用 | `ir start` | 注册开机自启服务并打开桌面窗口。新装的从 `127.0.0.1:7650` 起取第一个空闲端口 |
| 无头服务器 | `ir start --headless` | 只跑后台服务，不开窗口（也可通过 `iridium install -now` 安装服务） |
| 仅作执行器接入别处 | `ir start --no-server` | 不起本机服务，配合 `ir computer join <地址>` 接入其他 Iridium |
| 检查运行状态 | `ir status` | 查看版本、服务、本机监听与已接入节点 |

> **Linux 服务器提示**：务必启用用户 linger，否则账号退出登录后服务、托管 Agent 与隧道都会停止。执行 `loginctl show-user <用户> -p Linger` 确认输出 `yes`；若非 `yes`，运行一次 `sudo loginctl enable-linger <用户>`。

仅监听本机时，直接打开桌面窗口，或 `ir status` 显示的本机地址。

## 2. 开启外网访问与创建登录

需要从手机、其他电脑或跨节点访问时，在本机终端运行 `ir public`，按提示选一种（细节见[公网访问](public.md)）：

| 方式 | 命令 |
|---|---|
| Cloudflare 隧道 | `ir public cloudflare --host ir.example.com` |
| 自有反代、Tailscale 等地址 | `ir public url https://ir.example.com` |
| 局域网、公网 IP 直连 | `ir public listen all` |

开启后，本机窗口以外都要登录。关闭用 `ir public off`。

- **首个账号**：本机还没有账号时，状态目录里会有一次性链接 `~/.local/state/iridium/setup-token`。打开它起名注册，这个账号就是本机的 Master。
- **邀请他人**：在「设置 › 成员」新建邀请，或运行 `ir invite <名字>`。链接 10 分钟有效，只能用一次。不选权限时，新账号没有任何权限。
- **登录页申请**：在「设置 › 成员」打开“允许申请”后，没有账号的人可以在登录页申请，由管理员批准。默认关闭。
- **通行密钥**：外网地址是 `https://` 域名时，可在自己的卡片里绑定 Passkey。
- **本机的浏览器**：开启外网访问后，本机浏览器也要登录。运行 `ir public`，打开它打印的“本机”链接即可，不影响桌面窗口。

## 3. 本机 Master 与成员权限

| 身份 | 能做什么 |
|---|---|
| Master | 本机唯一。权限同 Member，别人不能移除或修改 |
| Member | 管理成员、设置、更新和 Link；使用本机的文件、终端和凭据 |
| Restricted | 只看得到给它的群组，只能用给它的 Harness |

每个成员的 Harness 和群组在「设置 › 成员」的卡片上单独选。完整规则见[权限与单向 Link](access.md)。

### 指定 Master

只能在本机设置：

```sh
ir master                        # 现在的 Master
ir master <登录名或节点/登录ID>
```

或在桌面窗口的「设置 › 成员」里，对目标账号点「设为 Master」。

### 从旧版升级

- **从 0.2.x**：旧权限自动迁移，结果逐行写在状态目录的 `iridium.access.txt`（不含密钥）。升级后请核对它，并确认 Master。
- **从 0.3.1**：原来的 Admin 就是现在的 Member，名单、Link 和 Bot 的 TOKEN 都保留。已开启外网访问的，本机浏览器需按上面“本机的浏览器”重新打开一次。
- 升级前的数据库自动备份在状态目录，名为 `iridium.db.v<版本>.bak`。

## 4. 多端登录（网页、桌面 App、CLI）

- **网页端**：通过通行密钥登录，或在已登录设备打开设置左栏首行的**个人页（自己的头像与名字）**，在「登入」栏添加新设备（核对短码放行）或随时撤销单台设备。
- **桌面 App**　登录服务器后，打开「应用设置」：在「终端与文件」中设置命令行和文件夹，从「权限配置」右侧的 + 开启该服务器，再逐个成员授权。如需共享 Agent 或群组，在本机「设置 › Link」创建 Link。
- **安卓 App**　安装发布页的 `iridium-app-android-arm64.apk`，填服务器地址登录。它只连接服务器，不在手机上运行 Agent。
- **轻量 Bash 连接**　只需远程文件和终端时，在「设置 › 轻量 Bash 连接」点「添加轻量 Bash 连接」，把对应系统的命令复制到目标机运行。命令里的接入码 10 分钟内有效，请勿转发。
- **命令行 `ir`**：
  - **登录本机**：在宿主机终端运行 `ir login`（多登录时加 `--as <名字>`），经本机 socket 绑定当前终端身份；退出用 `ir logout`。
  - **添加设备的链接**：在宿主机终端运行 `ir login link <登录>`，打印一条 10 分钟、一次性的链接（要公网地址）。
  - **登录远端**：运行 `ir login <地址>`，按终端提示的短码在已登录该服务器的浏览器或桌面窗口放行。远端 CLI 的设备钥匙仅当前系统用户可读，权限限定在聊天与会话读写/控制路由，不允许修改管理配置或批准其他设备；退出用 `ir logout <地址>`。
  - **终端聊天**：运行 `ir cli` 进入终端聊天（已登录多台时加 `--server <名字>`）。

## 5. 用 Link 连接另一台 Iridium

Link 让两台 Iridium 互相使用对方的 Agent、群组和文件。方向有三种：

| 方向 | 命令 | 结果 |
|---|---|---|
| 使用对方（默认） | `ir link <对方地址>` | 本机的人使用对方 |
| 共享本机 | `ir link <对方地址> --share` | 对方的人使用本机 |
| 双向 | `ir link <对方地址> --both` | 互相使用 |

1. **发起**：在「设置 › Link」新建，填对方地址、选方向，或在终端运行上面的命令。页面会给出一个确认地址。
2. **确认**：在浏览器打开确认地址，用自己在对方的账号登录并确认。对方的管理员也能在「设置 › 请求」里处理，或在终端用 `ir link ls`、`ir link accept`。桌面 App 同时登录两边时会自动确认。
3. **给权限**：两边默认都是 0 权限。确认卡片上的“给予 <名字> 管理权限”只给文件、终端和成员管理，不含群组和 Harness。

连接后在「设置 › 成员」里按对方账号授权：

- 列表最上面的“默认配置”用于没有单独设置的对方账号，只能选 Harness 和群组。
- 单独设置过的账号只看自己那张卡。
- 对方也可以在 Link 页申请管理权限，由本机管理员批准。

关闭 Link 的开关或收回某个账号的权限后，它正在进行的回合立即停止，终端和连接随即关闭。

> 两边都是 0.3.1 或更新的版本即可连接，新功能要两边都更新后才能用。Link 页的“同步更新”可让两台一起升级。

## 延伸阅读

- [权限与单向 Link 规则](access.md)
- [服务端 Link 机制](link.md)
- [数据库结构与升级约定](schema.md)
- [网页层与 Passkey](web.md) · [桌面应用](app.md) · [部署与运维](deploy.md)
