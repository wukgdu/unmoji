package archive

import (
	"compress/flate"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/yeka/zip"
)

type zipArchive struct {
	path     string
	password string
	r        *zip.ReadCloser
	files    []*zip.File
	ents     []Entry
}

func openZIP(path, password string) (Archive, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	a := &zipArchive{path: path, password: password, r: r, files: r.File}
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
			ModTime:     zipModTime(f),
			Mode:        mode,
			Method:      f.Method,
			Encrypted:   f.IsEncrypted(),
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
	f := a.files[index]
	if !f.IsEncrypted() {
		return f.Open()
	}
	if a.password == "" {
		return nil, ErrPasswordRequired
	}
	f.SetPassword(a.password)
	rc, err := f.Open()
	if err != nil {
		return nil, zipPasswordError(err)
	}
	return rc, nil
}

// VerifyPassword checks the password against the first encrypted file, so a
// wrong password can be reported before extraction starts.
func (a *zipArchive) VerifyPassword() error {
	var encrypted *zip.File
	for _, f := range a.files {
		if f.IsEncrypted() && !f.FileInfo().IsDir() {
			encrypted = f
			break
		}
	}
	if encrypted == nil {
		return nil
	}
	if a.password == "" {
		return ErrPasswordRequired
	}
	encrypted.SetPassword(a.password)
	rc, err := encrypted.Open()
	if err != nil {
		return zipPasswordError(err)
	}
	// ZipCrypto has no password verification value: a wrong password shows
	// up as a checksum or decompression error. Read a bounded prefix so a
	// wrong password is caught before extraction for typical files.
	_, err = io.Copy(io.Discard, io.LimitReader(rc, 1<<20))
	rc.Close()
	return zipPasswordError(err)
}

func (a *zipArchive) Close() error { return a.r.Close() }

// zipModTime reads the DOS date and time as local time, as archive/zip does.
// yeka/zip's ModTime builds them in UTC, which would shift every ZIP entry by
// the machine's offset from UTC.
func zipModTime(f *zip.File) time.Time {
	t := f.ModTime()
	if t.IsZero() {
		return t
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
}

func zipPasswordError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, zip.ErrPassword) || errors.Is(err, zip.ErrChecksum) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrBadPassword
	}
	var corrupt flate.CorruptInputError
	if errors.As(err, &corrupt) {
		return ErrBadPassword
	}
	return err
}
