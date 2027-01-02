package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"unmoji/internal/encoding"
)

func runCLI(stdin string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func makeCLIZIP(t *testing.T, name, body string) string {
	t.Helper()
	raw, ok := encoding.Encode(name, encoding.GBK)
	if !ok {
		t.Fatalf("encode %q as GBK", name)
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: string(raw), NonUTF8: true, Method: zip.Store}
	f, err := w.CreateHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "gbk.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCLIInspectAndExtract(t *testing.T) {
	path := makeCLIZIP(t, "报告.txt", "hello")

	code, out, errOut := runCLI("", "inspect", path)
	if code != 0 {
		t.Fatalf("inspect exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "报告.txt") || !strings.Contains(out, "GB") {
		t.Fatalf("inspect output missing repaired name or encoding:\n%s", out)
	}

	// Flags after the positional argument must work too.
	code, out, errOut = runCLI("", "inspect", path, "--json")
	if code != 0 {
		t.Fatalf("inspect --json exit = %d, stderr = %s", code, errOut)
	}
	var preview inspectJSON
	if err := json.Unmarshal([]byte(out), &preview); err != nil {
		t.Fatalf("inspect JSON: %v\n%s", err, out)
	}
	if len(preview.Rows) != 1 || preview.Rows[0].Output != "报告.txt" || !preview.Rows[0].Changed {
		t.Fatalf("inspect JSON rows = %+v", preview.Rows)
	}

	dest := filepath.Join(t.TempDir(), "out")
	code, out, errOut = runCLI("", "extract", path, "--output", dest)
	if code != 0 {
		t.Fatalf("extract exit = %d, stderr = %s, stdout = %s", code, errOut, out)
	}
	body, err := os.ReadFile(filepath.Join(dest, "报告.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "hello" {
		t.Fatalf("extracted body = %q", body)
	}

	code, out, errOut = runCLI("", "extract", path, "--output", dest, "--conflict", "skip", "--json")
	if code != 0 {
		t.Fatalf("second extract exit = %d, stderr = %s", code, errOut)
	}
	var report extractJSON
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("extract JSON: %v\n%s", err, out)
	}
	if report.Skipped != 1 || report.Files != 0 {
		t.Fatalf("second extract report = %+v", report)
	}
}

func TestCLIPasswordFile(t *testing.T) {
	fixture := filepath.Join("..", "..", "internal", "archive", "testdata", "t2.7z")
	if _, err := os.Stat(fixture); err != nil {
		t.Skipf("7z fixture unavailable: %v", err)
	}
	code, _, errOut := runCLI("", "inspect", fixture)
	if code == 0 || !strings.Contains(errOut, "密码") {
		t.Fatalf("inspect without password = %d, stderr = %q", code, errOut)
	}
	code, out, errOut := runCLI("password\n", "inspect", fixture, "--password-file", "-")
	if code != 0 {
		t.Fatalf("inspect with password = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "7z") {
		t.Fatalf("inspect output = %s", out)
	}
}

func TestCLIFolderScanAndFix(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("folder mode is Linux-only")
	}
	root := t.TempDir()
	raw, _ := encoding.Encode("报告.txt", encoding.GBK)
	rawPath := filepath.Join(root, string(raw))
	if err := os.WriteFile(rawPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runCLI("", "scan", root, "--json")
	if code != 0 {
		t.Fatalf("scan exit = %d, stderr = %s", code, errOut)
	}
	var preview folderScanJSON
	if err := json.Unmarshal([]byte(out), &preview); err != nil {
		t.Fatalf("scan JSON: %v\n%s", err, out)
	}
	if len(preview.Rows) != 1 || preview.Rows[0].Output != "报告.txt" {
		t.Fatalf("scan rows = %+v", preview.Rows)
	}
	if _, err := os.Stat(rawPath); err != nil {
		t.Fatalf("scan changed the folder: %v", err)
	}

	code, out, errOut = runCLI("", "fix", root, "--dry-run")
	if code != 0 || !strings.Contains(out, "dry-run") {
		t.Fatalf("fix --dry-run = %d, stdout = %q, stderr = %q", code, out, errOut)
	}
	if _, err := os.Stat(rawPath); err != nil {
		t.Fatalf("dry-run changed the folder: %v", err)
	}

	code, out, errOut = runCLI("", "fix", root)
	if code != 0 {
		t.Fatalf("fix exit = %d, stderr = %s, stdout = %s", code, errOut, out)
	}
	if _, err := os.Stat(filepath.Join(root, "报告.txt")); err != nil {
		t.Fatalf("fixed name missing: %v", err)
	}
	if _, err := os.Stat(rawPath); !os.IsNotExist(err) {
		t.Fatalf("old name still exists: %v", err)
	}
}

func TestCLIUsage(t *testing.T) {
	code, _, errOut := runCLI("", "nope")
	if code != 2 || !strings.Contains(errOut, "未知命令") {
		t.Fatalf("unknown command = %d, stderr = %q", code, errOut)
	}
	code, out, _ := runCLI("", "version")
	if code != 0 || !strings.Contains(out, "unmoji-cli") {
		t.Fatalf("version = %d, stdout = %q", code, out)
	}
}
