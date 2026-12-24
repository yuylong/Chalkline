package app

// file.go：节点文件备份（台账型）——挂在迭代 / 任务的流程节点上，可多份、随时追加，
// 不参与评审轮次与门禁判定，仅作为资料备份（不变量 25）。文件字节落本地磁盘卷，
// DB 只存元数据；上传 / 删除沿用挂材料权限，下载沿用材料查看权限（产品成员或 admin）。

import (
	"context"
	"errors"
	"io"
	"mime"
	"strings"
	"time"

	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/platform"
	"github.com/yuylong/Chalkline/internal/store"
)

const defaultNodeFileContentType = "application/octet-stream"

// NodeFileView 是节点文件投影（随实例视图下发，控制台节点详情展示）。
type NodeFileView struct {
	ID          string `json:"id"`
	NodeID      string `json:"nodeId"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
	SHA256      string `json:"sha256"`
	UploadedBy  string `json:"uploadedBy"`
	CreatedAt   string `json:"createdAt,omitempty"`
	// DownloadURL 是可直接用于 <a href> 的下载路径（含 /api/v1 前缀）。
	DownloadURL string `json:"downloadUrl,omitempty"`
}

// UploadFileInput 是上传文件的入参（API 层从 multipart 解析后传入）。
type UploadFileInput struct {
	Filename    string
	ContentType string
	Reader      io.Reader
}

// NodeFileDownload 是下载产物：元数据 + 文件内容流（调用方负责 Close）。
type NodeFileDownload struct {
	Filename    string
	ContentType string
	SizeBytes   int64
	Reader      io.ReadCloser
}

func (s *Service) fileMaxBytes() int64 {
	if s.FileMaxBytes > 0 {
		return s.FileMaxBytes
	}
	return workitem.DefaultMaxFileBytes
}

func nodeFileViewOf(r store.NodeFileRow, downloadURL string) NodeFileView {
	v := NodeFileView{
		ID: r.ID, NodeID: r.NodeID, Filename: r.Filename, ContentType: r.ContentType,
		SizeBytes: r.SizeBytes, SHA256: r.SHA256, UploadedBy: r.UploadedBy, DownloadURL: downloadURL,
	}
	if !r.CreatedAt.IsZero() {
		v.CreatedAt = r.CreatedAt.UTC().Format(time.RFC3339)
	}
	return v
}

// nodeFileDownloadURL 生成下载路径（/api/v1/{tasks|iterations}/{workItemId}/files/{fileId}/download）。
func nodeFileDownloadURL(wtype workitem.Scope, workItemID, fileID string) string {
	seg := "tasks"
	if wtype == workitem.ScopeIteration {
		seg = "iterations"
	}
	return "/api/v1/" + seg + "/" + workItemID + "/files/" + fileID + "/download"
}

// UploadNodeFile 上传一份节点文件备份：先流式落盘（限大小、算 sha256），再在事务内
// 校验权限与节点存在并写元数据 + 审计；事务失败清理已落盘文件，避免孤儿文件。
func (s *Service) UploadNodeFile(ctx context.Context, actor Actor, wtype workitem.Scope,
	workItemID, nodeID string, in UploadFileInput) (NodeFileView, error) {
	if s.FileStore == nil {
		return NodeFileView{}, Internal(errors.New("文件存储未配置"))
	}
	if strings.TrimSpace(nodeID) == "" {
		return NodeFileView{}, Invalid("缺少节点 id")
	}
	filename, err := workitem.SanitizeFilename(in.Filename)
	if err != nil {
		return NodeFileView{}, Invalid("%s", err.Error())
	}
	contentType := strings.TrimSpace(in.ContentType)
	if contentType == "" {
		contentType = defaultNodeFileContentType
	} else if mt, _, perr := mime.ParseMediaType(contentType); perr == nil && mt != "" {
		contentType = mt
	} else {
		contentType = defaultNodeFileContentType
	}

	id := s.newID("fil")
	size, sum, serr := s.FileStore.Save(id, in.Reader, s.fileMaxBytes())
	if serr != nil {
		if errors.Is(serr, platform.ErrFileTooLarge) {
			return NodeFileView{}, FileTooLarge(s.fileMaxBytes())
		}
		return NodeFileView{}, Internal(serr)
	}

	var view NodeFileView
	err = s.DB.WithTx(ctx, func(q store.Querier) error {
		if _, _, err := s.stepPermission(ctx, q, actor, wtype, workItemID); err != nil {
			return err
		}
		li, err := s.loadInstance(ctx, q, wtype, workItemID)
		if err != nil {
			return err
		}
		if _, ok := li.Inst.Definition.Node(nodeID); !ok {
			return NotFound("节点不存在")
		}
		row := store.NodeFileRow{
			ID: id, InstanceID: li.Row.ID, NodeID: nodeID, Filename: filename,
			ContentType: contentType, SizeBytes: size, SHA256: sum, StorageKey: id,
			UploadedBy: actor.UserID,
		}
		if verr := workitem.ValidateFile(workitem.NodeFile{
			ID: id, NodeID: nodeID, Filename: filename, ContentType: contentType,
			SizeBytes: size, SHA256: sum, StorageKey: id, UploadedBy: actor.UserID,
		}, s.fileMaxBytes()); verr != nil {
			return Invalid("%s", verr.Error())
		}
		createdAt, err := store.InsertNodeFile(ctx, q, row)
		if err != nil {
			return err
		}
		row.CreatedAt = createdAt
		if err := audit(ctx, q, actor, "node_file.upload", string(wtype), workItemID,
			map[string]any{"node": nodeID, "fileId": id, "filename": filename, "size": size}); err != nil {
			return err
		}
		view = nodeFileViewOf(row, nodeFileDownloadURL(wtype, workItemID, id))
		return nil
	})
	if err != nil {
		_ = s.FileStore.Remove(id)
		return NodeFileView{}, err
	}
	return view, nil
}

// DeleteNodeFile 删除一份节点文件备份（元数据提交后尽力删除磁盘字节）。
func (s *Service) DeleteNodeFile(ctx context.Context, actor Actor, wtype workitem.Scope,
	workItemID, fileID string) error {
	if s.FileStore == nil {
		return Internal(errors.New("文件存储未配置"))
	}
	var storageKey string
	err := s.DB.WithTx(ctx, func(q store.Querier) error {
		if _, _, err := s.stepPermission(ctx, q, actor, wtype, workItemID); err != nil {
			return err
		}
		instRow, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
		if err != nil {
			return wrapNotFound(err, "工作流实例不存在")
		}
		row, err := store.NodeFileByID(ctx, q, fileID)
		if err != nil {
			return wrapNotFound(err, "文件不存在")
		}
		if row.InstanceID != instRow.ID {
			return NotFound("文件不存在")
		}
		if err := store.DeleteNodeFile(ctx, q, fileID); err != nil {
			return wrapNotFound(err, "文件不存在")
		}
		if err := audit(ctx, q, actor, "node_file.delete", string(wtype), workItemID,
			map[string]any{"node": row.NodeID, "fileId": fileID, "filename": row.Filename}); err != nil {
			return err
		}
		storageKey = row.StorageKey
		return nil
	})
	if err != nil {
		return err
	}
	if storageKey != "" {
		if rerr := s.FileStore.Remove(storageKey); rerr != nil && s.Log != nil {
			s.Log.Warn("删除节点文件字节失败", "fileId", fileID, "error", rerr)
		}
	}
	return nil
}

// DownloadNodeFile 读取节点文件内容：沿用材料查看权限（产品成员或 admin）。
func (s *Service) DownloadNodeFile(ctx context.Context, actor Actor, wtype workitem.Scope,
	workItemID, fileID string) (NodeFileDownload, error) {
	if s.FileStore == nil {
		return NodeFileDownload{}, Internal(errors.New("文件存储未配置"))
	}
	q := s.DB.Q()
	productID, err := s.productOf(ctx, q, wtype, workItemID)
	if err != nil {
		return NodeFileDownload{}, wrapNotFound(err, "工作项不存在或不可见")
	}
	if _, err := s.mustView(ctx, q, actor, productID); err != nil {
		return NodeFileDownload{}, err
	}
	instRow, err := store.InstanceByWorkItem(ctx, q, wtype, workItemID)
	if err != nil {
		return NodeFileDownload{}, wrapNotFound(err, "工作流实例不存在")
	}
	row, err := store.NodeFileByID(ctx, q, fileID)
	if err != nil {
		return NodeFileDownload{}, wrapNotFound(err, "文件不存在")
	}
	if row.InstanceID != instRow.ID {
		return NodeFileDownload{}, NotFound("文件不存在")
	}
	f, err := s.FileStore.Open(row.StorageKey)
	if err != nil {
		return NodeFileDownload{}, Internal(err)
	}
	return NodeFileDownload{
		Filename: row.Filename, ContentType: row.ContentType, SizeBytes: row.SizeBytes, Reader: f,
	}, nil
}
