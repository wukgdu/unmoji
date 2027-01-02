package app

import (
	"os"
	"strings"
	"testing"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"
	"unmoji/internal/extract"
	"unmoji/internal/service"
	"unmoji/internal/settings"
)

func TestSetEntryEncoding(t *testing.T) {
	a := newLoadedApp(t)
	a.setEntryEncoding(1, encoding.Big5)
	if len(a.rows) < 2 || a.rows[1].Override != encoding.Big5 {
		t.Fatalf("rows[1] = %+v, want Big5 override", a.rows)
	}
	a.setEntryEncoding(1, "")
	if len(a.rows) < 2 || a.rows[1].Override != "" {
		t.Fatalf("rows[1] = %+v, want the global encoding", a.rows)
	}
}

func TestStartExtractBlocksOnSafety(t *testing.T) {
	a := newLoadedApp(t)
	a.destPath = t.TempDir()
	a.stats.Bytes = service.MaxTotalBytes + 1
	a.startExtract()
	if a.extracting {
		t.Fatal("extraction started despite the safety warning")
	}
	if !a.showExtract {
		t.Fatal("extract modal closed despite the safety warning")
	}
	if !strings.Contains(a.loadErr, "安全") {
		t.Errorf("loadErr = %q", a.loadErr)
	}
}

func TestAnswerConflictApplyAll(t *testing.T) {
	a := New()
	ch := make(chan extract.Decision, 1)
	a.conflictCh = ch
	a.showConflict = true
	a.answerConflict(extract.DecisionSkip, true)
	if d := <-ch; d != extract.DecisionSkip {
		t.Errorf("decision = %v", d)
	}
	if !a.applyAll || a.applyAllPolicy != "skip" {
		t.Errorf("applyAll = %v, policy = %q", a.applyAll, a.applyAllPolicy)
	}
	if a.showConflict {
		t.Error("conflict modal still open")
	}
}

func TestEntryEncodingValue(t *testing.T) {
	if got := entryEncodingValue(extract.Row{Entry: archive.Entry{NameUTF8: true}}); got != "utf-8" {
		t.Errorf("unicode value = %q, want utf-8", got)
	}
	r := extract.Row{Entry: archive.Entry{NameUTF8: true}, Override: encoding.GBK}
	if got := entryEncodingValue(r); got != "gbk" {
		t.Errorf("override value = %q, want gbk", got)
	}
	if got := entryEncodingValue(extract.Row{}); got != "" {
		t.Errorf("global value = %q, want empty", got)
	}
	r = extract.Row{Entry: archive.Entry{NameUTF8: true}, Override: encoding.Global}
	if got := entryEncodingValue(r); got != "" {
		t.Errorf("forced global value = %q, want empty", got)
	}
}

func TestUnicodeEntryCanChooseGlobal(t *testing.T) {
	a := New()
	a.entries = []archive.Entry{{
		RawName: []byte("项目/报告.txt"), Name: "项目/报告.txt", NameUTF8: true,
	}}
	a.sourceEnc = encoding.GB18030
	a.checked = []bool{true}
	a.rebuild()
	if got := entryEncodingValue(a.rows[0]); got != "utf-8" {
		t.Fatalf("default value = %q, want utf-8", got)
	}
	a.setEntryEncoding(0, "")
	if got := entryEncodingValue(a.rows[0]); got != "" {
		t.Fatalf("after choosing global = %q, want empty", got)
	}
	if a.rows[0].Override != encoding.Global {
		t.Fatalf("override = %q, want Global", a.rows[0].Override)
	}
}

func TestEntryEncodingLabel(t *testing.T) {
	if got := entryEncodingLabel(extract.Row{}); got != "全局" {
		t.Errorf("legacy default = %q, want 全局", got)
	}
	if got := entryEncodingLabel(extract.Row{Override: encoding.GBK}); got != "GBK" {
		t.Errorf("legacy override = %q, want GBK", got)
	}
	unicode := extract.Row{Entry: archive.Entry{NameUTF8: true}}
	if got := entryEncodingLabel(unicode); got != "UTF-8" {
		t.Errorf("unicode default = %q, want UTF-8", got)
	}
	unicode.Override = encoding.Global
	if got := entryEncodingLabel(unicode); got != "全局" {
		t.Errorf("unicode global = %q, want 全局", got)
	}
}

func TestSaveRendererSetting(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MYGO_GPU", "0")
	a := New()
	a.settingsDraft = string(settings.RendererGPU)
	a.saveSettings()
	if a.settingsErr != "" {
		t.Fatal(a.settingsErr)
	}
	if a.renderer != settings.RendererGPU {
		t.Errorf("renderer = %q, want gpu", a.renderer)
	}
	if !a.showRestart {
		t.Error("restart prompt not requested")
	}
	if got := settings.Load().Renderer; got != settings.RendererGPU {
		t.Errorf("saved renderer = %q, want gpu", got)
	}
	if got := os.Getenv("MYGO_GPU"); got != "1" {
		t.Errorf("MYGO_GPU = %q, want 1 for the relaunched app", got)
	}
	a.showRestart = false
	a.OpenSettings()
	if a.settingsDraft != string(settings.RendererGPU) {
		t.Errorf("reopened settings = %q, want gpu", a.settingsDraft)
	}
}

func TestFriendlyOpenErrorFormat(t *testing.T) {
	got := friendlyOpenError(archive.ErrUnsupported, archive.Unknown)
	if !strings.Contains(got, "不支持解压此格式") {
		t.Errorf("unknown format message = %q", got)
	}
	got = friendlyOpenError(archive.ErrUnsupported, archive.BZ2)
	if !strings.Contains(got, "BZ2") || !strings.Contains(got, "不支持解压此格式") {
		t.Errorf("known format message = %q", got)
	}
}

func TestEntrySelectPersistsChoice(t *testing.T) {
	a := newLoadedApp(t)
	const idx = 1
	p := a.entrySelectValue(idx, a.rows[idx])
	if p != a.entrySelectValue(idx, a.rows[idx]) {
		t.Fatal("select value is not stable across builds")
	}
	*p = string(encoding.Big5)
	if *p != entryEncodingValue(a.rows[idx]) {
		a.setEntryEncoding(idx, encoding.ID(*p))
	}
	if a.rows[idx].Override != encoding.Big5 {
		t.Errorf("override = %q, want Big5", a.rows[idx].Override)
	}
	if *p != string(encoding.Big5) {
		t.Errorf("select value = %q, want Big5", *p)
	}
}
