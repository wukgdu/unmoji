package app

import (
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"
	"unmoji/internal/extract"
	"unmoji/internal/folder"
	"unmoji/internal/settings"
)

// View draws the window.
func (a *App) View(c *ui.Context) {
	theme.Apply(c)
	tk := theme.TokensOf(c)

	root := ui.Column(c).Fill().Background(tk.BgLayout)
	root.Children(func() {
		a.header(c)
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Padding(16, 20).Gap(12).Children(func() {
			switch {
			case a.showReport && a.report != nil:
				a.reportView(c)
			case a.mode == modeFolder:
				a.folderView(c)
			case a.ar == nil:
				a.welcome(c)
			default:
				a.fileCard(c)
				a.encodingCard(c)
				a.toolbar(c)
				if a.treeMode {
					a.treeCard(c)
				} else {
					a.tableCard(c)
				}
			}
		})
		if a.selDirty {
			a.selDirty = false
			a.rebuild()
		}
		if a.folderSelDirty {
			a.folderSelDirty = false
			a.rebuildFolder()
		}
		a.footer(c)
	})
	a.acceptDroppedFiles(c, root, false)
	a.modals(c)
	if a.conflictCh != nil && !a.showConflict {
		a.answerConflict(extract.DecisionCancel, false)
	}
}

func (a *App) header(c *ui.Context) {
	tk := theme.TokensOf(c)
	ui.Row(c).Height(54).Padding(0, 20).Gap(10).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tk.Border).Children(func() {
		if a.icon != nil {
			ui.Image(c, a.icon).Size(26, 26).Radius(7).Clip().Shrink(0)
		} else {
			ui.Icon(c, lucide.FileArchive()).FontSize(20).TextColor(tk.Primary).Shrink(0)
		}
		ui.Text(c, "解乱").FontSize(18).FontWeight(600).TextColor(tk.Text)
		ui.Text(c, "Unmoji").FontSize(13).TextColor(tk.TextTertiary)
		mode := []string{string(a.mode)}
		toggle := choice.ToggleGroup(c, &mode, choice.ToggleGroupProps{
			Items: []choice.ToggleItem{
				{Value: string(modeArchive), Label: "压缩包"},
				{Value: string(modeFolder), Label: "文件夹"},
			},
			Variant: choice.ToggleSegmented,
			Size:    theme.Small,
		})
		// The component aligns itself to the start; the header centers its
		// title, icon and buttons.
		toggle.AlignSelf(ui.Center)
		if len(mode) > 0 && mode[0] != string(a.mode) {
			a.SetMode(mode[0])
		}
		ui.Box(c).Grow(1)
		ui.Text(c, "把乱码文件名恢复成它本来的样子").FontSize(12).TextColor(tk.TextTertiary)
		action.Button(c, "设置", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			OnClick(a.OpenSettings)
		action.Button(c, "关于", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			OnClick(a.OpenAbout)
	})
}

func (a *App) welcome(c *ui.Context) {
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Center().Gap(14).Children(func() {
		ui.Column(c).Width(720).MaxWidthPercent(100).Gap(14).Children(func() {
			a.dropZone(c, 150)
			if a.loading {
				ui.Row(c).Gap(8).Center().Children(func() {
					feedback.Spin(c, feedback.SpinProps{Size: theme.Small}, nil)
					display.Text(c, "正在读取压缩包目录…", display.TextProps{Type: display.TextSecondary})
				})
			}
			if a.loadErr != "" {
				feedback.Alert(c, "无法打开", feedback.AlertProps{
					Type: feedback.Error, Description: a.loadErr, Selectable: true,
				})
			}
			display.Empty(c, display.EmptyProps{
				Icon:        lucide.Inbox(),
				Title:       "把压缩包拖进来，开始修复",
				Description: "支持 ZIP、TAR、TAR.GZ/TGZ、GZ、RAR、7Z；TAR.XZ、TAR.ZST 正在加入。",
			})
		})
	})
}

func (a *App) dropZone(c *ui.Context, height float32) {
	zone := field.Upload(c, field.UploadProps{
		Dragger:     true,
		Title:       "拖入压缩包，或点击选择文件",
		Description: "ZIP · TAR · TAR.GZ · TGZ · GZ · RAR · 7Z（更多格式正在加入）",
		// The picker offers standard MIME types, extensions and an "all
		// files" fallback, which some GTK/portal choosers need (Kylin V10).
		// Drag and drop still accepts any file.
		Picker: func(opts field.PickOptions) ([]field.File, error) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:    a.win,
				Title:     "选择压缩包",
				Filters:   archiveFilters(),
				Multiple:  opts.Multiple,
				Directory: opts.Directory,
			})
			if err != nil || len(paths) == 0 {
				return nil, err
			}
			files := make([]field.File, len(paths))
			for i, p := range paths {
				var size int64
				if info, err := os.Stat(p); err == nil {
					size = info.Size()
				}
				files[i] = field.File{
					Name: filepath.Base(p),
					Path: p,
					Size: size,
					Type: mime.TypeByExtension(filepath.Ext(p)),
				}
			}
			return files, nil
		},
		OnFiles: func(files []field.File) {
			paths := make([]string, len(files))
			for i, f := range files {
				paths[i] = f.Path
			}
			a.OpenDropped(paths)
		},
	}, nil)
	a.acceptDroppedFiles(c, zone, true)
	zone.Height(height).FillWidth()
}

// acceptDroppedFiles takes files dropped from any file manager. MyGo's
// DroppedFiles path accepts copy only, but Peony on Kylin V10 advertises
// move alone, so it used to show a no-drop cursor over Unmoji. The root
// view calls this without highlight, so a drop anywhere in the window
// works; the zone highlights while files are over it.
func (a *App) acceptDroppedFiles(c *ui.Context, e ui.Element, highlight bool) {
	opts := transfer.DropOptions{
		Formats:    []transfer.Format{transfer.FileList, transfer.URIList},
		Operations: transfer.Copy | transfer.Move,
	}
	if highlight {
		if _, over := ui.DataDragOver(e, opts); over {
			tk := theme.TokensOf(c)
			e.Border(2, tk.TextTertiary).BorderStyle(ui.BorderDashed).Background(tk.FillTertiary)
		}
	}
	drop, ok := ui.DropData(e, opts)
	if !ok {
		return
	}
	paths, err := drop.Data.Files()
	if err != nil {
		return
	}
	a.OpenDropped(paths)
}

// OpenDropped opens the first dropped archive, or scans a dropped folder in
// folder mode.
func (a *App) OpenDropped(paths []string) {
	for _, p := range paths {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			if runtime.GOOS != "linux" {
				a.showFolderUnsupported = true
				return
			}
			if a.mode == modeFolder {
				a.ScanFolder(p, false)
				return
			}
		}
	}
	if a.mode == modeFolder {
		if runtime.GOOS != "linux" {
			a.showFolderUnsupported = true
			return
		}
		if len(paths) > 0 {
			a.folderErr = "请拖入文件夹，或切换到压缩包模式。"
		}
		return
	}
	for _, p := range paths {
		if p != "" && archive.IsArchiveExt(p) {
			a.Open(p)
			return
		}
	}
	if len(paths) > 0 && paths[0] != "" {
		a.Open(paths[0])
	}
}

func (a *App) folderView(c *ui.Context) {
	if runtime.GOOS != "linux" {
		a.folderWelcome(c, "文件夹模式目前仅支持 Linux。")
		return
	}
	if a.folderRoot == "" {
		a.folderWelcome(c, "")
		return
	}
	a.folderCard(c)
	if a.folderLoading || a.folderErr != "" {
		return
	}
	if len(a.folderEntries) == 0 {
		display.Empty(c, display.EmptyProps{
			Icon:        lucide.FolderOpen(),
			Title:       "这个文件夹是空的",
			Description: "选择另一个文件夹，或把要修复的文件夹拖进来。",
		})
		return
	}
	a.folderEncodingCard(c)
	a.folderToolbar(c)
	if a.folderTreeMode {
		a.folderTreeCard(c)
	} else {
		a.folderTable(c)
	}
}

func (a *App) folderWelcome(c *ui.Context, note string) {
	tk := theme.TokensOf(c)
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Center().Gap(14).Children(func() {
		ui.Column(c).Width(720).MaxWidthPercent(100).Gap(14).Children(func() {
			layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Padding(28, 22).Gap(12).
				AlignItems(ui.Center).Children(func() {
				ui.Icon(c, lucide.FolderOpen()).FontSize(38).TextColor(tk.Primary)
				ui.Text(c, "修复文件夹里的乱码文件名").FontSize(20).FontWeight(600).TextColor(tk.Text)
				display.Text(c, "直接读取磁盘上的文件名，按源编码重新解释后原地重命名。文件内容、位置和时间都不会改变。", display.TextProps{
					Type: display.TextSecondary,
				})
				choice.Checkbox(c, &a.folderRecursive, "包含子目录", choice.CheckboxProps{}).
					OnChange(func() { a.setFolderRecursive(a.folderRecursive) })
				action.Button(c, "选择文件夹", action.ButtonProps{Variant: action.Primary, Size: theme.Large}).
					OnClick(a.PickFolder)
				ui.Text(c, "也可以把文件夹拖进窗口。").FontSize(11).TextColor(tk.TextTertiary)
			})
			if a.folderLoading {
				ui.Row(c).Gap(8).Center().Children(func() {
					feedback.Spin(c, feedback.SpinProps{Size: theme.Small}, nil)
					display.Text(c, "正在扫描文件夹…", display.TextProps{Type: display.TextSecondary})
				})
			}
			if note != "" {
				feedback.Alert(c, "文件夹模式", feedback.AlertProps{
					Type: feedback.Warning, Description: note,
				})
			}
			if a.folderErr != "" {
				feedback.Alert(c, "无法扫描文件夹", feedback.AlertProps{
					Type: feedback.Error, Description: a.folderErr, Selectable: true,
				})
			}
		})
	})
}

func (a *App) folderCard(c *ui.Context) {
	tk := theme.TokensOf(c)
	layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Padding(12, 14).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucide.FolderOpen()).FontSize(18).TextColor(tk.Primary).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, filepath.Base(a.folderRoot)).FontSize(14).FontWeight(600).SingleLine()
				ui.Text(c, a.folderRoot).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
			})
			if a.folderLoading {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					feedback.Spin(c, feedback.SpinProps{Size: theme.Small}, nil)
					ui.Text(c, "扫描中…").FontSize(12).TextColor(tk.TextTertiary)
				})
			} else {
				display.Tag(c, fmt.Sprintf("%d 个项目", len(a.folderEntries)), display.TagProps{
					Variant: display.TagBorderless, Color: display.TagGray, Size: theme.Small,
				})
			}
			choice.Checkbox(c, &a.folderRecursive, "包含子目录", choice.CheckboxProps{}).
				OnChange(func() { a.setFolderRecursive(a.folderRecursive) })
			action.Button(c, "重新扫描", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
				OnClick(func() { a.ScanFolder(a.folderRoot, true) })
			action.Button(c, "更换文件夹", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
				OnClick(a.PickFolder)
		})
		if a.folderErr != "" {
			ui.Box(c).Margin(8, 0, 0, 0).Children(func() {
				feedback.Alert(c, "提示", feedback.AlertProps{Type: feedback.Error, Description: a.folderErr})
			})
		}
	})
}

func (a *App) folderEncodingCard(c *ui.Context) {
	tk := theme.TokensOf(c)
	layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Padding(12, 14).Gap(10).Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					display.Text(c, "源编码", display.TextProps{FontSize: 12, Type: display.TextSecondary})
					action.Button(c, "候选编码", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
						OnClick(func() {
							a.OpenCandidates(&a.folderDetection, func(id encoding.ID) { a.setFolderSourceChoice(string(id)) })
						})
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					selectMenuLabeled(c, &a.folderSourceChoice, sourceOptions(a.folderDetection), 280, "", func(v string) {
						a.setFolderSourceChoice(v)
					})
					detectionTag(c, a.folderDetection, a.folderSourceChoice == string(encoding.Auto))
				})
				if a.folderDetection.Reason != "" && !a.folderDetection.ASCIIOnly {
					ui.Text(c, a.folderDetection.Reason).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
				}
			})
			ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
				display.Text(c, "已有同名文件时", display.TextProps{FontSize: 12, Type: display.TextSecondary})
				selectMenuLabeled(c, &a.folderConflict, folderConflictOptions(), 280, "", func(v string) {
					a.folderConflict = v
					a.rebuildFolder()
				})
				ui.Text(c, "只修改文件名；文件内容、所在位置和时间保持不变。").
					FontSize(11).TextColor(tk.TextTertiary).SingleLine()
			})
		})
		if !a.folderDetection.ASCIIOnly && a.folderDetection.Confidence < 0.6 {
			feedback.Alert(c, "自动检测不确定", feedback.AlertProps{
				Type:        feedback.Warning,
				Description: "候选编码的得分很接近。请点“候选编码”，看哪个样例最像正常文件名。",
			})
		}
	})
}

func (a *App) folderToolbar(c *ui.Context) {
	a.folderViewRows = a.filteredFolderRows()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Width(260).AlignItems(ui.Stretch).Children(func() {
			field.SearchBar(c, &a.folderQuery, field.SearchBarProps{
				Placeholder: "搜索路径…", Size: theme.Middle,
			})
		})
		for i, label := range []string{"全部", "有变化", "有警告", "已选", "未选", "跳过"} {
			variant := action.Text
			if a.folderFilter == i {
				variant = action.Primary
			}
			if action.Button(c, label, action.ButtonProps{Variant: variant, Size: theme.Small}).Clicked() {
				a.folderFilter = i
			}
		}
		for _, mode := range []struct {
			label string
			tree  bool
		}{{"平铺", false}, {"树形", true}} {
			variant := action.Text
			if a.folderTreeMode == mode.tree {
				variant = action.Primary
			}
			if action.Button(c, mode.label, action.ButtonProps{Variant: variant, Size: theme.Small}).Clicked() {
				a.folderTreeMode = mode.tree
			}
		}
		ui.Box(c).Grow(1)
		action.Button(c, "全选", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			OnClick(func() { a.folderSetAll(true) })
		action.Button(c, "全不选", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			OnClick(func() { a.folderSetAll(false) })
		action.Button(c, "只选需修复", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			OnClick(a.folderSelectNeedsRepair)
	})
}

func (a *App) folderTable(c *ui.Context) {
	tk := theme.TokensOf(c)
	layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Grow(1).Basis(0).MinHeight(0).
		Clip().Children(func() {
		cols := []ui.TableColumn{
			{Title: "", ID: "check", Width: 36, Fixed: true},
			{Title: "状态", ID: "status", Width: 56, Fixed: true},
			{Title: "当前路径（按字节直读）", ID: "current"},
			{Title: "修复后路径", ID: "fixed"},
			{Title: "类型", ID: "kind", Width: 64, Fixed: true},
			{Title: "源编码", ID: "enc", Width: 140},
		}
		ui.Table(c, &a.folderList, cols, len(a.folderViewRows), func(row, col int) {
			idx := a.folderViewRows[row]
			r := a.folderRows[idx]
			switch col {
			case 0:
				choice.Checkbox(c.Key(idx), &a.folderChecked[idx], "", choice.CheckboxProps{Size: 16}).
					OnChange(func() { a.folderSelDirty = true })
			case 1:
				label, color := folderStatus(r, tk)
				ui.Text(c, label).FontSize(12).TextColor(color).SingleLine()
			case 2:
				name := strings.ToValidUTF8(r.Entry.Rel, "\uFFFD")
				ui.Text(c, name).FontSize(12).TextColor(tk.TextTertiary).SingleLine().
					Tooltip(name)
			case 3:
				name := r.Output
				if name == "" {
					name = "—"
				}
				if r.Skip {
					name += "（将跳过）"
				}
				if len(r.Warnings) > 0 {
					name = "⚠ " + name
				}
				t := ui.Text(c, name).FontSize(12).SingleLine()
				if r.Changed && !r.Skip && r.Selected {
					t.TextColor(tk.Primary)
				}
				if len(r.Warnings) > 0 {
					t.Tooltip(strings.Join(r.Warnings, "\n"))
				}
			case 4:
				kind := "文件"
				if r.Entry.IsDir {
					kind = "目录"
				} else if r.Entry.Link {
					kind = "链接"
				}
				ui.Text(c, kind).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
			case 5:
				a.folderEntrySourceSelect(c, idx, r, 118)
			}
		}).Grow(1).Basis(0).MinHeight(0)
	})
}

func folderStatus(r folder.Row, tk *theme.Tokens) (string, ui.Color) {
	switch {
	case !r.Selected:
		return "未选", tk.TextTertiary
	case r.Skip:
		return "跳过", tk.TextTertiary
	case len(r.Warnings) > 0:
		return "警告", tk.Warning
	case r.Changed:
		return "修复", tk.Primary
	default:
		return "正常", tk.TextTertiary
	}
}

func (a *App) folderEntrySourceSelect(c *ui.Context, idx int, r folder.Row, width float32) {
	current := a.folderEntrySelectValue(idx, r)
	label := "全局"
	if r.Override != "" && r.Override != encoding.Global && r.Override != encoding.Auto {
		label = shortEncoding(r.Override)
	}
	tip := "此文件使用全局源编码：" + encoding.Label(a.folderSourceEnc)
	if label != "全局" {
		tip = "此文件单独使用 " + encoding.Label(r.Override)
	}
	c.Key(fmt.Sprintf("folder-enc-%d", idx))
	selectMenuLabeled(c, current, entryEncodingOptions(), width, label, func(v string) {
		a.setFolderEntryEncoding(idx, encoding.ID(v))
	}).Tooltip(tip)
}

func folderConflictOptions() []field.SelectOption {
	return []field.SelectOption{
		{Value: "rename", Label: "保留两者，此文件重命名"},
		{Value: "skip", Label: "跳过此文件"},
	}
}

func (a *App) folderFooter(c *ui.Context) {
	tk := theme.TokensOf(c)
	ui.Row(c).Height(62).Padding(0, 20).Gap(12).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(tk.Border).Background(tk.BgContainer).Children(func() {
		if a.folderApplying {
			ui.Row(c).Grow(1).Gap(8).AlignItems(ui.Center).Children(func() {
				feedback.Spin(c, feedback.SpinProps{Size: theme.Small}, nil)
				ui.Text(c, "正在重命名…").FontSize(12).TextColor(tk.TextSecondary)
			})
			return
		}
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, "直接重命名磁盘上的文件 · 不修改文件内容").FontSize(12).TextColor(tk.TextSecondary)
			ui.Text(c, fmt.Sprintf("已选 %d/%d · 修复 %d · 未选 %d · 跳过 %d · 警告 %d",
				a.folderStats.Selected, len(a.folderRows), a.folderStats.Changed,
				a.folderStats.Unselected, a.folderStats.Skipped, a.folderStats.Warnings)).
				FontSize(11).TextColor(tk.TextTertiary).SingleLine()
		})
		if a.folderRoot == "" {
			return
		}
		if len(a.folderUndo) > 0 {
			action.Button(c, "撤销上次重命名", action.ButtonProps{Variant: action.Text, Size: theme.Middle}).
				OnClick(a.undoFolderRename)
		}
		action.Button(c, "开始重命名", action.ButtonProps{Variant: action.Primary, Size: theme.Large}).
			Disabled(a.folderLoading || a.folderStats.Selected == 0 || a.folderStats.Changed == 0).
			OnClick(a.beginFolderRename)
	})
}

func (a *App) fileCard(c *ui.Context) {
	tk := theme.TokensOf(c)
	layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Padding(12, 14).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucide.FileArchive()).FontSize(18).TextColor(tk.Primary).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, filepath.Base(a.archivePath)).FontSize(14).FontWeight(600).SingleLine()
				ui.Text(c, a.archivePath).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
			})
			selectMenuLabeled(c, &a.formatChoice, formatOptions(), 128, "", func(v string) {
				a.setFormat(v)
			})
			if a.formatLoading {
				feedback.Spin(c, feedback.SpinProps{Size: theme.Small}, nil)
			}
			display.Tag(c, fmt.Sprintf("%d 个条目", len(a.entries)), display.TagProps{
				Variant: display.TagBorderless, Color: display.TagGray, Size: theme.Small,
			})
			if a.hasEncrypted() {
				display.Tag(c, "加密", display.TagProps{
					Variant: display.TagBorderless, Color: display.TagWarning, Size: theme.Small,
				})
			}
			action.Button(c, "更换压缩包", action.ButtonProps{Variant: action.Text, Size: theme.Small}).OnClick(a.PickArchive)
		})
		if a.loadErr != "" {
			ui.Box(c).Margin(8, 0, 0, 0).Children(func() {
				feedback.Alert(c, "提示", feedback.AlertProps{Type: feedback.Error, Description: a.loadErr})
			})
		}
	})
}

func (a *App) encodingCard(c *ui.Context) {
	tk := theme.TokensOf(c)
	layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Padding(12, 14).Gap(10).Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					display.Text(c, "源编码", display.TextProps{FontSize: 12, Type: display.TextSecondary})
					action.Button(c, "候选编码", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
						OnClick(func() {
							a.OpenCandidates(&a.detection, func(id encoding.ID) { a.setSourceChoice(string(id)) })
						})
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					selectMenuLabeled(c, &a.sourceChoice, sourceOptions(a.detection), 280, "", func(v string) {
						a.setSourceChoice(v)
					})
					detectionTag(c, a.detection, a.sourceChoice == string(encoding.Auto))
				})
				if a.detection.Reason != "" && !a.detection.ASCIIOnly {
					ui.Text(c, a.detection.Reason).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
				}
			})
			ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					display.Text(c, "目的编码", display.TextProps{FontSize: 12, Type: display.TextSecondary})
					if a.destEnc != string(encoding.UTF8) {
						display.Tag(c, "兼容旧工具", display.TagProps{
							Variant: display.TagBorderless, Color: display.TagWarning, Size: theme.Small,
						})
					}
				})
				selectMenuLabeled(c, &a.destEnc, destOptions(), 280, "", func(v string) {
					a.setDestination(v)
				})
				ui.Text(c, "现代系统以 Unicode 保存文件名；非 UTF-8 主要用于兼容旧工具。").
					FontSize(11).TextColor(tk.TextTertiary).SingleLine()
			})
		})
		if !a.detection.ASCIIOnly && a.detection.Confidence < 0.6 {
			feedback.Alert(c, "自动检测不确定", feedback.AlertProps{
				Type:        feedback.Warning,
				Description: "候选编码的得分很接近。请点“候选编码”，看哪个样例最像正常文件名。",
			})
		}
	})
}

func detectionTag(c *ui.Context, det encoding.Result, auto bool) {
	if !auto {
		display.Tag(c, "手动选择", display.TagProps{
			Variant: display.TagBorderless, Color: display.TagGray, Size: theme.Small,
		})
		return
	}
	if det.ASCIIOnly {
		display.Tag(c, "ASCII · 无需转换", display.TagProps{
			Variant: display.TagBorderless, Color: display.TagGray, Size: theme.Small,
		})
		return
	}
	conf := int(det.Confidence*100 + 0.5)
	color := display.TagGreen
	if det.Confidence < 0.6 {
		color = display.TagWarning
	}
	display.Tag(c, fmt.Sprintf("置信度 %d%%", conf), display.TagProps{
		Variant: display.TagBorderless, Color: color, Size: theme.Small,
	})
}

func conflictOptions() []field.SelectOption {
	return []field.SelectOption{
		{Value: "rename", Label: "重命名保留两者"},
		{Value: "overwrite", Label: "覆盖已有文件"},
		{Value: "skip", Label: "跳过已有文件"},
		{Value: "ask", Label: "有冲突时询问"},
	}
}

func conflictHint(s string) string {
	switch s {
	case "overwrite":
		return "同名文件会被覆盖"
	case "skip":
		return "同名文件会被跳过"
	case "ask":
		return "有同名文件时再询问"
	default:
		return "同名文件自动改为“名称 (1)”"
	}
}

func formatOptions() []field.SelectOption {
	return []field.SelectOption{
		{Value: string(archive.Unknown), Label: "自动识别"},
		{Value: string(archive.ZIP), Label: "ZIP"},
		{Value: string(archive.TAR), Label: "TAR"},
		{Value: string(archive.TARGZ), Label: "TAR.GZ / TGZ"},
		{Value: string(archive.GZ), Label: "GZ（单文件）"},
		{Value: string(archive.RAR), Label: "RAR"},
		{Value: string(archive.SevenZ), Label: "7Z"},
	}
}

func sourceOptions(det encoding.Result) []field.SelectOption {
	detected := ""
	if det.Best != "" {
		if det.ASCIIOnly {
			detected = "ASCII"
		} else {
			detected = encoding.Label(det.Best)
		}
	}
	var opts []field.SelectOption
	for _, c := range encoding.Codecs() {
		if c.ID == encoding.Raw {
			continue
		}
		label := c.Label
		switch {
		case c.ID == encoding.Auto:
			if detected != "" {
				label = "自动检测 · " + detected
			}
		case c.Group != "":
			label = c.Group + " · " + c.Label
		}
		opts = append(opts, field.SelectOption{Value: string(c.ID), Label: label})
	}
	return opts
}

func destOptions() []field.SelectOption {
	var opts []field.SelectOption
	for _, c := range encoding.Codecs() {
		if c.ID == encoding.Auto {
			continue
		}
		label := c.Label
		if c.Group != "" && c.ID != encoding.Raw {
			label = c.Group + " · " + c.Label
		}
		opts = append(opts, field.SelectOption{Value: string(c.ID), Label: label})
	}
	return opts
}

func (a *App) toolbar(c *ui.Context) {
	a.viewRows = a.filteredRows()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Width(260).AlignItems(ui.Stretch).Children(func() {
			field.SearchBar(c, &a.query, field.SearchBarProps{
				Placeholder: "搜索文件名…", Size: theme.Middle,
			})
		})
		for i, label := range []string{"全部", "有变化", "有警告", "已选", "未选", "跳过"} {
			variant := action.Text
			if a.filter == i {
				variant = action.Primary
			}
			if action.Button(c, label, action.ButtonProps{Variant: variant, Size: theme.Small}).Clicked() {
				a.filter = i
			}
		}
		for _, mode := range []struct {
			label string
			tree  bool
		}{{"平铺", false}, {"树形", true}} {
			variant := action.Text
			if a.treeMode == mode.tree {
				variant = action.Primary
			}
			if action.Button(c, mode.label, action.ButtonProps{Variant: variant, Size: theme.Small}).Clicked() {
				a.treeMode = mode.tree
			}
		}
		ui.Box(c).Grow(1)
		action.Button(c, "全选", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			OnClick(func() { a.setAll(true) })
		action.Button(c, "全不选", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			OnClick(func() { a.setAll(false) })
	})
}

func (a *App) tableCard(c *ui.Context) {
	tk := theme.TokensOf(c)
	layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Grow(1).Basis(0).MinHeight(0).
		Clip().Children(func() {
		cols := []ui.TableColumn{
			{Title: "", ID: "check", Width: 36, Fixed: true},
			{Title: "状态", ID: "status", Width: 56, Fixed: true},
			{Title: "冲突", ID: "target", Width: 56, Fixed: true},
			{Title: "原始名（按字节直读）", ID: "raw"},
			{Title: "解压后文件名", ID: "fixed"},
			{Title: "大小", ID: "size", Width: 88},
			{Title: "修改时间", ID: "time", Width: 142},
			{Title: "源编码", ID: "enc", Width: 140},
		}
		ui.Table(c, &a.table, cols, len(a.viewRows), func(row, col int) {
			idx := a.viewRows[row]
			r := a.rows[idx]
			switch col {
			case 0:
				choice.Checkbox(c.Key(idx), &a.checked[idx], "", choice.CheckboxProps{Size: 16}).
					OnChange(func() { a.selDirty = true })
			case 1:
				label, color := rowStatus(r, tk)
				ui.Text(c, label).FontSize(12).TextColor(color).SingleLine()
			case 2:
				if a.destChecked == a.destPath && a.destExists[idx] && !r.Skip {
					ui.Text(c, "已存在").FontSize(12).TextColor(tk.Warning).SingleLine().
						Tooltip("目标目录中已有同名文件")
				} else {
					ui.Text(c, "—").FontSize(12).TextColor(tk.TextTertiary).SingleLine()
				}
			case 3:
				name := r.Naive
				if name == "" {
					name = "—"
				}
				ui.Text(c, name).FontSize(12).TextColor(tk.TextTertiary).SingleLine().
					Tooltip(name)
			case 4:
				name := r.Output
				if r.Entry.IsDir {
					name += "/"
				}
				if name == "" {
					name = "（将跳过）"
				}
				if len(r.Warnings) > 0 {
					name = "⚠ " + name
				}
				t := ui.Text(c, name).FontSize(12).SingleLine()
				if r.Changed {
					t.TextColor(tk.Primary)
				}
				if len(r.Warnings) > 0 {
					t.Tooltip(strings.Join(r.Warnings, "\n"))
				}
			case 5:
				ui.Text(c, sizeLabel(r)).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
			case 6:
				ts := "—"
				if !r.Entry.ModTime.IsZero() {
					ts = r.Entry.ModTime.Format("2006-01-02 15:04")
				}
				ui.Text(c, ts).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
			case 7:
				if r.Entry.IsDir {
					ui.Text(c, "—").FontSize(11).TextColor(tk.TextTertiary).SingleLine()
				} else {
					a.entrySourceSelect(c, idx, r, 118)
				}
			}
		}).Grow(1).Basis(0).MinHeight(0)
	})
}

func rowStatus(r extract.Row, tk *theme.Tokens) (string, ui.Color) {
	switch {
	case !r.Selected:
		return "未选", tk.TextTertiary
	case r.Skip:
		return "跳过", tk.TextTertiary
	case len(r.Warnings) > 0:
		return "警告", tk.Warning
	case r.Changed:
		return "修复", tk.Primary
	default:
		return "正常", tk.TextTertiary
	}
}

func (a *App) entrySourceSelect(c *ui.Context, idx int, r extract.Row, width float32) {
	current := a.entrySelectValue(idx, r)
	label := entryEncodingLabel(r)
	tip := "此文件使用全局源编码：" + encoding.Label(a.sourceEnc)
	switch {
	case r.Override == encoding.Global:
		// The trigger says 全局, and the tooltip names the actual global encoding.
	case r.Override != "" && r.Override != encoding.Auto:
		tip = "此文件单独使用 " + encoding.Label(r.Override)
	case r.Entry.NameUTF8 || r.Entry.UnicodeName != "":
		tip = "此文件已是 UTF-8"
	}
	c.Key(fmt.Sprintf("entry-enc-%d", idx))
	selectMenuLabeled(c, current, entryEncodingOptions(), width, label, func(v string) {
		a.setEntryEncoding(idx, encoding.ID(v))
	}).Tooltip(tip)
}

// entrySelectValue keeps the per-row dropdown's value across builds. A local
// value would lose the choice when the next build replaces it, as MyGo
// updates bound values after construction.
func (a *App) entrySelectValue(idx int, r extract.Row) *string {
	if p := a.entrySelect[idx]; p != nil {
		return p
	}
	v := entryEncodingValue(r)
	p := &v
	a.entrySelect[idx] = p
	return p
}

// entryEncodingLabel is what the per-row select shows: 全局 when the entry
// follows the global choice, UTF-8 for an untouched Unicode name, otherwise
// the concrete override.
func entryEncodingLabel(r extract.Row) string {
	if r.Override == encoding.Global {
		return "全局"
	}
	if r.Override != "" && r.Override != encoding.Auto {
		return shortEncoding(r.Override)
	}
	if r.Entry.NameUTF8 || r.Entry.UnicodeName != "" {
		return "UTF-8"
	}
	return "全局"
}

func entryEncodingValue(r extract.Row) string {
	if r.Override == encoding.Global {
		return ""
	}
	if r.Override != "" && r.Override != encoding.Auto {
		return string(r.Override)
	}
	if r.Entry.NameUTF8 || r.Entry.UnicodeName != "" {
		return string(encoding.UTF8)
	}
	return ""
}

func entryEncodingOptions() []field.SelectOption {
	opts := []field.SelectOption{{Value: "", Label: "全局"}}
	for _, c := range encoding.Codecs() {
		if c.ID == encoding.Auto || c.ID == encoding.Raw {
			continue
		}
		opts = append(opts, field.SelectOption{Value: string(c.ID), Label: shortEncoding(c.ID)})
	}
	return opts
}

func shortEncoding(id encoding.ID) string {
	switch id {
	case encoding.UTF8:
		return "UTF-8"
	case encoding.GB18030:
		return "GB18030"
	case encoding.GBK:
		return "GBK"
	case encoding.GB2312:
		return "GB2312"
	case encoding.Big5:
		return "Big5"
	case encoding.CP950:
		return "CP950"
	case encoding.ShiftJIS:
		return "SJIS"
	case encoding.EUCJP:
		return "EUC-JP"
	case encoding.ISO2022JP:
		return "ISO-2022-JP"
	case encoding.EUCKR:
		return "EUC-KR"
	case encoding.CP949:
		return "CP949"
	case encoding.CP437:
		return "CP437"
	case encoding.CP850:
		return "CP850"
	case encoding.CP1252:
		return "CP1252"
	case encoding.CP1250:
		return "CP1250"
	case encoding.CP1251:
		return "CP1251"
	case encoding.CP866:
		return "CP866"
	case encoding.ISO88591:
		return "Latin-1"
	case encoding.KOI8R:
		return "KOI8-R"
	case encoding.MacRoman:
		return "MacRoman"
	default:
		return encoding.Label(id)
	}
}

func sizeLabel(r extract.Row) string {
	if r.Entry.IsDir {
		return "—"
	}
	return humanBytes(r.Entry.Size)
}

func (a *App) footer(c *ui.Context) {
	if a.mode == modeFolder {
		a.folderFooter(c)
		return
	}
	tk := theme.TokensOf(c)
	ui.Row(c).Height(62).Padding(0, 20).Gap(12).AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(tk.Border).Background(tk.BgContainer).Children(func() {
		if a.extracting {
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				feedback.Progress(c, percent(a.progress), feedback.ProgressProps{
					ShowInfo: true, Status: feedback.ProgressActive, Label: a.progress.Current,
				}).FillWidth()
				ui.Text(c, fmt.Sprintf("%d/%d 个文件 · %s / %s",
					a.progress.FilesDone, a.progress.FilesTotal,
					humanBytes(a.progress.Done), humanBytes(a.progress.Total))).
					FontSize(11).TextColor(tk.TextTertiary).SingleLine()
			})
			action.Button(c, "取消", action.ButtonProps{Variant: action.Default, Size: theme.Middle}).
				OnClick(a.cancelExtract)
			return
		}
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, "解压位置每次询问 · 源编码列可单独指定").FontSize(12).TextColor(tk.TextSecondary)
			ui.Text(c, fmt.Sprintf("已选 %d/%d · %s · 修复 %d · 未选 %d · 跳过 %d · 警告 %d",
				a.stats.Selected, len(a.rows), humanBytes(a.stats.Bytes), a.stats.Changed,
				a.stats.Unselected, a.stats.Skipped, a.stats.Warnings)).
				FontSize(11).TextColor(tk.TextTertiary).SingleLine()
		})
		action.Button(c, "开始解压", action.ButtonProps{Variant: action.Primary, Size: theme.Large}).
			Disabled(a.showReport || a.ar == nil || a.stats.Selected == 0 || a.formatMismatch()).OnClick(a.beginExtract)
	})
}

func (a *App) modals(c *ui.Context) {
	if a.showAbout {
		version := mygo.App.Version()
		if version == "" {
			version = "开发版"
		}
		feedback.Modal(c, &a.showAbout, feedback.ModalProps{
			Title: "关于", NoFooter: true, Width: 560,
		}, func() {
			tk := theme.TokensOf(c)
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				if a.icon != nil {
					ui.Image(c, a.icon).Size(56, 56).Radius(14).Clip().Shrink(0)
				}
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, "解乱 Unmoji").FontSize(20).FontWeight(600).TextColor(tk.Text)
					ui.Text(c, "把乱码文件名恢复成它本来的样子").FontSize(12).TextColor(tk.TextTertiary)
				})
			})
			ui.Box(c).Height(12)
			display.Text(c, "解乱是一个修复压缩包乱码文件名的桌面工具：自动识别源编码，预览原始名与修复名，再安全解压并保留文件属性。", display.TextProps{
				Type: display.TextSecondary,
			})
			ui.Box(c).Height(12)
			ui.Row(c).Gap(8).Children(func() {
				display.Text(c, "版本", display.TextProps{Type: display.TextSecondary})
				ui.Text(c, version).FontSize(13).TextColor(tk.Text)
			})
			ui.Row(c).Gap(8).Children(func() {
				display.Text(c, "维护者", display.TextProps{Type: display.TextSecondary})
				ui.Link(c, "github.com/wukgdu", "https://github.com/wukgdu")
			})
			ui.Row(c).Gap(8).Children(func() {
				display.Text(c, "构建", display.TextProps{Type: display.TextSecondary})
				ui.Text(c, "Go · MyGo 原生 UI · Lobe MyGo").FontSize(13).TextColor(tk.Text)
			})
			ui.Box(c).Height(12)
			ui.Row(c).Justify(ui.End).Children(func() {
				if action.Button(c, "关闭", action.ButtonProps{Variant: action.Primary}).Clicked() {
					a.showAbout = false
				}
			})
		})
	}

	if a.showSettings {
		ok := feedback.Modal(c, &a.showSettings, feedback.ModalProps{
			Title: "设置", OkText: "保存", CancelText: "取消", Width: 520,
		}, func() {
			display.Text(c, "渲染方式", display.TextProps{Strong: true})
			ui.Box(c).Height(6)
			choice.RadioGroup(c, choice.RadioGroupProps{Vertical: true, Gap: 8}, func() {
				choice.Radio(c, &a.settingsDraft, string(settings.RendererCPU), "CPU（推荐，稳定）", choice.RadioProps{})
				choice.Radio(c, &a.settingsDraft, string(settings.RendererGPU), "GPU（更快，可能花屏）", choice.RadioProps{})
			})
			if a.settingsDraft == string(settings.RendererGPU) {
				ui.Box(c).Height(8)
				feedback.Alert(c, "GPU 渲染警告", feedback.AlertProps{
					Type:        feedback.Warning,
					Description: "部分显卡或驱动可能出现花屏、闪烁或崩溃。保存后需要重启应用才会生效。",
				})
			}
			if a.settingsErr != "" {
				ui.Box(c).Height(8)
				feedback.Alert(c, "保存失败", feedback.AlertProps{Type: feedback.Error, Description: a.settingsErr})
			}
		})
		if ok {
			a.saveSettings()
		}
	}

	if a.showRestart {
		ok := feedback.Modal(c, &a.showRestart, feedback.ModalProps{
			Title: "需要重启", OkText: "立即重启", CancelText: "稍后", Width: 420,
		}, func() {
			display.Text(c, "渲染方式已保存，重启应用后生效。", display.TextProps{Type: display.TextSecondary})
		})
		if ok {
			a.Restart()
		}
	}

	if a.showCandidates {
		det := a.candidateDet
		if det == nil {
			det = &a.detection
		}
		apply := a.candidateApply
		if apply == nil {
			apply = func(id encoding.ID) { a.setSourceChoice(string(id)) }
		}
		feedback.Modal(c, &a.showCandidates, feedback.ModalProps{
			Title: "选择正确的编码", OkText: "关闭", CancelText: "取消", Width: 620,
		}, func() {
			ui.Text(c, "看哪个候选最像正常的文件名，点一下即可应用。").
				FontSize(12).TextColor(theme.TokensOf(c).TextTertiary).Margin(0, 0, 8, 0)
			if det.ASCIIOnly {
				display.Text(c, "文件名只包含 ASCII 字符（英文字母、数字和常见符号），不涉及多字节编码，不需要转换。", display.TextProps{
					Type: display.TextSecondary, FontSize: 12,
				})
				ui.Box(c).Height(6)
			}
			for _, cand := range det.Candidates {
				cand := cand
				row := layout.Block(c, layout.BlockProps{Clickable: true, Variant: layout.BlockBorderless}).
					Padding(8, 10).Gap(4)
				row.Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, cand.Label).FontSize(13).FontWeight(500).TextColor(theme.TokensOf(c).Text)
						ui.Box(c).Grow(1)
						display.Tag(c, fmt.Sprintf("%d%%", int(cand.Score*100+0.5)), display.TagProps{
							Variant: display.TagBorderless, Color: display.TagGray, Size: theme.Small,
						})
					})
					ui.Text(c, strings.Join(cand.Sample, "   ·   ")).
						FontSize(12).TextColor(theme.TokensOf(c).TextTertiary).SingleLine()
				})
				if row.Clicked() {
					apply(cand.ID)
					a.showCandidates = false
				}
			}
		})
	}

	if a.showFolderConfirm {
		ok := feedback.Modal(c, &a.showFolderConfirm, feedback.ModalProps{
			Title: "确认重命名", OkText: "确认重命名", CancelText: "取消", Width: 520,
		}, func() {
			tk := theme.TokensOf(c)
			ui.Text(c, fmt.Sprintf("将在 %s 中重命名 %d 个名称。", a.folderRoot, a.folderStats.Changed)).
				FontSize(13).TextColor(tk.Text)
			ui.Text(c, "只修改文件名，不移动文件，也不修改文件内容。").
				FontSize(12).TextColor(tk.TextSecondary).Margin(4, 0, 8, 0)
			if a.folderStats.Skipped > 0 {
				feedback.Alert(c, fmt.Sprintf("%d 个条目将被跳过", a.folderStats.Skipped), feedback.AlertProps{
					Type:        feedback.Warning,
					Description: "目标已存在或文件名无效。",
				})
			}
		})
		if ok {
			a.startFolderRename()
		}
	}

	if a.showFolderReport {
		rep := a.folderReport
		title := "重命名完成"
		if a.folderReportUndo {
			if len(rep.Errors) > 0 {
				title = "撤销失败"
			} else {
				title = "撤销完成"
			}
		} else if len(rep.Errors) > 0 {
			if rep.Renamed > 0 {
				title = "部分完成"
			} else {
				title = "重命名失败"
			}
		}
		feedback.Modal(c, &a.showFolderReport, feedback.ModalProps{
			Title: title, NoFooter: true, Width: 560,
		}, func() {
			tk := theme.TokensOf(c)
			verb := "重命名"
			if a.folderReportUndo {
				verb = "撤销"
			}
			ui.Text(c, fmt.Sprintf("%d 个名称已%s · 用时 %s",
				rep.Renamed, verb, rep.Elapsed.Round(time.Millisecond))).
				FontSize(13).TextColor(tk.Text)
			if len(rep.Errors) > 0 {
				ui.Text(c, fmt.Sprintf("%d 个条目失败", len(rep.Errors))).
					FontSize(12).TextColor(tk.Warning).Margin(12, 0, 4, 0)
				ui.Scroll(c).MaxHeight(160).Children(func() {
					ui.Column(c).Gap(4).Children(func() {
						for _, e := range rep.Errors {
							ui.Text(c, e.Path+" — "+e.Err.Error()).
								FontSize(12).TextColor(tk.TextSecondary).SingleLine().
								Tooltip(e.Err.Error())
						}
					})
				})
			}
			ui.Row(c).Justify(ui.End).Gap(8).Margin(12, 0, 0, 0).Children(func() {
				if len(a.folderUndo) > 0 {
					action.Button(c, "撤销本次重命名", action.ButtonProps{Variant: action.Default}).
						OnClick(a.undoFolderRename)
				}
				action.Button(c, "关闭", action.ButtonProps{Variant: action.Primary}).
					OnClick(func() { a.showFolderReport = false })
			})
		})
	}

	if a.showFolderUnsupported {
		feedback.Modal(c, &a.showFolderUnsupported, feedback.ModalProps{
			Title: "文件夹模式暂不支持", NoFooter: true, Width: 460,
		}, func() {
			display.Text(c, "文件夹功能目前只支持 Linux。Windows 和 macOS 版本会在后续加入。", display.TextProps{
				Type: display.TextSecondary,
			})
			ui.Box(c).Height(12)
			ui.Row(c).Justify(ui.End).Children(func() {
				if action.Button(c, "知道了", action.ButtonProps{Variant: action.Primary}).Clicked() {
					a.showFolderUnsupported = false
				}
			})
		})
	}

	if a.showPassword {
		ok := feedback.Modal(c, &a.showPassword, feedback.ModalProps{
			Title: "需要密码", OkText: "打开", CancelText: "取消", Width: 420,
		}, func() {
			display.Text(c, "这个压缩包已加密，请输入密码。", display.TextProps{Type: display.TextSecondary})
			ui.Box(c).Height(8)
			ui.TextInput(c, &a.password).Password().Placeholder("密码").FillWidth()
			if a.loadErr != "" {
				ui.Text(c, a.loadErr).FontSize(12).TextColor(theme.TokensOf(c).Error).Margin(6, 0, 0, 0)
			}
		})
		if ok {
			a.RetryPassword()
		}
	}

	if a.showExtract {
		ok := feedback.Modal(c, &a.showExtract, feedback.ModalProps{
			Title: "确认解压位置", OkText: "开始解压", CancelText: "取消", Width: 560,
		}, func() {
			ui.Text(c, fmt.Sprintf("将解压 %d 个条目（%s）。每次解压都会先确认位置。",
				a.stats.Selected, humanBytes(a.stats.Bytes))).
				FontSize(13).TextColor(theme.TokensOf(c).TextSecondary)
			ui.Box(c).Height(8)
			ui.TextInput(c, &a.destPath).Placeholder("解压位置").FillWidth().OnSubmit(func() {
				a.confirmRisks = false
				a.refreshDestConflicts()
			})
			ui.Row(c).Gap(8).Margin(8, 0, 0, 0).Children(func() {
				action.Button(c, "选择文件夹…", action.ButtonProps{Size: theme.Small}).
					OnClick(a.pickDest)
				ui.Text(c, "默认是压缩包所在文件夹。").
					FontSize(11).TextColor(theme.TokensOf(c).TextTertiary)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(8, 0, 0, 0).Children(func() {
				display.Text(c, "同名冲突", display.TextProps{FontSize: 12, Type: display.TextSecondary})
				selectMenu(c, &a.conflict, conflictOptions(), 190)
				ui.Text(c, conflictHint(a.conflict)).
					FontSize(11).TextColor(theme.TokensOf(c).TextTertiary)
			})
			if a.destConflicts > 0 {
				feedback.Alert(c, fmt.Sprintf("目标目录已有 %d 个同名文件", a.destConflicts), feedback.AlertProps{
					Type:        feedback.Warning,
					Description: "解压时会按上面的冲突策略处理；目录会自动合并。",
				})
				ui.Box(c).Height(6)
			}
			if a.destFreeErr == nil {
				ui.Text(c, "目标磁盘可用 "+humanBytes(int64(a.destFree))).
					FontSize(11).TextColor(theme.TokensOf(c).TextTertiary)
				if a.stats.Bytes > 0 && uint64(a.stats.Bytes) > a.destFree {
					feedback.Alert(c, "磁盘空间不足", feedback.AlertProps{
						Type:        feedback.Error,
						Description: fmt.Sprintf("需要 %s，可用 %s", humanBytes(a.stats.Bytes), humanBytes(int64(a.destFree))),
					})
				}
			}
			if a.safetyWarning != "" {
				feedback.Alert(c, "安全提示", feedback.AlertProps{
					Type: feedback.Warning, Description: a.safetyWarning,
				})
				choice.Checkbox(c, &a.confirmRisks, "我已了解风险，仍要解压", choice.CheckboxProps{})
			}
			if a.format == archive.RAR || a.format == archive.SevenZ || a.hasEncrypted() {
				ui.TextInput(c, &a.password).Password().Placeholder("密码（如果压缩包加密）").FillWidth()
				ui.Box(c).Height(6)
			}
			if a.loadErr != "" {
				feedback.Alert(c, "提示", feedback.AlertProps{Type: feedback.Warning, Description: a.loadErr})
				ui.Box(c).Height(6)
			}
			choice.Checkbox(c, &a.preserveTimes, "保留修改时间", choice.CheckboxProps{})
			choice.Checkbox(c, &a.preservePerms, "保留文件权限", choice.CheckboxProps{})
			choice.Checkbox(c, &a.skipJunk, "跳过 __MACOSX、.DS_Store 等系统文件", choice.CheckboxProps{}).
				OnChange(func() {
					a.confirmRisks = false
					a.rebuild()
				})
		})
		if ok {
			a.showExtract = false
			a.startExtract()
		}
	}

	if a.showConflict {
		tk := theme.TokensOf(c)
		feedback.Modal(c, &a.showConflict, feedback.ModalProps{
			Title: "文件已存在", NoFooter: true, Width: 560,
		}, func() {
			display.Text(c, "目标位置已有同名文件或目录：", display.TextProps{Type: display.TextSecondary})
			ui.Text(c, a.conflictPath).FontSize(12).TextColor(tk.Text).
				SingleLine().Tooltip(a.conflictPath).Margin(4, 0, 10, 0)
			choice.Checkbox(c, &a.conflictApplyAll, "应用到所有冲突文件", choice.CheckboxProps{})
			ui.Box(c).Height(10)
			ui.Row(c).Gap(8).Wrap().Children(func() {
				if action.Button(c, "覆盖", action.ButtonProps{Variant: action.Default}).Clicked() {
					a.answerConflict(extract.DecisionOverwrite, a.conflictApplyAll)
				}
				if action.Button(c, "跳过", action.ButtonProps{Variant: action.Default}).Clicked() {
					a.answerConflict(extract.DecisionSkip, a.conflictApplyAll)
				}
				if action.Button(c, "重命名保留两者", action.ButtonProps{Variant: action.Primary}).Clicked() {
					a.answerConflict(extract.DecisionRename, a.conflictApplyAll)
				}
				if action.Button(c, "取消解压", action.ButtonProps{Variant: action.Text}).Clicked() {
					a.cancelExtract()
				}
			})
		})
	}

	if a.showProgress && !a.showConflict {
		feedback.Modal(c, &a.showProgress, feedback.ModalProps{
			Title: "正在解压", NoFooter: true, Width: 560,
		}, func() {
			feedback.Progress(c, percent(a.progress), feedback.ProgressProps{
				ShowInfo: true, Status: feedback.ProgressActive, Size: theme.Middle,
			}).FillWidth()
			ui.Text(c, fmt.Sprintf("%d/%d 个文件 · %s / %s",
				a.progress.FilesDone, a.progress.FilesTotal,
				humanBytes(a.progress.Done), humanBytes(a.progress.Total))).
				FontSize(12).TextColor(theme.TokensOf(c).TextSecondary).Margin(8, 0, 0, 0)
			ui.Text(c, a.progress.Current).FontSize(11).
				TextColor(theme.TokensOf(c).TextTertiary).SingleLine().Margin(2, 0, 12, 0)
			ui.Row(c).Justify(ui.End).Children(func() {
				action.Button(c, "取消解压", action.ButtonProps{Variant: action.Default}).
					OnClick(a.cancelExtract)
			})
		})
	}
}

func (a *App) reportView(c *ui.Context) {
	tk := theme.TokensOf(c)
	rep := a.report
	status := feedback.ResultSuccess
	title := "解压完成"
	sub := fmt.Sprintf("%d 个文件 · %d 个目录 · %s · 用时 %s",
		rep.Files, rep.Dirs, humanBytes(rep.Written), rep.Elapsed.Round(1e6))
	if rep.Canceled {
		status, title = feedback.ResultWarning, "已取消"
	} else if len(rep.Errors) > 0 {
		status, title = feedback.ResultWarning, "部分完成"
	}
	ui.Column(c).Grow(1).Basis(0).Center().Children(func() {
		ui.Column(c).Width(720).MaxWidthPercent(100).Gap(6).Children(func() {
			feedback.Result(c, feedback.ResultProps{
				Status: status, Title: title, SubTitle: sub,
				Extra: func() {
					action.Button(c, "打开文件夹", action.ButtonProps{Variant: action.Primary}).
						OnClick(a.Reveal)
					action.Button(c, "复制报告", action.ButtonProps{}).OnClick(a.copyReport)
					action.Button(c, "返回", action.ButtonProps{Variant: action.Text}).
						OnClick(func() { a.showReport = false })
				},
			})
			if len(rep.Errors) > 0 {
				ui.Text(c, fmt.Sprintf("%d 个条目失败", len(rep.Errors))).
					FontSize(12).TextColor(tk.Warning).Margin(14, 0, 4, 0)
				ui.Scroll(c).MaxHeight(180).Children(func() {
					ui.Column(c).Gap(4).Children(func() {
						for _, e := range rep.Errors {
							ui.Text(c, e.Path+" — "+e.Err.Error()).
								FontSize(12).TextColor(tk.TextSecondary).SingleLine().
								Tooltip(e.Err.Error())
						}
					})
				})
			}
			if rep.Skipped > 0 || rep.Renamed > 0 {
				ui.Text(c, fmt.Sprintf("跳过 %d 个 · 重命名保留 %d 个", rep.Skipped, rep.Renamed)).
					FontSize(12).TextColor(tk.TextTertiary).Margin(10, 0, 0, 0)
			}
		})
	})
}
