package archive

import (
	"compress/flate"
	"errors"
	"io"
	"os"
	"strings"

	// yeka/zip is only used for ZIP entries that use ZipCrypto or WinZip AES;
	// unencrypted archives go through the standard library in zip.go.
	yzip "github.com/yeka/zip"
)

// encryptedZIPArchive reads ZIP archives with encrypted entries. The central
// directory is still readable without a password, so entries can be listed
// before the password prompt.
type encryptedZIPArchive struct {
	password string
	r        *yzip.ReadCloser
	files    []*yzip.File
	ents     []Entry
}

func openEncryptedZIP(path, password string) (Archive, error) {
	r, err := yzip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	a := &encryptedZIPArchive{password: password, r: r, files: r.File}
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
			Encrypted:   f.IsEncrypted(),
			LinkType:    link,
		})
	}
	return a, nil
}

func (a *encryptedZIPArchive) Entries() []Entry { return a.ents }

func (a *encryptedZIPArchive) Open(index int) (io.ReadCloser, error) {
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
		return nil, zipEncryptedError(err)
	}
	return rc, nil
}

// VerifyPassword checks the password against the first encrypted file, so a
// wrong password can be reported before extraction starts.
func (a *encryptedZIPArchive) VerifyPassword() error {
	var encrypted *yzip.File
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
		return zipEncryptedError(err)
	}
	// ZipCrypto has no password verification value: a wrong password shows
	// up as a checksum or decompression error. Read a bounded prefix so a
	// wrong password is caught before extraction for typical files.
	_, err = io.Copy(io.Discard, io.LimitReader(rc, 1<<20))
	rc.Close()
	return zipEncryptedError(err)
}

func (a *encryptedZIPArchive) Close() error { return a.r.Close() }

// zipEncryptedError turns wrong-password and checksum/decompression failures
// from encrypted entries into ErrBadPassword.
func zipEncryptedError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, yzip.ErrPassword) || errors.Is(err, yzip.ErrChecksum) ||
		errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrBadPassword
	}
	var corrupt flate.CorruptInputError
	if errors.As(err, &corrupt) {
		return ErrBadPassword
	}
	return err
}
