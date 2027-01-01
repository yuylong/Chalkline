# 技术架构

> 本文件是 Chalkline 的技术上下文，每次 Agent 交互都会注入。AI 提出实现方案时优先使用这里的技术栈，不得擅自引入替代品。

## 语言选型：Go

结论：**Go**。这是一个长期运行、以状态机与关系数据为核心、需要单实例承载多人并发长连接的协作服务。

| 维度 | Go | Rust | Python |
| --- | --- | --- | --- |
| 部署形态 | 静态单二进制，镜像 ~20MB | 单二进制，镜像更小 | 需解释器与依赖隔离，镜像与启动都重 |
| 并发模型 | goroutine 天然适配多路 SSE/HTTP 长连接 | tokio 更强，但心智负担高 | GIL 限制，异步生态分叉 |
| 开发速度 | 快，语法克制，新人一天上手 | 慢，借用检查与生命周期成本高 | 最快，但工程约束弱 |
| 领域建模表达力 | 中（无 sum type，用枚举 + 接口弥补） | 高（enum + match 最适合状态机） | 高 |
| 性能 | 足够（瓶颈在 DB 与网络 IO） | 过剩 | 足够，但并发场景需绕 |
| 可维护性 | 强，格式与工具链统一 | 强，但团队门槛高 | 依赖团队自律 |

Rust 的表达力最贴合状态机，但此项目的瓶颈不在 CPU，付出开发速度换性能不划算。Python 起动快，但长期运行服务与打包部署的成本会在 M1 之后反噬。**Go 的短板是缺少代数数据类型**，用「显式状态枚举 + 构造函数校验」弥补，禁止用 `string` 裸传状态。

## 技术栈

| 层 | 选型 | 说明 |
| --- | --- | --- |
| 语言 | Go 1.23+ | 标准库优先 |
| HTTP 路由 | chi | 贴近 `net/http`，不引入重框架 |
| 数据库 | PostgreSQL 19 | 唯一数据存储 |
| 数据访问 | pgx/v5 + sqlc | SQL 手写、类型安全生成，不用 ORM |
| 迁移 | goose | 只前进，不自动回滚 |
| MCP | modelcontextprotocol/go-sdk | streamable HTTP transport，无需桥接 |
| 鉴权 | 平台 JWT + 个人访问令牌（PAT） | 人用 JWT，MCP 用 PAT，二者共用权限模型 |
| 密码哈希 | argon2id | 不存明文，不用 md5/sha |
| 配置 | 环境变量 + `.env` | 无配置文件格式自研 |
| 日志 | log/slog（JSON） | 结构化，含 request_id、actor_id |
| 前端 | React 19 + TypeScript + Vite | SPA，构建产物由 nginx 托管 |
| UI 组件 | Ant Design 5 | 表格、表单、树、审批流密集，管理台适配好 |
| 数据请求 | TanStack Query | 缓存与失效策略统一 |
| 图表 | Recharts | 燃尽图、状态分布 |
| Markdown 渲染 | react-markdown + remark-gfm + mermaid | 成果物 / 任务描述等只读展示，GFM 表格与 mermaid 图 |
| Markdown 编辑 | Milkdown（kit 核心 + CommonMark/GFM）+ CodeMirror 6（源码模式） | 独立文档编辑窗口的所见即所得编辑与源码模式语法高亮（Issue #40）；源码编辑器按需懒加载，存储仍是 Markdown，不进入控制台首屏包 |
| 国际化（i18n） | react-i18next + i18next | 控制台中英双语（Issue #35），按命名空间分文件管理词条，antd / dayjs / `<html lang>` 随语言联动；语言作为用户偏好存入 `user_preferences.locale` |
| 部署 | docker compose + nginx | nginx 终止 TLS，反代 API/MCP，直接托管前端静态产物 |
| 集成 | provider 适配器（net/http、net/smtp） | Git/SVN、Outline、Redmine、邮件、Webhook，只存引用 |
| 测试 | go test + testcontainers-go | 集成测试跑真实 PG |

## 架构决策记录

- **单体而非微服务**：M1 之前一个 `chalklined` 进程同时提供 MCP 与 REST，共享领域层与事务边界。MCP 与 REST 只是两个入口，不构成两个服务。
- **工作流引擎自研且极小**：只支持节点、有向边、门禁三种要素；不引入 Temporal / Camunda。流程定义存于数据库，引擎是纯函数式的状态判定。
- **规格存数据库而非文件**：多人并发编辑与门禁审计要求事务与版本，文件方案（git 里放 Markdown）在协作场景会退化为冲突源。
- **不用 ORM**：状态机需要精确的事务与行锁语义，sqlc 生成的 SQL 可读可控。
- **TLS 由 nginx 终止，应用不感知**：`chalklined` 只监听容器内 HTTP，证书、HSTS、限流、内网白名单都在 nginx 层配置；应用不引入自签证书逻辑，避免两处维护。
- **集成只存引用，不做双向同步**：内容归外部系统，Chalkline 只存 URL、外部 ID 与快照。双向同步会产生无法裁决的冲突源。详见 [docs/domain/integrations.md](domain/integrations.md)。
- **通知走 outbox**：状态流转写事件表，由投递器异步发送，失败重试且不阻断流程。
- **实时推送用 SSE，不用 WebSocket**（M3）：控制台只需要服务端→客户端单向推送；SSE 走普通 HTTP 长连接，nginx 反代仅需关缓冲，鉴权复用 JWT 头。事件源是 outbox 的只读投影（进程内 hub 分发），轮询保留兜底。双向交互（如协作光标）不在产品目标内，需要时再评估。
- **前端静态产物由 nginx 托管**：Go 进程不承担静态文件服务，SPA 路由回退在 nginx 用 `try_files` 处理。
- **独立文档编辑窗口用 Milkdown 核心（Issue #40）**：Markdown 正文的编辑统一放进独立窗口（`/editor/...`，与文档全屏展示同一套路），存储格式仍是 Markdown，因此需要 Markdown 原生的所见即所得编辑器（加载 Markdown → 编辑 → 序列化回 Markdown）。采用 `@milkdown/kit` 的核心 + CommonMark / GFM 预置 + listener / history / indent / trailing 插件，自带基础格式工具栏，按路由懒加载，不进入控制台首屏包。**不使用重量级的 `@milkdown/crepe`**（会额外引入 Vue、CodeMirror、KaTeX、YAML、浮动工具栏等）：项目目标部署环境可能只有 1 核 2GB 内存，Crepe + Mermaid 会让 Vite 构建模块数膨胀到 4500+、在默认约 1GB Node 堆下 OOM 或长时间换页。构建优化：`mermaid` 使用包内预构建 UMD（`mermaid/dist/mermaid.min.js?url`）作为静态资源按需注入脚本，不进入 Rollup 打包图（只渲染含 mermaid 代码块的文档时加载），模块数降到约 2900；窗口「源码模式」使用按需懒加载的 CodeMirror 6 源码编辑器，提供 Markdown 语法高亮与 fenced code 中的 C/C++、JavaScript/TypeScript、JSON、Python、Go、Bash/Shell 高亮（只引入显式语言包，不引入 `@codemirror/language-data` 全量语言列表；JS/TS 语言包已由 `@codemirror/lang-markdown` 经 `lang-html` 间接引入，保留几乎无增量；Bash/Shell 使用 legacy-modes 的 shell 模式 + StreamLanguage）；WYSIWYG 正文里的代码块按纯文本编辑，不在编辑器内渲染为图。WYSIWYG 保存会重新序列化 Markdown（列表符号、表格对齐等可能被规范化）；`mermaid` 代码块在编辑器里按代码块编辑。

## 国际化（i18n）

控制台界面支持 **简体中文（`zh-CN`）/ English（`en-US`）** 两种语言（Issue #35，首批两种；用户语言的唯一事实来源是用户偏好）。

- **方案与选型**：前端使用 `i18next` + `react-i18next`（`web/src/i18n/index.ts` 初始化实例，`web/src/i18n/I18nProvider.tsx` 提供语言上下文并渲染 antd `ConfigProvider`）。首屏词条随包打入静态资源，不引入远程加载与语言包懒加载；不引入其他 i18n 框架或 UI 库自带国际化之外的方案。
- **语言是用户属性**：登录用户的语言保存在 `user_preferences.locale`（迁移 `0044`，默认 `zh-CN`，白名单 `zh-CN` / `en-US` 由 app 层校验、CHECK 兜底），经 `GET/PATCH /api/v1/preferences` 读写，按用户独立保存、跨设备生效、用户之间互不影响。切换入口只在个人属性页；初始（本机无记录）按 `localStorage['chalkline.locale']`（上次登录账号记住的语言）→ 浏览器语言（`en*` → `en-US`，其余 `zh-CN`）兜底；登录后由服务端 `user_preferences.locale` 覆盖并写入本机，换账号登录后由新账号偏好覆盖；登出保留本机记住的语言（不提供登录页切换）。
- **个人时区是用户属性**：`user_preferences.timezone`（迁移 `0046`，IANA 时区名，空串 = 跟随系统默认 `TZ`）经 `GET/PATCH /api/v1/preferences` 读写，服务端用 `time.LoadLocation` 校验（非法 422）并嵌入 `time/tzdata` 兜底精简环境；控制台 `fmtTime` / `fmtDate` 按当前用户时区渲染，邮件页脚时间按收件人 / 主要操作人时区渲染并附 `(UTC±HH:MM)` 标注，库内与接口时间仍为 RFC 3339 UTC（Issue #45）。
- **全局联动**：`applyLocale(locale)` 是切换语言的唯一入口，同时更新 i18next、`dayjs.locale()`（`zh-cn` / `en`）、`document.documentElement.lang` 与页面标题；`I18nProvider` 根据当前语言选择 antd 语言包（`antd/locale/zh_CN` / `antd/locale/en_US`），因此 antd 分页、日期选择、空态等内置文案随语言一致变化。
- **词条组织**：按页面 / 领域分命名空间，文件位于 `web/src/i18n/locales/<locale>/<namespace>.json`；当前命名空间：`common`（通用动作、状态 / 类型 / 优先级 / 材料类型 / 成员角色、错误）、`nav`、`auth`、`profile`、`products`、`iterations`、`tasks`、`gates`、`config`、`admin`、`editor`。**`zh-CN` 与 `en-US` 的嵌套 key 必须完全一致**；`common` 放跨页面复用的通用词条，页面私有词条放各自命名空间；key 使用 camelCase，插值使用 `{{var}}`，不在代码中用中文片段拼接句子。面向用户的内联中文字面量禁止出现在组件与共享模块中（注释与 `console.*` 开发日志除外）。
- **缺词条回退与告警**：`fallbackLng: 'zh-CN'`、`returnEmptyString: false`，当前语言缺词条时回退简体中文而非显示 key；中英均缺时展示 key 末段。开发环境启动时 `warnLocaleParity()` 对比中英 key 集合并 `console.warn` 不对齐项；运行时通过 `saveMissing` + `missingKeyHandler` 对缺失 key 告警（生产不告警、不阻断）。
- **服务端契约不随语言变化**：接口仍只返回稳定 code 与中文兜底 `message`（是否按 `Accept-Language` 本地化服务端 message 留作后续独立项）。前端状态 / 类型文案在 `web/src/shared/status.ts` 中维护 `labelKey` 与语义色，用 `metaLabel(t, meta, code)` 取当前语言文案，未知 code 原样展示；材料类型内置 key 走 `common:artifact.kind.*`，自定义类型回退服务端 label（`artifactKindLabel`）。非中文界面下接口错误优先按稳定 `code` 取 `common:error.code.*` 词条，未收录则回退服务端 `message`；简体中文界面直接展示服务端具体说明。

## 常用命令

```bash
go run ./cmd/chalklined          # 本地起后端（需 PG）
go test ./...                    # 单元测试
go test -tags=integration ./...  # 集成测试（需 testcontainers）
go vet ./...                     # 静态检查
golangci-lint run                # 代码规范
make fmt                         # 格式化 Go 源码（gofmt -w）
make fmt-check                   # 校验 Go 源码格式（不合规即失败，CI 用）
sqlc generate                    # 由 SQL 生成仓储代码
goose -dir migrations up         # 应用迁移
cd web && pnpm dev               # 前端开发服务器
cd web && pnpm build             # 构建前端产物
docker compose -f deploy/docker-compose.yml up -d
```

## 硬性约束

1. **状态只能由工作流引擎修改**。任何 handler、MCP 工具、定时任务都不得直接 UPDATE 工作项状态字段，必须经过引擎的裁决函数。
2. **门禁判定必须在服务端完成**。客户端或 Agent 传来的「已通过」一律忽略，只认数据库中的审批与材料记录。
3. **MCP 层只做协议转换**。参数校验在领域层，业务规则不得写在 MCP 工具里。
4. **禁止在 HTTP 路由层直接访问数据库**，必须经仓储接口。
5. **所有写操作必须在事务内**，且携带 `actor_id` 写入审计日志。
6. **禁止引入新的 Web 框架、ORM、消息队列**，确需引入时先在此文件记录理由。
7. **时间统一 UTC 存储**，展示层按用户时区转换。
8. **错误码语义固定**：`403` 权限不足、`404` 不存在或不可见、`409` 状态冲突或门禁未通过、`422` 参数非法。
9. **外部系统只能经 `internal/integration/` 访问**，domain / api / mcp 不得直连 Git、Outline、Redmine、SMTP。
10. **外部凭据不落库**：token、密码只从环境变量或密钥文件读取，日志中禁止出现。例外：SMTP 发件密码、LDAP 绑定密码、迭代级 / 个人 provider 凭据、大模型 API Key 可经管理台保存——均以 AES-GCM 加密落库（`platform.Seal`，密钥 `CHALKLINE_SECRET_KEY`，未设置回退 `CHALKLINE_JWT_SECRET`），API 永不回显、日志禁止出现。
11. **产品内查询必须先过成员关系**：列表与详情 SQL 都带 `product_id` 过滤，禁止「先查全量再在内存里过滤」。

## 代码约定

- 错误包装统一用 `fmt.Errorf("...: %w", err)`；对外错误经 `apierr` 转换，不泄露内部堆栈。
- 所有对外 API 输入输出使用显式 DTO，不直接序列化领域实体。
- 数据库列名 `snake_case`，Go 字段 `CamelCase`，JSON 字段 `camelCase`。
- 领域层不 import `database/sql`、`net/http`、任何 MCP 包。

## 行尾与格式化

**行尾统一 LF**，由仓库根 `.gitattributes` 强制（`* text=auto eol=lf`，Windows 脚本除外）。Windows 开发者的 `core.autocrlf=true` 会让工作区出现 CRLF，但**入库内容始终是 LF**。

**Go 源码必须通过 `gofmt`**：`make fmt` 就地格式化，`make fmt-check` 校验（CI 用）。

> 注意：Windows 下 `gofmt -l` 会把「工作区 CRLF、索引 LF」的文件整篇报为不合规（假阳性）。判定真实格式问题应以索引内容或 `make fmt-check` 为准，而非直接看 `gofmt -l` 的文件列表。

**中文注释与字段对齐**：`gofmt` 按 rune 宽度对齐结构体标签，中文占两个显示宽度但只算一个 rune，因此含中文行尾注释的结构体会与「按显示宽度对齐」的编辑器结果差一个空格。以 `gofmt` 输出为准，不要手动对齐。
