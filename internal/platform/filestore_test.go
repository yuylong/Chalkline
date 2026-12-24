package platform

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"testing"
)

func TestFileStoreSaveOpenRemove(t *testing.T) {
	s, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	body := []byte("hello chalkline")
	size, sum, err := s.Save("fil_1", bytes.NewReader(body), 1024)
	if err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if size != int64(len(body)) {
		t.Fatalf("大小应为 %d，得到 %d", len(body), size)
	}
	want := sha256.Sum256(body)
	if sum != hex.EncodeToString(want[:]) {
		t.Fatalf("sha256 不符: %s", sum)
	}
	f, err := s.Open("fil_1")
	if err != nil {
		t.Fatalf("打开失败: %v", err)
	}
	got, _ := io.ReadAll(f)
	_ = f.Close()
	if !bytes.Equal(got, body) {
		t.Fatalf("读回内容不符: %q", got)
	}
	if err := s.Remove("fil_1"); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := s.Open("fil_1"); !os.IsNotExist(err) {
		t.Fatalf("删除后应打不开，得到 %v", err)
	}
	// 幂等：再删一次不报错。
	if err := s.Remove("fil_1"); err != nil {
		t.Fatalf("重复删除应幂等: %v", err)
	}
}

func TestFileStoreRejectsTooLargeAndLeavesNoFile(t *testing.T) {
	root := t.TempDir()
	s, err := NewFileStore(root)
	if err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	_, _, err = s.Save("fil_big", bytes.NewReader([]byte("12345")), 4)
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("应返回 ErrFileTooLarge，得到 %v", err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Fatalf("超限后不应留下文件，实际有 %d 个", len(entries))
	}
}

func TestFileStoreRejectsTraversalKey(t *testing.T) {
	s, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	for _, key := range []string{"../evil", "a/b", "", ".."} {
		if _, _, err := s.Save(key, bytes.NewReader([]byte("x")), 10); err == nil {
			t.Errorf("存储键 %q 应被拒绝", key)
		}
		if _, err := s.Open(key); err == nil {
			t.Errorf("存储键 %q 打开应被拒绝", key)
		}
	}
}
