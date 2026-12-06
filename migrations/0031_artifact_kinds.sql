-- 材料类型注册表：内置类型由本迁移 seed，自定义类型由 admin 在控制台维护。
-- 类型定义决定不变量 14（允许来源）与单份/台账语义（multi）。
--
-- 删除口径（严格）：内置类型不可删；被任何工作流模板引用、或存在存量材料/
-- 历史版本/草稿引用时不可删；只能归档（archived=true，既有数据继续可读，
-- 新建下拉框不再出现）。归档同样受「活跃模板引用」保护。
-- +goose Up
CREATE TABLE artifact_kinds (
    key         TEXT        PRIMARY KEY CHECK (key ~ '^[a-z][a-z0-9_]{1,49}$'),
    label       TEXT        NOT NULL CHECK (btrim(label) <> ''),
    description TEXT        NOT NULL DEFAULT '',
    providers   TEXT[]      NOT NULL,
    multi       BOOLEAN     NOT NULL DEFAULT false,
    builtin     BOOLEAN     NOT NULL DEFAULT false,
    archived    BOOLEAN     NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO artifact_kinds (key, label, providers, multi, builtin) VALUES
    ('research_report', '调研报告', ARRAY['outline','inline','url','file'], false, true),
    ('tech_spike',      '技术验证', ARRAY['outline','git','svn','inline','url','file'], false, true),
    ('spec',            '需求规格', ARRAY['outline','inline','url','file'], false, true),
    ('design',          '技术设计', ARRAY['outline','inline','url','file'], false, true),
    ('test_plan',       '测试设计', ARRAY['outline','inline','url','file'], false, true),
    ('test_cases',      '用例集',   ARRAY['outline','file','inline','url'], false, true),
    ('test_execution',  '测试执行记录', ARRAY['file','url','inline'], false, true),
    ('test_report',     '测试报告', ARRAY['outline','file','inline','url'], false, true),
    ('pr',              '代码改动', ARRAY['git','svn'], false, true),
    ('summary',         '总结',     ARRAY['outline','inline','url','file'], false, true),
    ('meeting_minutes', '会议纪要', ARRAY['outline','inline','url','file'], true, true),
    ('pre_review',      'AI 自查报告', ARRAY['inline'], false, true),
    ('file',            '附件',     ARRAY['file','url'], false, true)
ON CONFLICT (key) DO NOTHING;

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
