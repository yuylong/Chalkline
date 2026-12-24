package workitem

import (
	"encoding/hex"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"
)

// NodeFile 是挂在流程节点上的文件备份（台账型）：可多份、随时追加，
// 不参与评审轮次与门禁判定，仅作为资料备份（不变量 25）。
type NodeFile struct {
	ID          string
	NodeID      string
	Filename    string // 原始文件名：仅用于展示与下载名，不用于存储路径
	ContentType string
	SizeBytes   int64
	SHA256      string // 十六进制小写，64 位
	StorageKey  string // 服务端生成的存储键（相对存储根），不含任何用户输入
	UploadedBy  string
}

// DefaultMaxFileBytes 是单文件大小默认上限（50 MiB）。
const DefaultMaxFileBytes int64 = 50 << 20

// MaxFilenameRunes 是文件名的最大字符数。
const MaxFilenameRunes = 255

// SanitizeFilename 只保留文件名本体（去掉任何路径成分），拒绝空名与控制字符。
// 结果只用于展示与下载名；存储路径永远使用服务端生成的存储键。
func SanitizeFilename(name string) (string, error) {
	name = strings.TrimSpace(name)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	if name == "" {
		return "", fmt.Errorf("文件名不能为空")
	}
	if name == "." || name == ".." {
		return "", fmt.Errorf("文件名非法")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("文件名包含非法控制字符")
		}
	}
	if utf8.RuneCountInString(name) > MaxFilenameRunes {
		return "", fmt.Errorf("文件名过长（最多 %d 字符）", MaxFilenameRunes)
	}
	return name, nil
}

// ValidateFile 校验文件元数据（不变量 25）：大小上限、sha256 格式、存储键安全与文件名。
func ValidateFile(f NodeFile, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxFileBytes
	}
	if f.NodeID == "" {
		return fmt.Errorf("文件必须绑定节点（node_id 为空）")
	}
	if f.UploadedBy == "" {
		return fmt.Errorf("文件必须绑定上传人（uploaded_by 为空）")
	}
	if _, err := SanitizeFilename(f.Filename); err != nil {
		return err
	}
	if f.SizeBytes < 0 {
		return fmt.Errorf("文件大小非法")
	}
	if f.SizeBytes > maxBytes {
		return fmt.Errorf("文件大小 %d 字节超过上限 %d 字节", f.SizeBytes, maxBytes)
	}
	if len(f.SHA256) != 64 {
		return fmt.Errorf("文件 sha256 非法")
	}
	if _, err := hex.DecodeString(f.SHA256); err != nil {
		return fmt.Errorf("文件 sha256 非法")
	}
	if f.StorageKey == "" || strings.Contains(f.StorageKey, "..") ||
		strings.HasPrefix(f.StorageKey, "/") || strings.ContainsAny(f.StorageKey, `\`) {
		return fmt.Errorf("文件存储键非法")
	}
	if clean := path.Clean(f.StorageKey); clean != f.StorageKey || strings.Contains(clean, "/") {
		return fmt.Errorf("文件存储键非法")
	}
	return nil
}
