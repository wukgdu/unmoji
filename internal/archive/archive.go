// Package archive reads archive directories without extracting their
// contents. The first implementation covers ZIP; the interface leaves room for
// TAR, RAR and 7Z.
package archive

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Format is an archive or compression format.
type Format string

const (
	Unknown Format = ""
	ZIP     Format = "zip"
	TAR     Format = "tar"
	TARGZ   Format = "tar.gz"
	RAR     Format = "rar"
	SevenZ  Format = "7z"
	GZ      Format = "gz"
	BZ2     Format = "bz2"
	XZ      Format = "xz"
	ZSTD    Format = "zstd"
	LZ4     Format = "lz4"
	Brotli  Format = "brotli"
)

// ErrUnsupported is returned for a format that is recognized but not yet
// readable by this build.
var ErrUnsupported = errors.New("archive: unsupported format")

// ErrPasswordRequired means the archive needs a password before its
// directory or contents can be read.
var ErrPasswordRequired = errors.New("archive: password required")

// ErrBadPassword means the password supplied was wrong.
var ErrBadPassword = errors.New("archive: incorrect password")

// ErrEncryptedUnsupported means the format is encrypted and this build cannot
// decrypt it.
var ErrEncryptedUnsupported = errors.New("archive: encrypted archives of this format are not supported yet")

// ErrArchiveTooLarge means a compressed stream would exceed the temporary
// preview limit or the available temporary disk space.
var ErrArchiveTooLarge = errors.New("archive: archive too large to preview")

// OpenOptions are extra settings for Open.
type OpenOptions struct {
	Password string
}

// LinkType says what kind of link an entry is.
type LinkType int

const (
	LinkNone LinkType = iota
	LinkSymlink
	LinkHardlink
)

// Entry is one item in an archive.
type Entry struct {
	Index       int
	RawName     []byte // original bytes, when the format exposes them
	Name        string // name as the format library decoded it
	UnicodeName string // Info-ZIP Unicode Path, when present
	NameUTF8    bool   // the format says the name is Unicode
	IsDir       bool
	Size        int64
	ModTime     time.Time
	Mode        fs.FileMode
	Method      uint16
	Encrypted   bool
	LinkType    LinkType
	LinkTarget  string
}

// Archive is an open archive whose directory has been read.
type Archive interface {
	Entries() []Entry
	Open(index int) (io.ReadCloser, error)
	Close() error
}

// PasswordVerifier is an archive that can check its password before
// extraction starts.
type PasswordVerifier interface {
	VerifyPassword() error
}

// Detect guesses the format from the file's header, falling back to its
// extension. It never returns an error: an unrecognized file yields Unknown.
func Detect(path string) Format {
	lower := strings.ToLower(path)
	if f, err := os.Open(path); err == nil {
		defer f.Close()
		head := make([]byte, 512)
		n, _ := io.ReadFull(f, head)
		head = head[:n]
		if len(head) >= 4 {
			switch {
			case head[0] == 'P' && head[1] == 'K':
				return ZIP
			case len(head) >= 7 && string(head[:7]) == "Rar!\x1a\x07\x00":
				return RAR
			case len(head) >= 8 && string(head[:8]) == "Rar!\x1a\x07\x01\x00":
				return RAR
			case len(head) >= 6 && string(head[:6]) == "7z\xbc\xaf\x27\x1c":
				return SevenZ
			case len(head) >= 2 && head[0] == 0x1f && head[1] == 0x8b:
				if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
					return TARGZ
				}
				return GZ
			case len(head) >= 3 && string(head[:3]) == "BZh":
				return BZ2
			case len(head) >= 6 && string(head[:6]) == "\xfd7zXZ\x00":
				return XZ
			case len(head) >= 4 && string(head[:4]) == "\x28\xb5\x2f\xfd":
				return ZSTD
			case len(head) >= 4 && string(head[:4]) == "\x04\x22\x4d\x18":
				return LZ4
			}
			if len(head) >= 265 && string(head[257:262]) == "ustar" {
				return TAR
			}
		}
	}
	switch {
	case strings.HasSuffix(lower, ".zip"), strings.HasSuffix(lower, ".zipx"),
		strings.HasSuffix(lower, ".jar"), strings.HasSuffix(lower, ".apk"),
		strings.HasSuffix(lower, ".docx"), strings.HasSuffix(lower, ".xlsx"),
		strings.HasSuffix(lower, ".pptx"), strings.HasSuffix(lower, ".epub"):
		return ZIP
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return TARGZ
	case strings.HasSuffix(lower, ".tar.bz2"), strings.HasSuffix(lower, ".tbz2"),
		strings.HasSuffix(lower, ".tbz"):
		return TAR
	case strings.HasSuffix(lower, ".tar.xz"), strings.HasSuffix(lower, ".txz"):
		return TAR
	case strings.HasSuffix(lower, ".tar.zst"), strings.HasSuffix(lower, ".tzst"):
		return TAR
	case strings.HasSuffix(lower, ".tar"):
		return TAR
	case strings.HasSuffix(lower, ".rar"), strings.HasSuffix(lower, ".r00"):
		return RAR
	case strings.HasSuffix(lower, ".7z"):
		return SevenZ
	case strings.HasSuffix(lower, ".gz"):
		return GZ
	case strings.HasSuffix(lower, ".bz2"):
		return BZ2
	case strings.HasSuffix(lower, ".xz"):
		return XZ
	case strings.HasSuffix(lower, ".zst"):
		return ZSTD
	case strings.HasSuffix(lower, ".lz4"):
		return LZ4
	case strings.HasSuffix(lower, ".br"):
		return Brotli
	}
	return Unknown
}

// Open opens path as the given format, or detects the format when it is
// Unknown.
func Open(path string, format Format, opts ...OpenOptions) (Archive, error) {
	if format == Unknown {
		format = Detect(path)
	}
	var password string
	if len(opts) > 0 {
		password = opts[0].Password
	}
	switch format {
	case ZIP:
		return openZIP(path, password)
	case TAR:
		return openTAR(path, false)
	case TARGZ:
		return openTAR(path, true)
	case GZ:
		return openGZ(path)
	case RAR:
		return openRAR(path, password)
	case SevenZ:
		return open7z(path, password)
	case BZ2, XZ, ZSTD, LZ4, Brotli:
		return nil, ErrUnsupported
	default:
		return nil, ErrUnsupported
	}
}

// BaseName returns an entry's final path component, preferring the Unicode
// Path field.
func (e Entry) BaseName() string {
	name := e.Name
	if e.UnicodeName != "" {
		name = e.UnicodeName
	}
	name = strings.TrimSuffix(name, "/")
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		return name[i+1:]
	}
	return name
}

// unicodePath reads the Info-ZIP Unicode Path extra field (0x7075). It is only
// trusted when its CRC matches the original name bytes, as the specification
// requires.
func unicodePath(extra, raw []byte) (string, bool) {
	for len(extra) >= 4 {
		id := binary.LittleEndian.Uint16(extra[0:2])
		size := int(binary.LittleEndian.Uint16(extra[2:4]))
		if size > len(extra)-4 {
			return "", false
		}
		data := extra[4 : 4+size]
		if id == 0x7075 && len(data) >= 5 && data[0] == 1 {
			want := binary.LittleEndian.Uint32(data[1:5])
			if crc32.ChecksumIEEE(raw) == want {
				return string(data[5:]), true
			}
		}
		extra = extra[4+size:]
	}
	return "", false
}

// IsArchiveExt reports whether name looks like an archive Unmoji may open.
func IsArchiveExt(name string) bool {
	lower := strings.ToLower(name)
	ext := filepath.Ext(lower)
	switch ext {
	case ".zip", ".zipx", ".rar", ".7z", ".tar", ".tgz", ".gz", ".bz2",
		".xz", ".zst", ".lz4", ".br", ".jar", ".apk", ".docx", ".xlsx",
		".pptx", ".epub", ".tbz", ".tbz2", ".txz", ".tzst", ".lz":
		return true
	}
	return false
}
