package store

// draft.go：节点材料暂存（草稿）——文档可能很长，允许先存草稿再反复修改
// （docs/domain/workflow.md「材料暂存」）。
// 草稿按「人」私有：同 (instance, node, kind) 每人一份，互不覆盖；不是材料，
// 不参与门禁判定。可见性与权限判定在 app 层，本层只负责读写。

import (
	"context"
	"time"
)

// ArtifactDraftRow 是 artifact_drafts 行。
type ArtifactDraftRow struct {
	ID         string
	InstanceID string
	NodeID     string
	Kind       string
	Provider   string
	URL        string
	ExternalID string
	Title      string
	Summary    string
	Content    string
	CreatedBy  string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

const artifactDraftCols = `id, instance_id, node_id, kind, provider, url, external_id,
	title, summary, content, created_by, created_at, updated_at`

func scanArtifactDraft(row rowScanner) (ArtifactDraftRow, error) {
	var d ArtifactDraftRow
	err := row.Scan(&d.ID, &d.InstanceID, &d.NodeID, &d.Kind, &d.Provider, &d.URL,
		&d.ExternalID, &d.Title, &d.Summary, &d.Content, &d.CreatedBy, &d.CreatedAt, &d.UpdatedAt)
	return d, err
}

// ListArtifactDrafts 取某人某实例下的全部草稿（按节点与类型排序）。
func ListArtifactDrafts(ctx context.Context, q Querier, instanceID, userID string) ([]ArtifactDraftRow, error) {
	return scanAll(ctx, q,
		`SELECT `+artifactDraftCols+` FROM artifact_drafts
		 WHERE instance_id = $1 AND created_by = $2 ORDER BY node_id, kind`,
		scanArtifactDraft, instanceID, userID)
}

// UpsertArtifactDraft 写入或覆盖草稿（同人同节点同类型一份），返回更新时间。
func UpsertArtifactDraft(ctx context.Context, q Querier, d ArtifactDraftRow) (time.Time, error) {
	var updatedAt time.Time
	err := q.QueryRow(ctx,
		`INSERT INTO artifact_drafts
		   (id, instance_id, node_id, kind, provider, url, external_id, title, summary, content, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		 ON CONFLICT (instance_id, node_id, kind, created_by) DO UPDATE SET
		   provider = EXCLUDED.provider,
		   url = EXCLUDED.url,
		   external_id = EXCLUDED.external_id,
		   title = EXCLUDED.title,
		   summary = EXCLUDED.summary,
		   content = EXCLUDED.content,
		   updated_at = now()
		 RETURNING updated_at`,
		d.ID, d.InstanceID, d.NodeID, d.Kind, d.Provider, d.URL, d.ExternalID,
		d.Title, d.Summary, d.Content, d.CreatedBy).Scan(&updatedAt)
	return updatedAt, err
}

// DeleteArtifactDraft 删除某条草稿（无记录时幂等成功）。
func DeleteArtifactDraft(ctx context.Context, q Querier, instanceID, nodeID, kind, userID string) error {
	_, err := q.Exec(ctx,
		`DELETE FROM artifact_drafts
		 WHERE instance_id = $1 AND node_id = $2 AND kind = $3 AND created_by = $4`,
		instanceID, nodeID, kind, userID)
	return err
}
