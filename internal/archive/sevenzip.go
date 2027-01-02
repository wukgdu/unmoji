package archive

import (
	"errors"
	"io"
	"os"

	"github.com/bodgit/sevenzip"
)

type sevenZipArchive struct {
	r        *sevenzip.ReadCloser
	ents     []Entry
	files    []*sevenzip.File
	password string
}

func classify7zError(err error, password string) error {
	var readErr *sevenzip.ReadError
	if errors.As(err, &readErr) && readErr.Encrypted {
		if password == "" {
			return ErrPasswordRequired
		}
		return ErrBadPassword
	}
	return err
}

func open7z(path, password string) (Archive, error) {
	r, err := sevenzip.OpenReaderWithPassword(path, password)
	if err != nil {
		return nil, classify7zError(err, password)
	}
	a := &sevenZipArchive{r: r, files: r.File, password: password}
	for i, f := range r.File {
		mode := f.Mode()
		link := LinkNone
		if mode&os.ModeSymlink != 0 {
			link = LinkSymlink
		}
		mod := f.Modified
		if mod.IsZero() {
			mod = f.Created
		}
		size := int64(0)
		if f.UncompressedSize <= uint64(^uint64(0)>>1) {
			size = int64(f.UncompressedSize)
		}
		a.ents = append(a.ents, Entry{
			Index:     i,
			RawName:   []byte(f.Name),
			Name:      f.Name,
			NameUTF8:  true,
			IsDir:     f.FileInfo().IsDir(),
			Size:      size,
			ModTime:   mod,
			Mode:      mode,
			LinkType:  link,
			Encrypted: false,
		})
	}
	return a, nil
}

func (a *sevenZipArchive) Entries() []Entry { return a.ents }

func (a *sevenZipArchive) Open(index int) (io.ReadCloser, error) {
	if index < 0 || index >= len(a.files) {
		return nil, os.ErrInvalid
	}
	rc, err := a.files[index].Open()
	if err != nil {
		return nil, classify7zError(err, a.password)
	}
	return &sevenZipReader{ReadCloser: rc, password: a.password}, nil
}

type sevenZipReader struct {
	io.ReadCloser
	password string
}

func (r *sevenZipReader) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		return n, classify7zError(err, r.password)
	}
	return n, err
}

func (a *sevenZipArchive) Close() error { return a.r.Close() }
