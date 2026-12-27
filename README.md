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
| 开发者 Developer | 平台成员，持有角色（管理员 / 产品经理 / 评审人 / 开发者 / 测试人员 / 测试经理），任务分配给具体的人推进 |
| 产品 Product | 顶层容器，拥有产品文档、模块树与多个迭代；成员只能看到自己加入的产品 |
| 产品成员 ProductMember | 成员与产品的关系：`owner` / `member` / `guest`，决定产品级可见性与管理权 |
| 模块 Module | 产品下的多级树，是任务归属的「块」；一个任务可跨多个模块 |
| 迭代 Iteration | **一个交付周期 = 一条完整生命周期**，从调研走到总结，承载任务 |
| 任务 Task | 工作项，挂在迭代下、关联模块，支持多级子任务拆解，有唯一负责人 |
| 工作流 Workflow | 可定制的节点图，节点之间可挂门禁；迭代与任务各自选模板 |
| 门禁 Gate | 节点上的准入条件：需 N 名指定角色确认 + 指定材料上传，缺一不可 |
| 材料 Artifact | 门禁所需证据的**引用**：Outline 文档、Git/SVN 变更、测试报告、附件；类型由**材料类型注册表**定义（内置 + 自定义），单份型重新提交即替换，台账型（如会议纪要）追加多份 |
| 文件附件 NodeFile | 挂在迭代 / 任务流程节点上的文件：可多份、随时上传 / 下载 / 删除，**不参与评审轮次与门禁判定** |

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

**询问下一步，而不是猜下一步。** Agent 调 `get_next_action` 得到结构化的 `{step, status, blockers[]}`：`ready` 才能开工，`blocked` 会明确告诉它卡在哪个门禁、缺哪份材料、该找谁批。错误响应除 `code` 与 `message` 外还可带 `hint`（可直接转述的下一步提示）、`details` 与规则文档锚点 `docs`。

**产品内透明，跨产品隔离。** 加入产品即可读该产品的全部迭代、任务、材料与审批记录；没加入就看不到，接口返回 `404` 而不是 `403`，不暴露产品是否存在。写权限按「产品角色 + 全局角色 + 负责人」判定——不是你的任务又没有对应角色，就只有读权限；`guest` 只读。门禁更严：审批人必须是门禁声明角色的持有者，判定全部在服务端；提交人本人是合格评审人时允许自审，但评审通过（`approve`）只能在控制台界面由评审人点击确认，MCP 的 `review_step` 仅开放驳回（必填理由），传 `approve` 返回 `403 MCP_APPROVE_FORBIDDEN`——确保提交材料后必经线下讨论评议。

**只做流程，成果物外置。** 门禁只校验材料引用存在且格式合法，不要求 Outline 或 Git 实时在线——外围系统挂了不该阻断评审。通知走 outbox 异步投递，失败重试但不影响状态流转。

**材料类型可扩展，历史轮次可回看。** 材料类型由注册表管理（内置 + 自定义，`pm` / `admin` 维护）：单份型从第 1 轮起按评审轮次记录，轮内重新提交改写覆盖同类型文档（不同类型互不覆盖），评审驳回时本轮单份文档与该轮评审记录一并封存为历史轮次，后续提交进入新一轮（评审通过时本轮文档保留在成果物列表）；台账型（如 `meeting_minutes`）不参与轮次（`round_no` 恒 0），同一节点追加多份、不作废审批，在独立台账列表中展示并可随时修改。

**文件附件独立于材料。** 迭代与任务的流程节点可随时上传多份文件附件（默认单文件上限 50 MiB），下载与删除即时生效；文件不参与评审轮次与门禁判定。

**任务可草稿、可中止，不可删除。** 正式任务只能建在模板允许该类型的节点上；任何阶段可先建草稿（不占编号、无工作流实例），在允许节点一次性整棵转正取号；需要终止时走「中止请求 → 审批」流程。`bug` 是一种任务类型，只能作为一级任务。

**AI 只产出材料，不参与裁决。** 平台 BYOK 大模型（OpenAI 兼容端点，支持自定义请求头）用于材料摘要（提交材料时或编辑窗口中生成）与 AI 预评审报告：`pre_review` 是挂在节点上的材料，不计入 approvals、不改变节点状态；模型未配置返回 `LLM_NOT_CONFIGURED`，不阻断流程。

**全员一个实例。** 服务端部署（docker compose），MCP 走 HTTP 原生支持多人并发，不需要 supergateway 之类的桥接，也不靠 git 同步规格。

## 设计理念

**给 AI 开发装上流程和门禁，让人只负责裁决。** 人不参与搬运信息，只在门禁处做判断；Agent 负责提议、起草与执行，但无法自行宣布通过。

- **门禁强制力优先于自动化程度**：宁可少自动化，也不能让流程可以被绕过。
- **服务端裁决，客户端建议**：权限与状态判定全部在服务端完成，Agent、Skill、控制台都只负责发起请求。
- **流程是数据，不是代码**：工作流以 YAML 配置表达，新增流程不改引擎代码。
- **只为流程负责**：代码、文档、通知继续用团队已有工具，平台只保存引用与事件。
- **默认收敛**：接口返回结构固定、状态有限、错误可读；不做开放式 DSL 与插件系统。
- **非目标**：不做 Agent 编排与模型调用、不做通用项目管理（甘特 / 工时 / OKR）、不做代码托管与文档知识库、不做多租户 SaaS（单部署服务一个团队）。

更完整的产品上下文见 [docs/product.md](docs/product.md)。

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

## 部署

### 环境要求

- Docker 与 Docker Compose（v2）
- 一台可被团队成员访问的服务器（生产环境建议提前准备 TLS 证书）

### 一键启动

```bash
git clone https://github.com/yuylong/Chalkline.git
cd Chalkline
cp deploy/.env.example deploy/.env   # 设置数据库密码、JWT 密钥等
docker compose --project-directory deploy -f deploy/docker-compose.yml up -d
```

`deploy/docker-compose.yml` 会拉起四个容器：`postgres`（PostgreSQL）、`api`（`chalklined` Go 单体）、`web`（控制台静态产物由独立 nginx 托管）、`nginx`（对外 HTTPS 入口 / 反代 / TLS 终止）。首次启动时 `api` 会自动执行数据库迁移并初始化内置工作流模板与材料类型。

### 必须关注的配置

`deploy/.env.example` 有逐项中文注释，以下是最关键的几项：

| 变量 | 作用 |
| --- | --- |
| `POSTGRES_PASSWORD` | 数据库密码，必填 |
| `CHALKLINE_JWT_SECRET` | JWT 签名密钥，建议 `openssl rand -hex 32`；未设置时重启会全员掉线 |
| `CHALKLINE_SECRET_KEY` | 落库凭据（SMTP / LDAP / 大模型 / Provider Token）的 AES-GCM 加密密钥，未设置回退 JWT 密钥；更换后已存凭据需重新保存 |
| `CHALKLINE_ADMIN_USERNAME` / `CHALKLINE_ADMIN_PASSWORD` | 首个管理员引导账号，仅在 `users` 表为空时生效，登录后请立即改密 |
| `NGINX_HTTP_PORT` / `NGINX_HTTPS_PORT` | 宿主机映射端口，默认 80 / 443，被占用时可改 |
| `CERT_CN` | 自签证书域名；生产环境直接替换 `deploy/certs/` 下的证书文件 |
| `CHALKLINE_CONSOLE_URL` | 控制台对外地址，填入后邮件里的任务 / 迭代 / 节点会渲染为可点击链接 |
| `CHALKLINE_OUTBOUND_ALLOWLIST` | 出站域名白名单，逗号分隔后缀；留空表示不允许任何出站（材料快照降级，不影响门禁） |

其余可选配置按模块分组：集成（Outline / Redmine / Webhook / SMTP）、大模型（BYOK，OpenAI 兼容端点）、节点文件附件（存储目录与单文件大小上限）、评审 SLA 与推送间隔等。镜像地址也可整体替换（`POSTGRES_IMAGE` 等），便于国内镜像源或离线环境部署。

### 启动之后

- 控制台：`https://<服务器地址>`（nginx 终止 TLS，首启自动生成自签证书）
- MCP 端点：`https://<服务器地址>/mcp`（Agent 配置见下）
- REST API：`https://<服务器地址>/api/v1/...`（控制台用 HttpOnly 会话 Cookie；脚本用登录返回的 JWT）

`api` 容器健康检查走 `/readyz`，确认数据库连接、迁移与初始化完成；`nginx` 等 `api` 健康后才启动，`up -d` 后稍等片刻即可访问。

### 升级与数据

- 升级：`git pull` 后重新执行 `docker compose ... up -d --build`，迁移会在启动时自动执行
- 数据持久化在 `pgdata`（PostgreSQL）与 `filedata`（节点文件附件）两个卷；备份请对 PostgreSQL 做常规备份（`pg_dump`）并一并备份 `filedata`
- PostgreSQL 大版本升级后旧数据卷不兼容，需先导出迁移；`deploy/docker-compose.yml` 中卷挂载路径遵循 18+ 镜像的目录布局
- 生产环境请替换自签证书，并在反代后正确转发 `X-Forwarded-Proto`（`CHALKLINE_SESSION_COOKIE_SECURE=auto` 会据此判定 Cookie 的 Secure 属性）

## 使用

### 控制台

控制台以进度为中心，主要入口：

| 页面 | 用途 |
| --- | --- |
| 当前迭代 | 登录后默认落地页，直接显示个人选定的当前迭代看板（阶段泳道、任务看板、燃尽与状态分布） |
| 审批 | 待我确认的门禁队列与审批历史，可查看成果物后通过或驳回 |
| 产品 | 产品列表与详情：模块树、默认工作流、产品成员；在迭代详情页可把迭代「设为当前迭代」 |
| 迭代 | 生命周期看板：阶段摘要可下钻到节点详情，管理材料、轮次、台账与文件附件，查看评审意见时间线 |
| 任务 | 多级任务树与任务详情：流程节点、按步骤组织的成果物、文件附件、子任务、历史轮次 |
| 流程配置 | 工作流模板（YAML 编辑 / 导入导出 / 归档）、材料类型注册表（pm / admin） |
| 系统与集成 | 用户管理、LDAP、Provider 地址、邮箱 / 大模型 / Webhook 配置（admin） |
| MCP 接入 | 生成 / 吊销个人访问令牌（PAT）与只读连接信息 |
| 我的凭据 | 维护个人 Provider 凭据，出站时优先于迭代绑定与环境变量 |

Markdown 文档正文与任务描述在独立窗口编辑（所见即所得，可切源码模式，支持 Ctrl/Cmd+S 保存与 AI 生成摘要）；Markdown 文档展示支持 Mermaid 图表。成员管理、评审、材料提交、迭代级 Provider 绑定等细节见 [docs/modules/](docs/modules/README.md)。

### REST API 与 PAT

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

### Agent 接入（MCP）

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

然后在对话里问它：「我在 Chalkline 里的下一步是什么？」或「我手上有哪些工作项？」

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
| [docs/modules/README.md](docs/modules/README.md) | 功能模块索引与各模块设计文档 |

## 本地开发

```bash
go run ./cmd/chalklined        # 起后端（需本地 PG）
cd web && pnpm dev             # 起前端
go test ./...                  # 跑测试
```

提交前请确保 `go vet ./...` 与 `golangci-lint run` 通过。

## 许可

BSD 3-Clause，见 [LICENSE](LICENSE)。
