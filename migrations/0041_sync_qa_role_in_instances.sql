-- 0039 退役 qa 全局角色时只迁移了 workflows 模板表，遗漏了 workflow_instances 的模板快照；
-- identity.Role.Valid 已不认可 qa，ParseJSON 校验实例快照失败，导致迭代/任务详情与首页当前迭代 500。
-- 与 0039 一致：把实例快照门禁 roles 中的 qa 迁移为 tm（运行中实例定义快照只改角色名）。

-- +goose Up
UPDATE workflow_instances wi
SET definition = jsonb_set(wi.definition, '{nodes}', sub.nodes)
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
    FROM workflow_instances w2
    CROSS JOIN LATERAL jsonb_array_elements(w2.definition -> 'nodes') WITH ORDINALITY AS x(n, ord)
    GROUP BY w2.id
) sub
WHERE wi.id = sub.id
  AND wi.definition -> 'nodes' @> '[{"gate":{"roles":["qa"]}}]';

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
