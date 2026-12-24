package store

import (
	"context"
	"time"
)

// NodeFileRow 是节点文件行（元数据；字节在本地存储卷，见 platform.FileStore）。
type NodeFileRow struct {
	ID          string
	InstanceID  string
	NodeID      string
	Filename    string
	ContentType string
	SizeBytes   int64
	SHA256      string
	StorageKey  string
	UploadedBy  string
	CreatedAt   time.Time
}

// InsertNodeFile 写一条节点文件元数据（事务内调用），返回入库时间。
func InsertNodeFile(ctx context.Context, q Querier, r NodeFileRow) (time.Time, error) {
	var createdAt time.Time
	err := q.QueryRow(ctx,
		`INSERT INTO node_files (id, instance_id, node_id, filename, content_type, size_bytes, sha256, storage_key, uploaded_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING created_at`,
		r.ID, r.InstanceID, r.NodeID, r.Filename, r.ContentType, r.SizeBytes, r.SHA256, r.StorageKey, r.UploadedBy).
		Scan(&createdAt)
	return createdAt, err
}

// ListNodeFiles 取实例下全部节点文件（按节点与上传时间升序，即台账追加顺序）。
func ListNodeFiles(ctx context.Context, q Querier, instanceID string) ([]NodeFileRow, error) {
	return scanAll(ctx, q,
		`SELECT id, instance_id, node_id, filename, content_type, size_bytes, sha256, storage_key, uploaded_by, created_at
		 FROM node_files WHERE instance_id = $1 ORDER BY node_id, created_at, id`,
		func(row rowScanner) (NodeFileRow, error) {
			var f NodeFileRow
			err := row.Scan(&f.ID, &f.InstanceID, &f.NodeID, &f.Filename, &f.ContentType,
				&f.SizeBytes, &f.SHA256, &f.StorageKey, &f.UploadedBy, &f.CreatedAt)
			return f, err
		}, instanceID)
}

// NodeFileByID 按 id 取节点文件（不存在返回 ErrNotFound）。
func NodeFileByID(ctx context.Context, q Querier, id string) (NodeFileRow, error) {
	var f NodeFileRow
	err := q.QueryRow(ctx,
		`SELECT id, instance_id, node_id, filename, content_type, size_bytes, sha256, storage_key, uploaded_by, created_at
		 FROM node_files WHERE id = $1`, id).
		Scan(&f.ID, &f.InstanceID, &f.NodeID, &f.Filename, &f.ContentType,
			&f.SizeBytes, &f.SHA256, &f.StorageKey, &f.UploadedBy, &f.CreatedAt)
	return f, err
}

// DeleteNodeFile 删一条节点文件元数据（未删到返回 ErrNotFound）。
func DeleteNodeFile(ctx context.Context, q Querier, id string) error {
	tag, err := q.Exec(ctx, `DELETE FROM node_files WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
