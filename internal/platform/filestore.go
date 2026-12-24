package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ErrFileTooLarge 表示上传内容超过单文件大小上限。
var ErrFileTooLarge = errors.New("文件超过大小上限")

// FileStore 是本地磁盘文件存储：字节落在配置的挂载目录下。
// 存储键由服务端生成（这里是文件 id），绝不使用用户提供的文件名做路径，避免路径穿越。
type FileStore struct {
	Root string
}

// NewFileStore 构造文件存储并确保根目录存在。
func NewFileStore(root string) (*FileStore, error) {
	if root == "" {
		return nil, fmt.Errorf("文件存储目录未配置")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("解析文件存储目录失败: %w", err)
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("创建文件存储目录失败: %w", err)
	}
	return &FileStore{Root: abs}, nil
}

// path 把存储键解析为根目录下的绝对路径，确保是单段且不越出根目录。
func (s *FileStore) path(key string) (string, error) {
	if key == "" || filepath.Base(key) != key || key == "." || key == ".." {
		return "", fmt.Errorf("非法存储键")
	}
	full := filepath.Join(s.Root, key)
	rel, err := filepath.Rel(s.Root, full)
	if err != nil || rel == ".." || filepath.IsAbs(rel) {
		return "", fmt.Errorf("非法存储键")
	}
	return full, nil
}

// Save 流式写入文件，同时计算 sha256 与大小；超过 maxBytes 返回 ErrFileTooLarge 且不留下文件。
// 先写临时文件再原子改名，避免留下半截文件。
func (s *FileStore) Save(key string, r io.Reader, maxBytes int64) (size int64, sum string, err error) {
	dst, err := s.path(key)
	if err != nil {
		return 0, "", err
	}
	tmp, err := os.CreateTemp(s.Root, ".upload-*")
	if err != nil {
		return 0, "", fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	h := sha256.New()
	// 多读 1 字节用于判断是否超限。
	lr := io.LimitReader(r, maxBytes+1)
	n, cerr := io.Copy(io.MultiWriter(tmp, h), lr)
	if cerr != nil {
		err = fmt.Errorf("写入文件失败: %w", cerr)
		return 0, "", err
	}
	if n > maxBytes {
		err = ErrFileTooLarge
		return 0, "", err
	}
	if err = tmp.Sync(); err != nil {
		return 0, "", fmt.Errorf("同步文件失败: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return 0, "", fmt.Errorf("关闭文件失败: %w", err)
	}
	if err = os.Rename(tmpName, dst); err != nil {
		return 0, "", fmt.Errorf("保存文件失败: %w", err)
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// Open 打开存储键对应文件（调用方负责 Close）。
func (s *FileStore) Open(key string) (*os.File, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}

// Remove 删除存储键对应文件；不存在视为成功（幂等）。
func (s *FileStore) Remove(key string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
