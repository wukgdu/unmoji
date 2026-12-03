package extract

import (
	"testing"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"
)

func TestEntryEncodingOverride(t *testing.T) {
	gbk, _ := encoding.Encode("项目/报告.txt", encoding.GBK)
	big5, _ := encoding.Encode("專案/報告.txt", encoding.Big5)
	rows, _ := Build([]archive.Entry{
		{RawName: gbk},
		{RawName: big5},
	}, Options{
		Source:        encoding.GBK,
		Dest:          encoding.UTF8,
		EntryEncoding: map[int]encoding.ID{1: encoding.Big5},
	})
	if rows[0].Name != "项目/报告.txt" {
		t.Errorf("row 0 = %q", rows[0].Name)
	}
	if rows[1].Name != "專案/報告.txt" {
		t.Errorf("row 1 = %q", rows[1].Name)
	}
	if rows[1].Override != encoding.Big5 {
		t.Errorf("override = %q, want Big5", rows[1].Override)
	}
}

func TestUnicodeNameOverride(t *testing.T) {
	e := archive.Entry{RawName: []byte("项目/报告.txt"), Name: "项目/报告.txt", NameUTF8: true}
	name, _, _ := decodeName(e, encoding.GB18030, "")
	if name != "项目/报告.txt" {
		t.Errorf("without override = %q", name)
	}
	name, _, _ = decodeName(e, encoding.GB18030, encoding.GBK)
	if name == "项目/报告.txt" {
		t.Error("override was ignored for a Unicode name")
	}
	name, _, _ = decodeName(e, encoding.GB18030, encoding.Global)
	if name == "项目/报告.txt" {
		t.Error("global selection was ignored for a Unicode name")
	}
}
