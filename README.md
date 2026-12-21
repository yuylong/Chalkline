# Chalkline · 墨线

> 先弹线，后施工。 Snap the line. Build to it.

Chalkline 是面向研发团队的规格驱动开发（SDD）协作平台。它把 **产品 → 模块 → 迭代 → 任务** 全部纳入可定制的工作流，用服务端门禁保证「规格先行、评审留痕、按步推进」，并让每个成员的编码 Agent 通过 MCP 远程接入同一份事实。

木匠开工前先用墨斗弹一条基准线，所有构件照线而做。Chalkline 弹的是规格线。

## 它解决什么问题

| 做法 | 卡在哪 |
| --- | --- |
| 在聊天框里不停推着 AI 前进 | 没有稳定上下文，越聊越漂移；换个会话就重来；无法多人协作 |
| 单机版 SDD 工具（Spec Kit / OpenSpec） | 规格只是本地 Markdown，没有角色、没有门禁、没有进度视图 |
| spec-workflow-mcp | 阶段序列写死，流程不可定制；MCP 为 stdio，团队协作要靠桥接 + git 双头同步 |
| **Chalkline** | 工作流是配置、门禁在服务端裁决、多用户一个实例、Agent 通过 HTTP 原生接入 |

## 核心概念

| 概念 | 说明 |
| --- | --- |
| 开发者 Developer | 平台成员，持有角色（管理员 / 产品经理 / 评审人 / 开发者 / 测试），任务分配给具体的人推进 |
| 产品 Product | 顶层容器，拥有产品文档、模块树与多个迭代；成员只能看到自己加入的产品 |
| 产品成员 ProductMember | 成员与产品的关系：`owner` / `member` / `guest`，决定产品级可见性与管理权 |
| 模块 Module | 产品下的多级树，是任务归属的「块」；一个任务可跨多个模块 |
| 迭代 Iteration | **一个交付周期 = 一条完整生命周期**，从调研走到总结，承载任务 |
| 任务 Task | 工作项，挂在迭代下、关联模块，支持多级子任务拆解，有唯一负责人 |
| 工作流 Workflow | 可定制的节点图，节点之间可挂门禁；迭代与任务各自选模板 |
| 门禁 Gate | 节点上的准入条件：需 N 名指定角色确认 + 指定材料上传，缺一不可 |
| 材料 Artifact | 门禁所需证据的**引用**：Outline 文档、Git/SVN 变更、测试报告、附件；类型由**材料类型注册表**定义（内置 + 自定义），单份型重新提交即替换，台账型（如会议纪要）追加多份 |

## 生命周期

**一个迭代就是一条完整生命周期**，产品则是迭代的序列。默认模板长这样，每一环的门禁都可改：

```
迭代（生命周期），支持并行分支：
  竞品调研 ◆ → { 产品规划 ◆ → 任务拆解 ◆  ∥  关键技术调研 ◆ } → { 研发  ∥  测试设计 ◆ } → 测评 ◆ → 发布 ◆ → 总结 ◆

  {} 内为并行；两处汇合分别要求「拆解 + 技术调研」「研发 + 测试设计」都通过。
  任务挂在允许建任务的阶段（拆解 / 研发 / 测试设计）下：CHK-12 → CHK-12.3（各自跑任务流）
```

调研、测试、总结不是编码任务的附属品，而是独立的任务类型（`research` / `test` / `summary`），各有自己的流程与必交材料：

| 阶段 / 节点 | 门禁要求 |
| --- | --- |
| 竞品调研 / 关键技术调研 | 调研报告（关键技术另需验证代码） |
| 产品规划 | 规格文档 |
| 任务拆解 | 人工确认任务树（一级任务是否覆盖规格、粒度是否可分派） |
| 测试设计 / 用例评审 | 测试计划、用例集 |
| 测试执行 / 测评 | 执行记录、测试报告 |
| 发布 | 测试报告 + 代码链接 |
| 总结 | 迭代或任务总结文档 |

阶段之间还有硬约束：只有「任务拆解」「研发」「测试设计」允许创建任务，所以调研与规划的门禁没通过时，任何人都无法开工。内置模板只是默认配置，可随时编辑或复制。详见 [docs/domain/workflow.md](docs/domain/workflow.md)。

## 与外围系统的边界

Chalkline 不做代码托管、不做文档库、不做通知中心。它只保存**引用**和**事件**，能力交给团队已在用的工具：

| 能力 | 由谁承担 | Chalkline 保存 |
| --- | --- | --- |
| 代码 | Git / GitLab / Gitea / SVN | 分支、commit / MR 链接 |
| 文档与知识库 | Outline | 文档 URL、`docId`、标题快照 |
| 进度说明 | Redmine | issue id 与链接（单向导出） |
| 通知 | 邮件（SMTP）、Webhook | 事件内容与投递记录 |
| 大模型 | 管理员配置的 BYOK 端点（OpenAI 兼容，可带自定义请求头） | 生成的摘要与 `pre_review` 报告（仅作材料，不参与门禁裁决） |
| 附件 | 本地 / 对象存储 | 文件元数据 |

好处是团队不用搬家：已有工具继续用，Chalkline 只补上流程与门禁这一层。详见 [docs/domain/integrations.md](docs/domain/integrations.md)。

## 关键机制

**工作流即配置。** 迭代与任务两层的工作流都以 YAML 定义：节点、连线、门禁条件全部可改。内置模板只是初始化数据，与自建模板完全等价。

**门禁即服务端裁决。** 门禁通过与否由服务端判定，不由对话上下文决定。Agent 在聊天里说「已通过评审」无效——没有评审人在平台上点确认、没有材料上传记录，状态就不会前进，接口直接返回 `409 GATE_BLOCKED` 并说明缺什么。

**询问下一步，而不是猜下一步。** Agent 调 `get_next_action` 得到结构化的 `{step, status, blockers[]}`：`ready` 才能开工，`blocked` 会明确告诉它卡在哪个门禁、缺哪份材料、该找谁批。

**产品内透明，跨产品隔离。** 加入产品即可读该产品的全部迭代、任务、材料与审批记录；没加入就看不到，接口返回 `404` 而不是 `403`，不暴露产品是否存在。写权限按「产品角色 + 全局角色 + 负责人」判定——不是你的任务又没有对应角色，就只有读权限；`guest` 只读。门禁更严：审批人必须是门禁声明角色的持有者，判定全部在服务端；提交人本人是合格评审人时允许自审，但必须走完整的 approve 流程留痕，流程不能省略。

**只做流程，成果物外置。** 门禁只校验材料引用存在且格式合法，不要求 Outline 或 Git 实时在线——外围系统挂了不该阻断评审。通知走 outbox 异步投递，失败重试但不影响状态流转。

**材料类型可扩展，历史轮次可回看。** 材料类型由注册表管理（内置 + 自定义，`pm` / `admin` 维护）：单份型从第 1 轮起按评审轮次记录，轮内重新提交改写覆盖同类型文档（不同类型互不覆盖），评审结论（通过或驳回）产生时本轮单份文档与该轮评审记录一并封存为历史轮次；台账型（如 `meeting_minutes`）不参与轮次（`round_no` 恒 0），同一节点追加多份、不作废审批，在独立台账列表中展示并可随时修改。

**任务可草稿、可中止，不可删除。** 正式任务只能建在模板允许该类型的节点上；任何阶段可先建草稿（不占编号、无工作流实例），在允许节点一次性整棵转正取号；需要终止时走「中止请求 → 审批」流程。`bug` 是一种任务类型，只能作为一级任务。

**AI 只产出材料，不参与裁决。** 平台 BYOK 大模型（OpenAI 兼容端点，支持自定义请求头）用于材料摘要与 AI 预评审报告：`pre_review` 是挂在节点上的材料，不计入 approvals、不改变节点状态；模型未配置返回 `LLM_NOT_CONFIGURED`，不阻断流程。

**全员一个实例。** 服务端部署（docker compose），MCP 走 HTTP 原生支持多人并发，不需要 supergateway 之类的桥接，也不靠 git 同步规格。

## 架构

```
┌───────────────┐   ┌───────────────┐   ┌───────────────┐
│ Trae / Claude │   │ Cursor / 其他 │   │ 浏览器（人类） │
│  Code（Agent）│   │   Agent       │   │   控制台       │
└───────┬───────┘   └───────┬───────┘   └───────┬───────┘
        │ MCP over HTTPS    │                   │ HTTPS
        └───────────┬───────┘                   │
                    ▼                           ▼
        ┌───────────────────────────────────────────┐
        │   nginx（TLS 终止 / 反代 / 前端静态）       │
        └───────────────────┬───────────────────────┘
                            ▼
        ┌───────────────────────────────────────────┐
        │            chalklined（Go 单体）           │
        │  MCP 网关 │ HTTP API │ 工作流引擎 │ 鉴权   │
        │          集成适配层（只做出站）             │
        └──────────┬────────────────────┬───────────┘
                   ▼                    │ 引用 / 事件
            ┌─────────────┐             ▼
            │ PostgreSQL  │   ┌──────────────────────────┐
            └─────────────┘   │ Git / GitLab / SVN       │
                              │  代码、MR 链接            │
                              │ Outline                  │
                              │  文档与知识库             │
                              │ Redmine                  │
                              │  进度说明（单向导出）     │
                              │ SMTP · Webhook           │
                              │  通知与外部订阅           │
                              └──────────────────────────┘
```

外部系统一律**单向**连接：平台发引用、快照与事件出去，不拉取也不代理其内容，因此不存在双向同步冲突。适配器只在 `internal/integration/` 中实现，外部系统宕机不影响门禁判定。

同一实例同时提供 MCP 与 REST：Agent 读写工作项，人在控制台评审与看进度。技术选型见 [docs/tech.md](docs/tech.md)。

## 快速开始

```bash
git clone https://github.com/yuylong/Chalkline.git
cd Chalkline
cp deploy/.env.example deploy/.env   # 设置数据库密码等
docker compose --project-directory deploy -f deploy/docker-compose.yml up -d
```

启动后：

- 控制台：`https://localhost`（nginx 终止 TLS，首启自动生成自签证书）
- MCP 端点：`https://localhost/mcp`（Agent 配置见下）
- REST API：`https://localhost/api/v1/...`（控制台用 HttpOnly 会话 Cookie；脚本用登录返回的 JWT）

> 当前交付至 M7（集成与 Provider 配置收口）。M1 的登录（JWT）+ PAT、产品/迭代/任务 CRUD、两层工作流与门禁审批；M2 的控制台 SPA 与集成适配器；M3 的多产品规模化（搜索/分页/归档守卫/概览）、工作流模板导入导出、审计留痕检索、评审超期提醒与升级链、材料快照固化、SSE 实时推送、Webhook 订阅管理与开放 API 策略；M4–M7 的邮箱配置台（SMTP 支持 PLAIN / LOGIN / CRAM-MD5、HTML 模板、控制台深层链接）、展示偏好、迭代级 Provider 绑定与凭据轮换、Provider 服务器列表与个人凭据、模块基本信息管理；以及材料类型注册表（含台账型多份材料）、任务草稿与中止流程、历史轮次按评审封存归档（第 1 轮起轮内改写覆盖、评审结论产生即封存单份文档与评审记录，台账型不参与轮次）、平台 BYOK 大模型的 AI 摘要与 AI 预评审。MCP 现有 **35 个工具（14 读 + 21 写）**；里程碑见下方路线图，模块设计见 `docs/modules/`。

首个成员：在 `deploy/.env` 设置 `CHALKLINE_ADMIN_USERNAME` / `CHALKLINE_ADMIN_PASSWORD`，首启会自动创建 admin。登录拿 JWT：

```bash
curl -k -X POST https://localhost/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<你的密码>"}'
```

签发 PAT（MCP 接入用，明文只显示一次）：

```bash
curl -k -X POST https://localhost/api/v1/auth/pat \
  -H "Authorization: Bearer <JWT>" -H 'Content-Type: application/json' \
  -d '{"name":"my-agent","ttlDays":90}'
```

在 Agent 的 MCP 配置里加入：

```json
{
  "mcpServers": {
    "chalkline": {
      "type": "http",
      "url": "https://<服务器地址>/mcp",
      "headers": { "Authorization": "Bearer <个人访问令牌>" }
    }
  }
}
```

然后在对话里问它：「我在 Chalkline 里的下一步是什么？」

## 给 Agent 装 Skill

MCP 让 Agent **能**调用平台，Skill 让它知道按什么顺序、用什么话术推进，开发人员不必记工具名：

```
agent/skills/chalkline/
├── SKILL.md                     六步推进循环、硬规矩、汇报模板
└── references/
    ├── workflow-basics.md       节点、门禁、拆解与并行速查
    ├── errors.md                403 / 404 / 409 / 422 怎么处理
    └── examples.md              典型对话 → 调用序列
```

把 `agent/skills/chalkline/` 拷到 Agent 的 skills 目录即可，之后可以直接说：

- 「CHK-12 现在到哪一步了？」
- 「帮我把 CHK-12 拆成前端、后端、联调」
- 「现在能同时做什么？」

Skill 只做话术映射，**不承担权限与门禁判断**——即使模型忽略它，服务端仍会拦下越权与越级操作。设计说明见 [docs/domain/skill.md](docs/domain/skill.md)。

## 文档

| 文档 | 内容 |
| --- | --- |
| [docs/product.md](docs/product.md) | 产品愿景、目标用户、非目标、设计原则 |
| [docs/tech.md](docs/tech.md) | 技术选型、技术栈、开发命令、硬性约束 |
| [docs/structure.md](docs/structure.md) | 目录职责、放置规则、命名约定、分层边界 |
| [docs/domain/model.md](docs/domain/model.md) | 领域模型、实体关系、不变量 |
| [docs/domain/workflow.md](docs/domain/workflow.md) | 工作流定义格式、门禁语义、状态判定 |
| [docs/domain/integrations.md](docs/domain/integrations.md) | 外部系统集成契约、同步方向、降级策略 |
| [docs/domain/mcp.md](docs/domain/mcp.md) | MCP 工具清单、返回契约、错误码 |
| [docs/domain/skill.md](docs/domain/skill.md) | Agent Skill 的分工边界、话术约束与验收方式 |
| [docs/modules/README.md](docs/modules/README.md) | 功能模块索引，一块对应一批开发任务 |

## 路线图

- **M0 · 骨架**（已完成）：仓库结构、领域模型、工作流引擎核心判定、docker compose 起服务
- **M1 · 单产品跑通**（已完成）：成员与角色（JWT/PAT）、产品成员与隔离、产品/模块/迭代/任务 CRUD、迭代生命周期 + 任务两层工作流与预置模板、并行分支、门禁审批、MCP 工具集（后续持续扩展，当前 35 个：14 读 + 21 写）
- **M2 · 协作深化**（已完成）：控制台 SPA（产品总览、迭代看板、任务树、审批队列、燃尽/状态分布/成员负载图）、实例视图材料与审批投影、集成适配器（git/svn/outline/redmine 引用校验与标题快照）、安全出站（域名白名单、SSRF 防护）、outbox 通知投递（SMTP/Webhook、指数退避）、`external_links` 迁移
- **M3 · 规模化**（已完成）：多产品规模化管理（列表搜索/分页、归档守卫、跨产品概览）、工作流模板导入导出（YAML、冲突自动换 id/升版本）、审计留痕检索（admin 全局 + 产品内成员）、评审超期提醒与升级链（`gate.overdue` / `gate.escalated`，SLA 可配）、材料提交时固化快照（外部版本 + inline sha256）、实时推送（SSE，评估结论见 tech.md）、开放 API 与 Webhook 订阅管理（PAT 拉取 + 订阅推送，签名密钥不落库）
- **M4 · 邮箱与配置台**（已完成）：SMTP 配置台（AES-GCM 落库、按事件解析收件人、HTML 模板与控制台深层链接、PLAIN/LOGIN/CRAM-MD5）、系统配置分题签页、阶段/任务展示偏好（卡片 / 列表，跨设备）
- **M5 · 迭代级 Provider 绑定**（已完成）：每迭代独立绑定成果物（必选且唯一）/ 流程记录 / 代码库，首次提交成果物后冻结；写权限凭据加密落库、可轮换且不受冻结限制
- **M6 · 连接目录与个人凭据**（已完成）：Provider 服务器列表、个人 Provider 凭据（出站优先级：个人凭据 → 迭代绑定 → 环境变量）
- **M7 · 全局 Provider 与模块信息**（已完成）：全局 Provider 服务器列表管理（移除按 kind 的默认配置）、模块基本信息与增删改查（含 MCP `create_module` / `update_module`）
- **追加 · 协作与 AI**（已完成）：材料类型注册表与台账型多份材料、任务草稿与中止流程、材料草稿与历史轮次（按评审周期分组归档）、AI 摘要与 AI 预评审（BYOK 大模型 + 自定义请求头）、创建后修改迭代基本信息、控制台窄屏适配
- **后续 · 待规划**：Agent Skill 落盘校验、多实例部署与水平扩展评估

## 参与开发

```bash
go run ./cmd/chalklined        # 起后端（需本地 PG）
cd web && pnpm dev             # 起前端
go test ./...                  # 跑测试
```

提交前请确保 `go vet ./...` 与 `golangci-lint run` 通过。任务流程本身也用 Chalkline 管理。

## 许可

BSD 3-Clause，见 [LICENSE](LICENSE)。
