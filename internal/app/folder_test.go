package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"unmoji/internal/encoding"
	"unmoji/internal/folder"
)

func newFolderApp(t *testing.T, root string) *App {
	t.Helper()
	entries, err := folder.Scan(root, true)
	if err != nil {
		t.Fatal(err)
	}
	a := New()
	a.mode = modeFolder
	a.folderRoot = root
	a.folderEntries = entries
	a.folderDetection = folder.Detect(entries)
	a.folderSourceChoice = string(encoding.Auto)
	a.folderSourceEnc = a.folderDetection.Best
	if a.folderDetection.ASCIIOnly || a.folderSourceEnc == "" {
		a.folderSourceEnc = encoding.UTF8
	}
	a.folderChecked = make([]bool, len(entries))
	for i := range a.folderChecked {
		a.folderChecked[i] = true
	}
	a.rebuildFolder()
	return a
}

func TestFolderViewPreviewAndConfirm(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("folder mode is Linux-only")
	}
	root := t.TempDir()
	raw, ok := encoding.Encode("报告.txt", encoding.GBK)
	if !ok {
		t.Fatal("encode GBK")
	}
	if err := os.WriteFile(filepath.Join(root, string(raw)), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newFolderApp(t, root)
	if a.folderStats.Changed != 1 {
		t.Fatalf("stats = %+v, want one changed name", a.folderStats)
	}
	tt := ui.NewTester(a.View, 1200, 820)
	if !tt.HasText("报告.txt") {
		t.Fatalf("preview does not show the repaired name; texts: %v", tt.Texts())
	}
	if err := tt.Click("开始重命名"); err != nil {
		t.Fatalf("open confirm: %v", err)
	}
	tt.Frame()
	if !a.showFolderConfirm {
		t.Fatal("confirm modal did not open")
	}
	if !tt.HasText("确认重命名") {
		t.Fatalf("confirm modal missing; texts: %v", tt.Texts())
	}

	a.showFolderConfirm = false
	a.folderUndo = []folder.Rename{{From: filepath.Join(root, "x"), To: filepath.Join(root, "y")}}
	a.folderReport = folder.Report{Renamed: 1, Elapsed: time.Millisecond}
	a.showFolderReport = true
	tt.Frame()
	if !tt.HasText("重命名完成") {
		t.Fatalf("report modal missing; texts: %v", tt.Texts())
	}
	if !tt.HasText("撤销本次重命名") {
		t.Fatalf("undo button missing; texts: %v", tt.Texts())
	}
}

func TestFolderModeSwitch(t *testing.T) {
	a := New()
	if a.mode != modeArchive {
		t.Fatalf("mode = %q, want archive", a.mode)
	}
	a.SetMode(string(modeFolder))
	if runtime.GOOS == "linux" && a.mode != modeFolder {
		t.Fatalf("mode = %q, want folder", a.mode)
	}
	a.SetMode(string(modeArchive))
	if a.mode != modeArchive {
		t.Fatalf("mode = %q, want archive", a.mode)
	}
}
