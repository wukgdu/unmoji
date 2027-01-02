package archive

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"unmoji/internal/encoding"
)

func tarHeader(name, link string, size int64, mode int64, typeflag byte) []byte {
	h := make([]byte, 512)
	copy(h[0:100], name)
	copy(h[100:108], fmt.Sprintf("%07o\x00", mode))
	copy(h[108:116], "0000000\x00")
	copy(h[116:124], "0000000\x00")
	copy(h[124:136], fmt.Sprintf("%011o\x00", size))
	copy(h[136:148], "00000000000\x00")
	for i := 148; i < 156; i++ {
		h[i] = ' '
	}
	h[156] = typeflag
	copy(h[157:257], link)
	copy(h[257:263], "ustar\x00")
	copy(h[263:265], "00")
	var sum int64
	for _, b := range h {
		sum += int64(b)
	}
	copy(h[148:156], fmt.Sprintf("%06o\x00 ", sum))
	return h
}

func makeTAR(t *testing.T, gz bool) string {
	t.Helper()
	var buf bytes.Buffer
	add := func(name, body, link string, mode int64, typeflag byte) {
		raw, ok := encoding.Encode(name, encoding.GBK)
		if !ok {
			t.Fatalf("encode %q", name)
		}
		size := int64(len(body))
		if typeflag != '0' {
			size = 0
		}
		buf.Write(tarHeader(string(raw), link, size, mode, typeflag))
		if size > 0 {
			buf.WriteString(body)
			if pad := int(size) % 512; pad != 0 {
				buf.Write(make([]byte, 512-pad))
			}
		}
	}
	add("项目/", "", "", 0o755, '5')
	add("项目/报告.txt", "hello tar", "", 0o644, '0')
	add("项目/链接.txt", "", "报告.txt", 0o777, '2')
	buf.Write(make([]byte, 1024))
	data := buf.Bytes()
	dir := t.TempDir()
	name := "fixture.tar"
	if gz {
		var z bytes.Buffer
		gw := gzip.NewWriter(&z)
		_, _ = gw.Write(data)
		_ = gw.Close()
		data = z.Bytes()
		name = "fixture.tar.gz"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTARKeepsRawNames(t *testing.T) {
	path := makeTAR(t, false)
	if got := Detect(path); got != TAR {
		t.Fatalf("Detect = %s, want TAR", got)
	}
	a, err := Open(path, Unknown)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ents := a.Entries()
	if len(ents) != 3 {
		t.Fatalf("entries = %d", len(ents))
	}
	if got, _ := encoding.Decode(ents[1].RawName, encoding.GBK); got != "项目/报告.txt" {
		t.Errorf("decoded name = %q", got)
	}
	rc, err := a.Open(1)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b := make([]byte, 32)
	n, _ := rc.Read(b)
	if string(b[:n]) != "hello tar" {
		t.Errorf("body = %q", b[:n])
	}
}

func TestSpoolGzipLimit(t *testing.T) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(make([]byte, 4096)); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	data, temp, n, err := spoolReader(gz, "unmoji-test-*", 1024)
	if !errors.Is(err, ErrArchiveTooLarge) {
		if data != nil {
			data.Close()
		}
		if temp != "" {
			_ = os.Remove(temp)
		}
		t.Fatalf("spoolReader = (%v, %q, %d, %v), want ErrArchiveTooLarge", data, temp, n, err)
	}
	if data != nil || temp != "" || n != 0 {
		t.Fatalf("spoolReader returned data on limit error: data=%v temp=%q n=%d", data, temp, n)
	}
}

func TestTARGZ(t *testing.T) {
	path := makeTAR(t, true)
	if got := Detect(path); got != TARGZ {
		t.Fatalf("Detect = %s, want TAR.GZ", got)
	}
	a, err := Open(path, Unknown)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if len(a.Entries()) != 3 {
		t.Fatalf("entries = %d", len(a.Entries()))
	}
	if got, _ := encoding.Decode(a.Entries()[1].RawName, encoding.GBK); got != "项目/报告.txt" {
		t.Errorf("decoded name = %q", got)
	}
}
