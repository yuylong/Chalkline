# 错误处理

所有错误都返回结构化 `code` 与 `message`。按 code 处理，不要按文本匹配。

除 `code` / `message` 外，错误可能带可选字段：

- `hint`：可直接转述给人的下一步提示；
- `details`：结构化数据（如 `allowedKinds` / `unlocksAt` / `allowedProviders` / `bindingMode` / `missingArtifacts` / `eligibleReviewers` / `missingRole` / `currentRoles`），用于精确处理；
- `docs`：仓库内文档锚点，便于人查阅。

优先用 `hint` / `details` 向用户解释，不要重复相同的失败调用。

| HTTP | code | 含义 | 你该做什么 |
| --- | --- | --- | --- |
| 403 | `ROLE_REQUIRED` | 不持有该操作所需的角色（任务负责人 / owner / 门禁角色） | 告诉用户需要谁来做，**不要重试** |
| 404 | `NOT_FOUND` | 对象不存在，或你不是该产品成员 | 先 `whoami` 确认可见产品；提示加入产品，不要猜 ID |
| 409 | `NOT_READY` | 前驱节点未完成 | 说明还差哪个前驱节点，先去推进它 |
| 409 | `GATE_BLOCKED` | 门禁未满足 | 读 `blockers`：缺材料就挂材料，缺审批就说清找谁 |
| 409 | `STATE_CONFLICT` | 状态已被并发修改 | 重新 `get_next_action` 再决定，不要重复提交 |
| 409 | `STAGE_NOT_ALLOW_TASK` | 当前节点不允许建/转正该类型任务 | 正式任务说明流程走到哪个节点才能建；规划可先用 `create_task(draft=true)` 建草稿 |
| 409 | `TASK_NOT_DELETABLE` | 正式任务不可删除 | 说明终止须走中止流程：`request_task_cancel` → 审批 |
| 409 | `CANCEL_REQUEST_PENDING` | 该任务已有待审批的中止请求 | 告诉用户等待审批，不要重复发起 |
| 409 | `INVALID_TRANSITION` | 节点状态不允许该操作 | 重新读状态，按 `nextActions` 走 |
| 422 | `ARTIFACT_MISSING` | 提交时缺必需材料 | 按 `blockers` 列出的 `kind` 补挂 |
| 422 | `INVALID_ARTIFACT_REF` | 引用格式错或 provider 与 kind 不匹配 | 检查 URL 与 provider，`pr` 只能来自 `git`/`svn` |
| 422 | `TREE_DEPTH_EXCEEDED` | 模块 > 5 层或任务 > 3 层 | 建议合并子任务或另立一级任务 |
| 503 | `INTEGRATION_UNAVAILABLE` | 模板要求外部校验但适配器未连通 | 告知用户联系管理员，**不要反复重试** |

## 通用原则

1. **同一错误不重试超过一次**。重试只在 `STATE_CONFLICT` 时合理（先刷新状态）。
2. **不做兜底猜测**：报错信息不足以判断时，把原文摘要给用户，问怎么处理。
3. **不隐藏错误**：不要用「已完成」掩盖 409；门禁没通过就是没通过。
4. 用户坚持要做无权限的操作时，明确说明这是平台限制，不是你的疏忽。
