-- 追加内置材料类型「中间文档」：台账型，同节点可多份，过程结果随时追加。
-- 与 0031 一致：内置类型由迁移 seed，不可删除，可归档。
-- +goose Up
INSERT INTO artifact_kinds (key, label, providers, multi, builtin) VALUES
    ('intermediate_doc', '中间文档', ARRAY['outline','inline','url','file'], true, true)
ON CONFLICT (key) DO NOTHING;

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
