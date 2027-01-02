package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"unmoji/internal/extract"
	"unmoji/internal/platform"
)

// Default extraction safety thresholds shared by the GUI and CLI.
const (
	MaxEntries    = 100_000
	MaxTotalBytes = 20 << 30
	MaxRatio      = 1000
)

// HumanBytes formats a byte count for messages and reports.
func HumanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// SafetyWarning describes why an archive is beyond the default safe limits,
// or is empty when it is not.
func SafetyWarning(entries int, total, archiveSize int64) string {
	var reasons []string
	if entries > MaxEntries {
		reasons = append(reasons, fmt.Sprintf("条目数 %d 超过 %d", entries, MaxEntries))
	}
	if total > MaxTotalBytes {
		reasons = append(reasons, fmt.Sprintf("解压后总大小 %s 超过 %s", HumanBytes(total), HumanBytes(MaxTotalBytes)))
	}
	if archiveSize > 0 && total > 0 {
		ratio := float64(total) / float64(archiveSize)
		if ratio > MaxRatio {
			reasons = append(reasons, fmt.Sprintf("压缩比约 %.0f:1，超过 %d:1", ratio, MaxRatio))
		}
	}
	return strings.Join(reasons, "；")
}

// ParseConflictPolicy maps a CLI/preference name to an extract conflict policy.
func ParseConflictPolicy(s string) extract.ConflictPolicy {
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

// DestinationStatus describes conflicts and free space at an extraction target.
type DestinationStatus struct {
	Existing  map[int]bool
	Conflicts int
	Free      uint64
	FreeErr   error
}

// InspectDestination scans dest for existing names from rows and records the
// free space there. A nil selected slice selects every row not marked Skip.
func InspectDestination(dest string, rows []extract.Row, selected []bool) DestinationStatus {
	st := DestinationStatus{Existing: map[int]bool{}}
	if dest == "" {
		return st
	}
	for i, r := range rows {
		if r.Entry.IsDir || r.Skip || r.DiskName == "" {
			continue
		}
		if selected != nil && (i >= len(selected) || !selected[i]) {
			continue
		}
		full := filepath.Join(dest, filepath.FromSlash(r.DiskName))
		if _, err := os.Lstat(full); err == nil {
			st.Existing[i] = true
			st.Conflicts++
		}
	}
	st.Free, st.FreeErr = platform.FreeSpace(dest)
	return st
}
