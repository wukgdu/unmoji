package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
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
				ui.Box(row.Context).Width(float32(n.depth) * 16).Shrink(0)
				if n.dir {
					all, any := a.folderTreeSelection(n.path)
					on := all
					choice.Checkbox(row.Context.Key("dir:"+n.path), &on, "", choice.CheckboxProps{
						Size: 16, Indeterminate: any && !all,
					}).OnChange(func() { a.setFolderTreeSelection(n.path, on) })
					chevron := ui.ButtonBase(row.Context).Size(18, 18).Radius(4).Center()
					icon := lucide.ChevronRight()
					if !a.folderTreeCollapsed[n.path] {
						icon = lucide.ChevronDown()
					}
					chevron.Children(func() {
						ui.Icon(row.Context, icon).FontSize(14).TextColor(tk.TextTertiary)
					})
					if chevron.Clicked() {
						a.folderTreeCollapsed[n.path] = !a.folderTreeCollapsed[n.path]
					}
					ui.Icon(row.Context, lucide.Folder()).FontSize(16).TextColor(tk.TextSecondary)
				} else {
					choice.Checkbox(row.Context.Key("file:"+n.path), &a.folderChecked[n.idx], "", choice.CheckboxProps{Size: 16}).
						OnChange(func() { a.folderSelDirty = true })
					ui.Box(row.Context).Width(18).Shrink(0)
					icon := lucide.File()
					if r.Entry.Link {
						icon = lucide.Link()
					}
					ui.Icon(row.Context, icon).FontSize(15).TextColor(tk.TextTertiary)
				}
				name := ui.Text(row.Context, n.name).FontSize(13).SingleLine().Grow(1).MinWidth(0).Tooltip(n.path)
				if n.dir {
					name.TextColor(tk.Text).FontWeight(500)
				} else {
					name.TextColor(tk.Text)
					if r.Changed && !r.Skip && r.Selected {
						name.TextColor(tk.Primary)
					}
				}
				if n.dir {
					ui.Text(row.Context, fmt.Sprintf("%d 项", n.count)).FontSize(11).TextColor(tk.TextTertiary)
					ui.Text(row.Context, "—").FontSize(12).TextColor(tk.TextTertiary).Width(56)
					ui.Text(row.Context, "目录").FontSize(12).TextColor(tk.TextTertiary).Width(64)
					ui.Text(row.Context, "—").FontSize(11).TextColor(tk.TextTertiary).Width(140)
				} else {
					label, color := folderStatus(r, tk)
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
