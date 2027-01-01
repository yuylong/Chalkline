-- 任务归属迭代生命周期节点（Issue #51，docs/domain/model.md「Task」/不变量 26）：
-- tasks.iteration_node_id 关联所属迭代流程模板里的节点 id（节点定义在 workflow_instances.definition JSON 内，
-- 因此不建外键，合法性由 app 层按迭代流程实例定义校验）；空串 = 未归属任何节点（默认），
-- 未归属任务不阻塞任何迭代节点。

-- +goose Up
ALTER TABLE tasks
    ADD COLUMN iteration_node_id TEXT NOT NULL DEFAULT '';

CREATE INDEX idx_tasks_iteration_node ON tasks(iteration_id, iteration_node_id)
    WHERE iteration_node_id <> '';

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
