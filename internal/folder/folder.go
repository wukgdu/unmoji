// Package folder repairs garbled file names directly on disk.
//
// On Linux a file name is a byte string, so the original GBK, Shift_JIS or
// Big5 bytes are still there when a file manager shows them as mojibake. The
// package reads those bytes, decodes the base name with the chosen encoding,
// and renames each entry in place. File contents are never opened.
package folder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"unmoji/internal/encoding"
)

// Entry is one name found under the scanned root.
type Entry struct {
	Index int
	// Rel is the slash-separated path relative to the root.
	Rel string
	// Name is the current base name. On Linux its bytes are the bytes on
	// disk, even when they are not valid UTF-8.
	Name  string
	IsDir bool
	// Link says the entry itself is a symbolic link; the scan never follows
	// it.
	Link  bool
	Depth int
}

// ConflictPolicy says what to do when a repaired name already exists.
type ConflictPolicy int

const (
	// KeepBoth keeps both, adding " (1)" before the extension.
	KeepBoth ConflictPolicy = iota
	// SkipExisting leaves the colliding entry alone.
	SkipExisting
)

// Options controls planning.
type Options struct {
	// Source is the encoding used for entries without an override.
	Source encoding.ID
	// EntryEncoding overrides Source for an entry index.
	EntryEncoding map[int]encoding.ID
	// Selected marks entries to rename; nil selects every entry.
	Selected []bool
	// Conflict handles a target that already exists.
	Conflict ConflictPolicy
}

// Row is one planned rename.
type Row struct {
	Entry Entry
	Name  string // repaired base name
	Naive string // current name as a UTF-8 reader shows it
	// Output is the repaired path shown in the preview, with repaired parent
	// directories.
	Output string
	// ApplyOutput is the path used while applying the rename. It keeps the
	// old parent directory, because children are renamed before their parent.
	ApplyOutput string
	Changed     bool
	Selected    bool
	Skip        bool
	Override    encoding.ID
	Warnings    []string
}

// Stats summarizes a plan.
type Stats struct {
	Total      int
	Files      int
	Dirs       int
	Changed    int
	Selected   int
	Unselected int
	Skipped    int
	Warnings   int
}

// Rename is one applied rename, with absolute paths.
type Rename struct {
	From string
	To   string
}

// ItemError is one entry that could not be renamed.
type ItemError struct {
	Path string
	Err  error
}

// Report is the outcome of Apply.
type Report struct {
	Renamed int
	Skipped int
	Errors  []ItemError
	Elapsed time.Duration
	Renames []Rename
}

// Scan lists names under root. A non-recursive scan keeps the root's direct
// children, directories included, but does not descend into them.
func Scan(root string, recursive bool) ([]Entry, error) {
	root = filepath.Clean(root)
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s 不是文件夹", root)
	}
	var entries []Entry
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !recursive {
			if strings.Contains(rel, "/") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			entries = append(entries, Entry{
				Index: len(entries), Rel: rel, Name: d.Name(),
				IsDir: d.IsDir(), Link: d.Type()&os.ModeSymlink != 0,
			})
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		entries = append(entries, Entry{
			Index: len(entries), Rel: rel, Name: d.Name(),
			IsDir: d.IsDir(), Link: d.Type()&os.ModeSymlink != 0,
			Depth: strings.Count(rel, "/"),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// Detect guesses the encoding of names. Names that are not valid UTF-8 are
// the strongest evidence. When every name is valid UTF-8, it compares UTF-8
// with the legacy codecs, because some GBK or Shift_JIS byte sequences are
// valid UTF-8 by accident.
func Detect(entries []Entry) encoding.Result {
	var invalid, nonASCII [][]byte
	for _, e := range entries {
		b := []byte(e.Name)
		if !isASCII(b) {
			nonASCII = append(nonASCII, b)
		}
		if !utf8.Valid(b) {
			invalid = append(invalid, b)
		}
	}
	if len(nonASCII) == 0 {
		return encoding.Detect(nil)
	}
	if len(invalid) > 0 {
		return encoding.Detect(invalid)
	}
	if bridged, ok := detectBridge(nonASCII); ok {
		return bridged
	}
	legacy := encoding.DetectLegacy(nonASCII)
	utf8Score := 0.0
	for _, b := range nonASCII {
		q, _ := encoding.Score(b, encoding.UTF8)
		utf8Score += q
	}
	utf8Score /= float64(len(nonASCII))
	if legacy.Best != "" && legacy.Best != encoding.UTF8 && len(legacy.Candidates) > 0 &&
		legacy.Candidates[0].Score > utf8Score+0.15 {
		legacy.Reason = "文件名虽然也是合法 UTF-8，但按 " + encoding.Label(legacy.Best) + " 解码更像正常文件名"
		return legacy
	}
	return encoding.Result{
		Best: encoding.UTF8, Confidence: 1,
		Reason:     "文件名已是 UTF-8，无需转换",
		Candidates: []encoding.Candidate{{ID: encoding.UTF8, Label: encoding.Label(encoding.UTF8), Score: 1}},
	}
}

// Planner builds rename plans and caches decoded names across rebuilds.
// The zero value is ready to use.
type Planner struct {
	mu    sync.Mutex
	cache map[nameKey]decodedName
}

type nameKey struct {
	raw              string
	source, override encoding.ID
}

type decodedName struct {
	name, naive string
	warnings    []string
}

func NewPlanner() *Planner {
	return &Planner{cache: map[nameKey]decodedName{}}
}

func (p *Planner) decode(raw string, source, override encoding.ID) (string, string, []string) {
	key := nameKey{raw: raw, source: source, override: override}
	p.mu.Lock()
	if d, ok := p.cache[key]; ok {
		p.mu.Unlock()
		return d.name, d.naive, d.warnings
	}
	p.mu.Unlock()
	name, naive, warnings := decode(raw, source, override)
	p.mu.Lock()
	if p.cache == nil {
		p.cache = map[nameKey]decodedName{}
	}
	p.cache[key] = decodedName{name: name, naive: naive, warnings: warnings}
	p.mu.Unlock()
	return name, naive, warnings
}

// Build decodes names and plans the renames. The root is only read.
func Build(root string, entries []Entry, opt Options) ([]Row, Stats) {
	return NewPlanner().Build(root, entries, opt)
}

// Build is Build with a decoded-name cache.
func (p *Planner) Build(root string, entries []Entry, opt Options) ([]Row, Stats) {
	root = filepath.Clean(root)
	source := opt.Source
	if source == "" || source == encoding.Auto {
		source = encoding.UTF8
	}
	selected := func(i int) bool {
		if opt.Selected == nil {
			return true
		}
		return i >= 0 && i < len(opt.Selected) && opt.Selected[i]
	}

	rows := make([]Row, 0, len(entries))
	stats := Stats{Total: len(entries)}

	decoded := make([]decodedName, len(entries))
	for i, e := range entries {
		name, naive, warnings := p.decode(e.Name, source, opt.EntryEncoding[i])
		decoded[i] = decodedName{name: name, naive: naive, warnings: warnings}
	}

	// moving holds the current paths that will be freed by a rename. A target
	// that currently exists is not a conflict when that target is itself
	// moving away.
	moving := make(map[string]bool)
	for i, e := range entries {
		if !selected(i) {
			continue
		}
		target, ok := sanitizeComponent(decoded[i].name)
		if ok && target != e.Name {
			moving[e.Rel] = true
		}
	}

	// Snapshot each parent directory once instead of Lstat-ing every target.
	dirCache := make(map[string]map[string]bool)
	exists := func(rel string) bool {
		dir, base := path.Split(rel)
		dir = strings.TrimSuffix(dir, "/")
		if dir == "" {
			dir = "."
		}
		names, ok := dirCache[dir]
		if !ok {
			names = map[string]bool{}
			if ents, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir))); err == nil {
				for _, ent := range ents {
					names[ent.Name()] = true
				}
			} else {
				names = nil
			}
			dirCache[dir] = names
		}
		if names == nil {
			_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
			return err == nil
		}
		return names[base]
	}

	// dirMap maps an old directory path to the path its children will show
	// after the rename. WalkDir yields a directory before its children.
	dirMap := map[string]string{".": "."}
	used := make(map[string]bool, len(entries))
	for i, e := range entries {
		override := opt.EntryEncoding[i]
		name, naive, warnings := decoded[i].name, decoded[i].naive, decoded[i].warnings
		sel := selected(i)
		row := Row{
			Entry: e, Name: name, Naive: naive, Output: e.Rel, ApplyOutput: e.Rel,
			Selected: sel, Override: override,
		}
		oldParent := path.Dir(e.Rel)
		newParent := dirMap[oldParent]
		if newParent == "" {
			newParent = oldParent
		}
		target, ok := sanitizeComponent(name)
		if !ok {
			row.Skip = true
			row.Warnings = append(row.Warnings, "修复后的名字无效，已跳过")
			if e.IsDir {
				dirMap[e.Rel] = e.Rel
			}
			rows = append(rows, row)
			if sel {
				stats.Skipped++
			} else {
				stats.Unselected++
			}
			continue
		}
		row.Changed = target != e.Name
		row.Output = joinRel(newParent, target)
		row.ApplyOutput = joinRel(oldParent, target)
		if len(warnings) > 0 {
			row.Warnings = append(row.Warnings, warnings...)
		}

		if !sel || !row.Changed {
			// The entry keeps its current name; a renamed parent may still
			// move its displayed path.
			row.Output = joinRel(newParent, e.Name)
			row.ApplyOutput = e.Rel
			used[e.Rel] = true
			if e.IsDir {
				dirMap[e.Rel] = row.Output
			}
		} else {
			applyTarget := row.ApplyOutput
			blocked := used[applyTarget]
			if !blocked && exists(applyTarget) && !moving[applyTarget] {
				blocked = true
			}
			if blocked {
				if opt.Conflict == SkipExisting {
					row.Skip = true
				} else {
					applyTarget = uniqueRel(applyTarget, e.IsDir, used, moving, exists)
					row.ApplyOutput = applyTarget
					row.Output = joinRel(newParent, path.Base(applyTarget))
				}
			}
			used[applyTarget] = true
			if e.IsDir {
				if row.Skip {
					dirMap[e.Rel] = e.Rel
				} else {
					dirMap[e.Rel] = row.Output
				}
			}
		}

		switch {
		case !sel:
			stats.Unselected++
		case row.Skip:
			stats.Skipped++
		default:
			stats.Selected++
			if e.IsDir {
				stats.Dirs++
			} else {
				stats.Files++
			}
			if row.Changed {
				stats.Changed++
			}
		}
		if row.Selected && !row.Skip && len(row.Warnings) > 0 {
			stats.Warnings++
		}
		rows = append(rows, row)
	}
	return rows, stats
}

func decode(raw string, source, override encoding.ID) (name, naive string, warnings []string) {
	src := source
	explicit := false
	switch {
	case override == encoding.Global:
	case override != "" && override != encoding.Auto:
		src = override
		explicit = true
	}
	if src == "" || src == encoding.Auto {
		src = encoding.UTF8
	}
	naive = strings.ToValidUTF8(raw, "\uFFFD")
	if utf8.ValidString(raw) {
		// Some extractors decode CP437 or CP1252 ZIP names to Unicode and
		// write valid UTF-8 mojibake. Re-encode the Unicode name with the
		// bridge encoding to get the original bytes back.
		if decoded, _, ok := bridgeDecode(raw, src); ok {
			return decoded, naive, nil
		}
		if explicit {
			decoded, ok := encoding.Decode([]byte(raw), src)
			if !ok {
				warnings = append(warnings, "当前编码无法完整解码此文件名")
			}
			return decoded, naive, warnings
		}
		// A name that is already valid UTF-8 is taken as correct unless the
		// legacy decoding looks clearly more like a real file name. Some GBK
		// or Shift_JIS byte sequences are valid UTF-8 by accident.
		if src != encoding.UTF8 {
			utf8Score, _ := encoding.Score([]byte(raw), encoding.UTF8)
			legacyScore, legacyOK := encoding.Score([]byte(raw), src)
			if legacyOK && legacyScore > utf8Score+0.15 {
				decoded, ok := encoding.Decode([]byte(raw), src)
				if ok {
					return decoded, naive, nil
				}
			}
		}
		return raw, naive, nil
	}
	decoded, ok := encoding.Decode([]byte(raw), src)
	if !ok {
		warnings = append(warnings, "当前编码无法完整解码此文件名")
	}
	return decoded, naive, warnings
}

// bridgeCodecs are the encodings some extractors use when they turn a legacy
// ZIP name into Unicode. Ark, for example, turns GBK names into CP437 text.
var bridgeCodecs = []encoding.ID{
	encoding.CP437,
	encoding.CP850,
	encoding.CP1252,
	encoding.ISO88591,
	encoding.GBK, // CP936: Chinese Windows ANSI
}

func encodeBridge(name string, bridge encoding.ID) ([]byte, bool) {
	b, ok := encoding.Encode(name, bridge)
	if !ok || len(b) == 0 {
		return nil, false
	}
	back, ok := encoding.Decode(b, bridge)
	if !ok || back != name {
		return nil, false
	}
	return b, true
}

// bridgeDecode turns a valid UTF-8 mojibake name back into the bytes a tool
// like Ark started from, then decodes those bytes with source. It only
// accepts a result that scores clearly better than the UTF-8 name.
func bridgeDecode(name string, source encoding.ID) (string, encoding.ID, bool) {
	if source == "" || source == encoding.Auto {
		source = encoding.UTF8
	}
	utf8Score, _ := encoding.Score([]byte(name), encoding.UTF8)
	bestScore := utf8Score + 0.15
	var bestName string
	var bestBridge encoding.ID
	for _, bridge := range bridgeCodecs {
		raw, ok := encodeBridge(name, bridge)
		if !ok {
			continue
		}
		score, ok := encoding.Score(raw, source)
		if !ok || score <= bestScore {
			continue
		}
		decoded, ok := encoding.Decode(raw, source)
		if !ok {
			continue
		}
		bestScore, bestName, bestBridge = score, decoded, bridge
	}
	return bestName, bestBridge, bestName != ""
}

// detectBridge looks for a bridge encoding when every name is valid UTF-8.
func detectBridge(names [][]byte) (encoding.Result, bool) {
	utf8Total := 0.0
	for _, b := range names {
		q, _ := encoding.Score(b, encoding.UTF8)
		utf8Total += q
	}
	utf8Avg := utf8Total / float64(len(names))
	bestScore := utf8Avg + 0.15
	var best encoding.Result
	found := false
	for _, bridge := range bridgeCodecs {
		var bridged [][]byte
		for _, b := range names {
			raw, ok := encodeBridge(string(b), bridge)
			if !ok {
				continue
			}
			bridged = append(bridged, raw)
		}
		if len(bridged) == 0 {
			continue
		}
		res := encoding.DetectLegacy(bridged)
		if len(res.Candidates) == 0 || res.Candidates[0].Score <= bestScore {
			continue
		}
		bestScore = res.Candidates[0].Score
		res.Reason = "文件名看起来是按 " + encoding.Label(bridge) + " 错误解码后的 Unicode；还原字节后按 " + encoding.Label(res.Best) + " 解码"
		best = res
		found = true
	}
	return best, found
}

func joinRel(dir, name string) string {
	if dir == "." || dir == "" {
		return name
	}
	return path.Join(dir, name)
}

// uniqueRel adds " (1)", " (2)" and so on until the path is free in used and
// on disk, ignoring paths that are moving away.
func uniqueRel(rel string, isDir bool, used map[string]bool, moving map[string]bool, exists func(string) bool) string {
	dir, base := path.Split(rel)
	ext := ""
	if !isDir {
		ext = path.Ext(base)
		base = strings.TrimSuffix(base, ext)
	}
	for n := 1; n < 10000; n++ {
		candidate := path.Join(dir, base+" ("+itoa(n)+")"+ext)
		if used[candidate] {
			continue
		}
		if exists(candidate) && !moving[candidate] {
			continue
		}
		return candidate
	}
	return rel
}

func sanitizeComponent(s string) (string, bool) {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "_")
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == 0, r == '/', r < 0x20, r == 0x7f:
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" || out == "." || out == ".." {
		return "", false
	}
	if len(out) > 240 {
		rs := []rune(out)
		for len(string(rs)) > 240 && len(rs) > 1 {
			rs = rs[:len(rs)-1]
		}
		out = string(rs)
	}
	return out, true
}

// Apply renames the selected rows under root. It moves every source to a
// temporary name first, so swaps and chains work, and rolls the operation
// back if any rename fails.
func Apply(root string, rows []Row) (Report, error) {
	start := time.Now()
	root = filepath.Clean(root)
	rep := Report{Skipped: 0}

	type op struct {
		row  Row
		from string
		to   string
	}
	groups := make(map[string][]op)
	for _, row := range rows {
		if !row.Selected || row.Skip || !row.Changed {
			if row.Skip {
				rep.Skipped++
			}
			continue
		}
		to := row.ApplyOutput
		if to == "" {
			to = row.Output
		}
		if to == row.Entry.Rel {
			continue
		}
		parent := path.Dir(row.Entry.Rel)
		groups[parent] = append(groups[parent], op{row: row, from: row.Entry.Rel, to: to})
	}
	parents := make([]string, 0, len(groups))
	for p := range groups {
		parents = append(parents, p)
	}
	sort.SliceStable(parents, func(i, j int) bool {
		return depth(parents[i]) > depth(parents[j])
	})

	var journal []Rename
	rollback := func() {
		for i := len(journal) - 1; i >= 0; i-- {
			r := journal[i]
			_ = os.Rename(r.To, r.From)
		}
	}
	fail := func(p string, err error) (Report, error) {
		rollback()
		rep.Renamed = 0
		rep.Renames = nil
		rep.Errors = append(rep.Errors, ItemError{Path: p, Err: err})
		rep.Elapsed = time.Since(start)
		return rep, err
	}

	for _, parent := range parents {
		ops := groups[parent]
		temps := make([]string, len(ops))
		for i, o := range ops {
			from := filepath.Join(root, filepath.FromSlash(o.from))
			temp := uniqueTemp(from)
			if err := os.Rename(from, temp); err != nil {
				return fail(from, err)
			}
			temps[i] = temp
			journal = append(journal, Rename{From: from, To: temp})
		}
		for i, o := range ops {
			to := filepath.Join(root, filepath.FromSlash(o.to))
			if _, err := os.Lstat(to); err == nil {
				return fail(to, errors.New("目标已存在，未覆盖"))
			}
			if err := os.Rename(temps[i], to); err != nil {
				return fail(to, err)
			}
			journal = append(journal, Rename{From: temps[i], To: to})
			rep.Renames = append(rep.Renames, Rename{
				From: filepath.Join(root, filepath.FromSlash(o.from)),
				To:   to,
			})
			rep.Renamed++
		}
	}
	rep.Elapsed = time.Since(start)
	return rep, nil
}

// Undo reverses renames in reverse order. It never overwrites an existing
// path. Renames are grouped by directory and moved through temporary names,
// so swaps work as well.
func Undo(renames []Rename) (Report, error) {
	start := time.Now()
	rep := Report{}
	if len(renames) == 0 {
		rep.Elapsed = time.Since(start)
		return rep, nil
	}

	type op struct {
		from string
		to   string
	}
	groups := make(map[string][]op)
	for i := len(renames) - 1; i >= 0; i-- {
		from := filepath.Clean(renames[i].To)
		to := filepath.Clean(renames[i].From)
		parent := filepath.Dir(from)
		groups[parent] = append(groups[parent], op{from: from, to: to})
	}
	parents := make([]string, 0, len(groups))
	for p := range groups {
		parents = append(parents, p)
	}
	// A renamed directory is undone before the children inside it, so their
	// recorded paths exist again.
	sort.SliceStable(parents, func(i, j int) bool {
		return depthSlash(parents[i]) < depthSlash(parents[j])
	})

	var journal []Rename
	rollback := func() {
		for i := len(journal) - 1; i >= 0; i-- {
			_ = os.Rename(journal[i].To, journal[i].From)
		}
	}
	fail := func(p string, err error) (Report, error) {
		rollback()
		rep.Renamed = 0
		rep.Renames = nil
		rep.Errors = append(rep.Errors, ItemError{Path: p, Err: err})
		rep.Elapsed = time.Since(start)
		return rep, err
	}

	for _, parent := range parents {
		ops := groups[parent]
		temps := make([]string, len(ops))
		for i, o := range ops {
			if _, err := os.Lstat(o.from); err != nil {
				return fail(o.from, err)
			}
			temp := uniqueTemp(o.from)
			if err := os.Rename(o.from, temp); err != nil {
				return fail(o.from, err)
			}
			temps[i] = temp
			journal = append(journal, Rename{From: o.from, To: temp})
		}
		for i, o := range ops {
			if _, err := os.Lstat(o.to); err == nil {
				return fail(o.to, errors.New("原路径已被占用，无法撤销"))
			}
			if err := os.Rename(temps[i], o.to); err != nil {
				return fail(o.to, err)
			}
			journal = append(journal, Rename{From: temps[i], To: o.to})
			rep.Renamed++
		}
	}
	rep.Elapsed = time.Since(start)
	return rep, nil
}

func depthSlash(p string) int {
	p = filepath.ToSlash(p)
	if p == "." || p == "" || p == "/" {
		return 0
	}
	return strings.Count(strings.Trim(p, "/"), "/") + 1
}

func uniqueTemp(p string) string {
	dir := filepath.Dir(p)
	for n := 0; ; n++ {
		candidate := filepath.Join(dir, fmt.Sprintf(".unmoji-rename-%d-%d", os.Getpid(), n))
		if _, err := os.Lstat(candidate); err != nil {
			return candidate
		}
	}
}

func depth(p string) int {
	if p == "." || p == "" {
		return 0
	}
	return strings.Count(p, "/") + 1
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
