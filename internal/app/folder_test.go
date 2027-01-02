package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"unmoji/internal/encoding"
	"unmoji/internal/extract"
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

func TestFolderTreeAndFilters(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("folder mode is Linux-only")
	}
	root := t.TempDir()
	dir, _ := encoding.Encode("图片", encoding.GBK)
	file, _ := encoding.Encode("封面.jpg", encoding.GBK)
	if err := os.Mkdir(filepath.Join(root, string(dir)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, string(dir), string(file)), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "normal.txt"), []byte("n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFolderApp(t, root)
	tt := ui.NewTester(a.View, 1200, 820)

	if err := tt.Click("树形"); err != nil {
		t.Fatalf("tree mode: %v", err)
	}
	tt.Frame()
	if !a.folderTreeMode {
		t.Fatal("tree mode did not turn on")
	}
	if !tt.HasText("图片") || !tt.HasText("封面.jpg") {
		t.Fatalf("tree rows missing; texts: %v", tt.Texts())
	}

	if err := tt.Click("有变化"); err != nil {
		t.Fatalf("changed filter: %v", err)
	}
	tt.Frame()
	if a.folderFilter != 1 {
		t.Fatalf("filter = %d, want 1", a.folderFilter)
	}
	if !tt.HasText("封面.jpg") {
		t.Fatalf("changed row missing; texts: %v", tt.Texts())
	}
	if tt.HasText("normal.txt") {
		t.Fatalf("unchanged row still shown; texts: %v", tt.Texts())
	}

	if err := tt.Click("平铺"); err != nil {
		t.Fatalf("flat mode: %v", err)
	}
	tt.Frame()
	if a.folderTreeMode {
		t.Fatal("flat mode did not turn on")
	}

	a.folderSetAll(false)
	if a.folderStats.Unselected != len(a.folderRows) || a.folderStats.Selected != 0 || a.folderStats.Skipped != 0 {
		t.Fatalf("stats after deselect = %+v, want all unselected", a.folderStats)
	}
	a.folderFilter = 2
	if got := a.filteredFolderRows(); len(got) != 0 {
		t.Fatalf("warning filter with nothing selected shows %d rows, want none", len(got))
	}
	a.folderFilter = 4
	if got := a.filteredFolderRows(); len(got) != len(a.folderRows) {
		t.Fatalf("unselected filter with nothing selected shows %d of %d rows, want all", len(got), len(a.folderRows))
	}
	a.folderFilter = 5
	if got := a.filteredFolderRows(); len(got) != 0 {
		t.Fatalf("skip filter with nothing selected shows %d rows, want none", len(got))
	}
}

func TestFiltersSeparateWarningsFromSkipped(t *testing.T) {
	a := newLoadedApp(t)
	a.setAll(false)
	a.filter = 2
	if got := a.filteredRows(); len(got) != 0 {
		t.Fatalf("archive warning filter with nothing selected shows %d rows, want none", len(got))
	}
	a.filter = 4
	if got := a.filteredRows(); len(got) != len(a.rows) {
		t.Fatalf("archive unselected filter with nothing selected shows %d of %d rows, want all", len(got), len(a.rows))
	}
	a.filter = 5
	if got := a.filteredRows(); len(got) != 0 {
		t.Fatalf("archive skip filter with nothing selected shows %d rows, want none", len(got))
	}
}

func TestFiltersSplitUnselectedAndSkipped(t *testing.T) {
	a := New()
	a.rows = []extract.Row{
		{Selected: false},
		{Selected: true, Skip: true},
		{Selected: true},
	}
	a.filter = 4
	if got := a.filteredRows(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("archive unselected filter = %v, want only row 0", got)
	}
	a.filter = 5
	if got := a.filteredRows(); len(got) != 1 || got[0] != 1 {
		t.Fatalf("archive skip filter = %v, want only row 1", got)
	}

	a.folderRows = []folder.Row{
		{Selected: false},
		{Selected: true, Skip: true},
		{Selected: true},
	}
	a.folderFilter = 4
	if got := a.filteredFolderRows(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("folder unselected filter = %v, want only row 0", got)
	}
	a.folderFilter = 5
	if got := a.filteredFolderRows(); len(got) != 1 || got[0] != 1 {
		t.Fatalf("folder skip filter = %v, want only row 1", got)
	}
}

func TestFolderSelectNeedsRepair(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("folder mode is Linux-only")
	}
	root := t.TempDir()
	raw, _ := encoding.Encode("报告.txt", encoding.GBK)
	if err := os.WriteFile(filepath.Join(root, string(raw)), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "normal.txt"), []byte("n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newFolderApp(t, root)
	tt := ui.NewTester(a.View, 1200, 820)
	if err := tt.Click("只选需修复"); err != nil {
		t.Fatalf("select needs repair: %v", err)
	}
	tt.Frame()
	for i, r := range a.folderRows {
		want := r.Changed && !r.Skip
		if a.folderChecked[i] != want {
			t.Fatalf("row %q checked = %v, want %v", r.Entry.Name, a.folderChecked[i], want)
		}
	}
}

func TestWarningFilterShowsOnlyActiveWarnings(t *testing.T) {
	a := New()
	a.rows = []extract.Row{
		{Selected: true, Warnings: []string{"w"}},
		{Selected: false, Warnings: []string{"w"}},
		{Selected: true, Skip: true, Warnings: []string{"w"}},
	}
	a.checked = []bool{true, false, true}
	a.filter = 2
	if got := a.filteredRows(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("archive warning filter = %v, want only row 0", got)
	}

	a.folderRows = []folder.Row{
		{Selected: true, Warnings: []string{"w"}},
		{Selected: false, Warnings: []string{"w"}},
		{Selected: true, Skip: true, Warnings: []string{"w"}},
	}
	a.folderFilter = 2
	if got := a.filteredFolderRows(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("folder warning filter = %v, want only row 0", got)
	}
}

func TestFolderUnsupportedModal(t *testing.T) {
	a := New()
	a.showFolderUnsupported = true
	tt := ui.NewTester(a.View, 1200, 820)
	if !tt.HasText("文件夹功能目前只支持 Linux") {
		t.Fatalf("unsupported modal missing; texts: %v", tt.Texts())
	}
	if err := tt.Click("知道了"); err != nil {
		t.Fatalf("close modal: %v", err)
	}
	tt.Frame()
	if a.showFolderUnsupported {
		t.Fatal("modal did not close")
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

func TestFolderNewScanDefaultsToChangedFilter(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("folder mode is Linux-only")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "normal.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New()
	if a.folderFilter != 1 {
		t.Fatalf("default folder filter = %d, want 1", a.folderFilter)
	}
	// Selecting a new folder resets a manual filter to "changed".
	a.folderFilter = 3
	a.ScanFolder(root, false)
	if a.folderFilter != 1 {
		t.Fatalf("filter after new scan = %d, want 1", a.folderFilter)
	}
	// Rescanning or refreshing the same folder keeps the user's filter.
	a.folderFilter = 4
	a.ScanFolder(root, true)
	if a.folderFilter != 4 {
		t.Fatalf("filter after refresh = %d, want 4", a.folderFilter)
	}
}
