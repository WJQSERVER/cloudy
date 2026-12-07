package app

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// countBadge is how many wait in what a capsule opens, as a small capsule
// of the accent: the caller places it.
func countBadge(n int, bg, ink s.Color) ui.Element {
	box := ui.Box().Style(s.MinWidth(15), s.Height(15), s.Padding(0, 4, 0, 4), s.NoShrink(true), s.Radius(999), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true)
	box.Children(func() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ui.Text(countText(n)).Style(s.FontSize(10.5), s.FontWeight(600), s.LineHeight(1), s.TextAlign(s.Center), s.TextColor(ink), s.SingleLine(true)).Style(s.Translate(0, -0.5))
	})
	return box
}

// countBadgeWidth is about how wide countBadge of n is, with its margin, for
// a row that makes room for it; none, 0.
func countBadgeWidth(n int) float32 {
	if n <= 0 {
		return 0
	}
	return 6 + max(15, 8+6.5*float32(len(countText(n))))
}

func countText(n int) string {
	if n >= 100 {
		return "99+"
	}
	return strconv.Itoa(n)
}

// One quiet NetEase-style badge for conversations.
func privateUnreadBadge(count int, label string) {
	if count <= 0 {
		return
	}
	text := strconv.Itoa(count)
	if count >= 100 {
		text = "99+"
	}
	ui.Box().Style(s.MinWidth(18), s.Height(18), s.Padding(0, 4, 0, 4), s.NoShrink(true), s.Radius(999), s.Background(dangerColor), s.Align(s.Center), s.Justify(s.Center)).Label(label).PassThrough(true).Children(func() {
		// Digits have no descenders: optically center their ink rather than
		// the font's line box, which reserves space below the baseline.
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ui.Text(text).Style(s.FontSize(10.5), s.FontWeight(600), s.LineHeight(1), s.TextAlign(s.Center), s.TextColor(s.RGB(255, 255, 255)), s.SingleLine(true)).Style(s.Translate(0, -0.5))
	})
}
