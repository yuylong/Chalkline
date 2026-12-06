-- 台账型材料（如会议纪要 meeting_minutes）：同 (instance, node, kind) 允许多行，
-- 每次提交追加一条（entry_no 递增），既有条目与既有审批都不受影响。
--
-- 单份类型语义不变：ReplaceArtifact 仍是「归档旧行 → 删除 → 插入」，
-- 新行 entry_no 恒为 1；唯一键加上 entry_no 后单份类型的约束依然成立。
--
-- 说明：kind 是否多份由领域层 workitem.ArtifactKind.Multi() 判定；
-- 若某类型未来从多份改回单份，需先清理该类材料的额外条目（配置化后再约束）。
-- +goose Up
ALTER TABLE artifacts ADD COLUMN entry_no INT NOT NULL DEFAULT 1;

-- 0006 的唯一键是内联 UNIQUE(instance_id, node_id, kind)，名称由 PG 生成；
-- 这里按列集合查找并删除，避免依赖具体约束名。
-- 块内含分号，必须用 goose 的 StatementBegin/End 包裹，否则会被按 ";" 截断。
-- +goose StatementBegin
DO $$
DECLARE
    cname text;
BEGIN
    SELECT conname INTO cname
    FROM pg_constraint
    WHERE conrelid = 'artifacts'::regclass
      AND contype = 'u'
      AND conkey = ARRAY[
          (SELECT attnum FROM pg_attribute WHERE attrelid = 'artifacts'::regclass AND attname = 'instance_id'),
          (SELECT attnum FROM pg_attribute WHERE attrelid = 'artifacts'::regclass AND attname = 'node_id'),
          (SELECT attnum FROM pg_attribute WHERE attrelid = 'artifacts'::regclass AND attname = 'kind')
      ]
    LIMIT 1;
    IF cname IS NOT NULL THEN
        EXECUTE format('ALTER TABLE artifacts DROP CONSTRAINT %I', cname);
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE artifacts ADD CONSTRAINT artifacts_instance_node_kind_entry_key
    UNIQUE (instance_id, node_id, kind, entry_no);

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
