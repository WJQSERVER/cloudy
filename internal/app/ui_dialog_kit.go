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
				ui.Text(sub).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.LineHeight(1.4))
			}
		})
		if close != nil {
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
	look := s.Of(
		s.Height(32), s.Padding(0, 18, 0, 18), s.Gap(6), s.Radius(999), s.Align(s.Center), s.NoShrink(true),
		s.Background(fill), s.TextColor(fg),
		s.Hover(s.Background(fill.Mix(white, 0.12))),
		s.Pressed(s.Pose(s.Transform{Scale: 0.96})),
		ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: motionHover}),
	)
	if disabled {
		look = s.Of(look, s.Opacity(0.45))
	}
	b := ui.ButtonBase().Style(look).FocusRing(false).Label(label).Disabled(disabled)
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(14), s.Height(14))
		}
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true))
	})
	return b
}
