# 容器

状态：设计稿（2026-12-24，kumo #1），没有写代码，没有合入 `main`。

## 结论

容器是托管服务的另一种跑法。`POST internal/procs` 多一个 `image`：给了就在容器里跑，没给就是现在的进程。列表、面板、日志、启停、归属、网页挂载、跨 Link 都用现有的一套。

容器由机器上已有的 Docker 或 Podman 跑，Iridium 经它的接口管理，不自带运行时，也不装 k3s。从 k8s 学的是做法：记下想要的状态，不断对照实际状态去补；更新失败退回上一版；状态不明时不动手。

先修进程托管（第 0 步），再加容器。两者共用同一套监管，托管的毛病会原样带进容器。

## 为什么不自带运行时

| 做法 | Iridium 变大 | 问题 |
|---|---|---|
| 用机器上的 Docker / Podman（官方库 `moby/moby/client`） | +1.0 MB | 机器上要先有 |
| 自己拉镜像（`go-containerregistry`），再自己隔离 | +0.8 MB | 网络、存储、安全补丁全归自己；runc 在 2025-11 一次就修了三个逃逸漏洞 |
| 内嵌 containerd 的库 | +7.8 MB | 仍要另外装 containerd 和 runc |
| 带 k3s | 另一个程序 | 官方实测约 1.4 GB 内存；只有 Linux |
| 读 compose 文件（`compose-go`） | +2.3 MB | 第一版不需要 |

大小是 2026-12-24 编进真实的 `cmd/iridium`（linux/amd64，49.3 MB，不含网页）量的差。

自带运行时在现有机器上也跑不全：Winsov8-2、otae 是 Ubuntu 24.04，默认限制普通账号建用户命名空间；Mac 和 Windows 要先有虚拟机。

## 接口

```json
POST internal/procs
{"id": "blog-db", "name": "博客数据库", "image": "postgres:17-alpine",
 "port": 5432, "volumes": {"data": "/var/lib/postgresql/data"},
 "secrets": ["POSTGRES_PASSWORD"], "memory": "1g", "restart": "always", "health": "port"}
```

新字段，除 `image` 外都可以不写：

- `image` string：镜像。`argv` 这时是镜像命令的替换，可以不写。
- `container_port` int：容器里的端口，默认同 `port`。
- `volumes` {名字: 容器路径}：数据卷。名字以 `/` 开头的是本机文件夹。
- `memory` string、`cpus` number：上限，进程也能用。默认是留给系统之后的全部。
- `net` string：同名的容器互相用 `id` 访问。
- `public` bool：端口对外开放，默认只在本机。
- `start_timeout` int（秒）：启动最多等多久，默认 120，进程也能用。

返回多三项：`image_digest`、`revision`、`last_error`。权限不变，仍是主机的 Bash。

## 业界的坑，怎么避

- **两个监管者抢着重启。** Docker 文档明说不要把它的重启策略和外面的进程管理混用。容器一律设为 `no`，只由 Iridium 重启。
- **重启时悄悄换了版本。** 镜像只在新建和更新时拉，记下摘要；重启、开机都用同一个摘要。
- **更新坏了回不去。** 先拉镜像、查配置，再停旧的；新的在 `start_timeout` 内没就绪就退回上一版，并告诉建它的频道。留最近 5 版。
- **两份同时写一份数据。** 更新是先停旧的再起新的，会断几秒。容器只属于一台机器，机器断线显示已断开，不在别处另起一份。
- **删服务把数据删了。** 数据卷独立于服务。删服务留下卷，回复里写明卷名和大小；删卷是另一个动作。自动清理不碰卷。
- **健康检查杀掉启动慢的。** `start_timeout` 内只等不杀。间隔固定，和有没有人看面板无关。
- **反复崩溃拖垮机器。** 重启间隔翻倍到 5 分钟为止，正常跑满 10 分钟才清零（同 k8s），频道里只说一次。
- **端口绕过防火墙。** Docker 发布的端口不受 ufw 管（Docker 文档）。默认只绑 `127.0.0.1`，外面经 Iridium 的网页和登录进来。
- **日志写满磁盘。** Docker 默认的日志不限大小。每个容器限 10 MB × 3。
- **把“连不上”当“没了”。** Docker 没回答时状态是“未知”：不重启、不删除、不判失败。
- **清理误删别人的。** 只动带本节点标签（`chat.iridium.node`、`chat.iridium.proc`）的容器和网络。机器上别的容器只显示，不管理。

## 资源

进程在 `iridium-work` 资源组里，受“为系统预留”约束。普通 Docker 的容器归系统管，在组外，所以逐个设内存上限，内存不够时和别的服务同一档被杀。Rootless 的 Docker 或 Podman 以本账号运行，可以直接放进这个组，和进程一样预留、一样按人平分（待第 1 步实测）。

推荐 rootless。能用普通 Docker 的账号等于有 root，这个账号下的每个 agent 也就有了。

## 代码

`prochost.Manager` 只管想要的状态、重启、健康、版本。怎么跑由注入的一层决定：

```go
type runner interface {
	Start(ctx context.Context, r Revision) error
	Stop(ctx context.Context, grace time.Duration) error
	State(ctx context.Context) (State, error) // an error is "unknown", never "gone"
	Logs(ctx context.Context, tail int, follow bool) (io.ReadCloser, error)
	Stdin(line string) error
	Cgroup() string
}
```

进程的一份是现在的 `hold` 加 `platform.Launcher`，容器的一份是 Docker 接口。

## 第 0 步：进程托管

用临时测试复现的：

1. 开机后不回来。`on-failure` 的服务在关机时正常退出（退出码 0），开机后算“自己做完了”，不再启动。改：记下启动时是哪一次开机，换了就照想要的状态启动。
2. 看着面板时更容易被杀。没响应的服务，面板关着约 95 秒后重启，开着约 37 秒（按默认间隔折算）。改：间隔固定。
3. 更新写错命令，旧服务没了。先停了旧的才发现新的起不来，旧配置也被覆盖。改：同容器，退回上一版。
4. 密钥明文留在磁盘。停了以后 `spec.json` 里还有，文件权限是 0600。改：起来后就从文件里去掉。

读代码看到、没有复现的：

5. 查不到状态时当成已经停了（`waitUnitGone`）。
6. 所有服务排队检查，一个停不下来，别的要等约 10 秒。

Yoshinori 查到的（「Kumo-2 内存与磁盘清理」#15，kumo 还没定）：主进程和状态目录都没了，保持进程仍一直跑。

## 第 0 步：用量和预留漏算

2026-12-24 在 Kumo-2 量了 20 秒：整机 1571%，面板 1577% 到 1594%，准。“Iridium”面板写 874% 到 1001%，实际几乎是全部。漏的两处：

- `ir sh` 起的命令在 `iridium.service` 里：不算进用量，不受预留约束，CPU 权重是普通程序的 10 倍，命令卡住也没人收。改：每条命令一个单元，放进 `iridium-work`，命令结束就整个收掉。
- agent 用 `systemd-run --user --scope` 起的在 `app.slice`：同样不算、不限。改：按环境里的会话 ID 认出来，算到那个 agent 名下。

## 步骤

1. 第 0 步，单独合入，不依赖容器。
2. 容器：建、停、日志、更新退回、数据卷、面板。在测试实例用 rootless 验收，断掉 Docker、重启机器、拉不到镜像、磁盘满各试一次。
3. 以后再定：不断线更新、读 compose 文件、访客的 agent 放进容器（`docs/access.md` 里暂缓的那条）。

## 来源

- 重启策略：<https://docs.docker.com/engine/containers/start-containers-automatically/>
- 端口与 ufw：<https://docs.docker.com/engine/network/packet-filtering-firewalls/>
- 日志默认不限：<https://docs.docker.com/engine/logging/drivers/json-file/>
- 谁能用 Docker：<https://docs.docker.com/engine/security/>；rootless：<https://docs.docker.com/engine/security/rootless/>
- Podman 的 Docker 兼容接口（v1.40）：<https://docs.podman.io/en/latest/markdown/podman-system-service.1.html>
- 重启间隔、启动探针：<https://kubernetes.io/docs/concepts/workloads/pods/pod-lifecycle/>
- k3s 内存：<https://docs.k3s.io/reference/resource-profiling>
- runc 三个漏洞：<https://openwall.com/lists/oss-security/2025/11/05/3>
