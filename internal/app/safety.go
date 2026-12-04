package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"unmoji/internal/encoding"
	"unmoji/internal/extract"
	"unmoji/internal/platform"
)

const (
	maxEntries    = 100_000
	maxTotalBytes = 20 << 30
	maxRatio      = 1000
)

func (a *App) updateSafety() {
	a.safetyWarning = safetyWarning(a.stats.Selected, a.stats.Bytes, a.archiveSize)
}

// safetyWarning describes why an archive is beyond the default safe limits,
// or is empty when it is not.
func safetyWarning(entries int, total, archiveSize int64) string {
	var reasons []string
	if entries > maxEntries {
		reasons = append(reasons, fmt.Sprintf("条目数 %d 超过 %d", entries, maxEntries))
	}
	if total > maxTotalBytes {
		reasons = append(reasons, fmt.Sprintf("解压后总大小 %s 超过 %s", humanBytes(total), humanBytes(maxTotalBytes)))
	}
	if archiveSize > 0 && total > 0 {
		ratio := float64(total) / float64(archiveSize)
		if ratio > maxRatio {
			reasons = append(reasons, fmt.Sprintf("压缩比约 %.0f:1，超过 %d:1", ratio, maxRatio))
		}
	}
	return strings.Join(reasons, "；")
}

func conflictPolicy(s string) extract.ConflictPolicy {
	switch s {
	case "overwrite":
		return extract.Overwrite
	case "skip":
		return extract.Skip
	case "ask":
		return extract.Ask
	default:
		return extract.Rename
	}
}

// refreshDestConflicts scans the chosen destination for names that already
// exist. It also records the free space there for the confirmation dialog.
func (a *App) refreshDestConflicts() {
	a.destExists = map[int]bool{}
	a.destConflicts = 0
	a.destFree = 0
	a.destFreeErr = nil
	a.destChecked = a.destPath
	if a.destPath == "" {
		return
	}
	for i, r := range a.rows {
		if r.Entry.IsDir || r.Skip || i >= len(a.checked) || !a.checked[i] || r.DiskName == "" {
			continue
		}
		full := filepath.Join(a.destPath, filepath.FromSlash(r.DiskName))
		if _, err := os.Lstat(full); err == nil {
			a.destExists[i] = true
			a.destConflicts++
		}
	}
	a.destFree, a.destFreeErr = platform.FreeSpace(a.destPath)
}

func (a *App) setEntryEncoding(idx int, id encoding.ID) {
	if idx < 0 || idx >= len(a.entries) || a.entries[idx].IsDir {
		return
	}
	if id == "" || id == encoding.Auto {
		e := a.entries[idx]
		if e.NameUTF8 || e.UnicodeName != "" {
			a.entryEnc[idx] = encoding.Global
		} else {
			delete(a.entryEnc, idx)
		}
	} else {
		a.entryEnc[idx] = id
	}
	a.rebuild()
	if p := a.entrySelect[idx]; p != nil && idx < len(a.rows) {
		*p = entryEncodingValue(a.rows[idx])
	}
}
