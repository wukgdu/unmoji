package extract

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"unmoji/internal/archive"
)

// Progress is a snapshot for the progress bar.
type Progress struct {
	Done       int64
	Total      int64
	FilesDone  int
	FilesTotal int
	Current    string
}

// ItemError is one failed entry.
type ItemError struct {
	Path string
	Err  error
}

// Report is the outcome of an extraction.
type Report struct {
	Files    int
	Dirs     int
	Skipped  int
	Renamed  int
	Written  int64
	Errors   []ItemError
	Canceled bool
	Elapsed  time.Duration
}

// ErrUnsafePath is returned when a planned path would leave the destination.
var ErrUnsafePath = errors.New("extract: unsafe path")

// ErrConflictCanceled stops an extraction when the user cancels from the
// per-file conflict prompt.
var ErrConflictCanceled = errors.New("extract: canceled at a conflict")

// Run writes the planned rows under dest. Errors are collected per item so
// one bad file does not stop the rest.
func Run(ctx context.Context, ar archive.Archive, rows []Row, dest string, opt Options, onProgress func(Progress)) Report {
	start := time.Now()
	rep := Report{}
	dest = filepath.Clean(dest)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		rep.Errors = append(rep.Errors, ItemError{Path: dest, Err: err})
		rep.Elapsed = time.Since(start)
		return rep
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		rep.Errors = append(rep.Errors, ItemError{Path: dest, Err: err})
		rep.Elapsed = time.Since(start)
		return rep
	}
	defer root.Close()

	var totalBytes int64
	var totalFiles int
	for _, r := range rows {
		if r.Skip {
			rep.Skipped++
			continue
		}
		if !r.Entry.IsDir {
			totalBytes += r.Entry.Size
			totalFiles++
		}
	}
	var doneBytes int64
	var doneFiles int
	lastReport := time.Now().Add(-time.Second)
	report := func(current string) {
		if onProgress == nil {
			return
		}
		if time.Since(lastReport) < 80*time.Millisecond && doneBytes != totalBytes {
			return
		}
		lastReport = time.Now()
		onProgress(Progress{
			Done: doneBytes, Total: totalBytes,
			FilesDone: doneFiles, FilesTotal: totalFiles,
			Current: current,
		})
	}
	report("")

	type dirMeta struct {
		path string
		mode os.FileMode
		mod  time.Time
	}
	var dirs []dirMeta

	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			rep.Canceled = true
			break
		}
		if r.Skip {
			continue
		}
		rel, err := cleanRel(r.DiskName)
		if err != nil {
			rep.Errors = append(rep.Errors, ItemError{Path: r.Output, Err: err})
			continue
		}
		display := filepath.Join(dest, rel)
		if r.Entry.IsDir {
			if err := root.MkdirAll(rel, 0o755); err != nil {
				rep.Errors = append(rep.Errors, ItemError{Path: r.Output, Err: err})
				continue
			}
			rep.Dirs++
			dirs = append(dirs, dirMeta{rel, r.Entry.Mode.Perm(), r.Entry.ModTime})
			continue
		}
		if parent := filepath.Dir(rel); parent != "." {
			if err := root.MkdirAll(parent, 0o755); err != nil {
				rep.Errors = append(rep.Errors, ItemError{Path: r.Output, Err: err})
				continue
			}
		}

		final, renamed, err := resolveExisting(root, rel, display, opt.Conflict, r.Entry.IsDir, opt.Resolve)
		if errors.Is(err, ErrConflictCanceled) {
			rep.Canceled = true
			break
		}
		if err != nil {
			rep.Errors = append(rep.Errors, ItemError{Path: r.Output, Err: err})
			continue
		}
		if final == "" {
			rep.Skipped++
			continue
		}
		if renamed {
			rep.Renamed++
		}

		if r.IsLink {
			if err := writeSymlink(root, ar, r.Entry, final); err != nil {
				rep.Errors = append(rep.Errors, ItemError{Path: r.Output, Err: err})
				continue
			}
			doneFiles++
			rep.Files++
			report(r.Output)
			continue
		}

		rc, err := ar.Open(r.Entry.Index)
		if err != nil {
			rep.Errors = append(rep.Errors, ItemError{Path: r.Output, Err: err})
			continue
		}
		n, err := writeFile(ctx, root, rc, final, r.Entry, opt)
		rc.Close()
		if err != nil {
			rep.Errors = append(rep.Errors, ItemError{Path: r.Output, Err: err})
			continue
		}
		doneBytes += n
		doneFiles++
		rep.Files++
		rep.Written += n
		report(r.Output)
	}

	// Restore directory metadata after all children exist.
	sort.SliceStable(dirs, func(i, j int) bool {
		return strings.Count(dirs[i].path, string(os.PathSeparator)) > strings.Count(dirs[j].path, string(os.PathSeparator))
	})
	for _, d := range dirs {
		if opt.PreservePerms {
			_ = root.Chmod(d.path, safeMode(d.mode, true))
		}
		if opt.PreserveTimes && !d.mod.IsZero() {
			_ = root.Chtimes(d.path, d.mod, d.mod)
		}
	}
	report("")
	rep.Elapsed = time.Since(start)
	return rep
}

// cleanRel turns an archive output path into a clean relative path under the
// destination root.
func cleanRel(rel string) (string, error) {
	if rel == "" {
		return "", ErrUnsafePath
	}
	rel = filepath.FromSlash(rel)
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", ErrUnsafePath
	}
	clean := filepath.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", ErrUnsafePath
	}
	return clean, nil
}

// resolveExisting applies the conflict policy. A nil path means skip. rel is
// relative to root; display is the full path shown to the user.
func resolveExisting(root *os.Root, rel, display string, policy ConflictPolicy, isDir bool, resolve func(string) Decision) (string, bool, error) {
	_, err := root.Lstat(rel)
	if os.IsNotExist(err) {
		return rel, false, nil
	}
	if err != nil {
		return "", false, err
	}
	if policy == Ask {
		if resolve == nil {
			policy = Rename
		} else {
			switch resolve(display) {
			case DecisionOverwrite:
				return rel, false, nil
			case DecisionSkip:
				return "", false, nil
			case DecisionCancel:
				return "", false, ErrConflictCanceled
			default:
				policy = Rename
			}
		}
	}
	switch policy {
	case Skip:
		return "", false, nil
	case Overwrite:
		return rel, false, nil
	default:
		dir := filepath.Dir(rel)
		base := filepath.Base(rel)
		ext := ""
		if !isDir {
			ext = filepath.Ext(base)
			base = strings.TrimSuffix(base, ext)
		}
		for n := 1; n < 10000; n++ {
			candidate := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, n, ext))
			if _, err := root.Lstat(candidate); os.IsNotExist(err) {
				return candidate, true, nil
			}
		}
		return "", false, fmt.Errorf("too many name conflicts: %s", display)
	}
}

func writeFile(ctx context.Context, root *os.Root, r io.Reader, final string, e archive.Entry, opt Options) (int64, error) {
	dir := filepath.Dir(final)
	var tmp *os.File
	var tmpName string
	for n := 0; ; n++ {
		name := filepath.Join(dir, fmt.Sprintf(".unmoji-part-%d-%d", os.Getpid(), n))
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			tmp, tmpName = f, name
			break
		}
		if !os.IsExist(err) {
			return 0, err
		}
	}
	defer func() { _ = root.Remove(tmpName) }()
	buf := make([]byte, 128*1024)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			tmp.Close()
			return written, err
		}
		n, rerr := r.Read(buf)
		if n > 0 {
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				tmp.Close()
				return written, werr
			}
			written += int64(n)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			tmp.Close()
			return written, rerr
		}
	}
	if err := tmp.Close(); err != nil {
		return written, err
	}
	if opt.PreservePerms {
		_ = root.Chmod(tmpName, safeMode(e.Mode.Perm(), false))
	}
	if opt.PreserveTimes && !e.ModTime.IsZero() {
		_ = root.Chtimes(tmpName, e.ModTime, e.ModTime)
	}
	if err := root.Rename(tmpName, final); err != nil {
		// On Windows, rename cannot replace an existing file.
		_ = root.Remove(final)
		if err2 := root.Rename(tmpName, final); err2 != nil {
			return written, err
		}
	}
	return written, nil
}

func writeSymlink(root *os.Root, ar archive.Archive, e archive.Entry, final string) error {
	target := e.LinkTarget
	if target == "" {
		rc, err := ar.Open(e.Index)
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 4096))
		rc.Close()
		if err != nil {
			return err
		}
		target = string(b)
	}
	if filepath.IsAbs(target) || filepath.VolumeName(target) != "" {
		return fmt.Errorf("symlink target is absolute: %s", target)
	}
	resolved := filepath.Join(filepath.Dir(final), target)
	rel, err := filepath.Rel(filepath.Dir(final), resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return fmt.Errorf("symlink target escapes destination: %s", target)
	}
	_ = root.Remove(final)
	return root.Symlink(target, final)
}

func safeMode(m os.FileMode, isDir bool) os.FileMode {
	m &= os.ModePerm
	// Do not restore setuid/setgid from an untrusted archive.
	m &^= os.ModeSetuid | os.ModeSetgid
	if m == 0 {
		if isDir {
			return 0o755
		}
		return 0o644
	}
	return m
}
