package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Keep text and controls live. Only the plain pane's stable decoration is a
	// bitmap; row entrance, hover and typing cannot invalidate its cached scene.
)

func (a *app) privateMessagePane(panel ui.Element, content func()) {
	if a.settings.GlobalGlass || a.settings.glassIn(sceneDialog) {
		a.dialogPane(panel, 26, false)
		panel.Children(content)
		return
	}
	bg, line := s.Hex("#f6f6f8"), s.RGBA(0, 0, 0, 0.12)
	if a.pal.dark {
		bg = s.Hex("#232327")
		line = white.Alpha(0.12)
	}
	// Retain the original border's layout and an opaque backing for the
	// framework's text coverage decision. No text is flattened into the cache.
	panel.Style(s.Radius(26)).Style(s.BorderWidth(0.5), s.BorderColor(line)).Style(s.Background(bg))
	panel.Children(func() {
		surface := ui.Box().Key("dm-pane-surface").Style(s.Position(s.Absolute), s.Top(-0.5), s.Left(-0.5), s.Right(-0.5), s.Bottom(-0.5)).PassThrough(true).Cache()
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		surface.Style(s.Radius(26)).Style(s.Shadow(s.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: -12, Color: s.RGBA(0, 0, 0, 0.45)}))
		// Absolute decorations paint after normal-flow children in MyGo;
		// use a second absolute plane so the live content stays above it.
		ui.Column().Key("dm-pane-content").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).Children(content)
	})
}
