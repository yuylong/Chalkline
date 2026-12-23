-- 轻量交付周期（wf-iteration-light）的「任务拆解」节点补上门禁：
-- 与全生命周期模板一致，1 名 pm / reviewer 确认任务树，不要求新材料。
-- 种子只在首启写入（ON CONFLICT DO NOTHING），存量库需迁移同步。

-- +goose Up
UPDATE workflows w
SET definition = jsonb_set(w.definition, '{nodes}', sub.nodes),
    version = w.version + 1,
    updated_at = now()
FROM (
    SELECT w2.id,
           jsonb_agg(
               CASE
                   WHEN n ->> 'id' = 'breakdown' AND NOT jsonb_exists(n, 'gate') THEN
                       jsonb_set(n, '{gate}', '{"approvals":1,"roles":["pm","reviewer"],"mode":"all","artifacts":[]}'::jsonb)
                   ELSE n
               END
               ORDER BY ord
           ) AS nodes
    FROM workflows w2
    CROSS JOIN LATERAL jsonb_array_elements(w2.definition -> 'nodes') WITH ORDINALITY AS x(n, ord)
    WHERE w2.id = 'wf-iteration-light'
    GROUP BY w2.id
) sub
WHERE w.id = sub.id
  AND w.definition -> 'nodes' @> '[{"id":"breakdown"}]'
  AND NOT w.definition -> 'nodes' @> '[{"id":"breakdown","gate":{}}]';

-- +goose Down
-- 只前进，不自动回滚（docs/tech.md）。
