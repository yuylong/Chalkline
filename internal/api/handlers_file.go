package api

// handlers_file.go：节点文件备份（台账型，不参与评审与门禁）的上传 / 下载 / 删除入口。
// 只做协议转换与安全响应头；权限、大小上限、落盘与审计全部在 app / platform 层。

import (
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/yuylong/Chalkline/internal/app"
	"github.com/yuylong/Chalkline/internal/domain/workitem"
)

// fileUploadOverhead 是上传请求体在上限之外的余量（multipart 头与 nodeId 字段）。
const fileUploadOverhead int64 = 1 << 20

func (h *handlers) fileMaxBytes() int64 {
	if h.deps.FileMaxBytes > 0 {
		return h.deps.FileMaxBytes
	}
	return workitem.DefaultMaxFileBytes
}

func (h *handlers) taskUploadFile(w http.ResponseWriter, r *http.Request) {
	h.uploadNodeFile(w, r, workitem.ScopeTask)
}

func (h *handlers) iterationUploadFile(w http.ResponseWriter, r *http.Request) {
	h.uploadNodeFile(w, r, workitem.ScopeIteration)
}

func (h *handlers) uploadNodeFile(w http.ResponseWriter, r *http.Request, wtype workitem.Scope) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	maxBytes := h.fileMaxBytes()
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+fileUploadOverhead)
	if perr := r.ParseMultipartForm(8 << 20); perr != nil {
		if strings.Contains(perr.Error(), "request body too large") {
			writeAppError(w, app.FileTooLarge(maxBytes))
			return
		}
		writeAppError(w, app.Invalid("解析上传内容失败（需为 multipart/form-data）"))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	nodeID := strings.TrimSpace(r.FormValue("nodeId"))
	file, fh, ferr := r.FormFile("file")
	if ferr != nil {
		writeAppError(w, app.Invalid("缺少上传文件字段 file"))
		return
	}
	defer func() { _ = file.Close() }()

	res, uerr := h.svc().UploadNodeFile(r.Context(), actor, wtype, pathParam(r, "id"), nodeID,
		app.UploadFileInput{
			Filename:    fh.Filename,
			ContentType: fh.Header.Get("Content-Type"),
			Reader:      file,
		})
	if uerr != nil {
		writeAppError(w, uerr)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (h *handlers) taskDownloadFile(w http.ResponseWriter, r *http.Request) {
	h.downloadNodeFile(w, r, workitem.ScopeTask)
}

func (h *handlers) iterationDownloadFile(w http.ResponseWriter, r *http.Request) {
	h.downloadNodeFile(w, r, workitem.ScopeIteration)
}

func (h *handlers) downloadNodeFile(w http.ResponseWriter, r *http.Request, wtype workitem.Scope) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	dl, err := h.svc().DownloadNodeFile(r.Context(), actor, wtype,
		pathParam(r, "id"), pathParam(r, "fileId"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	defer func() { _ = dl.Reader.Close() }()

	w.Header().Set("Content-Type", safeDownloadContentType(dl.ContentType))
	w.Header().Set("Content-Length", strconv.FormatInt(dl.SizeBytes, 10))
	// 始终 attachment 强制下载，避免 HTML / SVG 在浏览器内联执行（XSS）。
	w.Header().Set("Content-Disposition", attachmentDisposition(dl.Filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = io.Copy(w, dl.Reader)
}

func (h *handlers) taskDeleteFile(w http.ResponseWriter, r *http.Request) {
	h.deleteNodeFile(w, r, workitem.ScopeTask)
}

func (h *handlers) iterationDeleteFile(w http.ResponseWriter, r *http.Request) {
	h.deleteNodeFile(w, r, workitem.ScopeIteration)
}

func (h *handlers) deleteNodeFile(w http.ResponseWriter, r *http.Request, wtype workitem.Scope) {
	actor, err := h.actor(r)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if err := h.svc().DeleteNodeFile(r.Context(), actor, wtype,
		pathParam(r, "id"), pathParam(r, "fileId")); err != nil {
		writeAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// safeDownloadContentType 只接受可解析的媒体类型，否则回退 octet-stream。
func safeDownloadContentType(ct string) string {
	ct = strings.TrimSpace(ct)
	if ct == "" {
		return "application/octet-stream"
	}
	if mt, _, err := mime.ParseMediaType(ct); err == nil && mt != "" {
		return mt
	}
	return "application/octet-stream"
}

// attachmentDisposition 生成强制下载的 Content-Disposition（RFC 6266 / 5987），
// 保留原始文件名（含非 ASCII 时自动带 filename*），始终 attachment。
func attachmentDisposition(filename string) string {
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": filename}); v != "" {
		return v
	}
	return "attachment"
}
