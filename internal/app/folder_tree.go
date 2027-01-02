package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"unmoji/internal/folder"
)

func (a *App) buildFolderTree() []treeRow {
	items := make([]treeItem, 0, len(a.folderViewRows))
	for _, idx := range a.folderViewRows {
		r := a.folderRows[idx]
		if r.Output == "" {
			continue
		}
		items = append(items, treeItem{path: r.Output, dir: r.Entry.IsDir, idx: idx})
	}
	return buildPathTree(items, a.folderTreeCollapsed)
}

func (a *App) folderTreeCard(c *ui.Context) {
	tk := theme.TokensOf(c)
	a.folderTreeView = a.buildFolderTree()
	a.folderTreeList.Key = func(i int) any { return a.folderTreeView[i].path }

	layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Grow(1).Basis(0).MinHeight(0).
		Clip().Children(func() {
		ui.Row(c).Height(28).Padding(0, 8).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tk.Border).Children(func() {
			ui.Text(c, "名称").FontSize(11).TextColor(tk.TextTertiary).Grow(1)
			ui.Text(c, "状态").FontSize(11).TextColor(tk.TextTertiary).Width(56)
			ui.Text(c, "类型").FontSize(11).TextColor(tk.TextTertiary).Width(64)
			ui.Text(c, "源编码").FontSize(11).TextColor(tk.TextTertiary).Width(140)
		})
		ui.List(c, &a.folderTreeList, len(a.folderTreeView)).Grow(1).Basis(0).MinHeight(0).Rows(func(row ui.ListRow) {
			n := a.folderTreeView[row.Index]
			var r folder.Row
			if n.idx >= 0 && n.idx < len(a.folderRows) {
				r = a.folderRows[n.idx]
			}
			rowEl := ui.Row(row.Context).Height(previewRowHeight).Padding(0, 8).Gap(8).AlignItems(ui.Center)
			if rowEl.Hovered() {
				rowEl.Background(tk.FillQuaternary)
			}
			rowEl.Children(func() {
				all, any := a.folderTreeSelection(n.path)
				var checked *bool
				if !n.dir {
					checked = &a.folderChecked[n.idx]
				}
				treeRowHeader(row.Context, tk, n, a.folderTreeCollapsed, "file:"+n.path, checked,
					func() { a.folderSelDirty = true }, all, any,
					func(sel bool) { a.setFolderTreeSelection(n.path, sel) },
					r.Entry.Link, r.Changed && !r.Skip && r.Selected)
				if n.dir {
					ui.Text(row.Context, "—").FontSize(12).TextColor(tk.TextTertiary).Width(56)
					ui.Text(row.Context, "目录").FontSize(12).TextColor(tk.TextTertiary).Width(64)
					ui.Text(row.Context, "—").FontSize(11).TextColor(tk.TextTertiary).Width(140)
				} else {
					label, color := previewStatus(r.Selected, r.Skip, r.Changed, len(r.Warnings), tk)
					ui.Text(row.Context, label).FontSize(12).TextColor(color).Width(56).SingleLine()
					kind := "文件"
					if r.Entry.Link {
						kind = "链接"
					}
					ui.Text(row.Context, kind).FontSize(12).TextColor(tk.TextTertiary).Width(64).SingleLine()
					ui.Box(row.Context).Width(140).Children(func() {
						a.folderEntrySourceSelect(row.Context, n.idx, r, 118)
					})
				}
			})
		})
	})
}

func (a *App) folderTreeSelection(path string) (all, any bool) {
	all = true
	for i, r := range a.folderRows {
		if i >= len(a.folderChecked) || r.Output == "" {
			continue
		}
		if r.Output != path && !strings.HasPrefix(r.Output, path+"/") {
			continue
		}
		if a.folderChecked[i] {
			any = true
		} else {
			all = false
		}
	}
	if !any {
		all = false
	}
	return all, any
}

func (a *App) setFolderTreeSelection(path string, selected bool) {
	for i, r := range a.folderRows {
		if i < len(a.folderChecked) && (r.Output == path || strings.HasPrefix(r.Output, path+"/")) {
			a.folderChecked[i] = selected
		}
	}
	a.folderSelDirty = true
}
