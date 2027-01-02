package service

import (
	"strings"
	"testing"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"
)

func TestDetectEntriesASCIICandidate(t *testing.T) {
	det := DetectArchiveEntries([]archive.Entry{
		{RawName: []byte("README.md")},
		{RawName: []byte("src/main.go")},
	})
	if !det.ASCIIOnly || det.Best != encoding.UTF8 {
		t.Fatalf("det = %+v, want ASCII-only UTF-8", det)
	}
	if len(det.Candidates) == 0 || det.Candidates[0].Label != "ASCII" {
		t.Errorf("candidates = %+v, want an ASCII candidate", det.Candidates)
	}
}

func TestDetectEntriesUTF8AndASCII(t *testing.T) {
	det := DetectArchiveEntries([]archive.Entry{
		{RawName: []byte("项目/报告.txt"), NameUTF8: true},
		{RawName: []byte("README.md")},
	})
	if det.ASCIIOnly {
		t.Fatalf("det = %+v, want UTF-8 rather than ASCII", det)
	}
	if det.Best != encoding.UTF8 {
		t.Errorf("best = %s, want UTF-8", det.Best)
	}
	if det.Reason == "" {
		t.Error("reason is empty")
	}
}

func TestDetectEntriesUTF8AndGBK(t *testing.T) {
	gbk, _ := encoding.Encode("项目/图片.jpg", encoding.GBK)
	det := DetectArchiveEntries([]archive.Entry{
		{RawName: []byte("项目/报告.txt"), NameUTF8: true},
		{RawName: gbk},
	})
	if det.ASCIIOnly {
		t.Fatalf("det = %+v, want a legacy encoding for the raw entry", det)
	}
	if det.Best != encoding.GB18030 && det.Best != encoding.GBK {
		t.Errorf("best = %s, want GB18030 or GBK", det.Best)
	}
	if len(det.Candidates) > 0 && det.Confidence > det.Candidates[0].Score+0.0001 {
		t.Errorf("confidence %.2f exceeds best score %.2f", det.Confidence, det.Candidates[0].Score)
	}
	if !strings.Contains(det.Reason, "部分条目") {
		t.Errorf("reason = %q, want a mixed-archive note", det.Reason)
	}
}
