package app

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/yuylong/Chalkline/internal/domain/workitem"
	"github.com/yuylong/Chalkline/internal/store"
)

func TestNodeFileDownloadURL(t *testing.T) {
	if got := nodeFileDownloadURL(workitem.ScopeTask, "tsk_1", "fil_1"); got != "/api/v1/tasks/tsk_1/files/fil_1/download" {
		t.Errorf("任务下载路径不符: %q", got)
	}
	if got := nodeFileDownloadURL(workitem.ScopeIteration, "itr_1", "fil_2"); got != "/api/v1/iterations/itr_1/files/fil_2/download" {
		t.Errorf("迭代下载路径不符: %q", got)
	}
}

func TestNodeFileViewOfFormatsTime(t *testing.T) {
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	v := nodeFileViewOf(store.NodeFileRow{
		ID: "fil_1", NodeID: "n1", Filename: "a.txt", ContentType: "text/plain",
		SizeBytes: 3, SHA256: "abc", UploadedBy: "usr_1", CreatedAt: at,
	}, "/api/v1/tasks/t/files/fil_1/download")
	if v.CreatedAt != at.Format(time.RFC3339) {
		t.Errorf("createdAt 应为 RFC3339: %q", v.CreatedAt)
	}
	if v.DownloadURL == "" || v.Filename != "a.txt" {
		t.Errorf("投影字段缺失: %+v", v)
	}
}

func TestUploadNodeFileWithoutStoreIsInternal(t *testing.T) {
	s := &Service{}
	_, err := s.UploadNodeFile(context.Background(), Actor{}, workitem.ScopeTask, "tsk_1", "n1", UploadFileInput{})
	if err == nil {
		t.Fatal("未配置文件存储应报错")
	}
	if aerr := AsError(err); aerr.Status != http.StatusInternalServerError {
		t.Fatalf("应映射为 500，得到 %d", aerr.Status)
	}
}
