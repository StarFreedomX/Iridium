# 节点、电脑、身份（kumo，2026-12-06 定）

一句话：ID 不变、名字可改；节点是 Iridium，电脑是人的工具，一人一个身份。agent 知道自己的驱动目录、所在的组和文件夹（`<guild>`）、频道 ID，就够了。

## 四样东西

| | 是什么 | ID | 名字 |
|---|---|---|---|
| 节点（node） | 一个 Iridium：本机，或 Link 连着的。agent、会话、频道都在节点上 | 本机空；Link 的 Ir 是它在这里的应用 ID | 本地名。本机默认系统主机名（规整后），在管理页 Iridium 那一行改；Link 的 Ir 用发请求时填的名字 |
| 电脑（computer） | 某个人的机器，加入某个 Ir，只给文件和命令行（12-04 起不跑 agent） | 应用 ID | 发请求的一方自己填，默认系统主机名；撞名当场 409 `name_taken`，不自动处理 |
| 人 | 一个登录。所有者（owner）是带标记的那一个，管理页里可以转给另一个非访客 | 登录 ID | 登录的名字 |
| 系统 | 只是用量里的一栏：Iridium 自己起的、算不到人的回合（`system`）。不是频道成员，不当消息作者（kumo，2026-12-07，`channels.md`“事件”）；给 agent 的话里它只是来源标签 | `system` | 显示“Iridium” |

- 所有者：桌面窗口、本机 socket 上的 `ir`、本机的页面，都算所有者的登录在说话（`Me.owner`、`Me.local`）。全新安装第一次启动时建一个，名字取系统账号的。已读照常算（不再是“没人在看”）。转给别人：`PUT internal/owner {login}`，只有所有者能转，对方是已批准、非访客的网页登录；所有者的登录不能删（409 `owner`）。
- 用量：Iridium 自己起的回合（邀请后的招呼、`on` 的唤醒、额度恢复和重启后的续上、提醒）也算给一个人（kumo，2026-12-07）：这次交给它、它还没看过的频道消息里，最新一条人的消息的作者；没有就是它为谁起的（邀请它的人）、开这个会话的人（agent 拉起的算拉起它的会话的）；再没有算给所有者。给 agent 的话来源仍记 `system`，只有用量和计费换人；它的 `ir` 能做什么照旧按回合的来源。agent 的 `@` 转达算这一串的发起人。
- 电脑归加入它的那个登录。本人、或为本人干活的 agent 直接用；别人用（`ir sh`、`ir cp`、看文件）弹审批卡给主人（`computer_grant`），可批一次或一直允许。桌面端把登录过的每个 Ir 都当电脑加入，所以你的电脑在别人的 Ir 上也是你的，那边要用就弹给你。
- 角色卡不是身份，只在新建会话时用（`docs/channels.md`“角色”）。

## 名字

- 存的永远是 ID；名字只给人看、给 agent 写。名字在节点和电脑之间唯一（它们都是应用；本机名也算）。
- 改名后旧名字记成别名，照样找得到，返回写新名字，直到旧名字被别的占用（像 GitHub 仓库改名的跳转）。`host`、`主机`、`本机`、`local` 都算本机的旧名，仍是保留字。
- 写法 `名字:路径`；不写前缀是调用者自己所在的地方。名字由收到这次调用的 Ir 认。
- 每次配对都是新应用，不判断“是不是同一台”（按名字更新、按机器标识认同一台都删掉）。

## 接口

| 现在 | 改后 |
|---|---|
| 会话行 `machine`（旧的执行端会话）、`iridium` | `node`（在哪个 Ir 上，空是本机）；`computer`（目录在哪台电脑上，没有 agent 的频道可以建在电脑的目录上） |
| 新会话、加成员、`choices` 的 `machine`，或 `agent=link`+`app`+`login` | `node`（+ `agent`）；只能是节点 |
| `files?machine=`、`files/copy` 的 `fromMachine`/`toMachine`、`folders` 的 `machine` | 路径里写 `名字:路径` |
| 终端 `computer` + `at` | 只留 `computer`（空是本机） |
| `machine_grant` | `computer_grant` |
| 用量 `machine` | `node` |
| `Me.host`、`named` | `Me.owner`（所有者的登录）、`Me.local`（本机的路子：窗口、socket、本机页面）；新增 `PUT internal/owner` |
| 路由别名 `internal/machines/…` | 删，只留 `internal/computers/…` |
| `<self machine=>` | 删，只留 `ir=` |
| 错误码 `no_such_app`/`no_such_machine`/`no_such_computer`、409 无码/500/502 | 422 `no_such_node` 或 `no_such_computer`；409 `offline` |

新增：`GET internal/nodes`（`id name kind online aliases`，`kind` 是 `self`、`link`）；`GET internal/sessions?node=<节点>`；Link 上“列会话”和“只读一个会话”。

## Link 共享

共享里加“共享的文件夹组”，和访客用同一个选择器，默认不共享。给了，对方能列出、读到这些组里的会话（只读）；没给，对方看不到，也不知道有。“提供给对方的 Agent”只有 agent 种类。

## 命令

`iridium computer join <地址> [--name] [--roots] [--no-shell]`、`ls`、`leave <地址>`：和桌面端读写同一份设置。`run`、`serve` 上的 `--join` 这组参数去掉，旧服务命令行里的升级时导入一次。代码在 `internal/computer/join`。

## 升级

- `local` 按意思分：人 → 所有者的登录（`local/*`、`local/local` 两种写法都并过去）；Iridium 自己的输入（标签 `Iridium`、`@…` 转达、`quota-resume`）→ `system`；当地方用的 → 空。分不开的算给所有者。Link 对面、电脑上终端里记着的 `local` 按别名认成所有者。
- dsh 插件报上来的旧会话（主实例 122 个）全部归档。
- 本机名：`server:name` 写入规整后的系统主机名。
- 所有者：已有的升级取最早批准的非访客网页登录，没有就新建。
- 用量：`local`、`Iridium` 名下的行，和招呼、唤醒那种由 Iridium 的一行叫起的回合（0.2.115 前记在邀请人名下）的行，按上面的规则改记给人；回合的输入取会话上一行用量之后给的第一条，交给它的频道消息从同一会话在这个频道上一次被给到的地方往后算。认不出的：`local` 的算所有者。
- 一律在一个事务里，之前留 `<库>.v<旧版本>.bak`。主实例的副本上核对过（2026-12-07）：消息、用量行数和 token 总数不变，`local` 只剩 Link 对面记的 1 条（别名），再跑一次不改任何东西。

## 顺序

1. computer（子代理在 `computer` 分支）。
2. （已做，2026-12-07）节点名和参数统一，修顺手的 bug（Windows 路径被当成电脑、`ir cp` 默认、像终端 ID 的名字、网页命令只认 ASCII、`folders?machine=host`）。
3. （已做，2026-12-07）身份合并（所有者、`system`、Iridium 起的回合算给人），在主实例数据库的副本上升级核对过。
4. 跨节点列会话、Link 共享的组。
