package app

import (
	"os"
	"path/filepath"
	"testing"

	"unmoji/internal/extract"
)

func TestRefreshDestConflicts(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "项目"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "项目", "报告.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New()
	a.destPath = dir
	a.rows = []extract.Row{
		{Output: "项目/报告.txt", DiskName: "项目/报告.txt"},
		{Output: "项目/新文件.txt", DiskName: "项目/新文件.txt"},
	}
	a.checked = []bool{true, true}
	a.refreshDestConflicts()
	if a.destConflicts != 1 {
		t.Errorf("conflicts = %d, want 1", a.destConflicts)
	}
	if !a.destExists[0] || a.destExists[1] {
		t.Errorf("destExists = %+v", a.destExists)
	}
	if a.destFreeErr != nil {
		t.Logf("free space unavailable: %v", a.destFreeErr)
	}
}
