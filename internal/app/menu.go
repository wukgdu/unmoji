package app

import (
	"github.com/egoist/mygo/ui"

	"unmoji/internal/encoding"
)

// buildEntryMenu lets the user choose a source encoding for one entry.
func (a *App) buildEntryMenu(m *ui.Menu, idx int) {
	if idx < 0 || idx >= len(a.entries) {
		return
	}
	e := a.entries[idx]
	if e.IsDir {
		m.Item("目录名称请使用全局编码").Disabled(true)
		return
	}
	if e.NameUTF8 || e.UnicodeName != "" {
		m.Item("已是 Unicode 名称").Disabled(true)
		return
	}
	current := a.entryEnc[idx]
	if m.Item("使用全局编码").Checked(current == "").Chosen() {
		a.setEntryEncoding(idx, "")
	}
	m.Submenu("此文件编码", func(sm *ui.Menu) {
		for _, id := range []encoding.ID{
			encoding.UTF8, encoding.GB18030, encoding.GBK, encoding.Big5,
			encoding.ShiftJIS, encoding.EUCKR, encoding.CP437, encoding.CP1252,
		} {
			if sm.Item(encoding.Label(id)).Checked(current == id).Chosen() {
				a.setEntryEncoding(idx, id)
			}
		}
	})
}
