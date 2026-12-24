-- 节点文件备份（台账型）：挂在迭代 / 任务的流程节点上，可多份、随时追加，
-- 不参与评审轮次与门禁判定，仅作为资料备份（不变量 25）。
-- 文件字节落本地磁盘卷（CHALKLINE_FILE_STORAGE_DIR），本表只存元数据与存储键。
-- +goose Up
CREATE TABLE node_files (
    id           TEXT        PRIMARY KEY,
    instance_id  TEXT        NOT NULL REFERENCES workflow_instances(id) ON DELETE CASCADE,
    node_id      TEXT        NOT NULL,
    filename     TEXT        NOT NULL CHECK (btrim(filename) <> ''),
    content_type TEXT        NOT NULL DEFAULT 'application/octet-stream',
    size_bytes   BIGINT      NOT NULL CHECK (size_bytes >= 0),
    sha256       TEXT        NOT NULL,
    storage_key  TEXT        NOT NULL UNIQUE,
    uploaded_by  TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX node_files_instance_node_idx ON node_files (instance_id, node_id, created_at);

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
