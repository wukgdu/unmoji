// Package extract turns archive entries into a safe list of files to write,
// then writes them while preserving as much metadata as the platform allows.
package extract

import (
	"os"
	"path"
	"runtime"
	"strings"
	"unicode/utf8"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"

	"golang.org/x/text/unicode/norm"
)

// ConflictPolicy says what to do when a target already exists.
type ConflictPolicy int

const (
	// Rename keeps both files, adding " (1)" before the extension.
	Rename ConflictPolicy = iota
	// Overwrite replaces the existing file.
	Overwrite
	// Skip leaves the existing file alone.
	Skip
	// Ask means the app asks the user before extraction which of the above to
	// use. Run treats it as Rename if it ever arrives here.
	Ask
)

// Options controls planning and extraction.
type Options struct {
	Source        encoding.ID
	Dest          encoding.ID
	Conflict      ConflictPolicy
	PreserveTimes bool
	PreservePerms bool
	SkipJunk      bool
	Selected      []bool
	// EntryEncoding overrides Source for individual entries, keyed by their
	// index in the archive.
	EntryEncoding map[int]encoding.ID
	// Resolve asks what to do about an existing target. It is used when
	// Conflict is Ask. Run calls it from its goroutine, so it may block until
	// the user answers.
	Resolve func(path string) Decision
}

// Decision is an answer to an Ask conflict.
type Decision int

const (
	DecisionOverwrite Decision = iota
	DecisionSkip
	DecisionRename
	DecisionCancel
)

// Row is one planned entry.
type Row struct {
	Entry    archive.Entry
	Name     string // decoded Unicode name, as shown in the preview
	Naive    string // name as a byte-naive reader would show it
	Output   string // relative path with "/" separators, Unicode
	DiskName string // what is written to disk (differs only on Unix for non-UTF-8 destinations)
	Changed  bool
	IsLink   bool
	Selected bool
	Skip     bool
	Override encoding.ID
	Warnings []string
}

// Stats summarizes a plan.
type Stats struct {
	Total      int
	Files      int
	Dirs       int
	Selected   int
	Unselected int
	Bytes      int64
	Changed    int
	Warnings   int
	Skipped    int
}

// Build decodes names, sanitizes paths, resolves collisions, and reports what
// would be written.
func Build(entries []archive.Entry, opt Options) ([]Row, Stats) {
	rows := make([]Row, 0, len(entries))
	stats := Stats{Total: len(entries)}
	seen := make(map[string]bool, len(entries))

	for i, e := range entries {
		override := opt.EntryEncoding[i]
		name, naive, warnings := decodeName(e, opt.Source, override)
		selected := opt.Selected == nil || (i < len(opt.Selected) && opt.Selected[i])
		row := Row{Entry: e, Name: name, Naive: naive, Changed: name != naive, Override: override, Selected: selected}
		if !selected {
			row.Skip = true
		}

		out, ok := sanitizePath(name)
		if !ok {
			row.Skip = true
			row.Warnings = append(row.Warnings, "路径不安全，已跳过")
		}
		if opt.SkipJunk && isJunk(name) {
			row.Skip = true
			row.Warnings = append(row.Warnings, "系统垃圾文件，已跳过")
		}
		switch {
		case e.Mode&os.ModeDevice != 0, e.Mode&os.ModeNamedPipe != 0, e.Mode&os.ModeSocket != 0:
			row.Skip = true
			row.Warnings = append(row.Warnings, "特殊文件，已跳过")
		}
		row.IsLink = e.LinkType == archive.LinkSymlink || e.Mode&os.ModeSymlink != 0
		if e.LinkType == archive.LinkHardlink {
			row.Skip = true
			row.Warnings = append(row.Warnings, "硬链接，暂不支持，已跳过")
		}
		if e.IsDir {
			out = strings.TrimSuffix(out, "/")
		} else if out == "" {
			row.Skip = true
		}
		if out != "" {
			if e.IsDir && seen[pathKey(out)] {
				// A second directory entry for the same path is common in
				// archives; the first one already reserved it.
				row.Skip = true
			} else {
				out = uniquePath(out, seen, e.IsDir)
			}
		}
		row.Output = out
		if !row.Skip && e.Encrypted {
			row.Warnings = append(row.Warnings, "需要密码")
		}
		row.Warnings = append(row.Warnings, warnings...)
		if row.Changed && row.Output != "" && !row.Skip {
			stats.Changed++
		}
		if row.Selected && !row.Skip && len(row.Warnings) > 0 {
			stats.Warnings++
		}
		switch {
		case !row.Selected:
			stats.Unselected++
		case row.Skip:
			stats.Skipped++
		default:
			stats.Selected++
			if e.IsDir {
				stats.Dirs++
			} else {
				stats.Files++
				stats.Bytes += e.Size
			}
		}
		row.DiskName = diskName(row.Output, opt.Dest)
		rows = append(rows, row)
	}
	return rows, stats
}

func decodeName(e archive.Entry, source, override encoding.ID) (name, naive string, warnings []string) {
	raw := e.RawName
	switch {
	case override == encoding.Global:
		// Use the global source on the raw bytes even when the format marked
		// the name as Unicode. This is what the per-entry "全局" choice means.
	case override != "" && override != encoding.Auto:
		// An explicit encoding wins even for names the format marked as
		// Unicode: the raw bytes may be a second, broken encoding layer.
		source = override
	default:
		switch {
		case e.UnicodeName != "":
			return e.UnicodeName, e.UnicodeName, nil
		case e.NameUTF8:
			return string(raw), string(raw), nil
		}
	}
	naive = strings.ToValidUTF8(string(raw), "\uFFFD")
	if source == encoding.Auto {
		source = encoding.UTF8
	}
	decoded, ok := encoding.Decode(raw, source)
	if !ok {
		warnings = append(warnings, "当前编码无法完整解码此文件名")
	}
	return decoded, naive, warnings
}

// sanitizePath turns an archive name into a relative slash path that cannot
// escape the destination. It reports false for absolute, parent-traversing or
// empty names.
func sanitizePath(name string) (string, bool) {
	p := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(p, "//") {
		return "", false // UNC
	}
	if len(p) >= 2 && p[1] == ':' {
		p = p[2:] // C:
	}
	p = strings.TrimLeft(p, "/")
	var parts []string
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			if part == ".." {
				return "", false
			}
			continue
		}
		part = sanitizeComponent(part)
		if part == "" {
			continue
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "", false
	}
	return path.Join(parts...), true
}

func sanitizeComponent(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "_")
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == 0, r < 0x20, r == 0x7f:
			b.WriteRune('_')
		case runtime.GOOS == "windows" && strings.ContainsRune(`<>:"|?*`, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	s = b.String()
	if runtime.GOOS == "windows" {
		s = strings.TrimRight(s, " .")
		if isReservedName(s) {
			s = "_" + s
		}
	}
	if s == "" {
		s = "_"
	}
	// Keep components below the common 255-byte limit without splitting a rune.
	if len(s) > 240 {
		rs := []rune(s)
		if len(rs) > 120 {
			s = string(rs[:120])
		}
	}
	return s
}

func isReservedName(s string) bool {
	base := strings.ToUpper(strings.TrimSuffix(s, "."))
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		return base[3] >= '1' && base[3] <= '9'
	}
	return false
}

func isJunk(name string) bool {
	parts := strings.Split(strings.ReplaceAll(name, "\\", "/"), "/")
	if len(parts) > 0 && parts[0] == "__MACOSX" {
		return true
	}
	base := parts[len(parts)-1]
	if strings.HasPrefix(base, "._") {
		return true
	}
	switch strings.ToLower(base) {
	case ".ds_store", "thumbs.db", "desktop.ini":
		return true
	}
	return false
}

func uniquePath(p string, seen map[string]bool, isDir bool) string {
	key := pathKey(p)
	if !seen[key] {
		seen[key] = true
		return p
	}
	dir, base := path.Split(p)
	base = strings.TrimSuffix(base, "/")
	ext := ""
	if !isDir {
		ext = path.Ext(base)
		base = strings.TrimSuffix(base, ext)
	}
	for n := 1; ; n++ {
		candidate := path.Join(dir, base+" ("+itoa(n)+")"+ext)
		if !seen[pathKey(candidate)] {
			seen[pathKey(candidate)] = true
			return candidate
		}
	}
}

func pathKey(p string) string {
	k := norm.NFC.String(p)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		k = strings.ToLower(k)
	}
	return k
}

func diskName(rel string, dest encoding.ID) string {
	if dest == "" || dest == encoding.Auto || dest == encoding.UTF8 || dest == encoding.Raw {
		return rel
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		// These systems take Unicode names; the selected destination
		// encoding only matters to legacy byte-oriented readers.
		return rel
	}
	b, _ := encoding.Encode(rel, dest)
	return string(b)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
