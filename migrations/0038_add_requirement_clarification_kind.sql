-- 追加内置材料类型「需求澄清」：单份型，承载需求澄清阶段的结论文档。
-- 与 0031 一致：内置类型由迁移 seed，不可删除，可归档。
-- +goose Up
INSERT INTO artifact_kinds (key, label, providers, multi, builtin) VALUES
    ('requirement_clarification', '需求澄清', ARRAY['outline','inline','url','file'], false, true)
ON CONFLICT (key) DO NOTHING;

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
