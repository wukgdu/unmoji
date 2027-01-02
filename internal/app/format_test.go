package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"unmoji/internal/archive"
)

func fixtureTGZ(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte("data")
	if err := tw.WriteHeader(&tar.Header{Name: "report.txt", Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fixture.tgz")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func newLoadedTGZApp(t *testing.T) *App {
	t.Helper()
	path := fixtureTGZ(t)
	ar, err := archive.Open(path, archive.TARGZ)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ar.Close() })

	a := New()
	a.ar = ar
	a.archivePath = path
	a.format = archive.TARGZ
	a.formatChoice = string(archive.TARGZ)
	a.entries = ar.Entries()
	a.checked = make([]bool, len(a.entries))
	for i := range a.checked {
		a.checked[i] = true
	}
	a.destPath = filepath.Dir(path)
	a.rebuild()
	return a
}

func waitFormat(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for a.formatLoading && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	if a.formatLoading {
		t.Fatal("format switch did not finish")
	}
}

func TestFormatSelectRecoversFromWrongChoice(t *testing.T) {
	a := newLoadedTGZApp(t)
	tt := ui.NewTester(a.View, 1200, 820)

	if err := tt.Click("TAR.GZ / TGZ"); err != nil {
		t.Fatalf("open format select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("ZIP"); err != nil {
		t.Fatalf("choose ZIP: %v", err)
	}
	waitFormat(t, a)
	tt.Frame()

	if a.formatChoice != string(archive.ZIP) {
		t.Fatalf("formatChoice = %q, want the failed choice to stay visible", a.formatChoice)
	}
	if a.format != archive.TARGZ {
		t.Fatalf("format = %q, want the loaded format to stay", a.format)
	}
	if !strings.Contains(a.loadErr, "切换格式失败") {
		t.Fatalf("loadErr = %q, want a format switch error", a.loadErr)
	}
	if !tt.HasText("ZIP") {
		t.Fatalf("trigger does not show the chosen format; texts: %v", tt.Texts())
	}

	a.showExtract = false
	a.beginExtract()
	if a.showExtract {
		t.Fatal("extract opened while the chosen format is not loaded")
	}

	// The trigger now shows ZIP; reopen it and choose the working format.
	if err := tt.Click("ZIP"); err != nil {
		t.Fatalf("reopen format select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("TAR.GZ / TGZ"); err != nil {
		t.Fatalf("choose TAR.GZ / TGZ: %v", err)
	}
	waitFormat(t, a)
	tt.Frame()

	if a.formatChoice != string(archive.TARGZ) || a.format != archive.TARGZ {
		t.Fatalf("did not return to TAR.GZ: choice=%q format=%q", a.formatChoice, a.format)
	}
	if a.loadErr != "" {
		t.Fatalf("loadErr = %q, want it cleared", a.loadErr)
	}

	a.beginExtract()
	if !a.showExtract {
		t.Fatal("extract did not open after returning to the working format")
	}
}
