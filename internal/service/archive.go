// Package service contains the UI-independent workflows shared by the GUI
// and command-line front ends.
package service

import (
	"os"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"
	"unmoji/internal/extract"
)

// OpenedArchive is an archive whose directory has been read and classified.
type OpenedArchive struct {
	Path      string
	Format    archive.Format
	Size      int64
	Archive   archive.Archive
	Entries   []archive.Entry
	Detection encoding.Result
}

// OpenArchive opens path, detects its format when format is Unknown, reads
// its directory and guesses the source encoding of legacy names.
func OpenArchive(path string, format archive.Format, password string) (*OpenedArchive, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrInvalid}
	}
	if format == archive.Unknown {
		format = archive.Detect(path)
	}
	ar, err := archive.Open(path, format, archive.OpenOptions{Password: password})
	if err != nil {
		return nil, err
	}
	entries := ar.Entries()
	return &OpenedArchive{
		Path:      path,
		Format:    format,
		Size:      info.Size(),
		Archive:   ar,
		Entries:   entries,
		Detection: DetectArchiveEntries(entries),
	}, nil
}

// DetectArchiveEntries guesses the encoding for legacy names, while
// accounting for entries the format already marked as UTF-8. A PAX TAR can
// mix a Unicode entry with ASCII ones; looking only at the latter would
// wrongly report that the whole archive is ASCII.
func DetectArchiveEntries(entries []archive.Entry) encoding.Result {
	var raws [][]byte
	hasUTF8 := false
	hasNonASCII := false
	for _, e := range entries {
		if e.NameUTF8 || e.UnicodeName != "" {
			hasUTF8 = true
			if !isASCII(e.RawName) {
				hasNonASCII = true
			}
			continue
		}
		raws = append(raws, e.RawName)
		if !isASCII(e.RawName) {
			hasNonASCII = true
		}
	}
	if len(raws) == 0 {
		if hasNonASCII {
			return encoding.Result{
				Best: encoding.UTF8, Confidence: 1,
				Reason:     "文件名已是 UTF-8，无需转换",
				Candidates: []encoding.Candidate{{ID: encoding.UTF8, Label: encoding.Label(encoding.UTF8), Score: 1}},
			}
		}
		return encoding.Result{
			Best: encoding.UTF8, Confidence: 1, ASCIIOnly: true,
			Reason:     "文件名只包含 ASCII 字符，不存在多字节编码问题",
			Candidates: []encoding.Candidate{{ID: encoding.UTF8, Label: "ASCII", Score: 1}},
		}
	}
	det := encoding.Detect(raws)
	if hasUTF8 && !det.ASCIIOnly {
		det.Reason = "部分条目已是 UTF-8；其余按 " + encoding.Label(det.Best) + " 解码"
	}
	if det.ASCIIOnly && hasUTF8 && hasNonASCII {
		det.ASCIIOnly = false
		det.Best = encoding.UTF8
		det.Confidence = 1
		det.Reason = "部分条目已是 UTF-8；其余文件名是 ASCII"
		det.Candidates = []encoding.Candidate{{ID: encoding.UTF8, Label: encoding.Label(encoding.UTF8), Score: 1}}
	}
	return det
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

// ResolveSourceEncoding turns a user encoding choice into the concrete codec
// used for legacy names. Auto uses the detector's best result.
func ResolveSourceEncoding(det encoding.Result, choice encoding.ID) encoding.ID {
	if choice == "" || choice == encoding.Auto {
		if det.ASCIIOnly || det.Best == "" {
			return encoding.UTF8
		}
		return det.Best
	}
	return choice
}

// ArchivePlanOptions controls archive preview planning.
type ArchivePlanOptions struct {
	Detection     encoding.Result
	Source        encoding.ID
	Dest          encoding.ID
	Conflict      extract.ConflictPolicy
	PreserveTimes bool
	PreservePerms bool
	SkipJunk      bool
	Selected      []bool
	EntryEncoding map[int]encoding.ID
}

// PlanArchive builds the decoded preview and stats for an archive.
func PlanArchive(entries []archive.Entry, opt ArchivePlanOptions) ([]extract.Row, extract.Stats) {
	return extract.Build(entries, extract.Options{
		Source:        ResolveSourceEncoding(opt.Detection, opt.Source),
		Dest:          opt.Dest,
		Conflict:      opt.Conflict,
		PreserveTimes: opt.PreserveTimes,
		PreservePerms: opt.PreservePerms,
		SkipJunk:      opt.SkipJunk,
		Selected:      opt.Selected,
		EntryEncoding: opt.EntryEncoding,
	})
}

// HasEncrypted reports whether any entry in the archive is encrypted.
func HasEncrypted(entries []archive.Entry) bool {
	for _, e := range entries {
		if e.Encrypted {
			return true
		}
	}
	return false
}
