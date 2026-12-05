package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDropFilesOpensArchive(t *testing.T) {
	path := fixtureZIP(t)
	a := New()
	tt := ui.NewTester(a.View, 1200, 820)

	box, ok := tt.Find("拖入压缩包，或点击选择文件")
	if !ok {
		t.Fatal("drop zone text not found")
	}
	if !tt.DropFiles(box.X+box.W/2, box.Y+box.H/2, path) {
		t.Fatal("drop zone did not take the dropped file")
	}
	if a.pendingOpen != path {
		t.Fatalf("pendingOpen = %q, want %q", a.pendingOpen, filepath.Clean(path))
	}
}
