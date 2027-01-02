# AGENT.md

> AI 编码代理与新成员的开发入口。本文件只做路由与红线，细则以 docs/ 为准；两者冲突时，修本文件。README 面向使用者，本文件面向改造者。

## 项目是什么

Chalkline（墨线）：面向 5–50 人研发团队的规格驱动开发（SDD）协作平台。产品 → 模块 → 迭代 → 任务纳入可定制工作流，服务端门禁保证「规格先行、评审留痕、按步推进」，编码 Agent 通过 MCP over HTTP 接入同一份事实。

一句话定位：**给 AI 开发装上流程和门禁，让人只负责裁决。**

架构：Go 单体（`chalklined`）同时提供 MCP 与 REST + React SPA + PostgreSQL，nginx 终止 TLS。代码、文档、通知等成果物全部外置（Git / Outline / Redmine / SMTP），平台只存引用与事件，**单向连接，不做双向同步**。

## 当前状态

**M0–M7 与追加能力已交付**：

- M0：领域模型四包 `internal/domain/{identity,product,planning,workitem}`（model.md 不变量的纯函数校验）；工作流引擎 `internal/workflow`（DAG 校验、5 内置模板、状态机、门禁会签、AND 汇合、驳回重提、next_action 投影）；store 基座（pgx + goose 嵌入迁移）；部署栈 `deploy/`（compose 四服务、nginx TLS、首启自签证书）
- M1 鉴权 `internal/auth`：argon2id 密码、HS256 JWT、PAT（只存 hash）、REST/MCP 双入口互斥中间件；首启 admin 引导（`CHALKLINE_ADMIN_*`）；控制台会话持久化（HttpOnly + Secure + SameSite=Lax Cookie + `POST /auth/refresh` 滑动续期，`CHALKLINE_SESSION_TTL` 默认 30 天）
- M1 业务层：migrations 0003–0006（users/PAT、产品/成员/模块/文档、迭代/任务/计数器、实例/节点状态/审批/材料）；`internal/app` 用例编排（登录、成员管理、产品隔离与不变量 16/17、编号原子分配与不变量 2/3/5、两层工作流实例化、材料替换重置审批、迭代状态投影、权限矩阵、审计与 outbox）
- M1 入口：`internal/api` 全套 REST（登录/成员/产品/迭代/任务/模板/节点操作/待我审批）；`internal/mcp` streamable HTTP（stateless）+ 34 个 `chalkline_*` 工具（读 14 + 写 20，错误统一包络）；组装引导移至 `internal/server`
- 追加 身份与 LDAP：迁移 0016 `ldap_configs` 与 `users.auth_source`（`local` / `ldap` / `both`）；`internal/app/ldapconfig.go` + `GET/PATCH /api/v1/auth/ldap`、`POST /api/v1/auth/ldap/test`（`admin`，绑定密码 AES-GCM 落库）；LDAP 不可用按「用户名或密码错误」401 处理；头像下拉「个人属性 / 修改密码」（`PATCH /auth/me`、`POST /auth/me/password`）；用户名允许英文句号
- M2 集成 `internal/integration`：`Provider` 接口与注册表（git/svn/outline/redmine，Validate 只做引用格式与私网拦截，Snapshot 尽力取标题且失败降级）；安全出站 `safeClient`（域名白名单、不跟随重定向、私网拦截，白名单空即零出站）；`notify` 投递器（outbox 轮询、SMTP/Webhook、指数退避最多 5 次、投递失败不阻断流程）、`external_links` 迁移（0007）
- M2 控制台 `web/`：React 19 + TS + Vite + Ant Design 5 + TanStack Query + Recharts SPA（登录、产品列表/详情、迭代看板与燃尽/分布/负载图、任务详情与多级任务树、材料提交、待审批队列）；构建产物由 `deploy/web.Dockerfile` 内的 nginx 托管并做 SPA 路由回退；实例视图补 material/approval 投影供控制台展示
- M3 规模化：迁移 0008（`webhook_subscriptions` / `gate_reminders` / 审计索引）；多产品管理（`internal/app/scale.go`：列表搜索/分页/归档守卫/`/overview` 概览）；模板导入导出（`/workflows/{id}/export`、`/workflows/import`，冲突自动换 id/升版本，YAML 往返有测试守卫）；审计检索（`internal/app/audit.go`：admin 全局 `/audit-logs` + 产品内 `/products/{id}/audit-logs`）；评审 SLA（`internal/app/sla.go` 监控器：`gate.overdue`/`gate.escalated`，只写水位与事件不改状态；pending reviews 带 `awaitingSince`/`overdue`）；材料快照固化（`artifacts.snapshot`：外部 title/version + inline sha256，随实例视图透传）；SSE 实时推送（`internal/events` hub + outbox tailer + `GET /api/v1/events`，按成员关系过滤，nginx 关缓冲）；Webhook 订阅管理（`internal/app/webhooks.go` + 投递器 `SubscriptionSource` 路由，签名密钥沿用全局 env 不落库）；控制台新增审计页、订阅页、产品搜索分页与归档入口、SSE 缓存失效
- M3 迭代直达：个人「当前迭代」偏好（迁移 0010 `user_current_iterations`、`internal/app/current.go`、`GET/PUT/DELETE /api/v1/current-iteration`）；控制台首页改为当前迭代看板（当前左侧菜单结构见 `docs/modules/console.md`「导航结构」）
- M4 邮箱配置：SMTP 发件服务器管理台（迁移 0011 `smtp_configs` 单行配置；`internal/app/smtpconfig.go` + `GET/PATCH /api/v1/integration/smtp`，admin）；密码 AES-GCM 加密落库（`internal/platform/secret.go`，密钥 `CHALKLINE_SECRET_KEY`，回退 `CHALKLINE_JWT_SECRET`；红线 8 唯一例外，API 永不回显）；投递器经 `notify.SMTP.Resolve` 每轮解析生效配置（保存即生效，无需重启）；**收件人按事件解析为相关成员**（`internal/app/notify.go`：任务负责人、节点合格评审人、产品 owner、升级 admin、迭代内任务负责人，地址取自 `users.email`；`CHALKLINE_NOTIFY_EMAILS` 仅兜底）；「发送测试邮件」发给当前登录账号的邮箱；控制台新增「邮箱配置」页（Webhook 订阅之前）；**邮件关键对象为控制台深层链接**（迁移 0027 `smtp_configs.console_url`，环境变量 `CHALKLINE_CONSOLE_URL` 兜底：产品/任务/迭代/节点 + 底部主按钮，未配置时退化纯文本）；**SMTP 认证方式**（迁移 0034 `smtp_configs.auth_method`，环境变量 `CHALKLINE_SMTP_AUTH_METHOD`）：`auto`（按 EHLO 声明择优）/ `plain` / `login` / `cram-md5`；控制台系统配置合并为邮箱 / LDAP / 大模型 / Webhook 题签页
- 追加 展示偏好：迭代阶段泳道与任务看板支持「卡片 / 纵向列表」两种展示形式（迁移 0028 `user_preferences`、`internal/app/preferences.go`、`GET/PATCH /api/v1/preferences`）；任务列表按工作流当前节点分组，偏好按用户独立保存、跨设备生效；默认阶段 `card`（放行卡片）、任务 `list`（迁移 0029 调整默认值）；任务详情页「流程节点」「子任务」另有两项偏好（迁移 0032 `task_node_view` / `task_subtask_view`，默认 `card` / `list`）；左侧「产品」菜单改为两级可展开（产品 → 迭代，各最多 5 项 + 「更多...」），最近查看的产品 / 迭代存 `user_preferences`（迁移 0042 `recent_product_ids` / `recent_iteration_ids`）并按最后查看时间倒序，`web/src/components/ProductNav.tsx`
- 追加 材料类型注册表：迁移 0030 给 `artifacts` 增加 `entry_no`（单份类型仍唯一，台账型如 `meeting_minutes` 追加多份且不作废审批）；迁移 0031 `artifact_kinds` 内置 seed + 自定义类型（允许来源 / 单份或台账 / 归档）；`internal/app/artifactkind.go` 提供 CRUD 与严格删除守卫（内置、被模板或存量材料引用 → 409），REST `/api/v1/artifact-kinds`；控制台「流程配置 → 材料类型」题签，提交表单类型下拉改为动态加载；迁移 0036 追加台账型 `intermediate_doc`（中间文档），迁移 0038 追加单份型 `requirement_clarification`（需求澄清）

- M5 迭代级 Provider 绑定与分发：迁移 0013 `iteration_providers`（`category` / `provider` / `base_url` / `target` / `dir_template` / `branch`）、0014 `auth_type` / `auth_username` / `auth_secret_enc`（AES-GCM 落库、API 永不回显）；`internal/domain/workitem/provider_binding.go`（成果物 `artifact` 必选且唯一、流程记录 `process` 至多一个、代码库 `code` 可多个；`ValidateBindings` / `CheckArtifactProvider` 不变量 22）；`internal/app/iteration_provider.go`；REST `GET/PUT /api/v1/iterations/{id}/providers` 与 `PUT .../providers/{providerId}/credential`；首次提交成果物后结构冻结（`409 PROVIDERS_LOCKED`），凭据轮换不受冻结限制；`integration_syncs` 记分发回执（幂等）
- M6 连接目录与个人凭据：迁移 0017 `provider_endpoints` / `user_provider_credentials`；`internal/app/provider_endpoint.go`、`user_credential.go`、`distribute.go`（`withSubmitterAuth`）；REST `/api/v1/integration/endpoints`（admin 管理，成员读已启用项作下拉建议）、`/api/v1/me/credentials`（成员自助维护本人 Key）；出站优先级 提交人个人凭据 → 迭代绑定的公共凭据 → 环境变量；控制台 `/integrations`（Provider 地址）与 `/credentials`（我的凭据）
- M7 全局 Provider 服务器列表与模块信息：迁移 0018 移除 `integration_provider_configs` 与 `/integration/providers`、`/integration/provider-options`（服务器列表成为唯一全局配置，含启停与类型筛选）；迁移 0019 给 `modules` 增 `description` / `tech_stack` / `owner_id` / `developers` / `testers`，模块基本信息可增删改查（`internal/app/catalog.go`），MCP 新增 `chalkline_create_module` / `chalkline_update_module`
- 追加 任务草稿与中止流程：迁移 0015 `products.task_workflow_defaults`（按任务类型的默认任务流模板）；0023 `tasks.is_draft` / `task_cancel_requests` / `workflow_instances.cancelled_at`；`internal/app/tasklifecycle.go`——`draft=true` 任意非终态阶段可建（不占编号、不实例化，转正整棵草稿树取号，当前节点须 `allows_task_kinds` 允许子树内全部类型；`bug` 只能一级）；正式任务不可删，终止走「中止请求 → 审批 → 引擎 `Cancel`」；MCP `chalkline_promote_task` / `chalkline_request_task_cancel` / `chalkline_review_task_cancel`
- 追加 材料版本、草稿与历史轮次：迁移 0020 `artifact_versions`（评审封存的轮次文档）、0021 `artifact_external_path`、0022 `artifact_drafts`（按人私有的材料草稿，不参与门禁）、0033 `artifact_rounds`（`submission_id` / `round_no` 按评审封存归档，`approval_history` 保存评审封存 / 换版作废的审批）；单份文档从第 1 轮起、轮内改写覆盖同类型文档（不同类型互不覆盖），评审驳回时本轮单份文档与评审记录一并封存为历史轮次，后续提交进入新一轮（评审通过时本轮文档保留在当前成果物列表）；台账型文档不参与轮次（`round_no=0`），单独台账列表展示且可随时修改；控制台按「第 N 轮」依次回看；文档查看支持独立全屏页 `/documents/:scope/:workItemId/:artifactId`
- 追加 材料摘要与 AI 预评审：迁移 0024 `summary`、0025 `llm_configs`（BYOK）、0026 `headers_json`（自定义请求头，非机密）；`internal/integration/llm/llm.go`（OpenAI 兼容客户端）、`internal/app/llmconfig.go`、`internal/app/llmgen.go`、`internal/api/handlers_llm.go` / `handlers_ai.go`；REST `/api/v1/integration/llm`（含 `/test`）、`POST /api/v1/{tasks|iterations}/{id}/ai/summary|pre-review`；MCP `submit_step` 的 `generateSummary=true` 与 `chalkline_generate_pre_review`；`pre_review` 是挂在节点上的材料不是审批（不改变节点状态）；模型未配置返回 `503 LLM_NOT_CONFIGURED`，摘要路径降级为无摘要、不阻断提交
- 追加 迭代编辑与流程配置权限：`PATCH /api/v1/iterations/{id}` + `chalkline_update_iteration`（名称 / 目标 / 计划日期可改；编号、所属产品与生命周期模板不可改）；工作流模板增改与材料类型维护收敛到 `pm` / `admin`（删除仅 `admin`，`WORKFLOW_IN_USE` 与材料类型删除守卫）；控制台窄屏适配（侧栏抽屉化、表格横向滚动）与任务/迭代详情版式对齐
- 追加 文档独立编辑窗口（Issue #40）：Markdown 文档正文编辑统一进入独立窗口 `/editor/...`（新标签页、无控制台布局、Milkdown 核心 + CommonMark/GFM 所见即所得、存储仍为 Markdown、源码模式切换（CodeMirror 6 懒加载，Markdown 高亮 + C/C++、JS/TS、JSON、Python、Go、Bash/Shell fenced code 高亮）、Ctrl/Cmd+S、未保存离开提示）；已有 inline 成果物保存即 `PUT .../artifacts/{artifactId}`；新建 inline 材料正文改为本人草稿编辑（`/editor/artifact-draft/...`，保存草稿并回填来源表单，提交节点仍在原表单）；已有任务描述保存即 `PATCH /tasks/{id}` 的 `description`（编辑任务弹窗拆出描述，详情页与弹窗提供「编辑描述」入口）；新建任务 / 拆解子任务描述走本地编辑会话（localStorage + `/editor/local/:sessionId`，保存后回填表单，实体创建时落库）；跨窗口刷新用同源 `BroadcastChannel`（`chalkline-document-editor`），不依赖 SSE 事件
- 追加 控制台多语言（Issue #35）：界面支持简体中文 / English，语言是用户属性，存入 `user_preferences.locale`（迁移 `0044 user_locale`，`GET/PATCH /api/v1/preferences` 透出，按人独立、跨设备生效、用户之间互不影响）；切换入口只在「个人属性」页，初始按浏览器语言 → 默认中文兜底，登录后以账号偏好为准并记住本机，换账号登录后由新账号偏好覆盖；`react-i18next` + `i18next` 按命名空间分文件管理词条（`web/src/i18n/locales/<locale>/<namespace>.json`），antd `ConfigProvider` 语言包、dayjs、`<html lang>` 与页面标题随语言联动；缺词条回退中文、开发环境校验中英 key 对齐与缺失告警；服务端枚举保持稳定 code，前端按 code 映射文案，错误在非中文界面优先按 code 取本地化词条再回退服务端 message（方案与词条约定见 [docs/tech.md](docs/tech.md)「国际化（i18n）」）
- 追加 个人时区（Issue #45）：「个人属性」页可选择本人 IANA 时区，存 `user_preferences.timezone`（迁移 `0046`，空串 = 跟随系统默认 `TZ`，容器默认 `Asia/Shanghai`；`GET/PATCH /api/v1/preferences` 的 `timezone`，`time.LoadLocation` 校验、非法 422，嵌入 `time/tzdata` 兜底）；按用户独立保存、跨设备生效（管理台「用户管理」新建/编辑成员也可设置初始/调整语言与时区），服务端存储与接口时间仍为 UTC；控制台绝对时间随当前用户时区渲染，事件邮件页脚时间单收件人按收件人时区、多人按主要操作人时区渲染并附 `(UTC±HH:MM)` 标注（未设置 / 无操作人回退默认时区），测试邮件按当前登录管理员时区渲染
- 追加 邮件通知偏好与材料事件（Issue #46）：节点新增 / 补挂 / 拷贝文档写 `artifact.added` 事件并发邮件（提交节点携带材料、补挂材料、拷贝文档；`notifyEvents` 新增「材料已添加」，模板 `evt_artifact_added`）；用户可在「个人属性」按分组勾选希望接收的邮件事件类型，存 `user_preferences.email_event_types`（迁移 `0045`，`NULL` = 接收全部，默认；`GET/PATCH /api/v1/preferences` 的 `emailEventTypes`，未知类型 422）；投递时按事件类型过滤收件人（`store.EmailsOfUsersForEvent`），相关用户全部关闭该类型时跳过发送且不回退 `CHALKLINE_NOTIFY_EMAILS`（仅影响事件邮件）

**尚未开始**：Agent Skill 落盘校验、多实例部署与水平扩展评估。模块划分见 [docs/modules/README.md](docs/modules/README.md)，里程碑见 README「路线图」。

## 按任务读文档

| 你要做的事 | 先读 |
| --- | --- |
| 写任何业务规则 / 校验 | [docs/domain/model.md](docs/domain/model.md)——不变量清单是硬边界 |
| 工作流判定、门禁语义、模板格式 | [docs/domain/workflow.md](docs/domain/workflow.md) |
| 加 / 改 MCP 工具 | [docs/domain/mcp.md](docs/domain/mcp.md)——工具名与错误码发布后不可改名 |
| 外部系统接入（Git / Outline / Redmine / SMTP / Webhook / 大模型 BYOK / Provider 地址与凭据） | [docs/domain/integrations.md](docs/domain/integrations.md) |
| 不知道文件放哪 | [docs/structure.md](docs/structure.md)「放置规则」 |
| 想换技术栈 / 加依赖 | [docs/tech.md](docs/tech.md)——先看「硬性约束」，大概率答案是「不许」 |
| 不确定需求是否在范围内 | [docs/product.md](docs/product.md)「非目标」 |
| 改控制台界面 / 页面文案 | 本文件「控制台界面与文案」+ [docs/modules/console.md](docs/modules/console.md) |
| Agent Skill 话术与验收 | [docs/domain/skill.md](docs/domain/skill.md) |

## 红线

违反任何一条即为错误，评审会直接打回：

1. **状态只能经工作流引擎修改**——handler / MCP 工具 / 定时任务都不得直接 UPDATE 工作项状态。
2. **门禁判定只在服务端**——客户端与 Agent 传来的一切「已通过」一律忽略，只认数据库中的审批与材料记录。
3. **MCP 与 API 只做协议转换**——参数校验在领域层，业务规则不得写在工具或 handler 里。
4. **依赖方向固定**：`api/mcp → app → domain / workflow`；`app → store / integration`（经接口）。`domain` 与 `workflow` 不 import `database/sql`、`net/http`、store、api、mcp。
5. **所有写操作在事务内**，携带 `actor_id` 并写审计日志。
6. **不引入新的 Web 框架、ORM、消息队列**；选型以 docs/tech.md 为准，不得擅自替换。
7. **错误码语义固定**：403 权限不足 / 404 不存在或不可见 / 409 状态或门禁冲突 / 422 参数非法；非成员访问产品返回 404 而非 403，不暴露产品是否存在。
8. **外部系统只经 `internal/integration/` 访问**；凭据不落库、不进日志。例外（均以 AES-GCM 加密落库 `platform.Seal`，密钥 `CHALKLINE_SECRET_KEY`，未设置回退 `CHALKLINE_JWT_SECRET`，API 永不回显、日志禁止出现）：SMTP 发件密码、LDAP 绑定密码、迭代级与个人 provider 凭据、大模型 API Key（BYOK）。

## 控制台界面与文案

界面面向使用者而非实现者：**只呈现用户需要知道的事实、状态与必要约束，不展示实现细节**。

- **禁止实现性说明**：界面（标题、表单 helper、空态、弹窗、Tooltip、灰色小字等）不得出现数据库字段、接口、内部流程或代码概念，例如 `round_no`、`allows_task_kinds`、`pre_review`、`entry_no`、`实例化任务流`、`服务端环境变量`、文档路径等。用业务语言改写或直接删除。
- **括号说明与灰色小字要克制**：不写解释原理、复述功能或推导过程的文字；需要告知的限定直接融入标题/字段/确认框。必要的权限说明、不可修改 / 不可删除 / 不可回退、覆盖且不保留旧版、封存轮次、有门禁进入待评审、必填与格式要求、加密不回显等客户告知必须保留；管理员系统配置页的操作提示与环境变量默认值可保留。
- **标题简洁**：卡片/区块标题不附带括号补充说明（如 `任务列表`、`任务看板`、`阶段列表`、`阶段泳道`、`流程节点`、`台账列表`、`历史轮次`、`节点成果物`、`评审意见`）；数量、状态、版本号等必要信息可用标签或短括号。
- **空态与占位简短**：如 `暂无成果物`、`暂无服务器`、`暂无个人凭据`、`草稿转正后显示流程节点`，不解释为什么空或系统如何工作。
- **不展示内部序号**：台账条目不在界面上展示「第 N 份」等 `entryNo` 标签；需要定位条目时用标题/时间/内容。
- **详情页头部规范**：迭代 / 任务 / 产品详情标题中的业务编号用 `<Tag>` 小标签展示，标签后紧跟名称（如 `<Tag>{it.number}</Tag>{it.name}`）。详情页返回按钮放在顶部卡片最上面一行最左侧（`Card` 的 `title`），右侧放编辑等操作按钮；迭代所属产品显示为 `所属产品：产品名（产品key）`，其中 `产品名（产品key）` 可点击跳转。
- **节点详情版式**（Issue #55）：顶部概要卡固定展示节点概要（返回迭代页、节点名、状态、所属迭代、进入 / 完成时间）与节点操作按钮，全局可见；只读或暂不可操作的原因提示留在概要卡内。主体按题签拆分「当前文档 / 任务 / 历史轮次」，题签走下级路径 `doc` / `tasks` / `history`，不带子路径 = 当前文档；`节点详情`（评审意见、成果物列表）、`台账列表`、`文件附件` 在「当前文档」题签内为独立卡片块，文件附件的 `上传文件` 在卡片右上角（`Card extra`）；`历史轮次` 为「历史轮次」题签的独立卡片块；归属任务阻塞提醒在「当前文档」题签顶部，以文字链接跳到「任务」题签。
- **按钮层级**：主要操作使用主按钮（蓝底白字，`type="primary"`），如 `新建任务`、`添加成员`、`上传文件`；次要操作使用默认按钮，破坏性操作使用 `danger`。

## 实现顺序

每个功能块固定从领域往外做，**禁止从 handler 倒推**：

```
domain 不变量 → workflow 判定 → migrations → store 查询 → app 用例 → api/mcp 入口 → 前端
```

## 常用命令

```bash
go run ./cmd/chalklined             # 起后端（需本地 PG）
go test ./...                       # 单元测试
go test -tags=integration ./...     # 集成测试（testcontainers 起真实 PG）
go vet ./... && golangci-lint run   # 提交前必须通过
sqlc generate                       # 由 SQL 生成仓储代码（store/sqlc 禁止手改）
goose -dir migrations up            # 应用迁移（只前进，不回滚）
cd web && pnpm dev                  # 前端开发服务器
docker compose -f deploy/docker-compose.yml up -d
```

## 命名速查

| 对象 | 约定 | 示例 |
| --- | --- | --- |
| 数据库表 / 列 | 复数 snake_case / snake_case | `gate_approvals` / `assignee_id` |
| REST 路径 | 复数小写，层级 ≤ 三层 | `/api/v1/products/{id}/iterations` |
| MCP 工具 | `chalkline_<动词>_<对象>` | `chalkline_get_next_action` |
| 迁移文件 | `NNNN_动词_对象.sql`，只增不改 | `0007_add_gate_artifacts.sql` |
| 分支 | `feat/<模块>-<简述>` | `feat/workflow-gate-sla` |
| 提交 | `type(scope): 描述` | `feat(workflow): 支持多级门禁` |

## 文档即规格

- 代码与 `docs/domain/` 冲突时**以文档为准修代码**；确需偏离，必须在同一次提交内对齐文档。
- MCP 新增 / 变更工具时，`docs/domain/mcp.md` 与 `agent/skills/chalkline/` 必须同一提交更新——Skill 中的工具名与错误码要能在 mcp.md 中找到，CI 会校验。
- 长期文档（product / tech / structure）的改动需在提交信息里说明原因。

## 动手前自检

1. 这个改动落在哪个模块？（见 [docs/modules/README.md](docs/modules/README.md) 模块清单）
2. 触碰了哪条不变量？（见 model.md「不变量」一节）
3. 是不是在正确的层？（见 structure.md「放置规则」）
4. 有没有绕过引擎直接改状态？（有就停）
