package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	yzip "github.com/yeka/zip"

	"unmoji/internal/archive"
)

func encryptedApp(t *testing.T, password string) *App {
	t.Helper()
	var buf bytes.Buffer
	w := yzip.NewWriter(&buf)
	ew, err := w.Encrypt("项目/报告.txt", "secret", yzip.AES256Encryption)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ew.Write([]byte("encrypted hello")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "encrypted.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	ar, err := archive.Open(path, archive.ZIP)
	if err != nil {
		t.Fatal(err)
	}
	a := New()
	a.win = nil
	a.ar = ar
	a.archivePath = path
	a.format = archive.ZIP
	a.formatChoice = string(archive.ZIP)
	a.entries = ar.Entries()
	a.password = password
	a.checked = []bool{true}
	a.destPath = t.TempDir()
	a.showExtract = false
	a.sourceEnc = "utf-8"
	a.rebuild()
	t.Cleanup(func() {
		if a.ar != nil {
			_ = a.ar.Close()
		}
	})
	return a
}

func TestEncryptedZIPShowsPasswordField(t *testing.T) {
	a := encryptedApp(t, "")
	tt := ui.NewTester(a.View, 1200, 820)
	if err := tt.Click("开始解压"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if !a.showExtract {
		t.Fatal("extract modal did not open")
	}
	if !tt.HasText("确认解压位置") {
		t.Fatalf("extract modal missing; texts: %v", tt.Texts())
	}
	if !a.hasEncrypted() {
		t.Fatal("encrypted entries missing")
	}
}

func TestEncryptedZIPNeedsPassword(t *testing.T) {
	a := encryptedApp(t, "")
	a.startExtract()
	if !a.showExtract {
		t.Error("extract modal closed without a password")
	}
	if !strings.Contains(a.loadErr, "密码") {
		t.Errorf("loadErr = %q, want a password message", a.loadErr)
	}
	if a.extracting {
		t.Error("extraction started without a password")
	}
}

func TestEncryptedZIPWrongPassword(t *testing.T) {
	a := encryptedApp(t, "wrong")
	a.startExtract()
	if !a.showExtract {
		t.Error("extract modal closed with a wrong password")
	}
	if !strings.Contains(a.loadErr, "密码不正确") {
		t.Errorf("loadErr = %q, want a wrong-password message", a.loadErr)
	}
	if a.extracting {
		t.Error("extraction started with a wrong password")
	}
}

func TestEncryptedZIPExtracts(t *testing.T) {
	a := encryptedApp(t, "secret")
	a.startExtract()
	if a.extracting {
		t.Error("extraction still running after a synchronous run")
	}
	if a.report == nil {
		t.Fatal("no report")
	}
	if len(a.report.Errors) != 0 {
		t.Fatalf("errors: %+v", a.report.Errors)
	}
	if _, err := os.Stat(filepath.Join(a.destPath, "项目", "报告.txt")); err != nil {
		t.Fatal(err)
	}
}
