package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// foldButton is 展开全部 n at the right of a section's title, which unfolds
// what the section holds past what it shows (foldGrid), and 收起 once open.
// It reports a click. 我的音乐, 私人雷达 and 今日为你推荐 have it.
func (a *app) foldButton(open bool, n int) bool {
	p := a.pal
	label := fmt.Sprintf("展开全部 %d", n)
	if open {
		label = "收起"
	}
	b := ui.ButtonBase().Key("fold").Style(s.Height(28), s.Padding(0, 12, 0, 12), s.Gap(6), s.Radius(999), s.Align(s.Center)).FocusRing(false).
		Role(ui.RoleDisclosure).Label(label)
	b.Expanded(open)
	bg := p.hover
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })


	b.Style(s.Hover(s.Background(p.press)))
	b.Style(ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}))
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(s.Background(p.hover))
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.SingleLine(true))
		turn := float32(0)
		if open {
			turn = 180
		}
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		ui.Icon(iconDown).Style(s.Width(12), s.Height(12), s.TextColor(p.muted)).Style(s.Rotate(b.AnimateTo("turn", turn, motionFast)))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked()
}
