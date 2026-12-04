package app

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"
)

func fixtureZIP(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range []string{"项目/", "项目/报告.txt", "项目/图片/封面.jpg"} {
		raw, ok := encoding.Encode(name, encoding.GBK)
		if !ok {
			t.Fatalf("encode %q", name)
		}
		h := &zip.FileHeader{Name: string(raw), NonUTF8: true, Method: zip.Store}
		if name[len(name)-1] == '/' {
			h.SetMode(os.ModeDir | 0o755)
		}
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if name[len(name)-1] != '/' {
			_, _ = f.Write([]byte("data"))
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fixture.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func newLoadedApp(t *testing.T) *App {
	t.Helper()
	path := fixtureZIP(t)
	ar, err := archive.Open(path, archive.ZIP)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ar.Close() })

	a := New()
	a.win = nil
	if png, err := os.ReadFile("../../resources/icon.png"); err == nil {
		a.SetIconPNG(png)
	}
	a.ar = ar
	a.archivePath = path
	a.format = archive.ZIP
	a.formatChoice = string(archive.ZIP)
	a.entries = ar.Entries()
	var raws [][]byte
	for _, e := range a.entries {
		if !e.NameUTF8 {
			raws = append(raws, e.RawName)
		}
	}
	a.detection = encoding.Detect(raws)
	a.sourceEnc = a.detection.Best
	a.checked = make([]bool, len(a.entries))
	for i := range a.checked {
		a.checked[i] = true
	}
	a.destPath = filepath.Dir(path)
	a.rebuild()
	return a
}

func TestViewShowsDecodedPreview(t *testing.T) {
	a := newLoadedApp(t)
	tt := ui.NewTester(a.View, 1200, 820)
	if !tt.HasText("项目/报告.txt") {
		t.Fatalf("preview does not show the decoded name; texts: %v", tt.Texts())
	}
	if !tt.HasText("自动检测 · GB18030") {
		t.Errorf("detected encoding missing from the source select; texts: %v", tt.Texts())
	}
	wantConf := fmt.Sprintf("置信度 %d%%", int(a.detection.Confidence*100+0.5))
	if !tt.HasText(wantConf) {
		t.Errorf("confidence tag %q missing; texts: %v", wantConf, tt.Texts())
	}
}

func TestViewOpensExtractModal(t *testing.T) {
	a := newLoadedApp(t)
	tt := ui.NewTester(a.View, 1200, 820)
	if err := tt.Click("开始解压"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.showExtract {
		t.Fatal("extract modal did not open")
	}
	if !tt.HasText("确认解压位置") {
		t.Fatalf("extract modal title missing; texts: %v", tt.Texts())
	}
	if !tt.HasText("保留修改时间") {
		t.Errorf("metadata options missing")
	}
}

func TestViewOpensCandidateModal(t *testing.T) {
	a := newLoadedApp(t)
	tt := ui.NewTester(a.View, 1200, 820)
	if err := tt.Click("候选编码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.showCandidates {
		t.Fatal("candidate modal did not open")
	}
	if !tt.HasText("选择正确的编码") {
		t.Fatalf("candidate modal title missing; texts: %v", tt.Texts())
	}
}

func TestViewExtracts(t *testing.T) {
	a := newLoadedApp(t)
	a.destPath = t.TempDir()
	tt := ui.NewTester(a.View, 1200, 820)
	if err := tt.Click("开始解压"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("开始解压"); err != nil {
		t.Fatal(err)
	}
	if !a.showReport || a.report == nil {
		t.Fatalf("extraction did not finish: extracting=%v report=%v", a.extracting, a.report)
	}
	if len(a.report.Errors) != 0 {
		t.Fatalf("errors: %+v", a.report.Errors)
	}
	if _, err := os.Stat(filepath.Join(a.destPath, "项目", "报告.txt")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("解压完成") {
		t.Errorf("result page missing; texts: %v", tt.Texts())
	}
}

func TestViewOpensEncodingMenu(t *testing.T) {
	a := newLoadedApp(t)
	tt := ui.NewTester(a.View, 1200, 820)
	if err := tt.Click("自动检测 · GB18030"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("GB18030") {
		t.Fatalf("encoding menu did not open; texts: %v", tt.Texts())
	}
}

func TestViewTreeMode(t *testing.T) {
	a := newLoadedApp(t)
	a.treeMode = true
	tt := ui.NewTester(a.View, 1200, 820)
	if !tt.HasText("图片") {
		t.Fatalf("tree rows missing; texts: %v", tt.Texts())
	}
	if !tt.HasText("报告.txt") {
		t.Errorf("file name missing from tree; texts: %v", tt.Texts())
	}
}

func TestConflictHidesProgress(t *testing.T) {
	a := newLoadedApp(t)
	a.showProgress = true
	a.showConflict = true
	a.conflictPath = "/tmp/项目/报告.txt"
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("文件已存在") {
		t.Fatalf("conflict prompt missing; texts: %v", tt.Texts())
	}
	if tt.HasText("正在解压") {
		t.Fatal("progress modal is still shown over the conflict prompt")
	}
}

func TestAboutModal(t *testing.T) {
	a := newLoadedApp(t)
	a.OpenAbout()
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("解乱 Unmoji") {
		t.Fatalf("about title missing; texts: %v", tt.Texts())
	}
	if !tt.HasText("github.com/wukgdu") {
		t.Fatalf("maintainer missing; texts: %v", tt.Texts())
	}
	if !tt.HasText("版本") {
		t.Fatalf("version label missing; texts: %v", tt.Texts())
	}
}

func TestEntrySourceSelectClick(t *testing.T) {
	a := newLoadedApp(t)
	tt := ui.NewTester(a.View, 1200, 820)
	if err := tt.Click("全局"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("GBK"); err != nil {
		t.Fatal(err)
	}
	if len(a.rows) < 2 || a.rows[1].Override != encoding.GBK {
		t.Fatalf("rows[1] = %+v, want GBK override", a.rows[1])
	}
}
