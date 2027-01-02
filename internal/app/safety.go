package app

import (
	"unmoji/internal/encoding"
	"unmoji/internal/service"
)

func (a *App) updateSafety() {
	a.safetyWarning = service.SafetyWarning(a.stats.Selected, a.stats.Bytes, a.archiveSize)
}

// refreshDestConflicts scans the chosen destination for names that already
// exist. It also records the free space there for the confirmation dialog.
func (a *App) refreshDestConflicts() {
	st := service.InspectDestination(a.destPath, a.rows, a.checked)
	a.destExists = st.Existing
	a.destConflicts = st.Conflicts
	a.destFree = st.Free
	a.destFreeErr = st.FreeErr
	a.destChecked = a.destPath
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
