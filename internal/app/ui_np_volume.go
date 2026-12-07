package app

import (
	"fmt"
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
	const speaker, gap = 32, 4
	width := transportWidth(size) + 2*size*volumeReach
	slider := max(60, width-speaker-gap)
	row := ui.Row().Key("np-volume").Style(style.Width(width), style.Gap(gap), style.Align(style.Center), style.AlignSelf(style.Center))
	vol := a.volumeSignal()
	row.Children(func() {
		mute := ui.ButtonBase().
			Style(style.Width(speaker+16), style.Height(speaker+16), style.Align(style.Center), style.Justify(style.Center), style.Radius(999),
				style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14))),
				ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).
			Label("静音").Tooltip("静音")
		mute.Children(func() {
			ui.Icon(func() *ui.SVG { return volumeIcon(vol.Get()) }).
				Style(style.Width(speaker), style.Height(speaker), style.TextColor(color))
		})
		mute.OnClick(func() {
			a.toggleMute()
			vol.Set(a.volume)
		})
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
	vol := a.volumeSignal()
	hot, pressed := ui.NewSignal(false), ui.NewSignal(false)
	percent := ui.NewSignal(false)
	shown := ui.AnimateTo(func() float32 {
		if percent.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 220 * time.Millisecond})
	// hidePercent clears the percent once the volume has stayed put a
	// moment: each move puts it off again.
	var hidePercent func()
	stay := func() {
		if hidePercent != nil {
			hidePercent()
		}
		hidePercent = c.After(volumeShown, func() {
			hidePercent = nil
			percent.Set(false)
		})
	}
	moved := func() {
		*at = c.Now()
		percent.Set(true)
		stay()
	}
	box := ui.Box().Key(key).Style(style.Width(width), style.Height(16))
	box.Children(func() {
		// Taller than it draws, 8 more over and under, for a finger to
		// find it on a touch screen; the hand says it can be dragged.
		s := ui.SliderBase(vol, 0, 1).Key("volume").
			Style(style.Width(width), style.Height(16+2*volumeTouch), style.Position(style.Absolute),
				style.Top(-volumeTouch), style.Left(0), style.Cursor(style.CursorPointer)).
			FocusRing(false).Label("音量")
		s.OnChange(func() {
			a.volume = vol.Get()
			a.pl.SetVolume(a.volume)
			a.keepVolume()
			moved()
		})
		s.OnHover(func(in bool) { hot.Set(in) })
		s.OnPress(func(down bool) {
			pressed.Set(down)
			if down {
				if hidePercent != nil {
					hidePercent()
					hidePercent = nil
				}
				percent.Set(true)
				*at = c.Now()
				return
			}
			stay()
		})
		s.OnScroll(func(ev ui.ScrollEvent) bool {
			if !a.scrollVolumeSignal(vol, ev.DY) {
				return false
			}
			moved()
			return true
		})
		// As the progress does over the pointer: thicker, with its knob.
		thick := ui.AnimateTo(func() float32 {
			if hot.Get() || pressed.Get() {
				return 6
			}
			return 4
		}, ui.Snappy)
		knob := ui.AnimateTo(func() float32 {
			if hot.Get() || pressed.Get() {
				return 1
			}
			return 0
		}, ui.Snappy)
		lamp := a.settings.NpLight
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			th, k := thick.Peek(), knob.Peek()
			y := r.Y + (r.H-th)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: th}, track, th/2)
			v := float32(vol.Peek())
			filled := ui.Rect{X: r.X, Y: y, W: max(th, r.W*v), H: th}
			if lamp {
				drawBarGlow(p, filled, y+th/2, a.glowColor, a.glowGain())
			}
			p.Fill(filled, color, th/2)
			if k > 0.01 {
				head, cy := r.X+r.W*v, r.Y+r.H/2
				side := 12 * k
				p.Shadow(ui.Rect{X: head - side/2, Y: cy - side/2, W: side, H: side}, side/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.3))
				// Solid, as the progress's: a knob the bar shows through looks hollow.
				p.Fill(ui.Rect{X: head - side/2, Y: cy - side/2, W: side, H: side}, solid(color), side/2)
			}
		})
		// Draw reads no signal: paint again as what it shows changes.
		ui.Effect(func() {
			vol.Get()
			thick.Get()
			knob.Get()
			s.Repaint()
		})
		attrs := []style.Attr{
			style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(digits), style.TextAlign(style.Center),
			style.Position(style.Absolute), style.Top(-17),
			style.Opacity(func() float32 { return shown.Get() }),
		}
		if back.A > 0 {
			attrs = append(attrs, style.Left(width/2-22), style.Width(44), style.Padding(1, 0), style.Radius(8), style.Background(back))
		} else {
			attrs = append(attrs, style.Left(0), style.Right(0))
		}
		ui.Text(func() string { return fmt.Sprintf("%d%%", int(vol.Get()*100+0.5)) }).
			Key("volume-percent").Style(attrs...).PassThrough(true)
	})
}

// volumeSignal is the volume as the controls that show it follow it: made
// once from the app's volume, and kept in step with it by those controls.
func (a *app) volumeSignal() *ui.Signal[float64] {
	if a.volumeUI == nil {
		a.volumeUI = ui.NewSignal(a.volume)
	}
	return a.volumeUI
}

// scrollVolumeSignal turns the volume by dy of the wheel, keeping the
// signal the controls show it by in step with the app's: one wheel notch is
// about 100 DIPs, and is one percent; a touchpad's finer deltas stay fine.
func (a *app) scrollVolumeSignal(vol *ui.Signal[float64], dy float32) bool {
	if dy == 0 {
		return false
	}
	v := min(1, max(0, a.volume-float64(dy)/10000))
	a.volume = v
	vol.Set(v)
	a.pl.SetVolume(v)
	a.keepVolume()
	return true
}
