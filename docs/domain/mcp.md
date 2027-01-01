# MCP 接口契约

Chalkline 通过 MCP over HTTP 暴露工具，编码 Agent 用它读流程、推进工作项。**工具只做协议转换，规则在领域层。**

端点：`POST /mcp`（streamable HTTP），鉴权：`Authorization: Bearer <PAT>`。

传输层约定：streamable HTTP 的响应为 SSE，nginx 反代 `/mcp` 必须关闭响应缓冲（`proxy_buffering off`）并拉长读超时；工具集静态，服务端声明 `tools.listChanged=false`，协议 2026-07-28 客户端不会开启 `subscriptions/listen` 长连接。

## 核心设计：下一步是查出来的，不是猜出来的

Agent 每轮先调 `chalkline_get_next_action`，服务端返回结构化结论。三种情况：

| `status` | 含义 | Agent 该做什么 |
| --- | --- | --- |
| `ready` | 下一步可开工 | 直接执行，完成后调 `submit_step` |
| `in_progress` | 当前节点已开始未提交 | 继续做完再提交 |
| `awaiting_review` | 已提交，等评审 | 停止推进，向人报告等谁批 |
| `blocked` | 前置条件不满足 | 按 `blockers[]` 逐条处理，不得跳过 |
| `done` | 已到终态 | 结束 |

这条契约替代了「在聊天框里推着 AI 走」：Agent 不需要被反复告知做到哪了，状态在平台里。

## 工具清单

### 读

| 工具 | 说明 |
| --- | --- |
| `chalkline_whoami` | 当前身份、角色、可见产品 |
| `chalkline_list_products` | 产品列表（含迭代数、任务统计），支持 `q` 搜索 / `status` 过滤 / `limit`+`offset` 分页（M3） |
| `chalkline_get_product` | 产品详情：模块树、产品文档、默认工作流 |
| `chalkline_list_iterations` | 迭代列表，可按产品与状态过滤 |
| `chalkline_get_iteration` | 迭代详情：当前节点、provider 绑定、**材料清单（inline 含正文）与审批时间线（含驳回理由）**。支持 `detail=summary|full`（默认 `summary`，见返回契约） |
| `chalkline_get_artifact` | 读取某节点当前生效的材料：inline 返回正文，外部 provider 返回 URL 与提交时快照；均含 `summary`（纯文本摘要，≤300 字）。台账型材料（如 `meeting_minutes`）有多份时返回最新一条，全量清单见 `get_task` / `get_iteration` 的 `artifacts`（带 `entryNo`）。默认 `detail=full`；`detail=summary` 省略正文与快照 |
| `chalkline_list_tasks` | 任务列表，可按迭代、模块、负责人、状态过滤 |
| `chalkline_get_task` | 任务详情：子树、关联模块、工作流节点状态、材料、审批、流程记录票（`ticket`）。支持 `detail=summary|full`（默认 `summary`，见返回契约） |
| `chalkline_get_next_action` | **当前工作项下一步与阻塞原因** |
| `chalkline_get_workflow` | 模板定义 + 本实例各节点状态 |
| `chalkline_list_workflows` | 可用模板列表（按 scope 过滤，含内置模板） |
| `chalkline_get_pending_reviews` | 我是评审人、待我确认的门禁；条目含 `awaitingSince` 与 `overdue`（超过评审 SLA，M3） |
| `chalkline_list_my_work_items` | 我提交/我负责/待我审批/我参与的工作项聚合：可见产品内的迭代与任务（含 `myRole` 与 `lastActedAt`，迭代附 `currentNodes`）。可选 `productId`（默认可见产品全量）、`scope`（`iteration`/`task`/`all`，默认 `all`）、`status`（`open`/`all`，默认 `open`） |
| `chalkline_list_product_members` | 产品成员与各自的产品角色 |
| `chalkline_list_iteration_members` | 迭代成员与角色（`pm` / `dev` / `test` / `watcher` 跟踪者只读） |
| `chalkline_list_task_members` | 任务成员与角色（`member` / `watcher` 跟踪者只读） |
| `chalkline_get_iteration_providers` | 迭代 provider 绑定（成果物 / 流程记录 / 代码库）与冻结状态 |

### 写

| 工具 | 说明 | 权限 |
| --- | --- | --- |
| `chalkline_create_iteration` | 建迭代（一条新生命周期），指定模板、`providers`（成果物必选且唯一，流程记录可选，代码库可选可多个）与可选 `members`（`pm` / `dev` / `test` / `watcher`；未指定 PM 时创建人自动补为 PM） | pm |
| `chalkline_update_iteration` | 改迭代基本信息：名称、目标（简介）、计划日期（未传字段保持原值）；编号与生命周期模板不可改 | 迭代 PM 成员 / 产品成员持 pm / admin |
| `chalkline_set_iteration_members` | 整组替换迭代成员：角色为 `pm` / `dev` / `test` / `watcher`（跟踪者，访客只读）；至少保留一位 PM，成员须已是产品成员 | 迭代 PM / 产品 owner / pm / admin |
| `chalkline_set_iteration_providers` | 整组替换迭代 provider 绑定（结构配置；已提交成果物后 `409 PROVIDERS_LOCKED`） | pm / 产品 owner |
| `chalkline_set_iteration_provider_credential` | 轮换 provider 写权限凭据（token / 用户名密码；加密落库、永不回显；**不受冻结限制**） | pm / 产品 owner |
| `chalkline_create_task` | 建任务：`kind`（`bug` 只能作为一级任务）、父任务、多个模块、可选 `memberIds`（任务成员，初始 `member`，须为所属迭代成员）、可选 `iterationNodeId`（归属迭代生命周期节点，须属本迭代流程节点；默认空 = 未归属）、可选计划起止日期（`startsOn` / `endsOn`，YYYY-MM-DD），返回分配的多级编号；`draft=true` 任意阶段可建草稿（不占编号、无工作流实例，转正后才取号） | pm / admin；迭代成员（非跟踪者）可建本迭代顶层任务 |
| `chalkline_update_task` | 修改任务字段：标题、描述、优先级、负责人、归属迭代节点（`iterationNodeId`，空串清空为未归属）、计划起止日期（`startsOn` / `endsOn`，YYYY-MM-DD，空串清空）；未传字段保持原值；编号/父子/所属迭代不可改；负责人变更时原负责人自动转为任务成员，新负责人若原为成员 / 跟踪者自动移出成员 | 任务负责人 / 迭代 PM / 产品 owner / pm / admin |
| `chalkline_set_task_members` | 整组替换任务成员：角色为 `member`（协作）/ `watcher`（跟踪者，访客只读）；成员须已是产品成员且属于任务所属迭代，负责人不能作为成员 | 任务负责人 / 迭代 PM / 产品 owner / pm / admin |
| `chalkline_decompose_task` | 拆解为子任务（批量），返回 `CHK-12.3` 形式的编号；草稿父任务拆出的子任务一律是草稿 | 任务负责人 / pm |
| `chalkline_promote_task` | 草稿转正：对草稿链顶端的草稿调用，整棵草稿子树一并转正；当前阶段须允许子树内全部类型（否则 `409 STAGE_NOT_ALLOW_TASK`） | pm / admin |
| `chalkline_assign_task` | 指派负责人 | pm / 任务负责人 |
| `chalkline_request_task_cancel` | 发起任务中止请求（理由必填；正式任务不可删除，中止是唯一终止出口；同一任务同时至多一条待审批，`409 CANCEL_REQUEST_PENDING`） | 任务负责人 / pm |
| `chalkline_review_task_cancel` | 审批中止请求：approve 经引擎置位实例级中止（任务转 `cancelled` 终态）；reject 必填理由 | 产品 owner / pm / admin |
| `chalkline_create_module` | 在产品下新建模块（可指定父模块形成子树）；同级名唯一，超深报错 | 产品成员持 pm / 产品 owner / admin |
| `chalkline_link_module` | 增删任务与模块的关联 | pm / 任务负责人 |
| `chalkline_update_module` | 更新模块基本信息：功能简介、技术栈、责任人、开发者、测试者（整组替换语义，不改名/不移动） | pm 产品成员 / 产品 owner / admin |
| `chalkline_start_step` | 开始当前可执行节点 | 任务负责人 |
| `chalkline_submit_step` | 提交节点，**推进节点状态**并携带材料与说明：单份型材料按 kind 覆盖（实质替换作废该节点既有审批），台账型追加；`generateSummary=true` 时由平台大模型为未带 `summary` 的 inline 材料生成摘要 | 任务负责人 |
| `chalkline_attach_artifact` | 挂接材料引用，**只改材料集合、不推进状态**：`provider` + `url`/`externalId`，或 `inline` 内容；单份型同 kind 覆盖或 `awaiting_review` 下补挂新单份类型会作废该节点既有审批，台账型只追加；可带 `summary` 摘要 | 任务负责人 |
| `chalkline_update_artifact` | 修改当前生效材料（按 `artifactId`）：仅节点尚未通过审批且尚无审批记录；修改人限材料作者、产品 `owner`、`admin`；`kind` 不可改；实质变更归档旧版，仅改摘要不换版 | 任务负责人 / 材料作者 / 产品 owner / admin |
| `chalkline_copy_artifact` | 拷贝归档材料（`artifactId` 取自 `artifactHistory`）为当前轮次的新材料；仅 `rejected` 节点允许，拷贝后作者为操作者 | 任务负责人 |
| `chalkline_generate_pre_review` | 用平台 BYOK 大模型生成 AI 预评审报告并作为 `pre_review` 材料挂到节点（材料非审批，不改变节点状态）；模型未配置返回 `LLM_NOT_CONFIGURED` | 任务负责人 |
| `chalkline_review_step` | 门禁驳回（**仅支持 `reject`**，驳回必填理由）。评审通过（`approve`）只能在控制台界面由评审人点击确认，MCP 传 `approve` 返回 `403 MCP_APPROVE_FORBIDDEN` | 门禁 `roles` 声明角色的成员（`admin` 恒可）；提交人本人为合格评审人时可自审，同样需在控制台界面点击通过 |
| `chalkline_update_product` | 修改产品基本信息：名称、描述、默认迭代/任务工作流、按任务类型的默认任务流，或归档；未传字段保持原值，产品 `key` 不可改 | 产品 `owner` / `admin` |
| `chalkline_upsert_product_member` | 加入成员或调整产品角色（`owner` / `member` / `guest`） | 产品 `owner` / `admin` |
| `chalkline_remove_product_member` | 移除成员，要求其未终结任务已转派 | 产品 `owner` / `admin` |
**跟踪者（`watcher`）** 为访客权限：只读、不可写、不可审批（`review_step` / 审批入口返回 403）。
权限列与 [model.md](model.md) 的对象级权限表一致，在服务端强制执行：越权写返回 `403`，访问未加入的产品返回 `404`；`get_next_action` 对无权执行的成员不返回该工具。
节点写工具（`start_step` / `submit_step` / `attach_artifact` / `update_artifact` / `copy_artifact` / `review_step`，以及 `generate_pre_review` 的 `result`）同 `get_task` / `get_iteration` 一样支持 `detail=summary|full`，默认 `summary`（见返回契约）。

**材料来源受迭代绑定约束**（不变量 22）：材料提交时 `provider=inline` 表示内容交给 Chalkline，由绑定的成果物 provider 决定落点（外部 provider 只回填摘要与链接）；`pr` 必须来自绑定的代码库；附件（`file` / `url`）不受限。来源与绑定冲突时 `submit_step` / `attach_artifact` 返回 `422 INVALID_ARTIFACT_REF`。

## 返回契约

### `detail` 返回体分级（`summary` | `full`）

`chalkline_get_task` / `chalkline_get_iteration` 与节点写工具 `chalkline_start_step` / `chalkline_submit_step` / `chalkline_attach_artifact` / `chalkline_update_artifact` / `chalkline_copy_artifact` / `chalkline_review_step` / `chalkline_generate_pre_review`（`result` 字段）支持可选入参 `detail`：

- `detail=summary`（默认）：节点写工具返回 `node`（`id`/`name`/`status`/`version`）+ `gate`（`passed`/`approvals`/`approvalsNeeded`/`missingArtifacts`/`pendingRejects`/`childrenBlocked`/`iterationBlocked`）+ `nextActions`（同 `get_next_action` 的 `nextActions`）+ `approvalsReset`（本次写材料是否真正作废了节点既有审批）与 `resetScope`（作废时为 `node`，未作废时省略）；`get_task` / `get_iteration` 返回任务/迭代基础字段 + 工作流摘要（`workflowId`/`scope`/`status`/`terminal`/`progressPct`/`currentNodes`）+ `nextActions` + `permissions`。**不含** `instance.nodes` 全量、材料正文、`artifactHistory` / `approvalHistory`。
- `detail=full`：保持原有全量结构（全部节点、材料含 inline 正文、审批与历史轮次），仅用于控制台/排障，**Agent 默认不要用**。
- 其他取值返回 `422` 错误包络，`message` 指出应为 `summary` / `full`。

`chalkline_get_artifact` 用于读取单份材料正文，默认仍为 `full`；`detail=summary` 只回引用元数据，省略 `content` 与 `snapshot`。

### `chalkline_get_next_action`

```json
{
  "workItem": { "type": "task", "id": "tsk_7f3a", "title": "工作流引擎状态判定" },
  "currentNodes": [
    { "id": "spec", "name": "规格编写", "status": "in_progress" }
  ],
  "status": "blocked",
  "nextActions": [
    {
      "nodeId": "spec",
      "tool": "chalkline_submit_step",
      "blockers": [
        { "type": "artifact_missing", "kind": "spec", "message": "需上传规格文档" },
        { "type": "approval_missing", "required": 1, "current": 0, "roles": ["reviewer"] },
        {
          "type": "pending_reject",
          "reviewer_id": "u_31",
          "comment": "跟 Jira 的对比还需要加强",
          "rejected_at": "2026-11-28T03:12:44Z",
          "message": "评审人 u_31 驳回：跟 Jira 的对比还需要加强"
        }
      ]
    }
  ],
  "allowedActions": ["chalkline_attach_artifact"]
}
```

`status` 为 `ready` 时各 `nextActions[].blockers` 为空数组，Agent 可直接调用对应的 `tool`。**并行分支时 `currentNodes` 与 `nextActions` 返回多个条目**：先向用户逐条报告分支状态，由人选择推进哪条，不替人排序；串行模板时数组长度恒为 1。

`pending_reject` blocker 携带 `comment`（驳回理由原文）与 `rejected_at`：Agent 直接据此修订，**不需要人转述驳回原因**。

`assigned_tasks_not_done` blocker 表示归属本迭代节点的任务尚未全部终结（不变量 26）：携带 `count`（未终结数）与 `task_ids`（供控制台 / Agent 跳转），先完成或中止这些任务后再提交节点；未归属任何节点的任务不阻塞节点。

### 门禁未通过

```json
{
  "error": {
    "code": "GATE_BLOCKED",
    "message": "节点 review 的门禁未满足",
    "hint": "门禁尚未通过：还缺 2 个有效审批且缺少材料 test_report；请联系可审批人 u_12 / u_31 审批，并先挂齐材料",
    "details": {
      "node": "review",
      "missingApprovals": 2,
      "missingArtifacts": ["test_report"],
      "eligibleReviewers": ["u_12", "u_31"]
    },
    "docs": "docs/domain/workflow.md#gate"
  }
}
```

### `chalkline_list_my_work_items`

```json
{
  "items": [
    {
      "type": "iteration", "id": "itr_1", "productId": "prd_1",
      "number": "CHK-IT1", "name": "竞品调研", "status": "active",
      "currentNodes": [{ "id": "spec", "name": "规格", "status": "awaiting_review" }],
      "myRole": "submitter", "lastActedAt": "2026-12-24T06:00:00Z"
    },
    {
      "type": "task", "id": "tsk_1", "productId": "prd_1", "iterationId": "itr_1",
      "number": "CHK-12", "title": "工作流引擎状态判定", "status": "open",
      "myRole": "assignee"
    }
  ]
}
```

`myRole` 取最高优先级关系：`assignee`（任务负责人）> `submitter`（audit_logs 中提交过材料）> `reviewer`（已评审或当前待我评审）> `member`（可见产品成员）。`lastActedAt` 为该操作者在工作项上最近一次审计动作时间（UTC ISO 8601），无动作时省略。`scope=all` 返回迭代与任务；`status=open`（默认）只返回非终态（迭代 `planned`/`active`，任务 `open`/`draft`）。不传 `productId` 时聚合可见产品；显式传不可见产品返回 `404`。

## 错误码

| code | HTTP | 触发 |
| --- | --- | --- |
| `NOT_READY` | 409 | 前驱节点未完成时调 `start_step` |
| `STAGE_NOT_ALLOW_TASK` | 409 | 当前迭代阶段不允许创建（或转正）该类型任务 |
| `GATE_BLOCKED` | 409 | 门禁未满足时调 `submit_step` |
| `INVALID_TRANSITION` | 409 | 节点状态不允许该操作 |
| `STATE_CONFLICT` | 409 | 节点状态已被并发修改（乐观锁冲突），刷新状态后重试 |
| `TASK_NOT_DELETABLE` | 409 | 正式任务不可删除；终止走中止流程（`request_task_cancel` → 审批） |
| `CANCEL_REQUEST_PENDING` | 409 | 该任务已有待审批的中止请求 |
| `WORKFLOW_IN_USE` | 409 | 工作流模板仍被产品作为默认模板引用，归档会让这些产品无法新建迭代 / 任务 |
| `ARTIFACT_MISSING` | 422 | 提交时缺必需材料 |
| `INVALID_ARTIFACT_REF` | 422 | 材料引用格式非法、类型未在注册表内，或 provider 与 kind 不匹配 |
| `LLM_NOT_CONFIGURED` | 503 | 平台 BYOK 大模型未配置（AI 摘要 / AI 预评审不可用），需管理员先配置 |
| `LLM_CALL_FAILED` | 502 | 大模型调用失败（上游错误，`message` 含原因） |
| `INTEGRATION_UNAVAILABLE` | 503 | 模板要求外部校验，但对应适配器未连通 |
| `TREE_DEPTH_EXCEEDED` | 422 | 模块 > 5 层或任务 > 3 层 |
| `ROLE_REQUIRED` | 403 | 角色不满足 |
| `MCP_APPROVE_FORBIDDEN` | 403 | 通过 MCP 调 `review_step` 评审通过（`approve`）；评审通过只能在控制台界面由评审人点击确认，MCP 仅开放驳回 |
| `NOT_FOUND` | 404 | 不存在或不可见 |

错误响应统一为 `{ "error": { "code", "message", "hint"?, "details"?, "docs"? } }`：

```json
{
  "error": {
    "code": "STAGE_NOT_ALLOW_TASK",
    "message": "当前阶段 竞品调研（节点 research_market）不允许创建 dev 类型任务，模板未在 allows_task_kinds 中声明该类型",
    "hint": "当前阶段「竞品调研」（节点 research_market）未开放任务创建（未声明 allows_task_kinds）；要创建 dev 类型任务，任务创建将在节点 breakdown 开放；可先推进当前节点，或先用 chalkline_create_task(draft=true) 建草稿任务、到该阶段再用 chalkline_promote_task 转正",
    "details": {
      "node": "research_market",
      "stage": "竞品调研",
      "kind": "dev",
      "allowedKinds": [],
      "unlocksAt": "breakdown"
    },
    "docs": "docs/domain/workflow.md#allows_task_kinds"
  }
}
```

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `code` | ✅ | 错误码（见上表）；按 `code` 处理，不要按文本匹配 |
| `message` | ✅ | 可直接展示给用户的错误描述 |
| `hint` | 可选 | 可直接转述给人的「下一步怎么办」一句话 |
| `details` | 可选 | 结构化数据，Agent 可编程消费 |
| `docs` | 可选 | 仓库内规则文档锚点，便于人查阅 |

常见错误码的 `details` 字段：

| code | details 字段 |
| --- | --- |
| `STAGE_NOT_ALLOW_TASK` | `node` / `stage` / `kind` / `allowedKinds`（当前阶段允许的任务类型）/ `unlocksAt`（该类型任务开放的第一个后续节点） |
| `INVALID_ARTIFACT_REF` | `kind` / `provider` / `allowedProviders`（该 kind 在当前迭代绑定下允许的来源）/ `bindingMode`（`bound` / `unbound_frozen` / `unbound_open`） |
| `GATE_BLOCKED` / `ARTIFACT_MISSING` | `node` / `missingArtifacts` / `eligibleReviewers`（门禁合格评审人）/ `childrenBlocked` / `iterationBlocked` |
| `ROLE_REQUIRED`（403） | `missingRole`（所需角色）/ `currentRoles`（当前账号全局角色） |

`hint` / `details` / `docs` 为可选字段，服务端按错误场景补充；客户端应兼容缺省，既有 `code` / `message` / `details` 字段语义不变。

## 交互示例

```
Agent: chalkline_get_next_action(taskId=tsk_7f3a)
   → status=ready, tool=chalkline_start_step
Agent: chalkline_start_step(taskId=tsk_7f3a)
   → 节点进入 in_progress
Agent: （编写规格，落库到 Document）
Agent: chalkline_attach_artifact(taskId=tsk_7f3a, artifact={kind:"pre_review", provider:"inline", content:"对照门禁逐项自查：…（固定结构见 Skill）"})
Agent: chalkline_submit_step(taskId=tsk_7f3a, artifacts=[{kind:"spec", provider:"outline", url:"https://outline.example.com/doc/spec-91"}])
   → status=awaiting_review, 需 1 名 reviewer（评审人同时可见 pre_review 自查报告）
Agent: 向人报告「规格已提交，等待 <姓名> 审批」
--- 评审人在控制台界面点击通过（线下讨论评议后；MCP 不支持 approve） ---
Agent: chalkline_get_next_action(taskId=tsk_7f3a)
   → status=ready, node=implement
```

## 约定

- 所有 ID 带类型前缀：`prd_` / `mod_` / `itr_` / `tsk_` / `wf_` / `doc_` / `usr_`。
- 任务编号（`CHK-12.3`）由服务端分配并返回，客户端不可指定、不可修改；草稿任务（`draft=true` 创建）无编号，转正（`promote_task`）时才分配。
- 列表接口一律分页，默认 50，上限 200。
- 写接口幂等：`submit_step` 重复提交同一节点返回当前状态而非报错。
- **材料摘要**：`submit_step` / `attach_artifact` 的 `summary` 由调用方（本地 Agent）自行生成后直接上传；若传 `generateSummary=true`，平台会为**未带 summary 的 inline 材料**调用 BYOK 模型生成摘要（已有摘要不被覆盖，模型不可用时降级为无摘要、不阻断提交）。
- **AI 预评审**：`chalkline_generate_pre_review` 由平台模型生成 `pre_review` 报告并挂为 inline 材料；它是材料不是审批（不计入 approvals、不改变节点状态）。模型未配置时返回 `503 LLM_NOT_CONFIGURED`。
- **材料写入语义二分**：`submit_step` **推进节点状态**，其 `artifacts` 与既有材料按 kind 合并（单份型同 kind 覆盖，台账型追加）；`attach_artifact` **只改材料集合、不推进状态**。单份型被实质替换（含 `awaiting_review` 下补挂新单份类型、改写既有单份材料）会作废该节点**全部**既有审批（节点级，归档到 `approval_history`）；返回体 `approvalsReset` / `resetScope`（`node`）告知是否真的作废了审批，未作废时 `approvalsReset=false`、省略 `resetScope`。
- `awaiting_review` 期间可补挂新类型材料；**修改既有单份材料**仅在节点尚未通过审批且尚无审批记录时允许，修改人限材料作者、产品 `owner`、`admin`，同轮改写覆盖本轮文档（不归档旧版，见 [workflow.md](workflow.md)「材料变更」）。**评审驳回时**本轮全部单份文档与该轮评审记录一并封存为历史轮次，后续提交进入新一轮（**评审通过时**本轮文档保留为最终成果，仍在成果物列表）。**驳回（`rejected`）节点**可用 `chalkline_copy_artifact` 把归档文档拷贝成当前轮次的新材料，拷贝后再用 `chalkline_update_artifact` 修改。**台账型材料**（`meeting_minutes` 等 `ArtifactKind.Multi()` 类型）不参与轮次（`round_no` 恒 0），同一节点可追加多份并可随时修改：`submit_step` / `attach_artifact` 只追加、不覆盖，也不作废审批；完全相同条目重复提交幂等忽略。
- 时间字段 ISO 8601 UTC。
- 工具名与参数一旦发布不得重命名，破坏性变更通过新工具名提供。
