-- 退役旧全局角色 qa：统一迁移为 tm（测试经理，原 qa 承担测试类门禁审批权）。
-- 同时补上迭代成员 CHECK 约束中的 tm（新增 tm 迭代角色时遗漏约束更新）。

-- +goose Up
UPDATE users
SET roles = ARRAY(
    SELECT DISTINCT CASE WHEN r = 'qa' THEN 'tm' ELSE r END
    FROM unnest(roles) AS r
)
WHERE 'qa' = ANY(roles);

UPDATE workflows w
SET definition = jsonb_set(w.definition, '{nodes}', sub.nodes)
FROM (
    SELECT w2.id,
           jsonb_agg(
               CASE
                   WHEN jsonb_exists(n, 'gate') AND jsonb_exists(n -> 'gate', 'roles') THEN
                       jsonb_set(
                           n,
                           '{gate,roles}',
                           (SELECT jsonb_agg(DISTINCT CASE WHEN r = '"qa"'::jsonb THEN '"tm"'::jsonb ELSE r END)
                            FROM jsonb_array_elements(n -> 'gate' -> 'roles') AS r)
                       )
                   ELSE n
               END
               ORDER BY ord
           ) AS nodes
    FROM workflows w2
    CROSS JOIN LATERAL jsonb_array_elements(w2.definition -> 'nodes') WITH ORDINALITY AS x(n, ord)
    GROUP BY w2.id
) sub
WHERE w.id = sub.id
  AND w.definition -> 'nodes' @> '[{"gate":{"roles":["qa"]}}]';

ALTER TABLE iteration_members DROP CONSTRAINT IF EXISTS iteration_members_role_check;
ALTER TABLE iteration_members
    ADD CONSTRAINT iteration_members_role_check
    CHECK (role IN ('pm', 'tm', 'dev', 'test', 'watcher'));

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
