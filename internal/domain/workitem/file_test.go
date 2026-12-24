package workitem

import (
	"strings"
	"testing"
)

func TestSanitizeFilenameStripsPath(t *testing.T) {
	got, err := SanitizeFilename(`C:\tmp\dir/报告.pdf`)
	if err != nil {
		t.Fatalf("应允许含路径的文件名并取末段: %v", err)
	}
	if got != "报告.pdf" {
		t.Fatalf("应剥离路径只留文件名，得到 %q", got)
	}
}

func TestSanitizeFilenameRejectsBadInput(t *testing.T) {
	for _, name := range []string{"", "   ", ".", "..", "a\x00b", strings.Repeat("x", MaxFilenameRunes+1)} {
		if _, err := SanitizeFilename(name); err == nil {
			t.Errorf("非法文件名 %q 应被拒绝", name)
		}
	}
}

func validFile() NodeFile {
	return NodeFile{
		ID: "fil_1", NodeID: "node_1", Filename: "report.pdf", ContentType: "application/pdf",
		SizeBytes: 1024, SHA256: strings.Repeat("a", 64), StorageKey: "fil_1", UploadedBy: "usr_1",
	}
}

func TestValidateFileAcceptsValid(t *testing.T) {
	if err := ValidateFile(validFile(), DefaultMaxFileBytes); err != nil {
		t.Fatalf("合法文件应通过: %v", err)
	}
}

func TestValidateFileEnforcesSizeLimit(t *testing.T) {
	f := validFile()
	f.SizeBytes = 11
	if err := ValidateFile(f, 10); err == nil {
		t.Fatal("超过大小上限应被拒绝")
	}
}

func TestValidateFileRejectsUnsafeStorageKey(t *testing.T) {
	for _, key := range []string{"", "../x", "a/b", `a\b`, "sub/../x"} {
		f := validFile()
		f.StorageKey = key
		if err := ValidateFile(f, DefaultMaxFileBytes); err == nil {
			t.Errorf("非法存储键 %q 应被拒绝", key)
		}
	}
}

func TestValidateFileRejectsBadSHA(t *testing.T) {
	f := validFile()
	f.SHA256 = "xyz"
	if err := ValidateFile(f, DefaultMaxFileBytes); err == nil {
		t.Fatal("非法 sha256 应被拒绝")
	}
}
