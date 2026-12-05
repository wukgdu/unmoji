package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"unmoji/internal/extract"
)

// treeRow is one visible line of the directory tree.
type treeRow struct {
	path  string
	name  string
	depth int
	dir   bool
	idx   int // index into a.rows, or -1 for a directory without an entry
	count int
}

type treeNode struct {
	path     string
	name     string
	dir      bool
	idx      int
	children map[string]*treeNode
	count    int
}

// treeItem is one path to place in a directory tree.
type treeItem struct {
	path string
	dir  bool
	idx  int
}

// buildTree turns the entries in viewRows into visible directory rows.
// Collapsed directories are kept in treeCollapsed.
func (a *App) buildTree() []treeRow {
	items := make([]treeItem, 0, len(a.viewRows))
	for _, idx := range a.viewRows {
		r := a.rows[idx]
		if r.Output == "" {
			continue
		}
		items = append(items, treeItem{path: r.Output, dir: r.Entry.IsDir, idx: idx})
	}
	return buildPathTree(items, a.treeCollapsed)
}

// buildPathTree turns paths into visible directory rows, inferring
// directories that have no entry of their own.
func buildPathTree(items []treeItem, collapsed map[string]bool) []treeRow {
	root := &treeNode{dir: true, children: map[string]*treeNode{}}
	for _, item := range items {
		parts := strings.Split(item.path, "/")
		cur := root
		prefix := ""
		for i, part := range parts {
			if part == "" {
				continue
			}
			if prefix == "" {
				prefix = part
			} else {
				prefix += "/" + part
			}
			child := cur.children[part]
			if child == nil {
				child = &treeNode{path: prefix, name: part, dir: true, idx: -1, children: map[string]*treeNode{}}
				cur.children[part] = child
			}
			if i == len(parts)-1 {
				if item.dir {
					child.idx = item.idx
				} else {
					child.dir = false
					child.idx = item.idx
				}
			}
			cur = child
		}
	}
	var count func(n *treeNode) int
	count = func(n *treeNode) int {
		if !n.dir {
			n.count = 1
			return 1
		}
		total := 0
		for _, ch := range n.children {
			total += count(ch)
		}
		n.count = total
		return total
	}
	count(root)

	var out []treeRow
	var walk func(n *treeNode, depth int)
	walk = func(n *treeNode, depth int) {
		keys := make([]string, 0, len(n.children))
		for k := range n.children {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			a, b := n.children[keys[i]], n.children[keys[j]]
			if a.dir != b.dir {
				return a.dir
			}
			return strings.ToLower(a.name) < strings.ToLower(b.name)
		})
		for _, k := range keys {
			ch := n.children[k]
			out = append(out, treeRow{
				path: ch.path, name: ch.name, depth: depth,
				dir: ch.dir, idx: ch.idx, count: ch.count,
			})
			if ch.dir && !collapsed[ch.path] {
				walk(ch, depth+1)
			}
		}
	}
	walk(root, 0)
	return out
}

func (a *App) treeCard(c *ui.Context) {
	tk := theme.TokensOf(c)
	a.treeView = a.buildTree()
	a.treeList.Key = func(i int) any { return a.treeView[i].path }

	layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Grow(1).Basis(0).MinHeight(0).
		Clip().Children(func() {
		ui.Row(c).Height(28).Padding(0, 8).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tk.Border).Children(func() {
			ui.Text(c, "名称").FontSize(11).TextColor(tk.TextTertiary).Grow(1)
			ui.Text(c, "状态").FontSize(11).TextColor(tk.TextTertiary).Width(56)
			ui.Text(c, "冲突").FontSize(11).TextColor(tk.TextTertiary).Width(56)
			ui.Text(c, "大小").FontSize(11).TextColor(tk.TextTertiary).Width(88)
			ui.Text(c, "修改时间").FontSize(11).TextColor(tk.TextTertiary).Width(132)
			ui.Text(c, "源编码").FontSize(11).TextColor(tk.TextTertiary).Width(140)
		})
		ui.List(c, &a.treeList, len(a.treeView)).Grow(1).Basis(0).MinHeight(0).Rows(func(row ui.ListRow) {
			n := a.treeView[row.Index]
			var r extract.Row
			if n.idx >= 0 && n.idx < len(a.rows) {
				r = a.rows[n.idx]
			}
			rowEl := ui.Row(row.Context).Height(previewRowHeight).Padding(0, 8).Gap(8).AlignItems(ui.Center)
			if rowEl.Hovered() {
				rowEl.Background(tk.FillQuaternary)
			}
			rowEl.Children(func() {
				ui.Box(row.Context).Width(float32(n.depth) * 16).Shrink(0)
				if n.dir {
					all, any := a.treeSelection(n.path)
					on := all
					choice.Checkbox(row.Context.Key("dir:"+n.path), &on, "", choice.CheckboxProps{
						Size: 16, Indeterminate: any && !all,
					}).OnChange(func() { a.setTreeSelection(n.path, on) })
					chevron := ui.ButtonBase(row.Context).Size(18, 18).Radius(4).Center()
					icon := lucide.ChevronRight()
					if !a.treeCollapsed[n.path] {
						icon = lucide.ChevronDown()
					}
					chevron.Children(func() {
						ui.Icon(row.Context, icon).FontSize(14).TextColor(tk.TextTertiary)
					})
					if chevron.Clicked() {
						a.treeCollapsed[n.path] = !a.treeCollapsed[n.path]
					}
					ui.Icon(row.Context, lucide.Folder()).FontSize(16).TextColor(tk.TextSecondary)
				} else {
					choice.Checkbox(row.Context.Key(n.path), &a.checked[n.idx], "", choice.CheckboxProps{Size: 16}).
						OnChange(func() { a.selDirty = true })
					ui.Box(row.Context).Width(18).Shrink(0)
					ui.Icon(row.Context, lucide.File()).FontSize(15).TextColor(tk.TextTertiary)
				}
				name := ui.Text(row.Context, n.name).FontSize(13).SingleLine().Grow(1).MinWidth(0).Tooltip(n.path)
				if n.dir {
					name.TextColor(tk.Text).FontWeight(500)
				} else {
					name.TextColor(tk.Text)
					if r.Changed {
						name.TextColor(tk.Primary)
					}
				}
				if n.dir {
					ui.Text(row.Context, fmt.Sprintf("%d 项", n.count)).FontSize(11).TextColor(tk.TextTertiary)
					ui.Text(row.Context, "—").FontSize(12).TextColor(tk.TextTertiary).Width(56)
					ui.Text(row.Context, "—").FontSize(12).TextColor(tk.TextTertiary).Width(56)
					ui.Text(row.Context, "—").FontSize(12).TextColor(tk.TextTertiary).Width(88)
					ui.Text(row.Context, "—").FontSize(12).TextColor(tk.TextTertiary).Width(132)
					ui.Text(row.Context, "—").FontSize(11).TextColor(tk.TextTertiary).Width(140)
				} else {
					label, color := rowStatus(r, tk)
					ui.Text(row.Context, label).FontSize(12).TextColor(color).Width(56).SingleLine()
					if a.destChecked == a.destPath && a.destExists[n.idx] && !r.Skip {
						ui.Text(row.Context, "已存在").FontSize(12).TextColor(tk.Warning).Width(56).SingleLine()
					} else {
						ui.Text(row.Context, "—").FontSize(12).TextColor(tk.TextTertiary).Width(56)
					}
					ui.Text(row.Context, sizeLabel(r)).FontSize(12).TextColor(tk.TextTertiary).Width(88).SingleLine()
					ts := "—"
					if !r.Entry.ModTime.IsZero() {
						ts = r.Entry.ModTime.Format("2006-01-02 15:04")
					}
					ui.Text(row.Context, ts).FontSize(12).TextColor(tk.TextTertiary).Width(132).SingleLine()
					ui.Box(row.Context).Width(140).Children(func() {
						a.entrySourceSelect(row.Context, n.idx, r, 118)
					})
				}
			})
		})
	})
}

func (a *App) treeSelection(path string) (all, any bool) {
	all = true
	for i, r := range a.rows {
		if r.Entry.IsDir || r.Output == "" || i >= len(a.checked) {
			continue
		}
		if r.Output != path && !strings.HasPrefix(r.Output, path+"/") {
			continue
		}
		if a.checked[i] {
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

func (a *App) setTreeSelection(path string, selected bool) {
	for i, r := range a.rows {
		if i >= len(a.checked) {
			continue
		}
		if r.Output == path || strings.HasPrefix(r.Output, path+"/") {
			a.checked[i] = selected
		}
	}
	a.selDirty = true
}
