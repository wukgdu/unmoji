package archive

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type tarArchive struct {
	data    *os.File
	temp    string
	ents    []Entry
	offsets []int64
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func openTAR(path string, compressed bool) (Archive, error) {
	var (
		data *os.File
		temp string
		err  error
	)
	if compressed {
		data, temp, err = decompressGzip(path)
	} else {
		data, err = os.Open(path)
	}
	if err != nil {
		return nil, err
	}
	a := &tarArchive{data: data, temp: temp}
	cr := &countingReader{r: data}
	tr := tar.NewReader(cr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			a.Close()
			return nil, err
		}
		offset := cr.n
		mode := hdr.FileInfo().Mode()
		link := LinkNone
		switch hdr.Typeflag {
		case tar.TypeSymlink:
			link = LinkSymlink
		case tar.TypeLink:
			link = LinkHardlink
		}
		a.ents = append(a.ents, Entry{
			Index:      len(a.ents),
			RawName:    []byte(hdr.Name),
			Name:       hdr.Name,
			NameUTF8:   hdr.Format == tar.FormatPAX && hdr.PAXRecords["hdrcharset"] == "UTF-8",
			IsDir:      hdr.Typeflag == tar.TypeDir,
			Size:       hdr.Size,
			ModTime:    hdr.ModTime,
			Mode:       mode,
			LinkType:   link,
			LinkTarget: hdr.Linkname,
		})
		a.offsets = append(a.offsets, offset)
	}
	return a, nil
}

func openGZ(path string) (Archive, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tmp, err := os.CreateTemp("", "unmoji-gz-*")
	if err != nil {
		return nil, err
	}
	temp := tmp.Name()
	n, err := io.Copy(tmp, gz)
	closeErr := tmp.Close()
	if err != nil {
		_ = os.Remove(temp)
		return nil, err
	}
	if closeErr != nil {
		_ = os.Remove(temp)
		return nil, closeErr
	}
	name := gz.Name
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	data, err := os.Open(temp)
	if err != nil {
		_ = os.Remove(temp)
		return nil, err
	}
	mod := gz.ModTime
	if mod.IsZero() {
		if info, err := f.Stat(); err == nil {
			mod = info.ModTime()
		}
	}
	return &tarArchive{
		data: data,
		temp: temp,
		ents: []Entry{{
			Index:    0,
			RawName:  []byte(name),
			Name:     name,
			NameUTF8: false,
			Size:     n,
			ModTime:  mod,
			Mode:     0o644,
		}},
		offsets: []int64{0},
	}, nil
}

func decompressGzip(path string) (*os.File, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, "", err
	}
	defer gz.Close()
	tmp, err := os.CreateTemp("", "unmoji-tar-*")
	if err != nil {
		return nil, "", err
	}
	temp := tmp.Name()
	if _, err := io.Copy(tmp, gz); err != nil {
		tmp.Close()
		_ = os.Remove(temp)
		return nil, "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(temp)
		return nil, "", err
	}
	data, err := os.Open(temp)
	if err != nil {
		_ = os.Remove(temp)
		return nil, "", err
	}
	return data, temp, nil
}

func (a *tarArchive) Entries() []Entry { return a.ents }

func (a *tarArchive) Open(index int) (io.ReadCloser, error) {
	if index < 0 || index >= len(a.ents) {
		return nil, os.ErrInvalid
	}
	r := io.NewSectionReader(a.data, a.offsets[index], a.ents[index].Size)
	return io.NopCloser(r), nil
}

func (a *tarArchive) Close() error {
	var err error
	if a.data != nil {
		err = a.data.Close()
	}
	if a.temp != "" {
		_ = os.Remove(a.temp)
	}
	return err
}
