# 模块：planning

> M1 范围。领域模型已于 M0 交付（`internal/domain/planning`）；本模块补齐迭代、任务、子任务拆解、指派与模块关联的持久化和接口，并与 workflow 集成。模块索引见 [README.md](README.md)。

## 边界

负责：

- **迭代 Iteration**：一条完整生命周期的业务实体（编号 `CHK-IT<n>`、计划日期、状态 `planned`/`active`/`closed`/`cancelled`），创建时实例化生命周期工作流。
- **任务 Task**：工作项（多级编号 `CHK-12` / `CHK-12.3` / `CHK-12.3.2`、`kind`、负责人、优先级、模块关联），创建时实例化任务工作流；**任务状态是工作流节点状态的投影，不单独维护**。
- **任务拆解**：在允许建任务的迭代节点下创建一级任务、批量拆子任务（深度 ≤ 3）。
- **指派与模块关联**：`assignee_id` 唯一负责人；`TaskModule` 多对多，跨模块但同产品。

不负责：工作流引擎与状态判定（workflow）、产品与成员（catalog）、材料与审批（workflow + workitem 领域）。

## 对外接口

REST（M1）：

| 端点 | 说明 | 权限 |
| --- | --- | --- |
| `GET /api/v1/products/{pid}/iterations` | 迭代列表，可按状态过滤 | 该产品成员 |
| `POST /api/v1/products/{pid}/iterations` | 建迭代（实例化工作流 + 写入 provider 绑定） | `pm` / `admin` |
| `GET /api/v1/iterations/{id}` | 迭代详情 + 当前阶段进度 + provider 绑定 + 查看人 `permissions` | 该产品成员 |
| `PATCH /api/v1/iterations/{id}` | 改迭代基本信息（名称、目标/简介、计划日期）；编号与生命周期模板不可改 | 迭代 PM / 测试经理（tm）成员 / 产品成员持 `pm` / 产品 owner / `admin`（迭代跟踪者只读） |
| `GET /api/v1/iterations/{id}/members` | 迭代成员与角色（`pm` / `tm` / `dev` / `test` / `watcher` 跟踪者只读） | 该产品成员 |
| `PUT /api/v1/iterations/{id}/members` | 整组替换迭代成员（至少保留一位 PM；成员须是产品成员） | 迭代 PM / 测试经理（tm） / 产品 owner / 产品成员持 `pm` / `admin` |
| `GET /api/v1/tasks/{id}/members` | 任务成员与角色（`member` / `watcher` 跟踪者只读） | 该产品成员 |
| `PUT /api/v1/tasks/{id}/members` | 整组替换任务成员（成员须是产品成员且属于该迭代；负责人单独列示，不能作为成员） | 任务负责人 / 迭代 PM / 测试经理（tm） / 产品 owner / 产品成员持 `pm` / `admin` |
| `GET /api/v1/iterations/{id}/providers` | 迭代 provider 绑定与冻结状态 | 该产品成员 |
| `PUT /api/v1/iterations/{id}/providers` | 整组替换绑定（结构配置；已提交成果物后 `409 PROVIDERS_LOCKED`） | 产品成员持 `pm` / owner / `admin` |
| `PUT /api/v1/iterations/{id}/providers/{providerId}/credential` | 轮换写权限凭据（加密落库、永不回显；不受冻结限制） | 产品成员持 `pm` / owner / `admin` |
| `GET /api/v1/current-iteration` | 我的当前迭代（未设置返回 `null`） | 登录用户 |
| `PUT /api/v1/current-iteration` | 设为当前迭代（须对该产品可见、非终态） | 该产品成员 |
| `DELETE /api/v1/current-iteration` | 取消当前迭代（幂等） | 登录用户 |
| `POST /api/v1/iterations/{id}/tasks` | 建一级任务（正式任务校验当前阶段允许该类型；`draft=true` 任意阶段建草稿）；可选 `iterationNodeId` 指定归属迭代节点（须是本迭代流程节点，默认未归属） | `pm` / `admin` / 产品成员 |
| `GET /api/v1/tasks/{id}` | 任务详情：子树、模块、工作流状态、材料、审批、中止请求、流程记录票、查看人 `permissions` | 该产品成员 |
| `POST /api/v1/tasks/{id}/children` | 批量拆子任务（草稿父任务的子任务一律草稿） | 任务负责人 / `pm` |
| `POST /api/v1/tasks/{id}/promote` | 草稿转正：整棵草稿子树一并转正（当前阶段须允许子树内全部类型） | `pm` / `admin` / 产品成员 |
| `POST /api/v1/tasks/{id}/cancel-request` | 发起中止请求（理由必填；同一任务同时至多一条待审批，409 `CANCEL_REQUEST_PENDING`） | 任务负责人 / `pm` |
| `POST /api/v1/tasks/{id}/cancel-review` | 审批中止请求（approve 经引擎置位实例级中止；reject 必填理由） | 产品 owner / `pm` / `admin` |
| `PATCH /api/v1/tasks/{id}` | 改标题、描述、优先级、负责人、关联模块（`moduleIds` 非空即整体替换）、所属迭代节点（`iterationNodeId`，空串清空为未归属）、计划起止日期（`startsOn` / `endsOn`，空串清空） | 任务负责人 / 迭代 PM / 测试经理（tm） / 产品 owner / pm / admin |
| `DELETE /api/v1/tasks/{id}` | 删草稿（整棵草稿子树级联）；正式任务不可删（409 `TASK_NOT_DELETABLE`，终止走中止流程） | 任务负责人 / `pm` |
| `POST /api/v1/tasks/{id}/modules` | 增删模块关联 | 任务负责人 / `pm` |

MCP：`create_iteration`（含 `providers`）/ `update_iteration` / `create_task`（含 `draft`）/ `decompose_task` / `promote_task` / `request_task_cancel` / `review_task_cancel` / `assign_task` / `link_module` / `list_iterations` / `list_tasks` / `get_task` / `get_iteration_providers` / `set_iteration_providers`（见 [mcp.md](../domain/mcp.md)，权限列与对象级权限表一致）。

## 核心流程

- **建迭代**：事务内校验调用者是产品成员 + `pm`/`admin` → 分配 `CHK-IT<n>` 编号 → 写 `iterations` → 调 workflow 实例化生命周期模板（写 `workflow_instances` + 起始节点 `ready`）→ 写迭代 provider 绑定（成果物必选，见 [integrations.md](../domain/integrations.md)「迭代 Provider」）→ 写迭代成员 → 审计 → 写 outbox `iteration.created`（通知产品全体成员；后续迭代操作只通知迭代成员与责任人）。
- **改迭代基本信息**：名称、目标（简介）、计划日期创建后仍可修改（`PATCH`，权限/门禁同建迭代）；编号、所属产品、生命周期模板（工作流指定）创建时固化，不在可更新字段内；校验 `ends_on >= starts_on` 与名称非空 → 更新 → 审计 `iteration.update`。
- **建任务/拆子任务**：正式任务校验当前迭代所处节点的 `allows_task_kinds` 白名单包含该类型（不变量 5，向 workflow 查实例当前节点）→ 校验子任务与父同产品同迭代（不变量 2）→ `bug` 只能作为一级任务、不可拆解 → 按父级维度分配编号（并发不重复）→ 写 `tasks` → 继承父任务模板/模块（无继承时回退产品按类型默认 `task_workflow_defaults`，再回退产品默认）→ 实例化任务工作流 → 审计。
- **建草稿/转正**：`draft=true` 任意非终态阶段可建：不占编号（`number` 存 `draft:<id>` 占位）、不实例化、不建票、不发指派通知；草稿父任务的子任务一律草稿。转正（`promote`）只对草稿链顶端调用：校验当前节点允许子树内每种类型 → 整棵草稿树按父先子后取号 → 逐个实例化任务流并清除草稿标记 → 建票/指派通知/审计（`task.promote`）。
- **中止**：正式任务不可删除。`cancel-request`（负责人 / owner / pm / admin，理由必填，同一任务至多一条待审批）→ `cancel-review`（owner / pm / admin）→ 批准后加载实例调引擎 `Instance.Cancel`（红线 1）并写回 `workflow_instances.cancelled_at`，任务状态投影为 `cancelled`；驳回必填理由。请求与决策行存 `task_cancel_requests`，审计 `task.cancel_request` / `task.cancel` / `task.cancel_rejected`，outbox 发 `task.cancel_requested` / `task.cancelled` / `task.cancel_rejected`。
- **任务状态**：不存独立 `status` 字段做真相；读时由 workflow 实例的终态节点投影（`done` / `cancelled`，含实例级中止），未到终态为 `open`；草稿为 `draft`（`is_draft` 投影）。
- **删任务**：草稿可删（整棵草稿子树随 `parent_id` 外键级联，无实例无历史负担，审计 `task.delete`）；正式任务一律 409 `TASK_NOT_DELETABLE`（历史保留，不变量 24），终止走中止流程。
- **移除迭代（收口）**：迭代进入终态前，其下未终结任务必须显式转移或取消（不变量 10，由 workflow 迭代收口节点 `require_iteration_tasks_done` 拦截）。
- **迭代/任务成员**：`PUT /iterations/{id}/members`（`pm` / `tm` / `dev` / `test` / `watcher`）与 `PUT /tasks/{id}/members`（`member` / `watcher`）整组替换；成员必须先是产品成员（`validateMemberProduct`），任务成员还须属于任务所属迭代（`validateTaskMemberIteration`）；负责人单独列示、不能作为任务成员；负责人变更时原负责人自动转为成员，新负责人若原为成员 / 跟踪者自动移出成员；迭代至少保留一位 `pm`（`EnsureIterationPMRetained`），创建迭代未指定 PM 时 `EnsureIterationPMMember` 自动补创建人。任务级 `watcher`（含任务级 `member`）只是邮件订阅标记，不影响读写；迭代 `watcher` 为访客只读：`canWorkTaskIn` / `canWorkIterationIn` / `canManageIteration` / `canCreateTaskInIteration` / `ReviewStep` / `ReviewTaskCancel` 均对迭代跟踪者返回 403；迭代 PM 与测试经理（`tm`）可编辑本迭代全部任务并管理成员，迭代 `dev` / `test` 须命中任务编辑身份才可编辑对应任务，否则页面只读。审计 `iteration.members.set` / `task.members.set`。
- **当前迭代（个人偏好）**：每人至多一条「当前迭代」，登录后控制台首页直接渲染该迭代看板，省去「产品 → 迭代」逐级点击。设置时校验对该迭代所属产品可见（非成员 404）且迭代非终态；取消幂等。迭代被删除时随外键级联清理；若已失去可见性（成员被移除），读接口按「未设置」返回而不报错。

## 数据

M1 新建迁移：

- `iterations`：`id` / `product_id` / `name` / `goal` / `number`（`CHK-IT<n>`）/ `starts_on` / `ends_on` / `status` / `workflow_instance_id` / 时间戳；`(product_id, number)` 唯一；名称 / 目标 / 计划日期可改，编号与 `workflow_id`（生命周期模板）创建时固化。
- `tasks`：`id` / `product_id` / `iteration_id` / `number`（多级）/ `parent_id` / `title` / `description` / `kind` / `assignee_id` / `priority` / `workflow_id` / `iteration_node_id`（归属迭代节点，0047，默认空 = 未归属）/ `starts_on` / `ends_on`（计划起止日期，可空，0037 追加）/ `workflow_instance_id` / `is_draft`（0023）/ 时间戳；编号不可变（草稿以 `draft:<id>` 占位，转正时改写为正式编号）。
- `task_cancel_requests`（0023）：`task_id` / `reason` / `requested_by` / `status`（`pending` / `approved` / `rejected`）/ `decided_by` / `comment` / `decided_at` / `created_at`；中止请求与审批留痕。
- `iteration_members`（0037）：`iteration_id` + `user_id` 联合主键 / `role`（`pm` / `dev` / `test` / `watcher`）/ `created_by` / `created_at`；成员须先是产品成员（产品隔离唯一依据）；至少保留一位 `pm`。
- `task_members`（0037）：`task_id` + `user_id` 联合主键 / `role`（`member` / `watcher`）/ `created_by` / `created_at`；成员须先是产品成员。
- `workflow_instances.cancelled_at`（0023）：实例级中止时间（NULL = 未中止），由引擎 `Cancel` 置位、app 层写回。
- `task_modules`：`task_id` + `module_id` 联合主键；模块必须与任务同产品（不变量 2）。
- `user_current_iterations`（0010）：`user_id` 主键（每人一条）/ `iteration_id`（外键级联删除）/ `updated_at`。
- 编号分配：用 Postgres sequence 或计数器表按「产品（顶层任务）/ 父任务（子任务）」维度单调递增，**永不复用、永不重排**（不变量 3）。
- `iteration_providers`（0013，归 integration 模块）：迭代级 provider 绑定，`iteration_id` 外键级联；详情见 [integration.md](integration.md)「M5 增量」。

> 工作流实例与节点状态表归 workflow 模块，本模块只存外键 `workflow_instance_id`。

## 不变量（本模块保证）

- 任务 `product_id` = 迭代 `product_id`；`TaskModule` 的模块与任务同产品（不变量 2）。
- 编号唯一、不可变、不复用；父子关系不可变（不变量 3）。
- 任务只创建在 `allows_task_kinds` 白名单包含该类型的迭代节点（不变量 5；`allows_task_creation: true` 是「全部类型」的语法糖）；草稿任意阶段可建但只能在允许节点转正；`bug` 只能作为一级任务、不可拆解。
- 草稿不占编号、不实例化、不进收口统计；转正整树取号（不变量 23）。
- 正式任务不可删除，终止只能经「请求 → 审批 → 引擎中止」（不变量 24）。
- 一个任务一个负责人；父任务负责人收口（不变量 4）。
- 任务深度 ≤ 3（不变量 1）；模块深度 ≤ 5 归 catalog。
- 任务进入终态前全部子任务 `done`（不变量 9，由 workflow `require_children_done` 拦截，本模块提供子任务终结状态查询）。
- 迭代收口前未终结任务须转移/取消；终态后不可回退（不变量 10 / 11）。
- 迭代任务可归属本迭代流程模板中的一个生命周期节点（`iteration_node_id`，单值、可选，默认未归属；非空须是模板内节点）；节点通过要求归属该节点的全部正式任务终结（`done` / `cancelled`），未归属任务不阻塞任何节点（不变量 26，节点收口输入由本模块提供）。
- 迭代成员与任务成员须先是产品成员；迭代至少保留一位 `pm` 角色；`watcher`（跟踪者）为访客权限，只读、不可写、不可审批（跟踪者只读由 `canWorkTaskIn` / `canWorkIterationIn` / 审批入口统一拦截）。
- 同产品可多 `active` 迭代并行（不变量 12）。

## 验收标准

- [ ] 建迭代返回 `CHK-IT<n>`，并可见起始阶段 `ready`；并发建任务编号不重复。
- [ ] 子任务编号 `CHK-12.3` 正确延伸，深度 > 3 被拒（422 `TREE_DEPTH_EXCEEDED`）。
- [ ] 非允许建任务的阶段建**正式**任务返回 409 `STAGE_NOT_ALLOW_TASK`；同阶段建草稿成功且无编号。
- [ ] 草稿在允许节点转正后取号、可推进；非允许阶段转正返回 409；草稿可随意删除（整棵草稿子树）。
- [ ] 正式任务删除返回 409 `TASK_NOT_DELETABLE`；中止请求待审批时不可重复发起（409 `CANCEL_REQUEST_PENDING`）；批准后任务状态为 `cancelled` 且节点状态保留。
- [ ] 跨产品/跨迭代挂子任务、模块被拒。
- [ ] 任务状态与工作流终态一致：终态 `done`，未到终态 `open`。
- [ ] 任务可设置 / 修改所属节点且默认未归属；所属节点只能是本迭代流程节点；迭代节点在归属任务未终结前不能通过，归属任务全部 `done` / `cancelled` 后不再阻塞。
- [ ] 测试全绿（含编号并发、收口拦截的集成测试）。

## 任务拆解

1. `migrations/0005_planning.sql`：建 `iterations` / `tasks` / `task_modules` + 编号序列/计数器表。
2. `internal/store`：planning 相关 sqlc 查询（全部带产品成员过滤），编号分配函数（事务内取号）。
3. `internal/domain/planning` 补充：编号分配与延伸的领域服务、子任务模板/模块继承校验。
4. `internal/app/planning`：建迭代（+ workflow 实例化）、建任务/拆子任务、指派、模块关联的用例编排（事务 + 审计 + 不变量校验）。
5. 跨模块：与 workflow 约定「创建实例」「查当前节点 allows_task_kinds 白名单」「查子任务终结状态」的接口。
6. `internal/api`：上表 REST 端点 + DTO；`STAGE_NOT_ALLOW_TASK`/`TREE_DEPTH_EXCEEDED` 等错误码映射（见 [mcp.md](../domain/mcp.md)）。
7. `internal/mcp`：`create_iteration` / `create_task` / `decompose_task` / `assign_task` / `link_module` / 列表与详情读工具。
8. 集成测试：编号并发安全、拆解边界、跨产品拒绝、收口约束。
9. 文档：验收后更新 `docs/modules/README.md` 状态。

## 开放问题

- 编号分配用 Postgres sequence 还是显式计数器表？→ 任务 1/2 评估（sequence 简单但「父任务内递增」需每行一个序列或计数器行）。
- 任务允许更换所属迭代（编号不变，model.md 允许）的 UI/MCP 入口是否在 M1 做？→ M1 先支持，作为独立用例。
