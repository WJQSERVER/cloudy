package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// transportWidth returns how wide transport's row of controls of size is:
// the mode, previous, play and next buttons, and the spacer after next
// that keeps play in the middle.
func transportWidth(size float32) float32 {
	mode := size*0.62 + 16
	step := size*0.85 + 16
	play := size*1.25 + 16
	return 2*mode + 2*step + play + 4*size*0.5
}

// volumeReach is how far past the controls, in their size, the volume
// reaches on either side.
const volumeReach = 0.5

// volumeShown is how long the volume's percent stays after the slider was
// last moved or the wheel last turned it.
const volumeShown = 1200 * time.Millisecond

// npVolume is Now Playing's volume under its controls of size: the speaker,
// which mutes, and a slim slider. Like the controls it is centered on
// play, as wide as their row and a little more on either side: the
// speaker starts a little before the mode's button, and the slider ends
// as far past the spacer on the right. The wheel over them turns the
// volume, finely, and while it moves its percent shows over the middle of
// the slider, as the times do by the progress.
func (a *app) npVolume(size float32, color, track, digits style.Color) {
	c := ui.Current()
	const speaker, gap = 32, 4
	width := transportWidth(size) + 2*size*volumeReach
	slider := max(60, width-speaker-gap)
	now := c.Now()
	moved := func() { a.more.volumeAt = now }
	// TODO(mygo 1.0): .Width(width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Key("np-volume").Style(style.Width(width), style.Gap(gap), style.Align(style.Center), style.AlignSelf(style.Center))
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	row.HandleInput(func(ev ui.InputEvent) bool {
		if a.scrollVolume(ev) {
			moved()
			return true
		}
		return false
	})
	row.Children(func() {
		a.muteButton(color)
		a.volumeBar("volume", slider, color, track, digits, &a.more.volumeAt, style.Color{})
	})
}

// volumeTouch is how far over and under the volume's slider it can be
// taken hold of.
const volumeTouch = 8

// volumeBar is a slim volume slider width wide. While it moves, or the wheel
// turns it (which sets at), its percent shows over its middle, on back if
// that is not clear, and fades after volumeShown.
func (a *app) volumeBar(key string, width float32, color, track, digits style.Color, at *time.Time, back style.Color) {
	c := ui.Current()
	now := c.Now()
	box := ui.Box().Key(key).Style(style.Width(width), style.Height(16))
	box.Children(func() {
		// Taller than it draws, 8 more over and under, for a finger to
		// find it on a touch screen; the hand says it can be dragged.
		// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep a.volume in a *ui.Signal and pass it
		s := ui.SliderBase(&a.volume, 0, 1).Key("volume").Style(style.Width(width), style.Height(16+2*volumeTouch), style.Position(style.Absolute), style.Top(-volumeTouch), style.Left(0), style.Cursor(style.CursorPointer)).FocusRing(false).Label("音量")
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.Changed() {
			a.pl.SetVolume(a.volume)
			a.keepVolume()
			*at = now
		}
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		pressed := s.Pressed()
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		hot := s.Hovered() || pressed
		thick, knob := float32(4), float32(0)
		if hot {
			// As the progress does: thicker, with its knob.
			thick, knob = 6, 1
		}
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		thick = ui.NewAnimated(thick, ui.Snappy)
		knob = ui.NewAnimated(knob, ui.Snappy)
		v := float32(a.volume)
		lamp := a.settings.NpLight
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
			filled := ui.Rect{X: r.X, Y: y, W: max(thick, r.W*v), H: thick}
			if lamp {
				drawBarGlow(p, filled, y+thick/2, a.glowColor, a.glowGain())
			}
			p.Fill(filled, color, thick/2)
			if knob > 0.01 {
				k := 12 * knob
				head, cy := r.X+r.W*v, r.Y+r.H/2
				p.Shadow(ui.Rect{X: head - k/2, Y: cy - k/2, W: k, H: k}, k/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.3))
				// Solid, as the progress's: a knob the bar shows through looks hollow.
				p.Fill(ui.Rect{X: head - k/2, Y: cy - k/2, W: k, H: k}, solid(color), k/2)
			}
		})
		if pressed {
			*at = now
		}
		fade := float32(0)
		if since := now.Sub(*at); pressed || !at.IsZero() && since < volumeShown {
			fade = 1
			if !pressed {
				// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
				c.After(volumeShown - since)
			}
		}
		label := ui.Textf("%d%%", int(a.volume*100+0.5)).Key("volume-percent").Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(digits), style.TextAlign(style.Center), style.Position(style.Absolute), style.Top(-17)).PassThrough(true)
		if back.A > 0 {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			label.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Left(width/2-22))))))))))))))))))))))))))))))), s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Width(44)))))))))))))), s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Padding(1, 0))))))))), s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Radius(8))))))), s.Style(s.Style(s.Style(s.Style(s.Background(back))))))
		} else {
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			label.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Left(0))))))))))))))))))))))))))))))), s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Right(0))))))))))))))))
		}
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		shown := ui.NewAnimated(fade, ui.Animation{Duration: 220 * time.Millisecond})
		label.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Style(s.Opacity(shown))))))))))))))))))))))))))))))))
	})
}
