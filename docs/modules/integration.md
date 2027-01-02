# 模块：integration

> **M2 范围** · **已交付**。外部系统适配器：只做协议转换与引用校验，不写领域状态、不做双向同步。模块索引见 [README.md](README.md)。

## 边界

负责：

- **Provider 适配器**：`git` / `svn` / `outline` / `redmine`，实现 `Provider` 接口（`Kind` / `Validate` / `Snapshot`）。
- **通知投递**：`notify` 子包——SMTP 邮件与 Webhook，消费 outbox 事件异步发送。
- **出站安全**：域名白名单、禁止跟随任意重定向（防 SSRF）、凭据只从环境变量/密钥文件读取（不落库、不进日志）、Webhook 签名头。
- **降级**：集成不可用时控制台标「未连通」，流程照常推进（不变量 15）。

不负责：领域状态变更（domain/workflow/app）、材料内容存储（只存引用）、反向回写（Redmine 不回写状态，见 [integrations.md](../domain/integrations.md)）。

## 对外接口

Go 接口（被 app 层经依赖倒置调用）：

```go
type Provider interface {
    Kind() workitem.ArtifactProvider
    Validate(ctx context.Context, ref workitem.ArtifactRef) error
    Snapshot(ctx context.Context, ref workitem.ArtifactRef) (workitem.ArtifactMeta, error)
}
```

`Registry` 实现 `app.ArtifactGate`（`Validate` / `Snapshot`），由 `internal/server` 注入 `app.Service.Gate`。

- `Validate`：校验引用可达与格式（如 `pr` 必须是 http(s) 绝对 URL 且 provider 为 git/svn；`inline` 必须有内容无 URL）。**只校验引用存在与格式合法，不要求外部系统实时可访问**（[workflow.md](../domain/workflow.md)）。
- `Snapshot`：取标题/版本/状态快照，仅用于展示与审计，不回写。

通知：`notify.Dispatcher` 消费 `outbox_events` 表，按事件类型路由到 SMTP / Webhook。

## 核心流程

- **材料挂接时**：`attach_artifact` app 用例调对应 provider 的 `Validate`；失败返回 `INVALID_ARTIFACT_REF`（422）。可选调 `Snapshot` 存快照（不阻断挂接）。
- **状态流转时**：app 层写领域事件到 `outbox_events`（`node.passed` / `gate.pending` 等）；投递器后台异步发送，失败指数退避重试最多 5 次，超过标 `failed` 并控制台告警。**投递失败不阻断流程**。
- **安全**：出站请求前过域名白名单；Webhook 载荷加签名头；邮件默认只发内网 SMTP。

## 数据

- `outbox_events`（M0 `0001_platform_baseline.sql` 已建，M2 `0007_integration.sql` 增加 `next_attempt_at`）：`id` / `event_type` / `payload`（id、标题、链接、操作者，不携带正文）/ `status`（pending/sent/failed）/ `attempts` / `last_error` / `next_attempt_at` / 时间戳。
- `external_links`（`0007_integration.sql` 已建）：`subject_type` / `subject_id` / `provider` / `external_id` / `url`，唯一键 `(subject_type, subject_id, provider, external_id)`，用于 Redmine issue 回写、Outline 文档归属等稳定关联（见 model.md「ExternalLink」）；store 提供 `UpsertExternalLink` / `ListExternalLinks`。
- `provider_endpoints`（`0017_provider_endpoints.sql`）：全局 Provider 服务器列表——admin 维护的多套外部系统地址（`kind` / `label` / `base_url` / `note` / `enabled`，唯一键 `(kind, base_url)`）。这是全局 provider 配置的唯一形态：没有「默认 git / 默认 svn / 默认 outline / 默认 redmine」，任何选择 provider 的地方（迭代绑定、个人凭据）都从列表取下拉建议，也可手填任意地址；只存地址与展示名，不存任何凭据。
- `user_provider_credentials`（`0017_provider_endpoints.sql`）：成员个人凭据——按 `(user_id, provider, base_url)` 配置本人 Key（`auth_type` / `auth_username` / `secret_enc` AES-GCM 密文）。出站解析顺序：提交人个人凭据 → 迭代绑定凭据 → 服务端环境变量；API 永不回显，只报「已配置 / 未配置」。
- `smtp_configs`（`0011_add_smtp_config.sql`，单行 `config_key='default'`）：`enabled` / `host` / `port` / `username` / `password_enc`（AES-GCM 密文）/ `from_addr` / `updated_by` / `updated_at`。**唯一落库凭据**：SMTP 发件密码，加密存储（`platform.Seal`，密钥 `CHALKLINE_SECRET_KEY`，回退 `CHALKLINE_JWT_SECRET`），API 永不回显。
- 各 provider 的 `base_url` 与凭据：环境变量/密钥文件，**不入库**（快照适配器沿用环境变量构造值；迭代绑定的地址随迭代固化，凭据永不入库——SMTP 发件密码是唯一例外，见上）。

## 不变量（本模块保证）

- 集成投递失败不改变门禁判定与工作项状态（不变量 15）。
- 材料 `provider` 与 `kind` 必须匹配（不变量 14）——来源白名单随材料类型注册表（`artifact_kinds`）走，由 `internal/domain/workitem.KindCatalog` 统一校验；适配器只做可达性校验。
- 外部凭据不落库、不进日志（tech.md 约束 10）。唯一例外：SMTP 发件密码经管理台保存时 AES-GCM 加密落库，API 永不回显、日志禁止出现。
- Redmine 不反向回写状态（integrations.md 明确），状态唯一事实来源是 Chalkline。
- 出站请求防 SSRF（域名白名单 + 不跟任意重定向）。

## 验收标准

- [x] 各 provider 的 `Validate` 正确拒绝非法引用（格式/provider 不匹配，私网/回环地址拒绝）。
- [x] 通知投递器：事件入 outbox → 异步发送 → 成功标 sent；失败重试 5 次后 failed（单测覆盖 30s/60s/120s/240s 退避）。
- [x] 测试覆盖：适配器用 httptest 桩、SMTP 用内存桩、投递失败重试与降级场景。
- [ ] 投递失败时工作流状态不受影响（集成测试：断网后流程仍推进）——需真实 PG，沙箱未执行。
- [x] 凭据不出现在日志与数据库（审计验证：配置只经环境变量，未落库、未打印）。唯一例外 SMTP 发件密码为 AES-GCM 密文，明文与密钥均不落库、不进日志。
- [x] Webhook 签名头可被接收方校验；出站域名白名单生效。
- [x] `go test ./internal/integration/...` 全绿。

## 任务拆解（M2 排期）

1. [x] `internal/integration/provider.go`：定义 `Provider` 接口与注册表（按 kind 找 provider）。
2. [x] `internal/integration/notify/dispatcher.go`：outbox 投递器（后台 worker、指数退避、SMTP/Webhook 路由）。
3. [x] 适配器逐个实现：`git` / `svn` / `outline` / `redmine`（各含 Validate + Snapshot）。
4. [x] 安全：出站域名白名单、SSRF 防护（不跟随重定向 + 私网拦截）、Webhook 签名。
5. [x] app 层接入：`attach_artifact` 调 Validate/Snapshot；状态流转写 outbox（与 workflow app 协作）。
6. [x] 迁移：`external_links` 表（0007）。
7. [x] 测试：适配器 mock 测试、投递失败重试、降级场景。
8. [x] 文档：更新模块索引状态。

## 开放问题

- 各适配器的优先级：M2 先做 `outline` + `git`（门禁材料最常用），`redmine`/`svn` 按需？→ **已定**：M2 四个全部实现，Validate 均为本地校验（不出站），Snapshot 仅 outline/redmine 做，且白名单为空时零出站。
- 是否需要配置化的 provider 启停与 base_url 管理界面？→ **已定并交付，后被 M7 取代**：M3 曾交付按 kind 的启停与地址覆盖（`integration_provider_configs`）；M7 起全局 provider 配置只有「服务器列表」（`provider_endpoints`），按 kind 的默认配置与运行时覆盖整体移除（见下「M7 增量」）。
- `next_attempt_at` 与 `attempts` 的语义？→ **已定**：`attempts` 累计失败次数，`next_attempt_at` 控制下次可投递时间（指数退避），达到 5 次标 `failed`。

## M3 增量：Webhook 订阅管理与开放 API 策略

> 已交付。策略详见 [integrations.md](../domain/integrations.md)「Webhook 订阅管理」与「开放 API 策略」。

- **订阅 CRUD**（admin）：`GET/POST /api/v1/webhooks`、`PATCH/DELETE /api/v1/webhooks/{id}`；订阅行只存 `name` / `url` / `event_types`（空 = 全部）/ `status` 与最近投递结果，**不存任何凭据**——签名密钥沿用全局 `CHALKLINE_WEBHOOK_SECRET`。
- **投递路由**：`notify.Dispatcher` 每轮读取 active 订阅，按 `event_types` 过滤后投递，带 `X-Chalkline-Subscription-Id` 与 `X-Chalkline-Signature` 头；**尽力而为**——单个订阅失败记在订阅行（`last_error`），不触发事件重试、不阻断其他订阅。静态通道（环境变量）语义不变（失败重试）。
- **信任模型**：订阅 URL 由 admin 指定，属受信出站，不走材料白名单；投递不跟随重定向、10s 超时。
- **开放 API**：REST + PAT 即开放 API（拉），Webhook 订阅即推送（推）；不做匿名访问与独立 API Key。
- 代码：`internal/store/webhooks.go`、`internal/app/webhooks.go`、`internal/api/handlers_scale.go`、`notify/dispatcher.go`（`SubscriptionSource`）；迁移 `0008_scale.sql`。
- 测试：`notify/dispatcher_subs_test.go`（event_types 过滤、订阅失败不阻断事件、签名头）。

## M3 增量：Provider 配置可视化（已交付，M7 起移除）

> 曾交付按 kind 的启停与 `base_url` 覆盖（`integration_provider_configs` + `Registry.WithConfig` 运行时解析）。M7 起被「服务器列表」模型取代：表已随迁移 `0018_drop_provider_default_config.sql` 删除，REST `/integration/providers` 与 `/integration/provider-options` 下线，运行时覆盖机制一并移除（见「M7 增量」）。

## M4 增量：邮箱配置（已交付）

> SMTP 发件服务器管理台。策略详见 [integrations.md](../domain/integrations.md)「邮箱配置」。

- **表**：`smtp_configs`（迁移 `0011_add_smtp_config.sql`，单行 `config_key='default'`；`0012_smtp_tls.sql` / `0027_smtp_console_url.sql` / `0034_smtp_auth_method.sql` 增列）：`enabled` / `host` / `port` / `username` / `password_enc`（AES-GCM 密文）/ `from_addr` / `tls_mode`（'' = 沿用环境变量；`none` / `starttls` / `tls`）/ `tls_skip_verify`（NULL = 沿用环境变量）/ `auth_method`（'' = 沿用环境变量；`auto` / `plain` / `login` / `cram-md5`）/ `console_url`（'' = 沿用环境变量 `CHALKLINE_CONSOLE_URL`）/ `updated_by` / `updated_at`。**唯一落库凭据**：SMTP 发件密码，加密存储（`internal/platform/secret.go`，密钥 `CHALKLINE_SECRET_KEY`，未设置回退 `CHALKLINE_JWT_SECRET`），API 永不回显。
- **邮件深层链接**：`console_url` 是控制台对外地址（如 `https://chalkline.example.com`，须 http(s) 绝对地址、不含查询串/锚点/内嵌凭据，保存时去尾斜杠）。渲染时产品、工作项（任务 / 迭代）、节点都拼成可点击链接（任务 → `/tasks/:id`，迭代 → `/iterations/:id`，迭代节点 → `/iterations/:id/node/:nodeId`，产品 → `/products/:id`），正文底部另有主行动按钮（门禁类事件为「前往审批」），页脚给控制台入口；地址为空时全部退化为纯文本，不留死链。
- **TLS/STARTTLS**：`tls_mode` 三态——`none`（明文，默认）/ `starttls`（连接后 EHLO 协商升级，587 常用）/ `tls`（隐式 TLS，465 常用）；`tls_skip_verify` 跳过证书校验（仅内网自签场景，公网必须关闭）。环境变量默认值：`CHALKLINE_SMTP_TLS`（默认 `none`）与 `CHALKLINE_SMTP_TLS_SKIP_VERIFY`（默认 `false`）。
- **认证方式**：`auth_method` 四态——`auto`（默认，按服务器 EHLO 声明的 AUTH 机制选择：优先 `PLAIN`，其次 `LOGIN`、`CRAM-MD5`；未声明时回退 `PLAIN`）/ `plain` / `login`（RFC AUTH LOGIN，常见于只支持 LOGIN 的 163 / QQ / Exchange 等）/ `cram-md5`；环境变量默认值 `CHALKLINE_SMTP_AUTH_METHOD`（默认 `auto`）。认证失败的错误信息带出所用机制与服务器声明列表，便于在管理台切换认证方式。
- **REST（admin）**：`GET /api/v1/integration/smtp`、`PATCH /api/v1/integration/smtp`；字段留空 = 沿用环境变量默认值（`CHALKLINE_SMTP_*` / `CHALKLINE_CONSOLE_URL`），`password` 空串 = 清除库内密码，`tlsMode` / `authMethod` / `consoleUrl` 空串 = 清除库内设置（回退环境变量）；写事务 + 审计（`integration.smtp.update`，只记是否设置密码）。另有 `POST /api/v1/integration/smtp/test`：用当前生效配置向**当前登录账号的邮箱**发送一封测试邮件（审计 `integration.smtp.test`；当前账号未配置邮箱或失败返回可展示错误，发送失败为 `SMTP_SEND_FAILED` 502）。
- **运行时生效**：`notify.SMTP.Resolve`（server 组装层注入 `app.Service.EffectiveSMTP`）每轮投递前解析合并配置，保存即生效、无需重启；解密失败按「密码未配置」降级并告警。**收件人按事件解析为相关成员的邮箱**（`notify.SMTP.Recipients` ← `app.Service.NotifyRecipients`）：任务负责人、当前节点合格评审人、产品 owner、升级兜底 admin、迭代内任务负责人；`CHALKLINE_NOTIFY_EMAILS` 只作解析不出相关成员时的兜底（页面只读展示）。**正文按 HTML 模板渲染**（`notify.SMTP.Data` ← `app.Service.NotifyEmailData`，`notify/email.go` 模板集）：主题 `[产品名] 事件标签：迭代名 › 工作项编号 标题 · 节点名`（超长先截断标题并加 `…`，无动态数据回退 `[Chalkline] 事件标签`）；统一布局（品牌头中文为「Chalkline」+ 右侧小号「墨线」，英文语境只显示「Chalkline」；事件邮件语言取主要操作人的界面语言偏好，测试邮件取当前登录管理员偏好，英文语境下主题标签与正文文案同步英文）+ 按事件语义配色横幅 + 上下文面包屑 + 一句话结论 + 「需要我做什么」待办提示 + 关键信息表（含所属迭代行）+ 摘要块（任务描述/迭代目标与节点材料摘要，最多 3 行预览、超长以 `...` 省略）+ 本次新增材料清单；`artifact.added` 另列本次新增材料标题（事实表单条附文档全屏链接，多条顿号连接）+ **控制台深层链接**（面包屑、事实表与底部次级链接中的产品 / 迭代 / 任务 / 节点均可点，`console_url` 由生效配置注入 `EmailData.ConsoleURL`），动态信息发送前填入（显示名与业务编号为主，括号内是产品编号前缀或登录名，不展示内部 ID，`html/template` 转义），信体 `multipart/alternative`（HTML + 降级纯文本），主题 RFC 2047 编码；主体已删除或解析失败回退通用模板（不暴露内部 ID），不阻断投递。测试邮件与投递器共用同一 `notify.SMTP` 实例（同一拨号/TLS/认证路径；依赖倒置经 `Service.SMTPTestSend` 注入，app 不 import integration）。
- **事件与收件人**：`iteration.created` → 产品全体成员（owner / member / guest）；`node.ready` → 责任人；`node.passed` / `node.rejected` → 责任人 + 产品 owner；`gate.pending` / `gate.overdue` → 责任人 + 合格评审人；`gate.escalated` → 上述 + 产品 owner + admin；`task.assigned` → 被指派人；`task.cancel_requested` / `task.cancelled` → 责任人 + 产品 owner；`task.cancel_rejected` → 责任人；`iteration.closed` → 迭代创建人 + 产品 owner + 迭代内任务负责人；`artifact.added`（新增 / 补挂 / 拷贝文档）→ 责任人 + 当前节点合格评审人。自 0037 起所有工作项事件另加工作项相关成员（迭代成员 / 任务成员，含跟踪者）。**按用户过滤**：用户可在「个人属性」配置希望接收的邮件事件类型白名单（`user_preferences.email_event_types`，迁移 `0045`；`NULL` = 全部，默认），投递时按事件类型剔除关闭该类型的收件人；相关用户全部关闭时跳过发送且不回退 `CHALKLINE_NOTIFY_EMAILS`（仅 Webhook / 测试邮件 / SSE 不受影响）。
- **控制台**：`/smtp`「邮箱配置」（admin，位于 Webhook 订阅之前）；「发送测试邮件」按钮即时验证生效配置。
- 代码：`internal/store/smtp_config.go`、`internal/app/smtpconfig.go`、`internal/app/notify.go`（收件人与邮件动态信息按事件解析）、`internal/integration/notify/email.go`（HTML 模板集与渲染）、`internal/api/handlers_integration.go`、`internal/platform/secret.go`。
- 测试：`platform/secret_test.go`（加解密往返、密钥不符）、`platform/config_test.go`（`CHALKLINE_CONSOLE_URL` 归一化与非法值报错）、`app/smtpconfig_test.go`（视图合并、入参校验、TLS 字段、控制台地址合并与校验、测试发送前置校验）、`app/notify_test.go`（事件 → 相关用户画像、载荷字段解析）、`notify/email_test.go`（模板渲染：动态信息填入、显示名 + 产品编号/登录名括号、不展示内部 ID、摘要三行预览、转义、降级纯文本、通用模板回退、控制台深层链接与未配置时无链接）、`notify/smtp_resolve_test.go`（Resolve 生效/未启用跳过、控制台地址进入正文链接、测试邮件完整投递）、`notify/smtp_recipients_test.go`（解析收件人 / 兜底 / 无收件人跳过 / 解析失败）、`notify/smtp_tls_test.go`（STARTTLS / 隐式 TLS 自签桩投递、不跳过校验时自签证书被拒）。

## M5 增量：迭代级 Provider 绑定与分发（已交付）

> 策略详见 [integrations.md](../domain/integrations.md)「迭代 Provider」。核心变化：**Provider 不是全局配置，而是每个迭代一套**。

- **领域模型**：`internal/domain/workitem/provider_binding.go`
  - `ProviderCategory`：`artifact`（成果物，必选且唯一）/ `process`（流程记录，至多一个）/ `code`（代码库，可多个）。
  - `ProviderBinding{Category, Provider, BaseURL, Target, DirTemplate, Branch}`：连接信息随迭代固化；`ValidateBindings` 校验整套绑定；`CheckArtifactProvider` 校验材料来源（不变量 22）。
  - `LinkURL()` 生成控制台可点击地址；`DirPath()` 展开目录模板（默认 `chalkline/{iteration}/{node}`，文件名 `<kind>.md`）。
- **表**（迁移 `0013_iteration_providers.sql` + `0014_iteration_provider_auth.sql`）
  - `iteration_providers`：`iteration_id` / `category` / `provider` / `base_url` / `target` / `dir_template` / `branch` / `auth_type`（'' / token / basic）/ `auth_username` / `auth_secret_enc`；唯一键 `(iteration_id, category, provider, target)`。
  - `auth_secret_enc` 是 AES-GCM 密文（`platform.Seal`，密钥 `CHALKLINE_SECRET_KEY` 回退 `CHALKLINE_JWT_SECRET`），API 永不回显；未配置时回退服务端环境变量。
  - `integration_syncs`：分发回执（`category` / `provider` / `subject_type` / `subject_id` / `action` / `status` / `external_id` / `url` / `summary` / `error` / `attempts`）；唯一键 `(iteration_id, category, provider, subject_type, subject_id, action)` 提供幂等：已成功的不重复推送。
- **REST**
  - `POST /api/v1/products/{pid}/iterations` 新增 `providers`（成果物必选）。
  - `GET /api/v1/iterations/{id}/providers`（成员）/ `PUT /api/v1/iterations/{id}/providers`（产品成员持 pm、owner、admin）：返回 `items` + `locked` / `editable` / `lockedReason`；结构修改在冻结后返回 `409 PROVIDERS_LOCKED`。
  - `PUT /api/v1/iterations/{id}/providers/{providerId}/credential`（产品成员持 pm、owner、admin）：**只更新认证方式与凭据，不受冻结限制**；`authSecret` 留空表示保持库内已有密文；审计 `iteration.providers.credential` 只记录方式与「是否更换」，绝不写密钥。
  - `GET /api/v1/iterations/{id}` 的 `providers` 字段随详情返回，迭代详情页据此展示连接配置（节点详情页不重复展示 Provider 配置块）。
- **MCP**：`chalkline_create_iteration` 接收 `providers`；新增 `chalkline_get_iteration_providers` / `chalkline_set_iteration_providers` / `chalkline_set_iteration_provider_credential`（轮换 Key，不受冻结限制）。材料提交时来源必须与绑定一致，否则 `422 INVALID_ARTIFACT_REF`。
- **分发**（`internal/integration/dispatch.go`，app 经 `ArtifactDistributor` / `ProcessRecorder` 依赖倒置调用）
  - 成果物：`outline` 建文档（集合 + 标题）；`git` 走 GitLab 兼容 `repository/commits`（文件已存在自动改用 `update`）；`svn` 走 WebDAV（`MKCOL` 建目录 + `PUT` 写文件）。
  - 流程：`redmine` 为阶段/任务建票（`POST /projects/{id}/issues.json`），节点动作追加回复（`PUT /issues/{id}.json`）；票 ID 存 `external_links`，回复幂等键为 `comment:<节点>:<状态版本>`。
  - 事务提交后执行（server 注入 `Async: go fn()`），失败只写 `integration_syncs.error`，不改变节点状态（不变量 15）。
  - 外部 provider 的成果物只落摘要：inline 正文经分发写入外部后即从平台清除，并回填 `url` / `external_id`；已带外部 URL 的引用不再外推。
- **凭据**：出站解析顺序为 **提交人个人凭据 → 迭代级 `authType`（token / basic）+ `authSecret`（AES-GCM 密文）→ `CHALKLINE_OUTLINE_TOKEN` / `CHALKLINE_REDMINE_TOKEN` / `CHALKLINE_GIT_TOKEN` / `CHALKLINE_SVN_TOKEN`**。出站仍过 `CHALKLINE_OUTBOUND_ALLOWLIST`。
- **控制台**：Provider 卡片位于迭代详情页**最下方**（初始化配置，不需要日常关注）；结构配置在冻结后只读，但「更新凭据」按钮任何时候可用；节点详情页不展示 Provider 配置块——文档元数据处直接给出 Outline 文档链接，任务详情顶部展示流程记录票（Redmine 票号 + 直达链接，随 `GET /api/v1/tasks/{id}` 的 `ticket` 返回）；材料提交表单提示本迭代绑定。绑定视图为每条外部绑定标注查看人的 `personalSecretConfigured`，未配置个人 Key 时提示「将以公共凭据出站」并引导到「我的凭据」页。
- **测试**：`domain/workitem/provider_binding_test.go`（整套绑定校验、材料来源判定、链接与目录模板）、`integration/dispatch_test.go`（Outline 建文档、Git 已存在转 update、SVN MKCOL+PUT、Redmine 建票与回复、白名单拒绝出站）、`app/provider_endpoint_test.go`（目录入参校验、视图组装、个人凭据视图不泄露 Secret）。

## M6 增量：连接目录与个人凭据（已交付）

> 策略详见 [integrations.md](../domain/integrations.md)「连接目录」与「个人凭据」。

- **连接目录**（`provider_endpoints`，迁移 `0017_provider_endpoints.sql`）：admin 增删改查多套外部系统地址（多个 git / svn / redmine / outline）；REST `GET/POST /api/v1/integration/endpoints`、`PATCH/DELETE /api/v1/integration/endpoints/{id}`（写操作 admin）；成员读已启用项作迭代绑定弹窗的下拉建议，也可自行填写额外地址。审计 `integration.endpoint.create/update/delete`。
- **个人凭据**（`user_provider_credentials`，同迁移）：成员经 `GET/PUT /api/v1/me/credentials`、`DELETE /api/v1/me/credentials/{provider}?baseUrl=…` 自助维护本人 Key；Secret AES-GCM 加密落库（`platform.Seal`），API 永不回显；审计 `user.credential.set/delete` 只记方式与「是否更换」。
- **出站优先级**：`app.withSubmitterAuth` 在成果物分发与流程记录前解析提交人个人凭据，未配置回退迭代绑定凭据（再回退环境变量）；解密失败按「未配置」降级并告警，不阻断流程（不变量 15）。
- **控制台**：管理台「Provider 管理」页（`/integrations`，系统与集成分组）即全局 Provider 列表（增删改查 + 启停 + 标题栏类型筛选按钮条）；新增全员可见「我的凭据」页（`/credentials`）；迭代绑定弹窗的 baseURL 建议来自服务器列表（带展示名）；迭代详情页在查看人缺个人 Key 时给出告警。
- **入口分层与权限标记**：`IterationProvidersView` 新增 `canManageCredential` / `canManageBinding`——前者决定是否显示「更新公共凭据」（产品成员 + `pm` 或 admin），后者决定是否显示「配置」（还要求未冻结）；普通成员只看到只读绑定 + 「我的凭据」引导，避免点到 403。迭代级按钮改名为「更新公共凭据」，弹窗内说明「公共 Key 与个人 Key 的区别」；材料提交 / 补挂表单顶部新增「本次将以谁的 Key 出站」提示条（缺个人 Key 为 warning 并带跳转）。
- 代码：`internal/store/provider_endpoint.go`、`internal/store/user_provider_credential.go`、`internal/app/provider_endpoint.go`、`internal/app/user_credential.go`、`internal/app/distribute.go`（`withSubmitterAuth`）、`internal/api/handlers_provider_endpoint.go`；前端 `web/src/features/integrations/Providers.tsx`、`web/src/features/credentials/My.tsx`、`web/src/features/iterations/Providers.tsx`。

## M7 增量：全局 Provider 服务器列表（已交付）

> 取消「默认 provider」概念：全局 provider 配置只有一张服务器列表（`provider_endpoints`），每条记录一个服务器的类型、名称与地址。

- **移除**：`integration_provider_configs` 表（迁移 `0018_drop_provider_default_config.sql`）、REST `GET/PATCH /integration/providers` 与 `GET /integration/provider-options`、`integration.Registry` 的运行时配置解析（`WithConfig` / `ProviderConfig` / `WithBaseURL` 副本）。快照适配器沿用环境变量构造值；`CHALKLINE_*_TOKEN` 仍作为公共凭据回退（界面只提示「是否已配置」，经 `app.Options.EnvSecretConfigured` 注入）。
- **类型注册表**：`app.providerKindLabels` 静态声明 git / svn / outline / redmine 的展示名与合法类型（目录与个人凭据校验共用），不再依赖环境变量组装。
- **控制台**：`/integrations`（admin）即服务器列表——列表上方是类型按钮条（「所有」+ 各类型，带数量），一键筛选；任何选择 provider 的地方（迭代绑定、我的凭据）都从列表取下拉建议，也可手填任意地址。
- **个人凭据**：`PUT /api/v1/me/credentials` 的 `baseUrl` 必填——凭据按 (provider, 服务器地址) 生效，没有「默认地址」；历史空地址行仍可列出与删除。
- 代码：`internal/app/integration.go`（仅余 `normalizeBaseURL`）、`internal/app/provider_endpoint.go`、`internal/app/user_credential.go`、`internal/app/iteration_provider.go`、`internal/integration/provider.go`、`internal/server/server.go`；前端 `web/src/features/integrations/Providers.tsx`、`web/src/features/iterations/Providers.tsx`、`web/src/features/credentials/My.tsx`。

## 增量：大语言模型配置（BYOK）

> 策略详见 [integrations.md](../domain/integrations.md)「大语言模型配置」。**只做配置存储与生效解析，不接入任何模型调用**；供将来的自动化能力取用。

- **表**：`llm_configs`（迁移 `0025_llm_config.sql`，单行 `config_key='default'`；`0026_llm_headers.sql` 增 `headers_json`，`0035_llm_tls_skip_verify.sql` 增 `tls_skip_verify`）：`enabled` / `provider` / `base_url` / `model` / `api_key_enc`（AES-GCM 密文）/ `headers_json`（自定义请求头 JSON 对象文本，非机密值）/ `tls_skip_verify`（可空，NULL = 沿用环境变量）/ `temperature` / `max_tokens` / `timeout_seconds` / `updated_by` / `updated_at`。未写入行 = 未配置。
- **合并语义**：字段留空 = 沿用环境变量（`CHALKLINE_LLM_ENABLED` / `_PROVIDER` / `_BASE_URL` / `_API_KEY` / `_HEADERS` / `_MODEL` / `_TEMPERATURE` / `_MAX_TOKENS` / `_TIMEOUT` / `_TLS_SKIP_VERIFY`）；`apiKey` 空串 = 清除库内 Key；`headersJson` 空串 = 回退环境变量、`'{}'` = 显式清空。自定义头按非机密值处理（明文可回显），禁止覆盖鉴权头、禁止换行与疑似凭据值，审计只记头名称。`tlsSkipVerify` 仅内网自签场景开启，公网必须关闭。
- **REST（admin）**：`GET/PATCH /api/v1/integration/llm`、`POST /api/v1/integration/llm/test`（用当前生效配置做 `max_tokens=1` 的极短调用；失败 `LLM_TEST_FAILED` 502）。写事务 + 审计 `integration.llm.update` / `integration.llm.test`（只记接入要素与「是否设置 Key」）。
- **运行时可取**：`app.Service.EffectiveLLM` 返回 `LLMRuntime`（含 `Ready()` 与 `Timeout()` 辅助），解密失败按「Key 未配置」降级并告警。
- **出站**：`internal/integration/llm` 的 OpenAI 兼容客户端（`Ping` / `Chat`），不跟随重定向、超时由配置控制、Key 只经请求头出站；属受信出站（与 Webhook 订阅一致），不走材料快照出站白名单。
- **控制台**：`/llm`「大模型配置」（admin，位于 LDAP 认证之后）——展示接入要素、Key 只显示「已配置 / 未配置」、「测试连接」按钮即时验证。
- 代码：`internal/store/llm_config.go`、`internal/app/llmconfig.go`、`internal/integration/llm/llm.go`、`internal/api/handlers_llm.go`；前端 `web/src/features/llm/Config.tsx`。
- 测试：`app/llmconfig_test.go`（视图合并、入参校验、`Ready`/`Timeout`、自定义头严格校验与头名排序）、`app/llmgen_test.go`（提示词拼装、模型输出清洗、截断、`LLM_NOT_CONFIGURED` / `LLM_CALL_FAILED` 语义）、`integration/llm/llm_test.go`（路径拼接、Bearer 头、自定义头出站与保留头防覆盖、无 Key 省略鉴权、错误体抽取、超时、Ping 的 max_tokens）。

- **已接入的辅助能力**（`internal/app/llmgen.go`）：
  - **材料摘要**：`POST /api/v1/{tasks|iterations}/{id}/ai/summary`，返回纯文本摘要（≤300 字，与手写同上限）；MCP 用 `chalkline_submit_step` 的 `generateSummary=true` 批量代劳。提交路径下模型不可用**降级为无摘要**，不阻断提交。
  - **AI 预评审**：`POST /api/v1/{tasks|iterations}/{id}/ai/pre-review` 与 MCP 工具 `chalkline_generate_pre_review`；生成报告后走 `AttachArtifact` 挂为 `pre_review` + `inline` 材料（复用绑定校验、快照、审计与「替换即重置审批」）。
  - 两者在模型未启用或要素不齐时统一返回 `503 LLM_NOT_CONFIGURED`（消息引导管理员配置）。生成能力经 `app.Options.LLMGenerate` 依赖倒置注入（`server` 用 `integration/llm.Chat` 实现）。
