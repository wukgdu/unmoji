package encoding

import (
	"strings"
	"testing"
)

func raw(t *testing.T, s string, id ID) []byte {
	t.Helper()
	b, ok := Encode(s, id)
	if !ok {
		t.Fatalf("Encode(%q, %s) failed", s, id)
	}
	return b
}

func TestDetectChinese(t *testing.T) {
	names := [][]byte{
		raw(t, "项目文件/报告.docx", GBK),
		raw(t, "图片/封面.jpg", GBK),
		raw(t, "新建文件夹/说明.txt", GBK),
	}
	got := Detect(names)
	if got.Best != GB18030 && got.Best != GBK {
		t.Fatalf("best = %s, want GB18030 or GBK (candidates: %+v)", got.Best, got.Candidates)
	}
	if got.Confidence < 0.6 {
		t.Errorf("confidence = %.2f, want >= 0.6", got.Confidence)
	}
	if len(got.Candidates) > 0 && got.Confidence > got.Candidates[0].Score+0.0001 {
		t.Errorf("confidence %.2f exceeds best score %.2f", got.Confidence, got.Candidates[0].Score)
	}
	if len(got.Candidates) == 0 || len(got.Candidates[0].Sample) == 0 {
		t.Errorf("candidates have no samples: %+v", got.Candidates)
	}
}

func TestDetectTraditionalChinese(t *testing.T) {
	names := [][]byte{
		raw(t, "專案文件/報告.docx", Big5),
		raw(t, "圖片/封面.jpg", Big5),
	}
	got := Detect(names)
	if got.Best != Big5 && got.Best != CP950 {
		t.Fatalf("best = %s, want Big5 (candidates: %+v)", got.Best, got.Candidates)
	}
}

func TestDetectJapanese(t *testing.T) {
	names := [][]byte{
		raw(t, "プロジェクト/報告書.docx", ShiftJIS),
		raw(t, "画像/表紙.jpg", ShiftJIS),
	}
	got := Detect(names)
	if got.Best != ShiftJIS {
		t.Fatalf("best = %s, want Shift_JIS (candidates: %+v)", got.Best, got.Candidates)
	}
}

func TestDetectUTF8(t *testing.T) {
	names := [][]byte{
		[]byte("项目/报告.txt"),
		[]byte("イメージ/cover.jpg"),
	}
	got := Detect(names)
	if got.Best != UTF8 {
		t.Fatalf("best = %s, want UTF-8", got.Best)
	}
	if got.Confidence != 1 {
		t.Errorf("confidence = %v, want 1", got.Confidence)
	}
}

func TestDetectASCII(t *testing.T) {
	got := Detect([][]byte{[]byte("docs/report.txt"), []byte("images/cover.jpg")})
	if !got.ASCIIOnly || got.Best != UTF8 {
		t.Fatalf("got %+v, want ASCII-only UTF-8", got)
	}
	if len(got.Candidates) == 0 || !strings.Contains(got.Candidates[0].Label, "ASCII") {
		t.Errorf("candidates = %+v, want an ASCII candidate", got.Candidates)
	}
}

func TestDecodeRejectsBrokenUTF8(t *testing.T) {
	_, ok := Decode([]byte{0xff, 0xfe, 0xfd}, UTF8)
	if ok {
		t.Fatal("Decode accepted invalid UTF-8")
	}
}
