package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The dialogs share one head, one foot and one pair of buttons, the
// settings': a title of 20 with what it is about under it in 12.5 and a
// close button on the right; and at the foot, capsules of 32, the one that
// does what the dialog is for in the accent.

// dialogHeader is the head of a dialog: its title, a word under it if sub
// says one, and a button that closes it, if close is given.
func dialogHeader(ink paneInk, title, sub string, close func()) {
	ui.Row().Style(s.Padding(22, 20, 14, 28), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(700))
			if sub != "" {
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sub).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.LineHeight(1.4))
			}
		})
		if close != nil {
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(iconX, 16, ink.muted, "关闭").OnClick(func() {
				close()
			})
		}
	})
}

// dialogFooter is the foot of a dialog, its buttons on the right.
func dialogFooter(buttons func()) {
	ui.Row().Style(s.Padding(14, 28, 22, 28), s.Gap(10), s.Align(s.Center), s.Justify(s.End)).Children(buttons)
}

// primaryButton is the button that does what a dialog is for: a capsule in
// the accent.
func primaryButton(label string, icon *ui.SVG, pal palette, disabled bool) ui.Element {
	return fillButton(label, icon, pal.accent, pal.onAccent, disabled)
}

// dangerButton is the button that deletes what a dialog names: red, whatever
// the accent.
func dangerButton(label string, icon *ui.SVG, disabled bool) ui.Element {
	return fillButton(label, icon, dangerColor, white, disabled)
}

// fillButton is a capsule of 32 filled with bg.
func fillButton(label string, icon *ui.SVG, fill, fg s.Color, disabled bool) ui.Element {
	b := ui.ButtonBase().Style(s.Height(32), s.Padding(0, 18, 0, 18), s.Gap(6), s.Radius(999), s.Align(s.Center), s.NoShrink(true)).
		FocusRing(false).Label(label).Disabled(disabled)
	bg := fill
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && !disabled {
		bg = bg.Mix(white, 0.12)
	}
	// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(s.Background(b.AnimateColor("bg", bg, motionHover))).Style(s.TextColor(fg))
	if disabled {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(0.45))
	}
	pose := s.Transform{}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() && !disabled {
		pose.Scale = 0.96
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if icon != nil {
			ui.Icon(icon).Style(s.Width(14), s.Height(14))
		}
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true))
	})
	return b
}
