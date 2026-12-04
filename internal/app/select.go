package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/motion"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// selectMenu is field.Select with a scrollable list. The Lobe component caps
// the popup's height but lays every option out in it, so a long list such as
// the encoding menu spills past the window. This keeps the same trigger and
// options, and puts them in a Scroll.
func selectMenu(c *ui.Context, selected *string, options []field.SelectOption, width float32) ui.Element {
	return selectMenuLabeled(c, selected, options, width, "")
}

// selectMenuLabeled is selectMenu with a fixed label in the trigger, while the
// options keep their own labels. entrySourceSelect uses it to show the
// effective encoding instead of the "follow the global encoding" option text.
func selectMenuLabeled(c *ui.Context, selected *string, options []field.SelectOption, width float32, triggerLabel string, onChange ...func(string)) ui.Element {
	tk := theme.TokensOf(c)
	sel := ui.SelectBase(c, selected)
	if len(onChange) > 0 && onChange[0] != nil {
		sel.Trigger = sel.Trigger.OnChange(func() { onChange[0](*selected) })
	}

	tr := sel.Trigger.MinHeight(32).Padding(4, 11).Gap(8).Radius(tk.BorderRadiusSM).
		FontSize(14).AlignItems(ui.Center).TextColor(tk.Text).Cursor(ui.CursorPointer).
		Unselectable().Width(width).Background(tk.BgContainer).
		Border(1, tk.BorderSecondary).Transition(optionTransition)
	if tr.Hovered() || sel.Open() {
		tr.BorderColor(tk.Primary)
	}

	var current *field.SelectOption
	for i := range options {
		if options[i].Value == *selected {
			current = &options[i]
		}
	}
	tr.Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			switch {
			case triggerLabel != "":
				ui.Text(c, triggerLabel).SingleLine()
			case current != nil:
				if current.Icon != nil {
					ui.Icon(c, current.Icon).TextColor(tk.TextSecondary)
				}
				ui.Text(c, current.Label).SingleLine()
			default:
				ui.Text(c, "请选择").TextColor(tk.TextPlaceholder).SingleLine()
			}
		})
		turn := float32(0)
		if sel.Open() {
			turn = 180
		}
		arrow := ui.Icon(c, lucide.ChevronDown()).FontSize(16).TextColor(tk.TextSecondary).Shrink(0)
		arrow.Rotate(arrow.AnimateTo("turn", turn, arrowTurn))
	})

	sel.Popup(func(panel ui.Element) {
		panel.Padding(4).Radius(tk.BorderRadius).MinWidth(width).MaxHeight(280).
			Background(tk.BgElevated).Transition(motion.Popup()).AttachedOrigin()
		tk.Elevate(panel, theme.BoxShadowSecondary)
		panel.Children(func() {
			ui.Scroll(c).MaxHeight(272).Children(func() {
				ui.Column(c).Children(func() {
					for _, o := range options {
						selectMenuItem(c, tk, sel, o, o.Value == *selected)
					}
				})
			})
		})
	})
	return tr
}

var (
	optionTransition = ui.ElementTransition{Duration: 150 * time.Millisecond, Ease: motion.EaseOut, Colors: true}
	arrowTurn        = ui.Animation{Duration: 150 * time.Millisecond, Ease: motion.EaseOut}
)

func selectMenuItem(c *ui.Context, tk *theme.Tokens, sel ui.SelectParts[string], o field.SelectOption, chosen bool) {
	item := sel.Item(o.Value).Disabled(o.Disabled).Padding(6, 12).MinHeight(32).Gap(8).AlignItems(ui.Center).
		Radius(tk.BorderRadiusSM).AlignSelf(ui.Stretch).FontSize(14).TextColor(tk.Text).Transition(optionTransition)
	switch {
	case o.Disabled:
		item.TextColor(tk.TextDisabled).Cursor(ui.CursorNotAllowed)
	case item.Highlighted():
		item.Background(tk.FillTertiary).Cursor(ui.CursorPointer)
	default:
		item.Cursor(ui.CursorPointer)
	}
	item.Children(func() {
		if o.Icon != nil {
			ui.Icon(c, o.Icon).FontSize(14).TextColor(tk.TextSecondary)
		}
		ui.Text(c, o.Label).Grow(1).SingleLine()
		if chosen {
			ui.Icon(c, lucide.Check()).FontSize(14).TextColor(tk.Primary).Margin(0, 0, 0, 8)
		}
	})
}
