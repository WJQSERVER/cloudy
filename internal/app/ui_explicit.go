package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// explicitBadge is the small E by a song or an album NetEase marks
	// explicit, as its own app marks them: the explicit version of an album
	// and its clean one have the same cover, name and year (#87). Quiet, in
	// the muted ink, a filled square with the letter cut out of it.
)

func explicitBadge(ink, under s.Color, size float32) ui.Element {
	// TODO(mygo 1.0): .Background(ink.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Box().Key("explicit").Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(3), s.Align(s.Center), s.Justify(s.Center), s.Background(ink.Alpha(0.75))).
		Label("Explicit").Tooltip("Explicit：含有不适合未成年人的内容").Children(func() {
		ui.Text("E").Style(s.FontSize(size*0.72), s.FontWeight(800), s.TextColor(under), s.SingleLine(true))
	})
}
