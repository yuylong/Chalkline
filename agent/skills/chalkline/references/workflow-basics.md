# Chalkline 概念速查

供 Agent 判断「用户这句话对应哪个工具」，不替代 [docs/domain/model.md](../../../docs/domain/model.md)。

## 层级

```
产品（隔离单位，成员才能看见）
 └── 迭代（一条完整生命周期：调研 → 规划 → 拆解 → 研发 → 测评 → 发布 → 总结）
      └── 任务（多级树，最多 3 层，唯一负责人，跑自己的任务流）
```

- **迭代**承载生命周期；产品只是迭代的序列，本身不跑流程。
- **模块**是任务的分类标签（多对多），不是容器；一个任务可跨多个模块。

## 节点与状态

`pending` → `ready` → `in_progress` → `awaiting_review` → `passed`（或 `rejected` 回到 in_progress）

- `ready` 才能开始；开始用 `start_step`，提交用 `submit_step`。
- 无门禁的节点提交即通过；有门禁的节点提交后进入等待评审。

## 材料

`kind` + `provider` + `url`/`externalId`，例如 `{kind: "pr", provider: "git", url: "..."}`。没有外部工具时用 `inline` 附一段说明。**只挂引用，不贴正文。**提交前用 `kind: pre_review` 挂一份自查报告（inline，逐项对照门禁要求给结论与证据）——它是材料不是审批，帮评审人聚焦用。报告可以自己写，也可以调 `chalkline_generate_pre_review` 让平台 BYOK 模型生成（平台未配置模型时返回 `LLM_NOT_CONFIGURED`）。**会议纪要（`meeting_minutes`）是台账型**：同节点可多份，每次提交追加一条，不会覆盖上一份、也不会作废审批。

材料可带 `summary`（纯文本 ≤300 字，列表三行预览）：本地 Agent 自己写好后直接上传；不想写时在 `chalkline_submit_step` 里传 `generateSummary: true`，平台会为未带摘要的 inline 材料代劳（已有摘要不会被覆盖，模型不可用时降级为无摘要、不阻断提交）。

- 需求澄清节点的结论文档用 `kind: requirement_clarification`（单份型，允许 outline / inline / url / file）；不要用 `intermediate_doc`（台账型，过程临时记录，不参与评审轮次）。

- 修改已有材料用 `chalkline_update_artifact(artifactId, artifact)`：仅节点尚未通过审批且尚无审批记录时允许，且修改人须是材料作者、产品 `owner` 或 `admin`；`kind` 不可改，实质变更会归档旧版。
- 节点被驳回（`rejected`）后，可从 `get_task` / `get_iteration` 的 `artifactHistory` 取归档 `artifactId`，用 `chalkline_copy_artifact` 拷贝为当前轮次的新材料（拷贝后作者为操作者），再 `chalkline_update_artifact` 修改后重新 `submit_step`。

## 任务拆解

- **正式任务**只能建在 `allows_task_kinds` 白名单包含该类型的节点：默认「任务拆解」全类型、「研发」`[dev, bug]`、「测试设计」`[test]`、「测评」`[bug]`。
- 阶段未到但想先记录规划：用 `chalkline_create_task(draft=true)` 建**草稿**（不占编号、不进流程）；等走到允许节点再用 `chalkline_promote_task` 转正（整棵草稿树一并转正）。草稿可随意删除。
- 一级任务 `CHK-12`，二级 `CHK-12.3`，最多到三级；**不能跨迭代拆**，父子关系不可改。
- 二/三级子任务是纯开发拆解（实现切片），测试设计/测试执行在一级任务上做。
- 拆解用 `chalkline_decompose_task` 批量创建，父任务负责人负责收口；草稿父任务拆出的子任务一律是草稿。
- 父任务终态要等所有子任务终结（`done` 或经中止 `cancelled`），叶子任务才是真正执行单元。

## 任务终止

- **正式任务不可删除**。要终止须发起中止：`chalkline_request_task_cancel(taskId, reason)`（理由必填）→ 由产品 owner / pm / admin 用 `chalkline_review_task_cancel` 审批。
- 批准后任务状态为 `cancelled`（节点状态保留，历史留痕）；驳回必填理由，可修正后重新发起。
- 同一任务同时只能有一条待审批的中止请求（409 `CANCEL_REQUEST_PENDING`）；草稿任务直接删除即可，无需中止。

## 缺陷（bug）

- 测试/使用中发现的缺陷建 `kind=bug` 的一级任务（`chalkline_create_task`），**不可拆解、不能挂为子任务**；优先级即严重度。
- 默认走「缺陷修复」模板：修复 → 回归验证（`qa` 审批 + `test_execution` 材料）→ 完成。
- 溯源写进描述（引用原任务编号）并挂同一模块；发布节点会等全部任务（含 bug）终结才放行。

## 并行

- 工作流是 DAG：一个节点多条出边即并行，多前驱节点要**全部通过**才放行（AND 汇合）。
- 并行时 `get_next_action` 可能同时返回多个 `ready` 节点；先问用户做哪条，不替人选。
- 一条分支被驳回**不影响**其他分支；不要说「整个迭代卡住了」。
- 汇合点之前，缺少的那条分支会阻塞汇合节点，但不阻塞另一条分支的推进。

## 权限

- 只能看到自己加入的产品；非成员访问返回 `404`。
- 产品角色 `owner` / `member` / `guest`；`guest` 只读。
- 审批必须是门禁声明角色的持有者。提交人本人是合格评审人时也**不能经 MCP 直接通过**——评审通过（`approve`）只能在控制台界面由评审人点击确认（线下讨论评议后），MCP 的 `review_step` 仅支持驳回（必填理由），传 `approve` 返回 `403 MCP_APPROVE_FORBIDDEN`。
