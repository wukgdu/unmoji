package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"unmoji/internal/encoding"
)

// previewToolbarOptions describes the search, filter and selection controls
// shared by archive and folder previews.
type previewToolbarOptions struct {
	query            *string
	queryPlaceholder string
	filter           *int
	treeMode         *bool
	setAll           func(bool)
	trailing         func(c *ui.Context)
}

func previewToolbar(c *ui.Context, opts previewToolbarOptions) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Width(260).AlignItems(ui.Stretch).Children(func() {
			field.SearchBar(c, opts.query, field.SearchBarProps{
				Placeholder: opts.queryPlaceholder, Size: theme.Middle,
			})
		})
		for i, label := range []string{"全部", "有变化", "有警告", "已选", "未选", "跳过"} {
			variant := action.Text
			if *opts.filter == i {
				variant = action.Primary
			}
			if action.Button(c, label, action.ButtonProps{Variant: variant, Size: theme.Small}).Clicked() {
				*opts.filter = i
			}
		}
		for _, mode := range []struct {
			label string
			tree  bool
		}{{"平铺", false}, {"树形", true}} {
			variant := action.Text
			if *opts.treeMode == mode.tree {
				variant = action.Primary
			}
			if action.Button(c, mode.label, action.ButtonProps{Variant: variant, Size: theme.Small}).Clicked() {
				*opts.treeMode = mode.tree
			}
		}
		ui.Box(c).Grow(1)
		action.Button(c, "全选", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			OnClick(func() { opts.setAll(true) })
		action.Button(c, "全不选", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			OnClick(func() { opts.setAll(false) })
		if opts.trailing != nil {
			opts.trailing(c)
		}
	})
}

// sourceEncodingColumn draws the source-encoding picker used by both previews.
func sourceEncodingColumn(c *ui.Context, tk *theme.Tokens, det encoding.Result, choiceValue *string, set func(string), openCandidates func()) {
	ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			display.Text(c, "源编码", display.TextProps{FontSize: 12, Type: display.TextSecondary})
			action.Button(c, "候选编码", action.ButtonProps{Variant: action.Text, Size: theme.Small}).
				OnClick(openCandidates)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			selectMenuLabeled(c, choiceValue, sourceOptions(det), 280, "", set)
			detectionTag(c, det, *choiceValue == string(encoding.Auto))
		})
		if det.Reason != "" && !det.ASCIIOnly {
			ui.Text(c, det.Reason).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
		}
	})
}

func confidenceAlert(c *ui.Context, det encoding.Result) {
	if !det.ASCIIOnly && det.Confidence < 0.6 {
		feedback.Alert(c, "自动检测不确定", feedback.AlertProps{
			Type:        feedback.Warning,
			Description: "候选编码的得分很接近。请点“候选编码”，看哪个样例最像正常文件名。",
		})
	}
}

func previewStatus(selected, skip, changed bool, warnings int, tk *theme.Tokens) (string, ui.Color) {
	switch {
	case !selected:
		return "未选", tk.TextTertiary
	case skip:
		return "跳过", tk.TextTertiary
	case warnings > 0:
		return "警告", tk.Warning
	case changed:
		return "修复", tk.Primary
	default:
		return "正常", tk.TextTertiary
	}
}

// previewRowState captures the flags used by the shared preview filters.
type previewRowState struct {
	selected      bool
	active        bool
	skip          bool
	changedActive bool
	warnings      int
}

func previewRowMatches(q string, filter int, s previewRowState, fields ...string) bool {
	if q != "" {
		found := false
		for _, f := range fields {
			if strings.Contains(strings.ToLower(f), q) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	switch filter {
	case 1:
		return s.changedActive
	case 2:
		return s.selected && !s.skip && s.warnings > 0
	case 3:
		return s.active && !s.skip
	case 4:
		return !s.selected
	case 5:
		return s.selected && s.skip
	default:
		return true
	}
}

func entryEncodingSelect(c *ui.Context, key any, current *string, width float32, label, tip string, onChange func(string)) {
	c.Key(key)
	selectMenuLabeled(c, current, entryEncodingOptions(), width, label, onChange).Tooltip(tip)
}

// treeRowHeader draws the shared indentation, checkbox, expander and name of
// one directory-tree row.
func treeRowHeader(c *ui.Context, tk *theme.Tokens, n treeRow, collapsed map[string]bool,
	fileKey any, fileChecked *bool, onFileChange func(), all, any bool,
	onSelect func(bool), link, highlight bool) {
	ui.Box(c).Width(float32(n.depth) * 16).Shrink(0)
	if n.dir {
		on := all
		choice.Checkbox(c.Key("dir:"+n.path), &on, "", choice.CheckboxProps{
			Size: 16, Indeterminate: any && !all,
		}).OnChange(func() { onSelect(on) })
		chevron := ui.ButtonBase(c).Size(18, 18).Radius(4).Center()
		icon := lucide.ChevronRight()
		if !collapsed[n.path] {
			icon = lucide.ChevronDown()
		}
		chevron.Children(func() {
			ui.Icon(c, icon).FontSize(14).TextColor(tk.TextTertiary)
		})
		if chevron.Clicked() {
			collapsed[n.path] = !collapsed[n.path]
		}
		ui.Icon(c, lucide.Folder()).FontSize(16).TextColor(tk.TextSecondary)
	} else {
		choice.Checkbox(c.Key(fileKey), fileChecked, "", choice.CheckboxProps{Size: 16}).
			OnChange(onFileChange)
		ui.Box(c).Width(18).Shrink(0)
		icon := lucide.File()
		if link {
			icon = lucide.Link()
		}
		ui.Icon(c, icon).FontSize(15).TextColor(tk.TextTertiary)
	}
	name := ui.Text(c, n.name).FontSize(13).SingleLine().Grow(1).MinWidth(0).Tooltip(n.path)
	if n.dir {
		name.TextColor(tk.Text).FontWeight(500)
		ui.Text(c, fmt.Sprintf("%d 项", n.count)).FontSize(11).TextColor(tk.TextTertiary)
		return
	}
	name.TextColor(tk.Text)
	if highlight {
		name.TextColor(tk.Primary)
	}
}
