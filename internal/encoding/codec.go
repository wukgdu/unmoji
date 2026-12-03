// Package encoding names the character encodings Unmoji can read and write,
// and guesses which one an archive's file names use.
package encoding

import (
	"bytes"
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// ID identifies a character encoding.
type ID string

const (
	Auto      ID = "auto"
	UTF8      ID = "utf-8"
	GB18030   ID = "gb18030"
	GBK       ID = "gbk"
	GB2312    ID = "gb2312"
	Big5      ID = "big5"
	CP950     ID = "cp950"
	ShiftJIS  ID = "shift_jis"
	EUCJP     ID = "euc-jp"
	ISO2022JP ID = "iso-2022-jp"
	EUCKR     ID = "euc-kr"
	CP949     ID = "cp949"
	CP437     ID = "cp437"
	CP850     ID = "cp850"
	CP1252    ID = "cp1252"
	CP1250    ID = "cp1250"
	CP1251    ID = "cp1251"
	CP866     ID = "cp866"
	ISO88591  ID = "iso-8859-1"
	KOI8R     ID = "koi8-r"
	MacRoman  ID = "macroman"
	Raw       ID = "raw"

	// Global is a marker for a per-entry choice: use the app's current global
	// source encoding instead of the entry's Unicode name. It is not a codec
	// and never appears in Codecs.
	Global ID = "global"
)

// ErrUnknownEncoding is returned for an ID that is not registered.
var ErrUnknownEncoding = errors.New("encoding: unknown encoding")

// Codec is an encoding Unmoji can use, with the labels its menus show.
type Codec struct {
	ID    ID
	Label string
	Group string
	enc   encoding.Encoding // nil for UTF-8 and Raw
}

// Codecs returns the encodings in menu order. Auto and Raw are included so
// callers can show them, though only Raw and UTF-8 are used to write names.
func Codecs() []Codec {
	return []Codec{
		{ID: Auto, Label: "自动检测", Group: "推荐"},
		{ID: UTF8, Label: "UTF-8", Group: "Unicode"},
		{ID: GB18030, Label: "GB18030", Group: "简体中文", enc: simplifiedchinese.GB18030},
		{ID: GBK, Label: "GBK", Group: "简体中文", enc: simplifiedchinese.GBK},
		{ID: GB2312, Label: "GB2312", Group: "简体中文", enc: simplifiedchinese.GBK},
		{ID: Big5, Label: "Big5", Group: "繁体中文", enc: traditionalchinese.Big5},
		{ID: CP950, Label: "CP950", Group: "繁体中文", enc: traditionalchinese.Big5},
		{ID: ShiftJIS, Label: "Shift_JIS (CP932)", Group: "日本語", enc: japanese.ShiftJIS},
		{ID: EUCJP, Label: "EUC-JP", Group: "日本語", enc: japanese.EUCJP},
		{ID: ISO2022JP, Label: "ISO-2022-JP", Group: "日本語", enc: japanese.ISO2022JP},
		{ID: EUCKR, Label: "EUC-KR (CP949)", Group: "한국어", enc: korean.EUCKR},
		{ID: CP949, Label: "CP949", Group: "한국어", enc: korean.EUCKR},
		{ID: CP437, Label: "CP437（ZIP 默认）", Group: "Windows / DOS", enc: charmap.CodePage437},
		{ID: CP850, Label: "CP850", Group: "Windows / DOS", enc: charmap.CodePage850},
		{ID: CP1252, Label: "CP1252（西欧）", Group: "Windows / DOS", enc: charmap.Windows1252},
		{ID: CP1250, Label: "CP1250（中欧）", Group: "Windows / DOS", enc: charmap.Windows1250},
		{ID: CP1251, Label: "CP1251（西里尔）", Group: "Windows / DOS", enc: charmap.Windows1251},
		{ID: CP866, Label: "CP866", Group: "Windows / DOS", enc: charmap.CodePage866},
		{ID: ISO88591, Label: "ISO-8859-1", Group: "其他", enc: charmap.ISO8859_1},
		{ID: KOI8R, Label: "KOI8-R", Group: "其他", enc: charmap.KOI8R},
		{ID: MacRoman, Label: "MacRoman", Group: "其他", enc: charmap.Macintosh},
		{ID: Raw, Label: "保留原始字节", Group: "其他"},
	}
}

// Lookup finds a codec by ID.
func Lookup(id ID) (Codec, bool) {
	for _, c := range Codecs() {
		if c.ID == id {
			return c, true
		}
	}
	return Codec{}, false
}

// Label returns the codec's menu label, falling back to the ID.
func Label(id ID) string {
	if id == Global {
		return "全局"
	}
	if c, ok := Lookup(id); ok {
		return c.Label
	}
	return string(id)
}

// Decode reads raw name bytes as id. It reports false when the bytes are not
// valid in that encoding, or when decoding and re-encoding does not round-trip
// exactly; s still holds the best-effort text in that case.
func Decode(raw []byte, id ID) (s string, ok bool) {
	if id == Raw {
		return string(raw), utf8.Valid(raw)
	}
	if id == UTF8 || id == Auto {
		if !utf8.Valid(raw) {
			return strings.ToValidUTF8(string(raw), "\uFFFD"), false
		}
		return string(raw), true
	}
	c, found := Lookup(id)
	if !found || c.enc == nil {
		return strings.ToValidUTF8(string(raw), "\uFFFD"), false
	}
	out, err := c.enc.NewDecoder().Bytes(raw)
	if err != nil {
		return strings.ToValidUTF8(string(out), "\uFFFD"), false
	}
	s = string(out)
	if strings.ContainsRune(s, '\uFFFD') {
		return s, false
	}
	back, err := c.enc.NewEncoder().Bytes(out)
	if err != nil {
		return s, false
	}
	if !bytes.Equal(back, raw) {
		return s, false
	}
	return s, true
}

// Encode writes s as id. Characters the encoding cannot represent become '?'
// rather than failing the whole name, and the result reports whether every
// character was representable.
func Encode(s string, id ID) ([]byte, bool) {
	if id == Raw || id == UTF8 || id == Auto {
		return []byte(s), true
	}
	c, found := Lookup(id)
	if !found || c.enc == nil {
		return []byte(s), false
	}
	out, err := c.enc.NewEncoder().Bytes([]byte(s))
	if err != nil {
		return []byte(s), false
	}
	return out, true
}
