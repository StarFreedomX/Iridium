# 给 agent 的东西（设计稿，待 kumo 审）

## 术语

| 中文 | 给 agent、代码里 | 含义 |
| --- | --- | --- |
| 工作频道 | work channel | 叫起这个回合的频道。这个回合的工具调用和最后的回复都发到这里。每次输入外层的 `<channel>` 就是它。 |
| 驱动目录 | driver directory | 驱动它的进程在哪台机器、哪个目录下跑，它读写的文件都在这里。开会话时定下，不变。写在系统提示的 `<self>` 里。 |
| 成员表 | members | 一个频道里谁是谁：短名对应完整 ID。给一次，变了再给。 |
| 账 | ledger（只在 Ir 内部） | Ir 记着已经告诉过这个会话什么。不给 agent 看。 |

代码：`route.Router.Working` 改名 `WorkChannel`；会话的 `cwd` 字段不改名（各家 CLI 的协议），说明和文档里一律叫驱动目录。

## 现在（量的）

主实例 `injections` 表，2026-11-16 到 12-06，174 个会话，3407 次。字数是字符数。

| 种类 | 什么时候 | 次数 | 平均 | 最多 | 片段 |
| --- | --- | --- | --- | --- | --- |
| 系统提示 | 起进程 | 374 | 5620 | 8392 | 42 种 |
| 叫起 | 被叫 | 2036 | 678 | 16964 | 70 多种 |
| 插话 | 干活时有人说话等 | 991 | 172 | 10905 | 7 种 |
| 工具回执 | 用 `ir` 发话后 | 6 | 504 | 1309 | 6 种 |

问题：`internal/prompts/texts/` 109 个碎片按条件拼；同一件事说几遍；一次输入里好几个 `<channel-context>`，有时套着；“没读到的话”没有上限；待办每次重复；跨 Ir 的发送者写成 `[link]`；块外挂尾巴；只记片段名，不记字数。

## 新的

### 三种话

| 种类 | 外壳 | 里面 | 范围 |
| --- | --- | --- | --- |
| 系统提示 | `<self>` `<glossary>` `<rules>` `<ir>` `<role>` `<memory>` | 自己是谁和驱动目录、术语、频道规则、`ir` 用法、角色、记忆 | 整个进程 |
| Ir 的话 | `<iridium>` | 属于这个人的：`<changed>`（改名、改角色模型模式记忆、版本更新）、`<todo>`（起称呼）、事件（额度恢复、重启后接着做） | 这个会话 |
| 频道的话 | `<channel id name ir>` | 属于这个频道的：`<members>`、`<todo>`（起标题）、`<more>`、`<work>`、消息 | 一个频道 |

系统提示（上限 3000 字）：

```
<self id="agent:2a13937e-…" name="克劳德大小姐" nick="Mio" ir="Kumo" machine="kumo-linux" driver-directory="/home/iridium/kumo/Iridium"/>
<glossary>work channel: … / driver directory: … / members: …</glossary>
<rules>频道规则，所有频道一样；叫人写 <at name>；没叫你的消息是背景，不必回</rules>
<ir>ir 怎么用，一段，细节靠 ir api help</ir>
<role>…</role> <memory>…</memory>
```

一次输入（Ir 的话在前，有才给；频道的话在后）：

```
<iridium>
<changed reason="Iridium 0.2.112: nicks are unique across this Iridium">…</changed>
<todo>choose your nick</todo>
</iridium>
<channel id="88baf9d5-…" name="computer 接入条件" ir="Otae">
<members>
<member name="kumo" id="kumo"/>
<member name="Haku" id="agent:5f3c…"/>
</members>
<todo>name this channel</todo>
<more count="12"/>
<work><agent name="Haku" bash="2" files="3"/></work>
<message id="1546"><author name="Haku"/>…</message>
<message id="1549"><author name="kumo"/><at name="Mio"/> 原文</message>
</channel>
```

- 消息照 Satori：`<message id>`，发言者是子元素 `<author>`，`name` 是成员表里的短名（有称呼用称呼，没有用名字，重名加 `#2`）。完整 ID 只在成员表里。
- 消息按顺序，只放它还没看到的、不是它自己说的；叫它的那句自然在最后。
- 至多 20 条、4000 字，多的写 `<more count>`；叫它的那句不截，超过 2 万字才截并说怎么读全文。
- @ 只认 `<at name="Mio"/>`（kumo，2026-12-06：给模型用名字，不用 ID）：name 在这个 Ir 里唯一（称呼唯一；没称呼用名字，重名加 `#2`），Ir 进出时和 Satori 的 `<at id>` 互转；ID 照旧是 `agent:<会话>`，存储里不变。纯文本 `@` 只是字。名字查不到：`ir` 发话被拒并列出现有名字；回复里写了纯文本 `@成员名`：不叫人，下次 `<iridium>` 提醒一行。引用 `<quote id>`。
- 正文只转义 `<`、`&`（Satori）。
- `<members>`、频道名：账上没有或变了才给。`<todo>`：第一次给，隔 10 次叫起再提一次，做了不提。
- 自己造的元素：`<iridium>` `<changed>` `<todo>` `<members>` `<member>` `<more>` `<work>`，`<channel>` 上的 `ir`。

### 五个时机

| 时机 | 送什么 | 唤醒 |
| --- | --- | --- |
| 1. 起进程（新开、重启） | 系统提示 | 不 |
| 2. 被叫起（@，或它的唤醒条件命中） | Ir 的话（有才给）＋频道的话 | 开一个回合，这个频道是工作频道 |
| 3. 回合中，工作频道有新消息 | 频道的话，只有消息 | 插进当前回合 |
| 4. 它用 `ir` 往某个频道发话后 | 那个频道它没看到的消息，附在工具结果里 | 不 |
| 5. Ir 的事件（额度恢复、重启后接着做） | Ir 的话 | 接着原来的工作频道 |

- 回合中别的频道叫它：排队，回合结束后按 2 送。
- 压缩不单独送东西：账清了，下一次 2 补全。

### 账（校对）

两层，和话的两层对应：

- 会话的账：系统提示各节版本、名字和称呼、角色模型模式、待办提过几次。
- 频道的账（每个频道一份）：给过的成员表、频道名、读到第几条、待办提过几次。

每次送 2、3、5 前拿账和现在比，只给不同的。

| 来源 | 情况 | 结果 |
| --- | --- | --- |
| 系统 | 版本更新，提示改了 | `<iridium><changed reason>`：只说和它有关的那条，原因取自仓库里改提示时写的一句 |
| 系统 | 进程重启 | 系统提示重给；频道的账清掉。Codex 例外：续接的会话沿用开头那份系统提示（`developerInstructions`），改了的只能靠 `<changed>` |
| 系统 | 上下文压缩 | 频道的账清掉（系统提示挂在进程上，压缩不动它） |
| 人为 | 它的角色、模型、模式、记忆被人改了 | `<iridium><changed>` |
| 人为 | 谁改了名字、称呼；成员进出 | 那些频道的 `<members>` 重给 |
| 人为 | 频道改名 | `<channel name>` 是新的 |

压缩：四种 agent 压缩时 Ir 都收到 `NoticeCompacted`；Claude 的摘要在它的记录里读得到，只拿来统计压缩后还剩多少，不拿来判断。

### 依赖注入

```
Satori 层（Identity、Channels、Records）
   │ Facts：频道、成员、消息、名字
中间层 relay
   ├─ route：谁叫的、工作频道（WorkChannel）
   ├─ Ledger：会话的账、频道的账（Get、Put、Reset）
   └─ Composer：System(self)；Iridium(会话的账, 现在)；Channel(频道的账, 事实, 这次)
   │ 每段 {种类, 节: [{名字, 文字, 字数}]}
驱动层（每种 agent 一个）
   ├─ 系统提示怎么挂：Claude、pi append-system-prompt；Codex developerInstructions；dsh 它自己的文件
   ├─ 输入怎么送：插进当前回合，或排队等回合结束
   └─ 压缩、重启：通知中间层 → Ledger.Reset
```

- 跨 Ir：频道在哪台，哪台拼频道的话、记频道的账；跑它的那台拼系统提示和 Ir 的话、记会话的账。压缩、重启的通知由跑它的那台转过去。
- `prompts/texts/` 109 个碎片合成：系统提示 5 个模板、Ir 的话 1 个、频道的话 1 个。

### 记账

- 注入单按段、按节记：名字、字数，加总字数和全文。
- 网页“上下文”窗口每份标总字数，展开看每节。
- 用量页加一列：给 agent 的说明多少字（按会话、按天）。

## 和现在比

| 情况 | 现在 | 改后 |
| --- | --- | --- |
| 一个频道一个 agent | `[kumo] #1549: 原文`，下面 `<channel-context>`；第一次附 2000 字规则 | `<channel>…<message id="1549"><author name="kumo"/>原文</message></channel>`；规则在系统提示，不再随叫起给 |
| 一个频道几个 agent | 每次叫起列一遍 Agents，发言者写全名 | 成员表给一次，之后只写短名 |
| 一个 agent 在几个频道 | 每份输入写频道名和 ID | 外层 `<channel>` 就是工作频道；每个频道各记一份账 |
| 正在为 A 干活时被 B 叫 | 排队，A 的回合结束后单开一个回合 | 不变 |
| 旁听 | `<channel-overhear>` 一段说明加原文 | 就是消息，按时机 3 送；“没 @ 你的是背景”写在系统提示的规则里 |
| 跨 Ir | 发送者写成 `[link]`；结尾一行 `You run on east…` | `<channel ir="Otae">`，发言者是那边的真名 |
| 压缩、重启 | 不知道它忘了什么，照常只给增量 | 账清到只剩系统提示，下次重给成员表和频道 |
| 版本更新改了提示 | 不说，靠下次起进程的系统提示 | 正在跑的会话下次叫起时收到一行 `<changed>` |
| 用 `ir` 发话后 | “你上次读过之后说了……”一段 | `<channel>` 里只有消息 |
| 待办 | 每次叫起都单独一块重复 | 称呼在 `<iridium>`、标题在 `<channel>`，各一行，第一次和隔 10 次各提一次 |
| 改角色、版本更新 | 不说 | `<iridium><changed>`，跟着下一份输入，不管哪个频道 |
| 记账 | 片段名和哈希 | 每节名字和字数，网页可看 |
