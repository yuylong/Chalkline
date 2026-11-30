-- 材料摘要：文档正文之外的纯文本短摘要，供节点详情列表做三行预览
-- （docs/domain/workflow.md「材料摘要」）。摘要不参与换版判定与门禁判定。
--
-- 历史轮次同样复制摘要字段，保持每轮数据完整；但控制台历史轮次只显示单行元数据，
-- 不展示摘要。草稿也保存摘要，方便长文档分次写完再提交。
-- +goose Up
ALTER TABLE artifacts ADD COLUMN summary TEXT NOT NULL DEFAULT '';
ALTER TABLE artifact_versions ADD COLUMN summary TEXT NOT NULL DEFAULT '';
ALTER TABLE artifact_drafts ADD COLUMN summary TEXT NOT NULL DEFAULT '';

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
