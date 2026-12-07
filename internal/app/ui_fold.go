package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// foldButton is 展开全部 n at the right of a section's title, which unfolds
// what the section holds past what it shows (foldGrid), and 收起 once open.
// It toggles open. 我的音乐, 私人雷达 and 今日为你推荐 have it.
func (a *app) foldButton(open *ui.Signal[bool], n int) {
	p := a.pal
	label := func() string {
		if open.Get() {
			return "收起"
		}
		return fmt.Sprintf("展开全部 %d", n)
	}
	b := ui.ButtonBase().Key("fold").
		Style(s.Height(28), s.Padding(0, 12, 0, 12), s.Gap(6), s.Radius(999), s.Align(s.Center), s.Background(p.hover), s.Hover(s.Background(p.press))).
		FocusRing(false).
		Role(ui.RoleDisclosure).
		Label(label).
		Expanded(open)
	b.Style(ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}))
	b.OnClick(func() { open.Set(!open.Peek()) })
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.SingleLine(true))
		turn := ui.AnimateTo(func() float32 {
			if open.Get() {
				return 180
			}
			return 0
		}, motionFast)
		ui.Icon(iconDown).Style(s.Width(12), s.Height(12), s.TextColor(p.muted), ui.LivePose(ui.AnimatedPose{Rotate: turn}))
	})
}
