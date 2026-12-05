//go:build ignore

// Command gen-testdata writes the local archive and folder fixtures under
// testdata/. Run it with: go run scripts/gen-testdata.go
package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"unmoji/internal/encoding"

	yzip "github.com/yeka/zip"
)

type item struct {
	name string
	body string
	dir  bool
	link string
}

var items = []item{
	{name: "项目/", dir: true},
	{name: "项目/报告.txt", body: "hello unmoji\n"},
	{name: "项目/说明.txt", body: "testdata\n"},
	{name: "项目/图片/", dir: true},
	{name: "项目/图片/封面.jpg", body: "fake-jpeg"},
}

var mod = time.Date(2024, 3, 5, 10, 20, 30, 0, time.Local)

func main() {
	writeZIP("testdata/gbk.zip", items, encoding.GBK, false)
	writeZIP("testdata/utf8.zip", items, encoding.UTF8, false)
	writeZIP("testdata/big5.zip", []item{
		{name: "專案/", dir: true},
		{name: "專案/報告.docx", body: "big5\n"},
		{name: "專案/圖片/", dir: true},
		{name: "專案/圖片/封面.jpg", body: "fake-jpeg"},
	}, encoding.Big5, false)
	writeZIP("testdata/sjis.zip", []item{
		{name: "プロジェクト/", dir: true},
		{name: "プロジェクト/報告書.docx", body: "sjis\n"},
		{name: "プロジェクト/画像/", dir: true},
		{name: "プロジェクト/画像/表紙.jpg", body: "fake-jpeg"},
	}, encoding.ShiftJIS, false)
	writeMixedZIP("testdata/mixed.zip")
	writeTARGZ("testdata/gbk.tar.gz", items)
	writeFolder("testdata/folder-gbk", items)
	writeEncryptedZIP("testdata/encrypted-aes.zip", yzip.AES256Encryption)
	writeEncryptedZIP("testdata/encrypted-zipcrypto.zip", yzip.StandardEncryption)
	write7z("testdata/fixture.7z", false)
	write7z("testdata/encrypted.7z", true)
	fmt.Println("wrote testdata/")
}

func writeZIP(path string, list []item, enc encoding.ID, nonUTF8 bool) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, it := range list {
		name := it.name
		if enc != encoding.UTF8 {
			raw, ok := encoding.Encode(name, enc)
			if !ok {
				panic("encode " + name)
			}
			name = string(raw)
		}
		h := &zip.FileHeader{Name: name, NonUTF8: nonUTF8 || enc != encoding.UTF8, Method: zip.Deflate}
		h.Modified = mod
		if it.dir {
			h.SetMode(os.ModeDir | 0o755)
		} else {
			h.SetMode(0o644)
		}
		f, err := w.CreateHeader(h)
		if err != nil {
			panic(err)
		}
		if !it.dir {
			_, _ = f.Write([]byte(it.body))
		}
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	writeFile(path, buf.Bytes())
}

func writeMixedZIP(path string) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	utf := &zip.FileHeader{Name: "项目/报告.txt", Method: zip.Deflate}
	utf.Modified = mod
	utf.SetMode(0o644)
	f, _ := w.CreateHeader(utf)
	_, _ = f.Write([]byte("utf8 entry\n"))

	raw, ok := encoding.Encode("项目/图片/封面.jpg", encoding.GBK)
	if !ok {
		panic("encode mixed")
	}
	gbk := &zip.FileHeader{Name: string(raw), NonUTF8: true, Method: zip.Deflate}
	gbk.Modified = mod
	gbk.SetMode(0o644)
	f, _ = w.CreateHeader(gbk)
	_, _ = f.Write([]byte("gbk entry"))
	if err := w.Close(); err != nil {
		panic(err)
	}
	writeFile(path, buf.Bytes())
}

func writeEncryptedZIP(path string, method yzip.EncryptionMethod) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	w := yzip.NewWriter(f)
	ew, err := w.Encrypt("项目/报告.txt", "secret", method)
	if err != nil {
		panic(err)
	}
	if _, err := ew.Write([]byte("encrypted hello\n")); err != nil {
		panic(err)
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	if err := f.Close(); err != nil {
		panic(err)
	}
}

// write7z uses the 7z command to make a Unicode fixture. 7z is read-only in
// Go, so this step is skipped when the command is not installed.
func write7z(path string, encrypted bool) {
	if _, err := exec.LookPath("7z"); err != nil {
		fmt.Println("7z not found; skipped", path)
		return
	}
	dir, err := os.MkdirTemp("", "unmoji-7z-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	for _, it := range items {
		full := filepath.Join(dir, filepath.FromSlash(it.name))
		if it.dir {
			if err := os.MkdirAll(full, 0o755); err != nil {
				panic(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			panic(err)
		}
		if err := os.WriteFile(full, []byte(it.body), 0o644); err != nil {
			panic(err)
		}
		_ = os.Chtimes(full, mod, mod)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		panic(err)
	}
	args := []string{"a", abs, "项目"}
	if encrypted {
		args = []string{"a", "-psecret", "-mhe=on", abs, "项目"}
	}
	cmd := exec.Command("7z", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		panic(fmt.Sprintf("7z: %v: %s", err, out))
	}
}

// writeFolder writes the same names as the GBK archive as real files in a
// folder, for the folder repair mode. It is Linux-only: only there can the
// test keep the original GBK bytes as a file name.
func writeFolder(root string, list []item) {
	if runtime.GOOS != "linux" {
		fmt.Println("folder fixtures are Linux-only; skipped", root)
		return
	}
	if err := os.RemoveAll(root); err != nil {
		panic(err)
	}
	for _, it := range list {
		raw, ok := encoding.Encode(it.name, encoding.GBK)
		if !ok {
			panic("encode " + it.name)
		}
		full := filepath.Join(root, filepath.FromSlash(string(raw)))
		if it.dir {
			if err := os.MkdirAll(full, 0o755); err != nil {
				panic(err)
			}
			_ = os.Chtimes(full, mod, mod)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			panic(err)
		}
		if err := os.WriteFile(full, []byte(it.body), 0o644); err != nil {
			panic(err)
		}
		_ = os.Chtimes(full, mod, mod)
	}
	writeFile(filepath.Join(root, "normal.txt"), []byte("plain\n"))
}

func writeTARGZ(path string, list []item) {
	var tarBuf bytes.Buffer
	for _, it := range list {
		raw, ok := encoding.Encode(it.name, encoding.GBK)
		if !ok {
			panic("encode " + it.name)
		}
		typ := byte('0')
		mode := int64(0o644)
		size := int64(len(it.body))
		link := ""
		if it.dir {
			typ, mode, size = '5', 0o755, 0
		} else if it.link != "" {
			typ, mode, size, link = '2', 0o777, 0, it.link
		}
		tarBuf.Write(tarHeader(string(raw), link, size, mode, typ))
		if size > 0 {
			tarBuf.WriteString(it.body)
			if pad := int(size) % 512; pad != 0 {
				tarBuf.Write(make([]byte, 512-pad))
			}
		}
	}
	tarBuf.Write(make([]byte, 1024))

	var gz bytes.Buffer
	gw := gzip.NewWriter(&gz)
	_, _ = gw.Write(tarBuf.Bytes())
	_ = gw.Close()
	writeFile(path, gz.Bytes())
}

func tarHeader(name, link string, size, mode int64, typ byte) []byte {
	h := make([]byte, 512)
	copy(h[0:100], name)
	copy(h[100:108], fmt.Sprintf("%07o\x00", mode))
	copy(h[108:116], "0000000\x00")
	copy(h[116:124], "0000000\x00")
	copy(h[124:136], fmt.Sprintf("%011o\x00", size))
	copy(h[136:148], fmt.Sprintf("%011o\x00", mod.Unix()))
	for i := 148; i < 156; i++ {
		h[i] = ' '
	}
	h[156] = typ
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

func writeFile(path string, b []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		panic(err)
	}
}
