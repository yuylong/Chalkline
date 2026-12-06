package store

// artifact_kind.go：材料类型注册表（内置 + 自定义，docs/domain/model.md Artifact）。
// 类型定义承载不变量 14 的「允许来源」与单份/台账语义；删除守卫在 app 层。

import (
	"context"
	"time"
)

// ArtifactKindRow 是 artifact_kinds 行。
type ArtifactKindRow struct {
	Key         string
	Label       string
	Description string
	Providers   []string
	Multi       bool
	Builtin     bool
	Archived    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

const artifactKindCols = `key, label, description, providers, multi, builtin, archived, created_at, updated_at`

func scanArtifactKind(row rowScanner) (ArtifactKindRow, error) {
	var k ArtifactKindRow
	err := row.Scan(&k.Key, &k.Label, &k.Description, &k.Providers, &k.Multi,
		&k.Builtin, &k.Archived, &k.CreatedAt, &k.UpdatedAt)
	return k, err
}

// ListArtifactKinds 列出材料类型（按 key 排序）。includeArchived=false 时只返回未归档。
func ListArtifactKinds(ctx context.Context, q Querier, includeArchived bool) ([]ArtifactKindRow, error) {
	return scanAll(ctx, q,
		`SELECT `+artifactKindCols+` FROM artifact_kinds
		 WHERE $1::boolean OR NOT archived
		 ORDER BY key`,
		scanArtifactKind, includeArchived)
}

// ArtifactKindByKey 取单个类型（包含已归档）。
func ArtifactKindByKey(ctx context.Context, q Querier, key string) (ArtifactKindRow, error) {
	return scanArtifactKind(q.QueryRow(ctx,
		`SELECT `+artifactKindCols+` FROM artifact_kinds WHERE key = $1`, key))
}

// InsertArtifactKind 新增自定义类型。
func InsertArtifactKind(ctx context.Context, q Querier, k ArtifactKindRow) error {
	_, err := q.Exec(ctx,
		`INSERT INTO artifact_kinds (key, label, description, providers, multi, builtin)
		 VALUES ($1, $2, $3, $4, $5, false)`,
		k.Key, k.Label, k.Description, k.Providers, k.Multi)
	return err
}

// ArtifactKindUpdate 是类型更新入参（nil 即不改；key / multi / builtin 不可改）。
type ArtifactKindUpdate struct {
	Label       *string
	Description *string
	Providers   *[]string
	Archived    *bool
}

// UpdateArtifactKind 更新类型；RowsAffected=0 即不存在。
func UpdateArtifactKind(ctx context.Context, q Querier, key string, u ArtifactKindUpdate) error {
	tag, err := q.Exec(ctx,
		`UPDATE artifact_kinds SET
		   label = COALESCE($2, label),
		   description = COALESCE($3, description),
		   providers = COALESCE($4, providers),
		   archived = COALESCE($5, archived),
		   updated_at = now()
		 WHERE key = $1`,
		key, u.Label, u.Description, u.Providers, u.Archived)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteArtifactKind 删除类型（调用方负责守卫）。
func DeleteArtifactKind(ctx context.Context, q Querier, key string) error {
	tag, err := q.Exec(ctx, `DELETE FROM artifact_kinds WHERE key = $1`, key)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ArtifactKindWorkflowRef 是引用某材料类型的工作流模板。
type ArtifactKindWorkflowRef struct {
	ID     string
	Name   string
	Status string
}

// ArtifactKindWorkflowRefs 找出 gate.artifacts 引用了该类型的模板。
// activeOnly=true 时排除已归档模板（归档模板不再约束归档操作）。
func ArtifactKindWorkflowRefs(ctx context.Context, q Querier, key string, activeOnly bool) ([]ArtifactKindWorkflowRef, error) {
	return scanAll(ctx, q,
		`SELECT DISTINCT w.id, w.name, w.status
		 FROM workflows w
		 CROSS JOIN LATERAL jsonb_array_elements(COALESCE(w.definition->'nodes', '[]'::jsonb)) AS n(node)
		 CROSS JOIN LATERAL jsonb_array_elements(COALESCE(n.node->'gate'->'artifacts', '[]'::jsonb)) AS a(art)
		 WHERE a.art->>'kind' = $1
		   AND (NOT $2::boolean OR w.status <> 'archived')
		 ORDER BY w.id`,
		func(row rowScanner) (ArtifactKindWorkflowRef, error) {
			var r ArtifactKindWorkflowRef
			err := row.Scan(&r.ID, &r.Name, &r.Status)
			return r, err
		}, key, activeOnly)
}

// ArtifactKindMaterialCounts 统计存量引用：当前材料 / 历史版本 / 草稿。
type ArtifactKindMaterialCounts struct {
	Materials int64
	Versions  int64
	Drafts    int64
}

// CountArtifactKindRefs 取该类型的存量引用计数（严格删除守卫用）。
func CountArtifactKindRefs(ctx context.Context, q Querier, key string) (ArtifactKindMaterialCounts, error) {
	var c ArtifactKindMaterialCounts
	err := q.QueryRow(ctx,
		`SELECT
		   (SELECT count(*) FROM artifacts WHERE kind = $1),
		   (SELECT count(*) FROM artifact_versions WHERE kind = $1),
		   (SELECT count(*) FROM artifact_drafts WHERE kind = $1)`,
		key).Scan(&c.Materials, &c.Versions, &c.Drafts)
	return c, err
}
