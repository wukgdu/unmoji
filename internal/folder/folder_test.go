package folder

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"unmoji/internal/encoding"
)

func gbkName(t *testing.T, s string) string {
	t.Helper()
	b, ok := encoding.Encode(s, encoding.GBK)
	if !ok {
		t.Fatalf("encode %q as GBK", s)
	}
	return string(b)
}

func writeFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestScanBuildApplyAndUndo(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("raw-byte file names are a Linux case")
	}
	root := t.TempDir()
	report := gbkName(t, "报告.txt")
	pics := gbkName(t, "图片")
	cover := gbkName(t, "封面.jpg")
	if err := os.Mkdir(filepath.Join(root, pics), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, report), "hello")
	writeFile(t, filepath.Join(root, pics, cover), "image")
	writeFile(t, filepath.Join(root, "normal.txt"), "plain")

	entries, err := Scan(root, true)
	if err != nil {
		t.Fatal(err)
	}
	det := Detect(entries)
	if det.Best != encoding.GB18030 && det.Best != encoding.GBK && det.Best != encoding.GB2312 {
		t.Fatalf("detected %s (%s), want a Chinese encoding", det.Best, det.Reason)
	}

	rows, stats := Build(root, entries, Options{Source: det.Best, Conflict: KeepBoth})
	if stats.Changed != 3 || stats.Selected != 4 {
		t.Fatalf("stats = %+v, want 3 changed of 4 selected", stats)
	}
	for _, r := range rows {
		if r.Entry.Rel == pics+"/"+cover && r.Output != "图片/封面.jpg" {
			t.Fatalf("nested preview = %q, want 图片/封面.jpg", r.Output)
		}
	}
	rep, err := Apply(root, rows)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Renamed != 3 {
		t.Fatalf("renamed %d, want 3; errors %+v", rep.Renamed, rep.Errors)
	}
	if got := readFile(t, filepath.Join(root, "报告.txt")); got != "hello" {
		t.Fatalf("content = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "图片", "封面.jpg")); got != "image" {
		t.Fatalf("nested content = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "normal.txt")); got != "plain" {
		t.Fatalf("untouched content = %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, report)); !os.IsNotExist(err) {
		t.Fatalf("old name still exists: %v", err)
	}

	if _, err := Undo(rep.Renames); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(root, report)); got != "hello" {
		t.Fatalf("content after undo = %q", got)
	}
	if got := readFile(t, filepath.Join(root, pics, cover)); got != "image" {
		t.Fatalf("nested content after undo = %q", got)
	}
}

func TestConflictKeepsBothAndKeepsUTF8Names(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("raw-byte file names are a Linux case")
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "报告.txt"), "keep")
	conflict := gbkName(t, "报告.txt")
	writeFile(t, filepath.Join(root, conflict), "gbk")

	entries, err := Scan(root, true)
	if err != nil {
		t.Fatal(err)
	}
	det := Detect(entries)
	rows, _ := Build(root, entries, Options{Source: det.Best, Conflict: KeepBoth})

	var fixed Row
	for _, r := range rows {
		if r.Entry.Name == conflict {
			fixed = r
		}
		if r.Entry.Name == "报告.txt" && r.Changed {
			t.Fatalf("valid UTF-8 name was changed: %+v", r)
		}
	}
	if !fixed.Changed || fixed.Output != "报告 (1).txt" {
		t.Fatalf("conflicting row = %+v, want 报告 (1).txt", fixed)
	}

	rep, err := Apply(root, rows)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Renamed != 1 {
		t.Fatalf("renamed %d, want 1", rep.Renamed)
	}
	if got := readFile(t, filepath.Join(root, "报告.txt")); got != "keep" {
		t.Fatalf("original content = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "报告 (1).txt")); got != "gbk" {
		t.Fatalf("renamed content = %q", got)
	}
}

func TestApplyHandlesSwap(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a"), "A")
	writeFile(t, filepath.Join(root, "b"), "B")
	rows := []Row{
		{Entry: Entry{Rel: "a", Name: "a"}, Output: "b", Changed: true, Selected: true},
		{Entry: Entry{Rel: "b", Name: "b"}, Output: "a", Changed: true, Selected: true},
	}
	rep, err := Apply(root, rows)
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(root, "a")); got != "B" {
		t.Fatalf("a = %q, want B", got)
	}
	if got := readFile(t, filepath.Join(root, "b")); got != "A" {
		t.Fatalf("b = %q, want A", got)
	}
	if _, err := Undo(rep.Renames); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(root, "a")); got != "A" {
		t.Fatalf("a after undo = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "b")); got != "B" {
		t.Fatalf("b after undo = %q", got)
	}
}

func TestDetectGBKThatIsValidUTF8(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("raw-byte file names are a Linux case")
	}
	// The GBK bytes of 图片 are also valid UTF-8, so the usual fast path
	// would call them UTF-8. It must compare the two readings.
	name := gbkName(t, "图片")
	if !utf8.ValidString(name) {
		t.Fatalf("test fixture is not valid UTF-8: %q", name)
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, name), "pic")

	entries, err := Scan(root, true)
	if err != nil {
		t.Fatal(err)
	}
	det := Detect(entries)
	if det.Best != encoding.GB18030 && det.Best != encoding.GBK && det.Best != encoding.GB2312 {
		t.Fatalf("detected %s, want a Chinese encoding; reason %s", det.Best, det.Reason)
	}
	rows, _ := Build(root, entries, Options{Source: det.Best, Conflict: KeepBoth})
	if len(rows) != 1 || rows[0].Name != "图片" || !rows[0].Changed {
		t.Fatalf("rows = %+v, want 图片", rows)
	}
	if _, err := Apply(root, rows); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(root, "图片")); got != "pic" {
		t.Fatalf("content = %q", got)
	}
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLocalFolderFixture(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("folder fixtures are Linux-only")
	}
	src := filepath.Join("..", "..", "testdata", "folder-gbk")
	if _, err := os.Stat(src); err != nil {
		if os.Getenv("UNMOJI_REQUIRE_FIXTURES") == "1" {
			t.Fatalf("folder-gbk missing; run go run scripts/gen-testdata.go")
		}
		t.Logf("folder-gbk not generated; run go run scripts/gen-testdata.go")
		return
	}
	root := t.TempDir()
	copyTree(t, src, root)
	entries, err := Scan(root, true)
	if err != nil {
		t.Fatal(err)
	}
	det := Detect(entries)
	if det.Best != encoding.GB18030 && det.Best != encoding.GBK && det.Best != encoding.GB2312 {
		t.Fatalf("detected %s, want a Chinese encoding", det.Best)
	}
	rows, stats := Build(root, entries, Options{Source: det.Best, Conflict: KeepBoth})
	if stats.Changed != 5 {
		t.Fatalf("stats = %+v, want five changed names", stats)
	}
	if _, err := Apply(root, rows); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(root, "项目", "报告.txt")); got != "hello unmoji\n" {
		t.Fatalf("content = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "项目", "图片", "封面.jpg")); got != "fake-jpeg" {
		t.Fatalf("nested content = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "normal.txt")); got != "plain\n" {
		t.Fatalf("untouched content = %q", got)
	}
}

func TestRepairsCP437Mojibake(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("folder mode is Linux-only")
	}
	root := t.TempDir()
	mojibake := func(s string) string {
		raw, ok := encoding.Encode(s, encoding.GBK)
		if !ok {
			t.Fatalf("encode %q as GBK", s)
		}
		m, ok := encoding.Decode(raw, encoding.CP437)
		if !ok {
			t.Fatalf("decode %q as CP437", s)
		}
		return m
	}
	dir := mojibake("项目")
	file := mojibake("报告.txt")
	sub := mojibake("图片")
	pic := mojibake("封面.jpg")
	if err := os.MkdirAll(filepath.Join(root, dir, sub), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, dir, file), "hello")
	writeFile(t, filepath.Join(root, dir, sub, pic), "image")
	writeFile(t, filepath.Join(root, "normal.txt"), "plain")

	entries, err := Scan(root, true)
	if err != nil {
		t.Fatal(err)
	}
	det := Detect(entries)
	if det.Best != encoding.GB18030 && det.Best != encoding.GBK && det.Best != encoding.GB2312 {
		t.Fatalf("detected %s, want a Chinese encoding; reason %s", det.Best, det.Reason)
	}
	if !strings.Contains(det.Reason, "CP437") {
		t.Fatalf("reason = %q, want the CP437 bridge", det.Reason)
	}
	rows, stats := Build(root, entries, Options{Source: det.Best, Conflict: KeepBoth})
	if stats.Changed != 4 {
		t.Fatalf("stats = %+v, want four changed names", stats)
	}
	rep, err := Apply(root, rows)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Renamed != 4 {
		t.Fatalf("renamed %d, want 4", rep.Renamed)
	}
	if got := readFile(t, filepath.Join(root, "项目", "报告.txt")); got != "hello" {
		t.Fatalf("content = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "项目", "图片", "封面.jpg")); got != "image" {
		t.Fatalf("nested content = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "normal.txt")); got != "plain" {
		t.Fatalf("untouched content = %q", got)
	}
}

func TestRepairsCP936Mojibake(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("folder mode is Linux-only")
	}
	root := t.TempDir()
	cp936 := func(s string) string {
		raw, ok := encoding.Encode(s, encoding.ShiftJIS)
		if !ok {
			t.Fatalf("encode %q as Shift_JIS", s)
		}
		m, ok := encoding.Decode(raw, encoding.GBK)
		if !ok {
			t.Fatalf("decode %q as GBK", s)
		}
		return m
	}
	dir := cp936("画像")
	file := cp936("報告書.txt")
	sub := cp936("表紙.jpg")
	if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, dir, file), "hello")
	writeFile(t, filepath.Join(root, dir, sub), "image")
	writeFile(t, filepath.Join(root, "normal.txt"), "plain")

	entries, err := Scan(root, true)
	if err != nil {
		t.Fatal(err)
	}
	det := Detect(entries)
	if det.Best != encoding.ShiftJIS {
		t.Fatalf("detected %s, want Shift_JIS; reason %s", det.Best, det.Reason)
	}
	if !strings.Contains(det.Reason, "GBK") {
		t.Fatalf("reason = %q, want the GBK bridge", det.Reason)
	}
	rows, stats := Build(root, entries, Options{Source: det.Best, Conflict: KeepBoth})
	if stats.Changed != 3 {
		t.Fatalf("stats = %+v, want three changed names", stats)
	}
	rep, err := Apply(root, rows)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Renamed != 3 {
		t.Fatalf("renamed %d, want 3", rep.Renamed)
	}
	if got := readFile(t, filepath.Join(root, "画像", "報告書.txt")); got != "hello" {
		t.Fatalf("content = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "画像", "表紙.jpg")); got != "image" {
		t.Fatalf("nested content = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "normal.txt")); got != "plain" {
		t.Fatalf("untouched content = %q", got)
	}
}

func TestDetectKeepsUTF8OnlyFolder(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "报告.txt"), "u")
	if err := os.Mkdir(filepath.Join(root, "图片"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "图片", "封面.jpg"), "u")
	entries, err := Scan(root, true)
	if err != nil {
		t.Fatal(err)
	}
	det := Detect(entries)
	if det.Best != encoding.UTF8 {
		t.Fatalf("detected %s, want UTF-8; reason %s", det.Best, det.Reason)
	}
	_, stats := Build(root, entries, Options{Source: det.Best, Conflict: KeepBoth})
	if stats.Changed != 0 || stats.Selected != 3 {
		t.Fatalf("stats = %+v, want an unchanged UTF-8 folder", stats)
	}
}

func TestBuildCountsOnlySelected(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "a")
	writeFile(t, filepath.Join(root, "b.txt"), "b")
	entries, err := Scan(root, false)
	if err != nil {
		t.Fatal(err)
	}
	rows, stats := Build(root, entries, Options{
		Source:   encoding.UTF8,
		Selected: []bool{false, true},
	})
	if stats.Selected != 1 || stats.Unselected != 1 || stats.Changed != 0 || stats.Skipped != 0 {
		t.Fatalf("stats = %+v, want one selected and one unselected", stats)
	}
	if len(rows) != 2 || rows[0].Selected || !rows[1].Selected {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestApplyRollsBackOnFailure(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a"), "A")
	writeFile(t, filepath.Join(root, "b"), "B")
	rows := []Row{
		{Entry: Entry{Rel: "a", Name: "a"}, Output: "b", ApplyOutput: "b", Changed: true, Selected: true},
	}
	rep, err := Apply(root, rows)
	if err == nil {
		t.Fatal("Apply succeeded over an existing target")
	}
	if rep.Renamed != 0 {
		t.Fatalf("renamed = %d, want a rollback", rep.Renamed)
	}
	if got := readFile(t, filepath.Join(root, "a")); got != "A" {
		t.Fatalf("a = %q, want A", got)
	}
	if got := readFile(t, filepath.Join(root, "b")); got != "B" {
		t.Fatalf("b = %q, want B", got)
	}
}

func TestScanNonRecursiveKeepsDirectChildren(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "dir", "inside.txt"), "x")
	writeFile(t, filepath.Join(root, "top.txt"), "y")

	entries, err := Scan(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v, want the directory and top.txt", entries)
	}
	for _, e := range entries {
		if e.Rel == "dir/inside.txt" {
			t.Fatalf("non-recursive scan descended: %+v", entries)
		}
	}
}

func TestPlannerCachesDecodedNamesAndRefreshesDiskState(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("raw-byte file names are a Linux case")
	}
	root := t.TempDir()
	raw := gbkName(t, "报告.txt")
	writeFile(t, filepath.Join(root, raw), "hello")
	entries, err := Scan(root, true)
	if err != nil {
		t.Fatal(err)
	}
	planner := NewPlanner()
	opt := Options{Source: encoding.GBK, Conflict: KeepBoth}
	rows, _ := planner.Build(root, entries, opt)
	if len(rows) != 1 || rows[0].Name != "报告.txt" || !rows[0].Changed {
		t.Fatalf("first plan = %+v", rows)
	}
	cached := len(planner.cache)
	if cached == 0 {
		t.Fatal("planner did not cache any decoded names")
	}
	// Rebuilding without changing names reuses the cache. A new conflicting
	// file on disk must still be seen by the next plan.
	writeFile(t, filepath.Join(root, "报告.txt"), "other")
	rows, _ = planner.Build(root, entries, opt)
	if len(planner.cache) != cached {
		t.Fatalf("cache entries = %d, want %d after repeated build", len(planner.cache), cached)
	}
	if len(rows) != 1 || rows[0].Output != "报告 (1).txt" {
		t.Fatalf("conflict plan = %q, want 报告 (1).txt", rows[0].Output)
	}
}
