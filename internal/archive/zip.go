package archive

import (
	"archive/zip"
	"io"
	"os"
	"strings"
	"time"
)

// zipArchive reads unencrypted ZIP archives with the standard library.
// Encrypted ZIPs are handled separately in zip_encrypted.go.
type zipArchive struct {
	r     *zip.ReadCloser
	files []*zip.File
	ents  []Entry
}

func openZIP(path, password string) (Archive, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	for _, f := range r.File {
		if f.Flags&0x1 != 0 {
			_ = r.Close()
			return openEncryptedZIP(path, password)
		}
	}
	a := &zipArchive{r: r, files: r.File}
	a.ents = make([]Entry, 0, len(r.File))
	for i, f := range r.File {
		raw := []byte(f.Name)
		name := f.Name
		utf8Name := f.Flags&0x800 != 0
		unicodeName := ""
		if u, ok := unicodePath(f.Extra, raw); ok {
			unicodeName = u
			name = u
			utf8Name = true
		}
		mode := f.Mode()
		link := LinkNone
		if mode&os.ModeSymlink != 0 {
			link = LinkSymlink
		}
		a.ents = append(a.ents, Entry{
			Index:       i,
			RawName:     raw,
			Name:        name,
			UnicodeName: unicodeName,
			NameUTF8:    utf8Name,
			IsDir:       f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/"),
			Size:        int64(f.UncompressedSize64),
			ModTime:     zipModTime(f.ModTime()),
			Mode:        mode,
			Method:      f.Method,
			Encrypted:   false,
			LinkType:    link,
		})
	}
	return a, nil
}

func (a *zipArchive) Entries() []Entry { return a.ents }

func (a *zipArchive) Open(index int) (io.ReadCloser, error) {
	if index < 0 || index >= len(a.files) {
		return nil, os.ErrInvalid
	}
	return a.files[index].Open()
}

func (a *zipArchive) Close() error { return a.r.Close() }

// zipModTime reads the DOS date and time as local time, as archive/zip does.
// yeka/zip's ModTime builds them in UTC, which would shift every ZIP entry by
// the machine's offset from UTC.
func zipModTime(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
}
