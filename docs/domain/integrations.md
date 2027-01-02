# 集成与边界

## 原则

**Chalkline 只负责流程与状态。** 成果物、代码、文档、进度视图、通知都交给既有工具，平台只保存**引用**与**事件**，不复制内容、不重建这些能力。

这样做的目的不是省事，而是避免平台变成「又一个代码托管 + 又一个文档库 + 又一个红点中心」，同时让团队继续用已经沉淀好的工具。

<a id="iteration-provider"></a>
## 迭代 Provider（核心模型）

**Provider 不是全局配置，而是每个迭代一套。** 迭代创建时选定，连接信息随迭代固化；首次提交成果物后冻结（不变量 22）。

| 分类 | 必选 | 可选 provider | 作用 |
| --- | --- | --- | --- |
| **成果物** `artifact` | ✅ 必选且唯一 | `inline` / `outline` / `git` / `svn` | 成果物记录位置。`inline` = 直接存平台内；外部 provider 只回填摘要与链接 |
| **流程记录** `process` | 可选，至多一个 | `redmine` | 每个阶段与任务在指定 project 建票，节点动作作为回复追加到票上 |
| **代码库** `code` | 可选，可多个 | `git` / `svn` | 供 `pr` 材料关联代码引用，也可作为成果物的目录化目标 |

五条规则：

1. **连接信息随迭代固化**：`baseUrl` 与目标（collection / project / 仓库路径）存在迭代绑定上；迭代中途修改全局配置不影响历史成果物的归属。
2. **成果物必选**：没有成果物 provider 的迭代不允许创建（选 `inline` 也要显式提交）。
3. **冻结时机**：迭代（含其下任务）一旦提交过成果物，或迭代进入终态，绑定不可再修改（`409 PROVIDERS_LOCKED`）。
4. **单向分发**：MCP / REST 提交的成果物先落 Chalkline，再由分发器按绑定写外部系统；外部失败只记回执，不阻断门禁（不变量 15）。
5. **摘要而非内容**：外部 provider 的成果物在平台内只保留标题 / 链接 / 外部 ID / 提交时点快照，正文写入外部后即从平台清除（`inline` 绑定除外）。

提交约定：内容类成果物以 `provider=inline` 交给 Chalkline，由绑定决定落到 `outline` / `git` / `svn`；已带外部 URL 的引用（含 `pr`）只做关联，不重复外推。

绑定模式（`bindingMode`）：有成果物绑定为 `bound`（材料来源须与绑定一致，`inline` 始终允许）；无绑定但已冻结（已提交成果物或迭代终态）为 `unbound_frozen`（历史迭代按类型默认来源放行）；无绑定且未冻结为 `unbound_open`。`INVALID_ARTIFACT_REF` 的 `details` 会给出 `allowedProviders` 与 `bindingMode`。

### 写权限凭据

外部 provider 需要写权限，因此迭代绑定可携带凭据：

| 字段 | 说明 |
| --- | --- |
| `authType` | `token`（API Key / Bearer）或 `basic`（用户名 + 密码） |
| `authUsername` | basic 的用户名（非机密） |
| `authSecret` | Key / 密码：**AES-GCM 加密落库**，API 永不回显，只报「已配置 / 未配置」 |

- 未配置时沿用服务端环境变量（`CHALKLINE_OUTLINE_TOKEN` / `CHALKLINE_REDMINE_TOKEN` / `CHALKLINE_GIT_TOKEN` / `CHALKLINE_SVN_TOKEN`）。
- **个人凭据优先**：提交人可在「我的凭据」维护本人 Key（AES-GCM 密文落库，永不回显）；出站解析顺序为 提交人个人凭据 → 迭代绑定凭据 → 服务端环境变量。未配置个人 Key 时界面告警并回退公共凭据，不阻断提交。
- **凭据更新不受冻结限制**：结构配置（provider / 地址 / 目标）在首次提交成果物后冻结，但 Key 与用户名密码可随时轮换（`PUT /api/v1/iterations/{id}/providers/{providerId}/credential`）。
- 加密密钥 `CHALKLINE_SECRET_KEY`（未设置回退 `CHALKLINE_JWT_SECRET`）；密钥变更导致解密失败时按「未配置」降级并告警，不阻断流程。
- 轮换时可只提交新 Key（用户名保持不变）；留空 Secret 表示保持库内已有密文。

全局 provider 配置只有一张**服务器列表**（`provider_endpoints`）：每条记录一个服务器的类型、名称与地址，没有「默认 git / 默认 svn / 默认 outline / 默认 redmine」的概念（按 kind 的默认配置表 `integration_provider_configs` 已随迁移 0018 移除）。任何选择 provider 的地方都从列表取下拉建议，也可手填任意地址。

### 服务器列表（全局 Provider 配置）

**服务器列表**（`provider_endpoints`，迁移 0017）回答「这套部署能连哪些外部系统」：

- **admin 增删改查**（`GET/POST /api/v1/integration/endpoints`、`PATCH/DELETE /api/v1/integration/endpoints/{id}`）：`kind` + 展示名 `label` + `baseUrl` + 备注 + 启停；同一 `(kind, baseUrl)` 不重复；列表**只存地址与展示名，不存任何凭据**。
- **成员可读已启用项**（`GET /api/v1/integration/endpoints`，admin 看全部含停用）：迭代创建 / 配置弹窗、我的凭据页把列表项作为 baseURL 下拉建议（带展示名），**也可手填任意地址**——列表是建议清单，不是白名单。
- **管理台**：`/integrations`（admin）即服务器列表，列表上方是类型按钮条（「所有」+ 各类型，带数量），一键筛选。
- 删除列表项不影响已保存的迭代绑定（连接信息随迭代固化），只是不再出现在选择列表。

### 个人凭据（以员工身份出站）

外部系统里的成果物 / 流程记录若都以公共 Key 提交，就看不到「对应员工」。因此引入**个人凭据**（`user_provider_credentials`，迁移 0017）：

- **成员自助维护**（`GET/PUT /api/v1/me/credentials`、`DELETE /api/v1/me/credentials/{provider}?baseUrl=…`）：按 `(provider, baseUrl)` 配置自己的 Key（`baseUrl` 必填——凭据按具体服务器地址生效，没有「默认地址」；地址从服务器列表选择或手填）；`authType` 为 `token` / `basic`，Secret **AES-GCM 加密落库**（`platform.Seal`），API 永不回显，只报「已配置 / 未配置」；留空 Secret 表示保持库内已有密文。
- **出站优先级**：提交人个人凭据 → 迭代绑定凭据 → 服务端环境变量（`CHALKLINE_*_TOKEN`）。成果物分发与流程记录（建票 / 回复）都按此解析；个人凭据解密失败按「未配置」降级并告警，不阻断流程（不变量 15）。
- **界面告警**：迭代绑定视图（`GET /api/v1/iterations/{id}/providers` 与迭代详情）为每条外部绑定标注 `personalSecretConfigured`——当前查看人未配置个人 Key 时，迭代详情页提示「将以公共凭据出站」，并引导到控制台「我的凭据」页维护。
- **入口分层**：迭代级公共 Key 在**迭代详情页最下方** Provider 卡片（按钮为「更新公共凭据」，需产品成员 + `pm` 或 admin；视图以 `canManageCredential` / `canManageBinding` 告知前端是否显示，普通成员不会点到 403）；个人 Key 在左侧菜单**「我的凭据」**（全员可读写自己的）。材料提交 / 补挂表单顶部也提示本次将以谁的 Key 出站，缺个人 Key 时给出跳转入口。
- **不强制**：未配置个人 Key 不阻断提交（回退公共凭据）；团队若要求「必须以本人身份提交」，以页面告警 + 管理约定推动，不在门禁上强制——门禁只认流程事实，不认外部系统身份。

### 数据流

```
Agent ──MCP──> Chalkline（成果物 + 节点/任务事件）
                   │  按该迭代绑定分发（尽力而为，不阻断流程）
                   ├─ 成果物：inline 存平台内 / outline 建文档 / git 提交文件 / svn WebDAV 写入
                   ├─ 流程记录：建票 + 追加回复（只出站，不回写状态）
                   └─ 代码库：pr 材料关联代码引用
```

### 目录结构约定

`git` / `svn` 的成果物按 `dirTemplate` 落到仓库，默认 `chalkline/{iteration}/{node}`，文件名 `<kind>.md`，支持 `{iteration}` / `{node}` / `{kind}` 占位符。

**历史轮次不靠文件名区分，靠外部系统自身的版本历史**：文件名保持 `<kind>.md` 不变（避免路径膨胀、与 `pr` 引用习惯一致），每次提交产生新 commit。
- 回执里的 `url` 指向该 **commit sha 的 permalink**（`<repo>/-/blob/<sha>/<path>`），这一版永久可读，不随后续覆盖而变；
- `externalPath` 记录仓库内文件路径，控制台直接展示；
- 归档行（`artifact_versions`）随评审驳回封存复制 `external_path`，历史轮次也能显示「这一版在哪」。

SVN 走 WebDAV `PUT`，行为与 git 一致（路径 + 该 URL）；SVN 服务端的版本历史同样保留每一版。

#### Outline 文档结构

`outline` 没有目录概念，用「集合 + 标题层级 + 父子关系」表达，**每版独立成篇**（Outline 没有 git 那样的版本历史，覆盖会让上一轮评审依据消失）：

```
collection（迭代绑定的 target）
└── CHK-IT1 / 竞品调研                      ← 容器文档，一个节点一篇（parentDocumentId 的父）
    ├── Chalkline 竞品调研报告 v1 · research_report · v1
    └── Chalkline 竞品调研报告 v2 · research_report · v2
```

- **容器文档**标题 `<迭代编号> / <节点名>`，首次分发时按标题在集合内查找，缺失才新建；找到的 id 记入 `external_links`（`subject_type=artifact_node`，`subject_id=<实例>:<节点>`），后续版本直接复用，不再查找。
- **材料文档**标题 `<材料标题> · <kind> · v<n>`，`parentDocumentId` 指向容器。**版本号由服务端写入**（= 该 `(实例, 节点, kind)` 的历史归档数 + 1），不依赖人写进标题。
- **回执带可读路径**：`externalPath` = `<容器标题> / <文档标题>`（如 `CHK-IT1 / 竞品调研 / 报告 v2 · research_report · v2`），`url` 指向该文档，`parentUrl` 指向容器。控制台的成果物卡片与历史轮次都直接展示这条面包屑，点「打开」跳到 Outline。
- 正文末尾附来源标注（迭代 / 节点 / 第 n 版 / 单向推送声明），便于在 Outline 侧看清出处。
- 容器建立失败不阻断材料分发，退回集合内平铺（不变量 15）。

Node 详情页按迭代绑定展示三类连接，可直接点击跳转（`linkUrl`）。

## 边界

| 能力 | 由谁承担 | Chalkline 保存 |
| --- | --- | --- |
| 代码 | Git / GitLab / Gitea / SVN | 仓库、分支、commit / MR 链接 |
| 文档与知识库 | Outline | 文档 URL、`docId`、标题与版本快照 |
| 进度说明 | Redmine | issue id 与 URL（单向导出） |
| 通知 | 邮件（SMTP）、Webhook | 事件内容与投递记录 |
| 附件 | 本地存储 / 对象存储 | 文件元数据（名称、大小、sha256、存储键） |
| CI 结果 | CI 系统 | 构建号与结果链接 |

平台自己只保留**门禁必需的最小说明**（一段 Markdown 备注、驳回理由、审批意见），不承担知识库职能。

## 引用模型

材料（Artifact）不是内容，而是引用：

```yaml
kind: pr                      # 材料类型
provider: git                 # git | svn | outline | redmine | file | url | inline
url: https://git.example.com/team/chalkline/-/merge_requests/42
externalId: "!42"             # 外部系统的稳定标识
title: "feat(workflow): 支持多级门禁"   # 快照，便于展示与审计
```

- `provider` 决定校验方式与展示形式；具体由迭代绑定的 provider 决定是否分发、分发到哪里。
- `externalId` 用于去重与回查，不要求所有 provider 都支持。
- `title` / `version` 等字段是**快照**：外部内容变化不回写，避免双向同步。
- `inline` 仅在团队没有对应工具时使用，存平台内 Markdown，明确标注为轻量说明，不承载长文档。
- 外部 provider 的材料只落摘要：正文不复制进 Chalkline，分发回执写 `integration_syncs`（含外部链接与摘要）。

## 适配器接口

```go
// 引用校验与快照（门禁挂接时）
type Provider interface {
    Kind() workitem.ArtifactProvider
    Validate(ctx context.Context, ref workitem.ArtifactRef) error
    Snapshot(ctx context.Context, ref workitem.ArtifactRef) (workitem.ArtifactMeta, error)
}

// 成果物分发（app 层通过依赖倒置调用，integration.Dispatcher 实现）
type ArtifactDistributor interface {
    PushArtifact(ctx context.Context, b workitem.ProviderBinding, ref workitem.ArtifactRef,
        meta workitem.ArtifactMeta, dir string) (workitem.PushedArtifact, error)
}

// 流程记录（Redmine 建票 + 追加回复）
type ProcessRecorder interface {
    EnsureTicket(ctx context.Context, b workitem.ProviderBinding, subject workitem.ProcessSubject) (workitem.ProcessTicket, error)
    CommentTicket(ctx context.Context, b workitem.ProviderBinding, ticket workitem.ProcessTicket, note workitem.ProcessNote) error
}
```

已实现：`git`、`svn`、`outline`、`redmine`、`smtp`、`webhook`、`file`。

适配器只做协议转换与校验，**不得写入领域状态**；分发回执由 app 写入 `integration_syncs`。

## 同步方向

**单向优先，避免双主。**

| 集成 | 方向 | 说明 |
| --- | --- | --- |
| Outline | 出站写入 + 出站链接 | 绑定时把成果物建成文档（`<迭代>/<节点>` 容器下每版一篇，标题带 `v<n>`），门禁材料指向该文档；不拉取正文 |
| Redmine | 出站写入 | 阶段/任务建票并追加动作回复；只回写 `issueId` 与链接，**不反向回写状态** |
| Git / SVN | 出站引用 + 出站写入 | `pr` 只存链接不克隆仓库；成果物按目录模板提交文件（Git 走 commits API，SVN 走 WebDAV） |
| 邮件 | 出站通知 | 门禁待办、驳回、超期提醒、节点/迭代进展 |
| Webhook | 出站事件 | 通用订阅，供外围系统消费 |

Redmine 明确**不反向回写状态**：流程状态的唯一事实来源是 Chalkline，否则两边冲突无法裁决。若团队以 Redmine 为准，则不应把该能力接入。

## 事件与投递

所有状态流转产生领域事件，写入 **outbox 表**后由投递器异步发送：

| 事件 | 触发 |
| --- | --- |
| `iteration.created` | 新建迭代，通知产品全体成员（owner / member / guest） |
| `node.started` | 节点开始推进（`start_step`，ready → in_progress） |
| `node.ready` | 节点可开始 |
| `node.passed` | 门禁通过 |
| `node.rejected` | 门禁驳回 |
| `gate.pending` | 进入等待评审，通知有权限的评审人 |
| `gate.overdue` | 评审超过 SLA 未裁决，提醒评审人（M3） |
| `gate.escalated` | 评审超过升级阈值，升级给产品 owner / admin（M3） |
| `task.assigned` | 任务指派 |
| `task.cancel_requested` | 发起任务中止请求，通知负责人与产品 owner |
| `task.cancelled` | 中止审批通过，任务转为 cancelled 终态 |
| `task.cancel_rejected` | 中止请求被驳回，通知发起人 |
| `iteration.closed` | 迭代收尾 |
| `artifact.added` | 节点新增 / 补挂 / 拷贝文档（提交节点携带材料、补挂材料、拷贝文档），通知节点相关人员 |

投递规则：

- **邮件收件人按事件解析**：投递器注入 `notify.SMTP.Recipients`（server 组装层调 `app.Service.NotifyRecipients`），按事件语义取相关成员邮箱：**`iteration.created` 通知产品全体成员（owner / member / guest）**，用于新建迭代告知全产品；**其余迭代/任务事件仅通知迭代/任务相关人员**——**迭代事件**发给迭代全部成员（PM / 开发 / 测试 / 跟踪者），**任务事件**发给任务成员（含跟踪者，保证订阅邮件）+ 所属迭代 PM（非任务成员的迭代开发 / 测试不收任务邮件）；节点进展（`node.started` / `node.ready`）→ 工作项责任人 + 相关成员；`gate.pending` / `gate.overdue` → 责任人 + 当前节点合格评审人 + 相关成员（按实例模板 `gate.roles`）；`node.passed` / `node.rejected` → 另加产品 owner；`gate.escalated` → 另加 admin；`task.assigned` → 被指派人 + 相关成员；`task.cancel_requested` / `task.cancelled` → 责任人 + 产品 owner + 相关成员；`task.cancel_rejected` → 责任人 + 相关成员；`iteration.closed` → 创建人 + 产品 owner + 迭代内任务负责人 + 迭代全部成员；`artifact.added` → 责任人 + 当前节点合格评审人 + 相关成员。解析不出时回退 `CHALKLINE_NOTIFY_EMAILS`（兜底收件人，可留空）。
- **按用户过滤邮件类型**：每个用户可在「个人属性」配置希望接收的邮件事件类型白名单（`user_preferences.email_event_types`，`NULL` = 接收全部，默认；显式列表 = 仅接收列表内类型，空数组 = 不接收任何事件邮件）。投递时按事件类型过滤收件人（`store.RecipientsOfUsersForEvent`），同一事件的其他收件人不受影响；仅影响事件邮件，Webhook、测试邮件与 SSE 不受影响。相关用户全部主动关闭该类型时返回空收件人列表并跳过发送，**不回退** `CHALKLINE_NOTIFY_EMAILS`（兜底只用于解析不出任何相关用户）。
- **邮件时间按个人时区渲染**：页脚事件时间由 UTC 转到目标时区并附 UTC 偏移标注（如 `2026-12-23 10:30 (UTC+08:00)`）。单收件人邮件按该收件人的个人时区（`user_preferences.timezone`，IANA 名）显示；多人共收的同一封邮件按事件**主要操作人**（`EmailData.ActorID`，如评审人 / 被指派人 / 开始人 / 提交人）的时区显示，仍单封群发、不逐收件人拆分；操作人未设置时区或事件无操作人时回退系统默认时区（`TZ`，容器默认 `Asia/Shanghai`）。测试邮件按当前登录管理员的时区显示。服务端存储与接口时间仍为 RFC 3339 UTC，仅展示口径按用户时区。
- **邮件主题与正文按 HTML 模板渲染**：投递器注入 `notify.SMTP.Data`（server 组装层调 `app.Service.NotifyEmailData`），发送前把动态信息填入模板——产品名与产品编号前缀（如 `CHK`）、所属迭代名 / 编号（`EmailData.IterationName` / `IterationNumber` / `IterationID`，任务事件解析任务所属迭代，迭代事件取迭代自身）、工作项编号与标题、节点名、评审人/被指派人/发起人显示名与登录名、超期时长、收尾状态、工作项摘要（任务描述 / 迭代目标）与节点材料摘要；`artifact.added` 另列本次新增 / 补挂 / 拷贝的材料清单（每条附文档全屏链接，事实表单条附链接、多条以顿号连接，缺标题回退类型展示名）。**主题**统一模板 `[产品名] 事件标签：迭代名 › 工作项编号 标题 · 节点名`（迭代级省略工作项与节点；无节点省略 `· 节点名`），优先完整保留产品 / 事件标签 / 迭代名 / 编号 / 节点名，超长时先截断任务 / 迭代标题并加 `…`（总长预算 100 字符），中文按 RFC 2047 编码，主体已删除或无动态数据时回退 `[Chalkline] 事件标签`。**正文**自上而下为：上下文面包屑（`产品 › 迭代 › 工作项 › 节点`，均可点）→ 一句话事件结论（谁、对什么、做了什么、结果如何，缺数据时给出可读降级，不出现空句）→ 「需要我做什么」待办提示（门禁待审批 / 超期 / 升级、节点可开始 / 被驳回、任务指派 / 中止请求 / 驳回、材料新增等需收件人行动的事件，附直达按钮）→ 关键信息表（产品、迭代、工作项、节点、负责人 / 操作人 / 评审人 / 发起人、超期时长、收尾状态按事件裁剪）→ 详情（任务 / 迭代摘要三行预览、节点材料摘要、本次新增材料清单、驳回意见 / 驳回理由原文）→ 底部主按钮 → 相关对象次级链接。展示一律以**显示名与业务编号**为准，括号内是产品编号前缀（如「墨线平台（CHK）」）或人员登录名（如「张三（zhangsan）」），**不展示内部 ID**（`prd_` / `tsk_` / `itr_` / `node_` / `usr_`）；摘要最多 3 行预览（空行折叠、超长以 `...` 省略），不携带材料正文全文；全部动态值经 `html/template` 转义。**驳回类事件正文附带意见原文**：`node.rejected` 带评审意见（标题「评审意见」）、`task.cancel_rejected` 带驳回理由（标题「驳回理由」），保留换行、无意见时不渲染意见块（意见来自事件载荷 `comment`）。每类邮件事件一个正文模板（`notify/email.go`，共用 `event_body` 布局：品牌头 + 语义配色横幅 + 面包屑 + 结论 + 待办 + 事实表 + 详情 + 按钮 + 次级链接 + 页脚）；**品牌头**中文为「Chalkline」+ 右侧小号「墨线」，英文语境（`Locale` 为 `en` 开头）只显示「Chalkline」且事件标签、结论、待办、事实表、按钮与页脚同步为英文；信体为 `multipart/alternative`（HTML + 降级纯文本）。主体已删除或解析失败时回退通用模板（只展示事件类型，不暴露内部 ID），不阻断投递。
- 静态通道（环境变量 `CHALKLINE_WEBHOOK_URL` / SMTP）：指数退避重试，最多 5 次，超过标记 `failed` 并在控制台告警。SMTP 发件服务器与账号可经管理台「邮箱配置」维护（见下节），环境变量仍是默认值与回退来源。
- **Webhook 订阅（M3）**：投递器每轮读取 `webhook_subscriptions` 中 `active` 的订阅，按 `event_types` 过滤后 POST 到各自 URL，带 `X-Chalkline-Subscription-Id` 与 `X-Chalkline-Signature` 头；**尽力而为**——单个订阅失败只记在该订阅行（`last_error`），不阻断事件流转，也不触发事件重试。
- **投递失败不阻断流程**：门禁判定不依赖通知是否送达。
- 事件内容只含 id、标题、链接、操作者，不携带正文。
- 控制台 SSE 实时推送（`/api/v1/events`）尾随同一 outbox，是只读投影，不参与投递状态机。

## Webhook 订阅管理（M3）

外部系统消费事件的正式入口：admin 在控制台或 REST（`/api/v1/webhooks`）维护订阅——`name` / `url` / `event_types`（空 = 全部）/ `status`。

- **签名**：全部订阅共用全局 `CHALKLINE_WEBHOOK_SECRET`（HMAC-SHA256，`X-Chalkline-Signature: sha256=<hex>`）。单部署服务一个团队（product.md 非目标：不做多租户），共享密钥是刻意取舍：凭据不落库（红线 8），轮换走环境变量。
- **信任模型**：订阅 URL 由 admin 显式指定，属受信出站，不走材料适配器的出站白名单；投递不跟随重定向、10s 超时。
- **接收方校验**：以密钥对 body 做 HMAC-SHA256，与 `X-Chalkline-Signature` 比对；`X-Chalkline-Subscription-Id` 区分订阅来源。

## 开放 API 策略（M3）

- **拉**：REST `/api/v1/...` 即开放 API。外部系统用 PAT（`Authorization: Bearer <PAT>`）访问，与 Agent 同一权限模型——PAT 属于某个成员，能看到的与该成员一致（产品内开放、跨产品 404）。
- **推**：Webhook 订阅（上节）。事件只含元数据，外部系统需要细节时再经 REST 回查。
- 不做匿名访问、不做独立 API Key 体系：单团队部署下，成员身份 + PAT 已覆盖全部外部消费方；新增凭据形态只会增加泄露面。

## 邮箱配置（M4）

admin 在控制台「邮箱配置」页（位于 Webhook 订阅之前）或 REST（`GET/PATCH /api/v1/integration/smtp`）维护发件服务器：`enabled` / `host` / `port` / `username` / `from` / `tlsMode` / `tlsSkipVerify` / `authMethod` / `consoleUrl` 与发件密码。

- **密码存储**：AES-GCM 加密落库（`smtp_configs.password_enc`），密钥来自 `CHALKLINE_SECRET_KEY`（未设置回退 `CHALKLINE_JWT_SECRET`）；API 永不回显，只报「已配置 / 未配置」。这是「凭据不落库」的唯一例外（AGENT 红线 8 / tech.md 约束 10）。
- **TLS/STARTTLS**：`tlsMode` ∈ `none`（明文，默认）/ `starttls`（连接后 EHLO 协商升级，587 常用）/ `tls`（隐式 TLS，465 常用）；`tlsSkipVerify` 跳过证书校验，**仅限内网自签证书场景**，公网 SMTP 必须关闭。
- **认证方式**：`authMethod` ∈ `auto`（默认，按服务器 EHLO 声明的 AUTH 机制选择：优先 `PLAIN`，其次 `LOGIN`，再 `CRAM-MD5`；未声明时回退 `PLAIN`）/ `plain`（简单密码）/ `login`（简单密码，常见于 163 / QQ / Exchange 等只支持 AUTH LOGIN 的服务）/ `cram-md5`（质询响应）。服务器声明不全时可显式指定；认证失败错误会带出所用机制与服务器声明列表，便于切换。
- **合并语义**：未保存过或字段留空 = 沿用环境变量默认值（`CHALKLINE_SMTP_*`，TLS 默认值来自 `CHALKLINE_SMTP_TLS` / `CHALKLINE_SMTP_TLS_SKIP_VERIFY`，认证方式来自 `CHALKLINE_SMTP_AUTH_METHOD`，控制台地址来自 `CHALKLINE_CONSOLE_URL`）；`enabled=false` 即整体停发；密码提交空串 = 清除库内密码（回退环境变量）；`tlsMode` / `authMethod` / `consoleUrl` 提交空串 = 清除库内设置（回退环境变量）。
- **控制台地址与邮件链接**：`consoleUrl` 是控制台对外地址（如 `https://chalkline.example.com`，http(s) 绝对地址，保存时去尾斜杠），决定邮件里链接的根。配置后产品、任务、迭代、节点都渲染为可点击链接（任务 → `/tasks/:id`，迭代 → `/iterations/:id`，迭代节点 → `/iterations/:id/node/:nodeId`，产品 → `/products/:id`），面包屑、关键信息表与底部次级链接中的对象均可直达对应页面，正文底部给主行动按钮与待办直达按钮（门禁类事件「前往审批」），页脚给控制台入口；未配置时只展示文字，不留死链。
- **收件人**：不再群发固定列表，按事件语义解析为**相关成员**，地址取自成员设置里的邮箱（`users.email`）——`iteration.created` 通知**产品全体成员**（owner / member / guest）；节点进展通知工作项责任人，**并通知工作项相关成员**（迭代全部成员含 PM / 开发 / 测试 / 跟踪者；任务成员含跟踪者 + 所属迭代全部成员）；`gate.pending` / `gate.overdue` 通知当前节点的合格评审人，`node.passed` / `node.rejected` / `iteration.closed` 另通知产品 owner，`gate.escalated` 升级给产品 owner 与 admin；`artifact.added`（新增 / 补挂 / 拷贝文档）通知责任人、当前节点合格评审人与相关成员。**按用户过滤**：收件人可在「个人属性」勾选希望接收的邮件事件类型（`user_preferences.email_event_types`，`NULL` = 全部，默认），关闭的类型不再发给该用户；相关用户全部关闭时跳过发送且不回退兜底。`CHALKLINE_NOTIFY_EMAILS` 保留为**兜底收件人**（只在解析不出任何相关成员时使用），页面只读展示。
- **正文模板**：邮件正文按 HTML 模板渲染（`notify/email.go`）：主题模板 `[产品名] 事件标签：迭代名 › 工作项编号 标题 · 节点名`（迭代级省略工作项 / 节点，超长先截断标题并加 `…`，回退 `[Chalkline] 事件标签`）；统一布局（品牌头 + 按事件语义配色的横幅 + 上下文面包屑 + 一句话结论 + 「需要我做什么」待办 + 关键信息表 + 摘要 / 本次新增材料 / 意见块 + 主按钮 + 次级链接 + 页脚），每类邮件事件一个正文模板；**品牌头**中文为「Chalkline」+ 右侧小号「墨线」，英文语境只显示「Chalkline」且主题标签与正文文案同步英文（事件邮件语言取主要操作人的界面语言偏好 `user_preferences.locale`，无操作人回退中文；测试邮件取当前登录管理员的语言偏好）；**页脚时间按个人时区渲染并附 UTC 偏移标注**（单收件人取收件人时区，多人取主要操作人时区，未设置 / 无操作人回退 `TZ` 默认时区，见上节）；发送前填入动态信息（`app.Service.NotifyEmailData` 解析产品名与编号前缀、所属迭代名 / 编号、工作项编号与标题、节点名、操作者显示名与登录名、超期时长、收尾状态、任务描述/迭代目标与节点材料摘要），展示以显示名与业务编号为准、不展示内部 ID（括号内是产品编号前缀或登录名），摘要最多 3 行预览（空行折叠、超长以 `...` 省略），驳回类事件（`node.rejected` / `task.cancel_rejected`）把事件载荷里的 `comment` 原文渲染为意见块（「评审意见」/「驳回理由」，保留换行），动态值全部经 `html/template` 转义；**关键对象（产品 / 迭代 / 任务 / 节点）在面包屑、事实表与底部次级链接中均为控制台深层链接，底部另给主行动按钮与待办直达按钮**（根地址取生效配置的 `consoleUrl`，未配置时退化为纯文本）；信体 `multipart/alternative`（HTML + 降级纯文本，链接文字保留可读）；主体已删除或解析失败回退通用模板（不暴露内部 ID），不阻断投递。
- **测试邮件**：`POST /api/v1/integration/smtp/test`（admin，控制台「发送测试邮件」按钮）用当前生效配置向**当前登录账号的邮箱**发送一封测试邮件，即时验证连通性；失败返回可展示的错误（拨号/握手/认证/TLS 各阶段），并写审计 `integration.smtp.test`。
- **生效时机**：投递器每轮投递前重新解析生效配置，保存后无需重启；密钥变更导致解密失败时按「密码未配置」降级并告警，不阻断投递。

## 大语言模型配置（BYOK）

admin 在控制台「大模型配置」页（`/llm`，位于 LDAP 认证之后）或 REST（`GET/PATCH /api/v1/integration/llm`）维护**自带 Key** 的模型接入：`enabled` / `provider` / `baseUrl` / `model` / `apiKey` / `temperature` / `maxTokens` / `timeoutSeconds` / `tlsSkipVerify`。表 `llm_configs`（迁移 `0025_llm_config.sql`，单行 `config_key='default'`；`0026_llm_headers.sql` 增 `headers_json`，`0035_llm_tls_skip_verify.sql` 增 `tls_skip_verify`）。

- **定位**：只做**配置存储与生效解析**，不接入任何模型调用。将来的自动化能力（规格草稿、材料摘要、评审预检）经 `app.Service.EffectiveLLM` 取运行时配置后调用；`product.md` 的「非目标：不做 Agent 编排与模型调用」指平台不承担开发者与 Agent 的对话，这里是服务端自身的可选辅助能力，不改变那一定位。
- **协议**：OpenAI 兼容（`POST {baseUrl}/chat/completions`，`Authorization: Bearer <key>`）；本地 Ollama 可不配 Key。`baseUrl` 必填含协议与版本前缀，且**不得内嵌凭据**（保存时拒绝）。
- **Key 存储**：AES-GCM 加密落库（`llm_configs.api_key_enc`），密钥来自 `CHALKLINE_SECRET_KEY`（未设置回退 `CHALKLINE_JWT_SECRET`）；API 永不回显，只报「已配置 / 未配置」。与 SMTP 发件密码、LDAP 绑定密码、迭代与个人 provider 凭据同属「凭据不落库」的管理台例外（AGENT 红线 8 / tech.md 约束 10），共用 `platform.Seal`。
- **合并语义**：未保存过或字段留空 = 沿用环境变量默认值（`CHALKLINE_LLM_*`）；`apiKey` 提交空串 = 清除库内 Key（回退环境变量）；`enabled=false` 即整体停用，所有自动化能力跳过模型调用。
- **出站信任模型**：目标地址由 admin 显式指定，属受信出站，与 Webhook 订阅一致，**不走**材料快照的 `CHALKLINE_OUTBOUND_ALLOWLIST`；请求不跟随重定向、超时由 `timeoutSeconds`（默认 60s，上限 600s）控制。
- **跳过证书校验**：`tlsSkipVerify` 跳过出站 HTTPS 证书校验，**仅限内网自签证书 / 自建网关场景**，公网模型服务必须关闭。库内 `tls_skip_verify` 为可空布尔：`NULL` = 沿用环境变量 `CHALKLINE_LLM_TLS_SKIP_VERIFY`（默认 `false`），保存后在「测试连接」与各类模型调用中统一生效。
- **自定义请求头**：`headersJson` 是 JSON 对象文本（如 `{"X-Org-Id":"acme"}`），用于 OpenCode 类有额外字段要求的网关。按**非机密值**处理——明文保存、管理台可回显编辑；禁止覆盖 `Authorization` / `Content-Type` / `User-Agent` / `Host`（鉴权仍走 `apiKey` 的 Bearer），值不得含换行或疑似凭据（`sk-` / `Bearer` 等）。空串 = 沿用环境变量 `CHALKLINE_LLM_HEADERS`，`'{}'` = 显式清空。审计只记头名称与数量，不记值。
- **测试连接**：`POST /api/v1/integration/llm/test`（admin，控制台按钮）用当前生效配置发起一次 `max_tokens=1` 的极短调用，验证地址、Key 与模型名；失败返回 `LLM_TEST_FAILED`（502，含上游 `error.message`），成功写审计 `integration.llm.test`；保存写 `integration.llm.update`（只记接入要素与「是否设置 Key」）。
- **已接入的辅助能力**（其余能力继续往后排）：
  - **材料摘要**：`POST /api/v1/{tasks|iterations}/{id}/ai/summary`（节点负责人/PM/owner/admin）。返回纯文本摘要（≤300 字，与手写摘要同一上限）。MCP 侧可用 `chalkline_submit_step` 的 `generateSummary=true` 批量代劳。
  - **AI 预评审**：`POST /api/v1/{tasks|iterations}/{id}/ai/pre-review` 与 MCP `chalkline_generate_pre_review`（节点负责人/PM/owner/admin）。平台模型对照门禁材料要求生成报告，并以 `pre_review` + `inline` 材料挂到节点——复用 `AttachArtifact`，享有绑定校验、快照固化、审计与「材料变更」语义（已有审批记录后不可替换既有 `pre_review`）；它是材料不是审批（不变量 19）。
  - **未配置时的行为**：两者在模型未启用或要素不齐时统一返回 `503 LLM_NOT_CONFIGURED`，消息直接引导管理员去「大模型配置」页；提交时的 `generateSummary` 是唯一例外——它降级为无摘要并记日志，不阻断提交。
  - **提示词与输出**：提示词在 `internal/app/llmgen.go` 拼装（服务端事实 + 正文截断上限 12000 字）；模型输出经首尾引号/围栏清洗与字数归一化，空结果报 `LLM_CALL_FAILED`。
- **代码**：`internal/store/llm_config.go`、`internal/app/llmconfig.go`、`internal/integration/llm/llm.go`（OpenAI 兼容客户端：`Ping` + `Chat`）、`internal/api/handlers_llm.go`；前端 `web/src/features/llm/Config.tsx`。
- **测试**：`app/llmconfig_test.go`（视图合并、入参校验、运行时 `Ready` / `Timeout` 辅助）、`integration/llm/llm_test.go`（路径拼接、Bearer 头、无 Key 省略鉴权、错误体抽取、超时、Ping 的 max_tokens）。

## 安全

- 全局连接配置与迭代绑定里的 `baseUrl` 只存地址，**不得内嵌凭据**（保存时校验并拒绝）。
- 凭据来源：迭代级 `authType/authSecret`（AES-GCM 加密落库）优先，未配置时回退服务端环境变量（`CHALKLINE_OUTLINE_TOKEN` / `CHALKLINE_REDMINE_TOKEN` / `CHALKLINE_GIT_TOKEN` / `CHALKLINE_SVN_TOKEN`）。环境变量与加密密钥都不进日志；API 永不回显凭据，只报是否已配置。
- 加密密钥 `CHALKLINE_SECRET_KEY`（未设置回退 `CHALKLINE_JWT_SECRET`）。这是「凭据不落库」的两处例外之一（另一处是 SMTP 发件密码），两者共用同一实现（`platform.Seal`）。
- 出站请求做域名白名单校验（`CHALKLINE_OUTBOUND_ALLOWLIST`），禁止跟随任意重定向（防 SSRF）；白名单为空时拒绝一切出站，分发失败只记回执。
- Webhook 载荷带签名头，接收方可校验。
- 邮件只发内网 SMTP，默认关闭对外直发。

## 降级

- 集成不可用时，控制台把该 provider 标为「未连通」，流程照常推进。
- 材料若来自外部系统，门禁只校验**引用存在且格式合法**，不要求外部系统实时可访问。
- 模板未来可声明「外部校验」（如「PR 必须已合并」），当前不实现，仅在配置结构上预留。
