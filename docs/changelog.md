# 更新日志

给人看的每版改了什么（kumo，2026-12-07）。和 GitHub release 的说明（提交列表）不是一回事，那个暂时不动。

- 每版一个文件 `changelog/<版本>.md`（`0.2.118.md`，不带 `v`），编进二进制，`GET /v1/internal/changelog` 给网页（新的在前），首页的“更新日志”读它。
- 文件只有两段 `## zh`、`## en`，每段是 `- ` 开头的条目，别的行不收：

  ```
  ## zh

  - 新增 空频道里选角色卡，随第一句话一起邀请

  ## en

  - Added Pick role cards in an empty channel, invited as you send
  ```

- 每条以类别开头，后面空一格：新增 / 改进 / 修复 / 移除（Added / Changed / Fixed / Removed）。类别后的字中文至多 30 字、英文至多 60 字符，不带句号。两种语言条数相同、类别逐条对应；每版至多 8 条。
- 历史从 0.2.118 起，不补旧版。
- 检查是 `go test ./changelog`：平时只查格式；发版时要发的那一版必须有文件，没有或格式不对测试不过。release.yml 由标签触发（`GITHUB_REF_TYPE=tag`，查那个标签）；`scripts/preflight.sh` 带 `IRIDIUM_RELEASE=next`（HEAD 上有标签查它，否则要有一个比最新标签新的文件）；也可以 `IRIDIUM_RELEASE=0.2.119 go test ./changelog` 单查一版。
- 改了用户看得见的东西，就在下一版的文件里加一条；还没有文件就新建。
