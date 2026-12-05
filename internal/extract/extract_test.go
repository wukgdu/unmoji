package extract

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"
)

type zipItem struct {
	name string
	dir  bool
	link string
	body string
	mode os.FileMode
	mod  time.Time
}

func buildZIP(t *testing.T, items []zipItem) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, it := range items {
		raw, ok := encoding.Encode(it.name, encoding.GBK)
		if !ok {
			t.Fatalf("encode %q", it.name)
		}
		h := &zip.FileHeader{Name: string(raw), NonUTF8: true, Method: zip.Store}
		mode := it.mode
		if it.dir {
			mode |= os.ModeDir
		}
		if it.link != "" {
			mode |= os.ModeSymlink
		}
		if mode != 0 {
			h.SetMode(mode)
		}
		if !it.mod.IsZero() {
			h.Modified = it.mod
		}
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if it.link != "" {
			_, _ = f.Write([]byte(it.link))
		} else if !it.dir {
			_, _ = f.Write([]byte(it.body))
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBuildAndExtractGBKZIP(t *testing.T) {
	mod := time.Date(2024, 3, 5, 10, 20, 30, 0, time.Local)
	path := buildZIP(t, []zipItem{
		{name: "项目/", dir: true, mode: 0o755, mod: mod},
		{name: "项目/报告.txt", body: "hello", mode: 0o640, mod: mod},
		{name: "项目/链接.txt", link: "报告.txt", mode: 0o777, mod: mod},
	})
	a, err := archive.Open(path, archive.ZIP)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	rows, stats := Build(a.Entries(), Options{
		Source: encoding.GBK, Dest: encoding.UTF8,
		Conflict: Rename, PreserveTimes: true, PreservePerms: true,
	})
	if stats.Changed != 3 {
		t.Errorf("changed = %d, want 3", stats.Changed)
	}
	if rows[0].Output != "项目" {
		t.Errorf("dir output = %q, want 项目", rows[0].Output)
	}
	if rows[1].Output != "项目/报告.txt" {
		t.Errorf("file output = %q, want 项目/报告.txt", rows[1].Output)
	}
	if !rows[1].Changed {
		t.Errorf("file was not marked changed: naive=%q name=%q", rows[1].Naive, rows[1].Name)
	}

	dest := t.TempDir()
	rep := Run(context.Background(), a, rows, dest, Options{
		PreserveTimes: true, PreservePerms: true,
	}, nil)
	if len(rep.Errors) != 0 {
		t.Fatalf("errors: %+v", rep.Errors)
	}
	if rep.Files != 2 || rep.Dirs != 1 {
		t.Errorf("report = %+v", rep)
	}
	info, err := os.Stat(filepath.Join(dest, "项目", "报告.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want 0640", info.Mode().Perm())
	}
	if d := info.ModTime().Sub(mod); d < -2*time.Second || d > 2*time.Second {
		t.Errorf("mtime = %v, want %v", info.ModTime(), mod)
	}
	target, err := os.Readlink(filepath.Join(dest, "项目", "链接.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if target != "报告.txt" {
		t.Errorf("symlink = %q", target)
	}
}

func TestBuildSplitsUnselectedFromSkipped(t *testing.T) {
	path := buildZIP(t, []zipItem{
		{name: "a.txt", body: "a", mode: 0o644},
		{name: "b.txt", body: "b", mode: 0o644},
	})
	a, err := archive.Open(path, archive.ZIP)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rows, stats := Build(a.Entries(), Options{
		Source: encoding.GBK, Dest: encoding.UTF8,
		Selected: []bool{true, false},
	})
	if stats.Selected != 1 || stats.Unselected != 1 || stats.Skipped != 0 {
		t.Fatalf("stats = %+v, want one selected and one unselected", stats)
	}
	if !rows[0].Selected || rows[0].Skip {
		t.Fatalf("row 0 = %+v, want selected and processed", rows[0])
	}
	if rows[1].Selected || !rows[1].Skip {
		t.Fatalf("row 1 = %+v, want unselected and skipped for extraction", rows[1])
	}
}

func TestBuildCountsWarningsOnlyForActiveRows(t *testing.T) {
	path := buildZIP(t, []zipItem{{name: "报告.txt", body: "x", mode: 0o644}})
	a, err := archive.Open(path, archive.ZIP)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	rows, stats := Build(a.Entries(), Options{Source: encoding.UTF8, Dest: encoding.UTF8})
	if len(rows) != 1 || len(rows[0].Warnings) == 0 {
		t.Fatalf("rows = %+v, want a decode warning", rows)
	}
	if stats.Warnings != 1 {
		t.Fatalf("warnings = %d, want 1 for the selected row", stats.Warnings)
	}

	_, stats = Build(a.Entries(), Options{
		Source: encoding.UTF8, Dest: encoding.UTF8, Selected: []bool{false},
	})
	if stats.Warnings != 0 {
		t.Fatalf("warnings = %d, want 0 for an unselected row", stats.Warnings)
	}
}

func TestBuildRejectsTraversal(t *testing.T) {
	path := buildZIP(t, []zipItem{
		{name: "../../etc/passwd", body: "x", mode: 0o644},
		{name: "safe.txt", body: "ok", mode: 0o644},
	})
	a, err := archive.Open(path, archive.ZIP)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rows, stats := Build(a.Entries(), Options{Source: encoding.GBK, Dest: encoding.UTF8})
	if !rows[0].Skip {
		t.Errorf("traversal entry was not skipped: %+v", rows[0])
	}
	if rows[1].Skip {
		t.Errorf("safe entry was skipped: %+v", rows[1])
	}
	if stats.Skipped != 1 {
		t.Errorf("skipped = %d, want 1", stats.Skipped)
	}
}
