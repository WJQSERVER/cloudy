package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Now Playing can take the whole screen, the taskbar too: F11 or the
// button at its top right go in and out, as Escape goes out. Full screen
// belongs to Now Playing: closing it, or hiding the window, leaves it.

var (
	iconFullScreen = strokeIcon(`<path d="M15 3h6v6"/><path d="M9 21H3v-6"/><path d="M21 3l-7 7"/><path d="M3 21l7-7"/>`)
	iconLeaveFull  = strokeIcon(`<path d="M4 14h6v6"/><path d="M20 10h-6V4"/><path d="M14 10l7-7"/><path d="M3 21l7-7"/>`)
)

// setNpFull puts the main window in full screen, or takes it out.
func (a *app) setNpFull(v bool) {
	if a.npFull == v {
		return
	}
	a.npFull = v
	// The button's glyph and the drag strip follow it (the F11 key
	// reaches here too), where plain reads kept the build's.
	if a.npFullSig == nil {
		a.npFullSig = ui.NewSignal(false)
	}
	a.npFullSig.Set(v)
	if a.win != nil {
		a.win.SetFullScreen(v)
	}
}

// hideMain hides the main window, out of full screen first, so that it
// does not come back covering the screen.
func (a *app) hideMain() {
	a.closeSongRecognition()
	a.closePrivateMessages()
	a.setNpFull(false)
	if a.win != nil {
		a.win.Hide()
	}
}

// fullHintFor is how long the bubble under the button says F11 is there,
// the first time Now Playing opens after the app starts.
const fullHintFor = 5 * time.Second

// fullScreenButton is the button at Now Playing's top right that goes in
// and out of full screen, and the settings right of it, left of the
// window's own buttons. The first time
// Now Playing opens in a run, a bubble under it tells of F11 for a while.
func (a *app) fullScreenButton(shown func() bool) {
	c := ui.Current()
	now := c.Now()
	if a.fullHintAt.IsZero() {
		a.fullHintAt = now
	}
	left := fullHintFor - now.Sub(a.fullHintAt)
	// The bubble goes when its time is up: the timer sets the signal it
	// shows by, and the view follows it.
	hint := ui.NewSignal(left > 0 && !a.npFull)
	if hint.Peek() {
		c.After(left, func() { hint.Set(false) })
	}
	// The glyph follows full screen as it changes (the F11 key
	// included): the one built with it was the build's.
	if a.npFullSig == nil {
		a.npFullSig = ui.NewSignal(a.npFull)
	}
	bar := c.TitleBar()
	right := func() float32 { return bar.Get().Right + 14 }
	ui.Show(func() bool { return shown() || hint.Get() }, func() {
		ui.Row().Key("full-reveal").Style(s.Position(s.Absolute), s.Top(0), s.Right(right), s.Height(topBar()), s.Gap(npTopGap), s.Align(s.Center)).
			Style(appear(motionPane, false, &motion{}, nil)...).Children(func() {
			fb := iconButton(iconFullScreen, 18, white.Alpha(0.7), "全屏")
			fb.Children(func() {
				ui.DynamicOn(a.npFullSig.Get, func(full bool) {
					icon := iconFullScreen
					if full {
						icon = iconLeaveFull
					}
					ui.Icon(icon).Style(s.Width(18), s.Height(18))
				})
			})
			fb.OnClick(func() {
				a.setNpFull(!a.npFull)
			})
			// The settings at the corner, as on the main window: those of
			// the tab showing (#111, whose pure music had no way there).
			gear := iconButton(iconSettings, 18, white.Alpha(0.7), "设置")
			gear.OnClick(func() {
				a.growFrom("settings", gear, 14)
				a.openSettingsAt(npSettingsFor(a.npPane))
			})
		})
	})
	// Under the full screen button, left of the settings.
	ui.Show(hint, func() {
		ui.Row().Key("full-hint").Style(s.Position(s.Absolute), s.Top(topBar()-2), s.Right(func() float32 { return right() - 8 + npTopButton + npTopGap }), s.Height(30), s.Padding(0, 12, 0, 12), s.Radius(999), s.Align(s.Center), s.Background(s.RGBA(0, 0, 0, 0.55)), s.BorderWidth(0.5), s.BorderColor(white.Alpha(0.16))).PassThrough(true).
			Style(appear(motionPane, false, &motion{Y: -6}, &motion{Y: -6})...).
			Children(func() {
				ui.Text("按 F11 全屏，Esc 退出").Style(s.FontSize(12.5), s.TextColor(white.Alpha(0.92)), s.SingleLine(true))
			})
	})
}

// npTopButton is how wide a button at Now Playing's top right is
// (roundButton of an 18 icon), and npTopGap the gap between them.
const (
	npTopButton = 18 + 16
	npTopGap    = 4
)

// npSettingsFor is the page of the settings Now Playing's gear opens on
// pane: the lyrics' for the lyrics and the stage, else Now Playing's own.
func npSettingsFor(pane int) settingsCategory {
	switch pane {
	case paneLyrics, paneStage:
		return settingsLyrics
	}
	return settingsNowPlaying
}
