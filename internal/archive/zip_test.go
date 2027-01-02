package archive

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"

	"unmoji/internal/encoding"
)

func makeZIP(t *testing.T, name []byte, extra []byte) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.zip")
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	h := &zip.FileHeader{
		Name:    string(name),
		NonUTF8: true,
		Method:  zip.Store,
	}
	h.Extra = extra
	f, err := w.CreateHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestZIPKeepsRawGBKName(t *testing.T) {
	names := []string{"项目/报告.txt", "图片/封面.jpg"}
	for _, name := range names {
		raw, ok := encoding.Encode(name, encoding.GBK)
		if !ok {
			t.Fatalf("encode %q as GBK", name)
		}
		path := makeZIP(t, raw, nil)
		a, err := Open(path, ZIP)
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		if _, ok := a.(*zipArchive); !ok {
			t.Fatalf("plain ZIP opened as %T, want *zipArchive", a)
		}
		ents := a.Entries()
		if len(ents) != 1 {
			t.Fatalf("entries = %d, want 1", len(ents))
		}
		if !bytes.Equal(ents[0].RawName, raw) {
			t.Errorf("RawName = %x, want %x", ents[0].RawName, raw)
		}
		if ents[0].NameUTF8 {
			t.Errorf("NameUTF8 = true, want false")
		}
		if got, ok := encoding.Decode(ents[0].RawName, encoding.GBK); !ok || got != name {
			t.Errorf("decode = %q, %v, want %q", got, ok, name)
		}
	}
}

func TestZIPUnicodePathExtra(t *testing.T) {
	raw, _ := encoding.Encode("报告.txt", encoding.GBK)
	unicodeName := "报告.txt"
	payload := make([]byte, 5+len(unicodeName))
	payload[0] = 1
	binary.LittleEndian.PutUint32(payload[1:5], crc32.ChecksumIEEE(raw))
	copy(payload[5:], unicodeName)
	extra := make([]byte, 4+len(payload))
	binary.LittleEndian.PutUint16(extra[0:2], 0x7075)
	binary.LittleEndian.PutUint16(extra[2:4], uint16(len(payload)))
	copy(extra[4:], payload)

	path := makeZIP(t, raw, extra)
	a, err := Open(path, ZIP)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	e := a.Entries()[0]
	if e.UnicodeName != unicodeName {
		t.Errorf("UnicodeName = %q, want %q", e.UnicodeName, unicodeName)
	}
	if e.Name != unicodeName {
		t.Errorf("Name = %q, want %q", e.Name, unicodeName)
	}
	if !e.NameUTF8 {
		t.Errorf("NameUTF8 = false, want true")
	}
}
