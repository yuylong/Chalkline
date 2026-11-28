-- 材料暂存（草稿）：文档可能很长，一次写不完，允许先在节点里存草稿、反复修改，
-- 想好后再正式提交（docs/domain/workflow.md「材料暂存」）。
--
-- 语义：
--   * 草稿按「人」私有：同 (instance, node, kind) 每人一份，互不覆盖——
--     几个人同时在同一节点写文档时，谁的草稿都不影响别人；
--   * 草稿不是材料：不参与门禁判定、不出现在成果物列表与评审视图里；
--   * 正式提交（submit/attach）成功后，本人同 (node, kind) 的草稿在提交事务内删除。
--
-- 与 artifacts 的关系：artifacts 仍是「生效材料」，唯一键 (instance, node, kind)
-- 决定同一类型最终只有一份（后提交者取代先提交者，旧版归档到 artifact_versions）。
-- +goose Up
CREATE TABLE artifact_drafts (
    id          TEXT        PRIMARY KEY,                          -- artd_ 前缀
    instance_id TEXT        NOT NULL REFERENCES workflow_instances(id) ON DELETE CASCADE,
    node_id     TEXT        NOT NULL,
    kind        TEXT        NOT NULL,                             -- 材料类型（workitem.ArtifactKind）
    provider    TEXT        NOT NULL DEFAULT 'inline',            -- 来源（workitem.ArtifactProvider）
    url         TEXT        NOT NULL DEFAULT '',
    external_id TEXT        NOT NULL DEFAULT '',
    title       TEXT        NOT NULL DEFAULT '',
    content     TEXT        NOT NULL DEFAULT '',                  -- 草稿正文（可为空：允许写一半）
    created_by  TEXT        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (instance_id, node_id, kind, created_by)               -- 同人同节点同类型仅一份
);

CREATE INDEX idx_artifact_drafts_instance_user ON artifact_drafts(instance_id, created_by);

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
