package archive

import (
	"errors"
	"io"
	"os"

	"github.com/nwaples/rardecode/v2"
)

type rarArchive struct {
	path string
	opts []rardecode.Option
	ents []Entry
	r    *rardecode.ReadCloser
	cur  int
}

func openRAR(path, password string) (Archive, error) {
	var opts []rardecode.Option
	if password != "" {
		opts = append(opts, rardecode.Password(password))
	}
	files, err := rardecode.List(path, opts...)
	if err != nil {
		switch {
		case errors.Is(err, rardecode.ErrArchiveEncrypted), errors.Is(err, rardecode.ErrArchivedFileEncrypted):
			return nil, ErrPasswordRequired
		case errors.Is(err, rardecode.ErrBadPassword):
			return nil, ErrBadPassword
		}
		return nil, err
	}
	a := &rarArchive{path: path, opts: opts, cur: -1}
	for i, f := range files {
		link := LinkNone
		switch f.LinkType {
		case rardecode.LinkTypeUnixSymlink, rardecode.LinkTypeWindowsSymlink, rardecode.LinkTypeWindowsJunction:
			link = LinkSymlink
		case rardecode.LinkTypeHardLink:
			link = LinkHardlink
		}
		a.ents = append(a.ents, Entry{
			Index:      i,
			RawName:    []byte(f.Name),
			Name:       f.Name,
			NameUTF8:   true, // RAR5 is Unicode; RAR4 is decoded by the library.
			IsDir:      f.IsDir,
			Size:       f.UnPackedSize,
			ModTime:    f.ModificationTime,
			Mode:       f.Mode(),
			Encrypted:  f.Encrypted || f.HeaderEncrypted,
			LinkType:   link,
			LinkTarget: f.LinkTarget,
		})
	}
	return a, nil
}

func (a *rarArchive) Entries() []Entry { return a.ents }

func (a *rarArchive) Open(index int) (io.ReadCloser, error) {
	if index < 0 || index >= len(a.ents) {
		return nil, os.ErrInvalid
	}
	if a.r == nil || a.cur > index {
		if a.r != nil {
			_ = a.r.Close()
		}
		r, err := rardecode.OpenReader(a.path, a.opts...)
		if err != nil {
			if errors.Is(err, rardecode.ErrArchiveEncrypted) {
				return nil, ErrPasswordRequired
			}
			return nil, err
		}
		a.r = r
		a.cur = -1
	}
	for {
		hdr, err := a.r.Next()
		if err != nil {
			return nil, err
		}
		a.cur++
		if a.cur == index {
			if hdr.Encrypted && len(a.opts) == 0 {
				return nil, ErrPasswordRequired
			}
			return io.NopCloser(a.r), nil
		}
		if _, err := io.Copy(io.Discard, a.r); err != nil {
			return nil, err
		}
	}
}

func (a *rarArchive) Close() error {
	if a.r == nil {
		return nil
	}
	return a.r.Close()
}
