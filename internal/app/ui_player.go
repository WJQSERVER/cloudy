package app

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// scrubState is a progress bar's own: the value dragged, while it is, and
// the levels of the music its smoke follows.
type scrubState struct {
	v *ui.Signal[float64]
	// chorusNamed is the chorus the pointer was last over, named as it
	// goes (#94).
	chorusNamed netease.Chorus
	// flownChoruses is how many choruses the progress flying between the
	// player bar and Now Playing drew last, for the tests.
	flownChoruses int
	// held is set while the pointer pressed on the bar is down, wherever
	// it has gone since: Pressed is false off the bar, which is thin.
	held   bool
	active bool // dragged since the last frame, to seek once let go
	// lens makes the knob a lens of glass, as the sliders of iOS 26 have,
	// for a bar on glass.
	lens bool
	// lamp gives the bar its glow in Now Playing (ui_light.go).
	lamp bool
	// wave shows the track's loudness along it behind the bar
	// (player.Wave), in Now Playing.
	wave  bool
	level barState
	// drops are the two of a 一起听 room, on Now Playing's bar
	// (ui_together_drops.go).
	drops togetherDrops
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubTouch is how far over and under a progress bar it can be taken
// hold of.
const scrubTouch = 6

// scrubber shows how far the track is, and seeks where it is dragged or
// clicked: the bar thickens under the pointer, and its knob shows. With a
// smoke color, the bar is a comet while music plays: what has played is a
// streak brightening to the playhead, which glows and trails smoke that
// rises and fades, thicker as the music is louder.
func (a *app) scrubber(st *scrubState, track, fill style.Color, height float32, smoke style.Color) ui.Element {
	c := ui.Current()
	pl := a.pl
	dur := pl.Duration().Seconds()
	if st.v == nil {
		st.v = ui.NewSignal(pl.Position().Seconds())
	}
	v := st.v
	// The value follows the playhead while the bar is not being
	// dragged: made once, the slider's own value (its range, its
	// keyboard and access value, where a release seeks) stayed at
	// the build's song and position, and only the custom drawing
	// read the player, so the bar looked alive while the control
	// itself was stale after a track change.
	ui.Effect(func() {
		_ = a.playRevSig().Get()
		if a.trackRev != nil {
			_ = a.trackRev.Get()
		}
		if !st.active && !st.held {
			v.Set(pl.Position().Seconds())
		}
	})
	hover, pressed := ui.NewSignal(false), ui.NewSignal(false)
	pointerX := ui.NewSignal(float32(0))
	var size ui.Reader[ui.Size]
	// It takes hold scrubTouch over and under what it takes up, for a
	// finger on a touch screen: the thin bar was hard to catch.
	// The range follows the song: bound, it updates as the track
	// changes, where the build's constant kept the old length and
	// clamped the new song's playhead.
	hiDur := ui.NewSignal(max(dur, 1))
	ui.Effect(func() {
		if a.trackRev != nil {
			_ = a.trackRev.Get()
		}
		hiDur.Set(max(pl.Duration().Seconds(), 1))
	})
	s := ui.SliderBase(v, 0, hiDur).OnChange(func() {
		st.active = true
	}).OnPress(func(down bool) {
		pressed.Set(down)
		st.held = down
		if down || !st.active {
			return
		}
		// Let go: there, but not right at the end, which would end the
		// song as it begins to play.
		st.active = false
		pl.Seek(secs(min(v.Peek(), max(0, dur-1))))
	}).OnHover(hover.Set).OnPointerMove(func(x, _ float32) {
		pointerX.Set(x)
	}).Style(style.Height(height+2*scrubTouch), style.Margin(-scrubTouch, 0, -scrubTouch, 0), style.Cursor(style.CursorPointer)).FocusRing(false).Label("播放进度")
	size = s.Size()
	// The bar thickens under the pointer, and its knob shows.
	thick := ui.AnimateTo(func() float32 {
		if hover.Get() || pressed.Get() {
			return 6
		}
		return 4
	}, ui.Snappy)
	knob := ui.AnimateTo(func() float32 {
		if !hover.Get() && !pressed.Get() {
			return 0
		}
		if st.lens && pressed.Get() {
			return 1.25 // the lens swells as it is held
		}
		return 1
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	// The smoke settles away as the music pauses, and while dragging.
	smoking := ui.AnimateTo(func() float32 {
		if smoke.A > 0 && a.settings.Smoke && pl.Playing() && !pl.Loading() && !st.active {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 600 * time.Millisecond})
	// Where the choruses are, coming in as they are known, each named
	// while the pointer is over it (#94).
	choruses, chorusSince := a.choruses(c.Now())
	named := ui.AnimateTo(func() float32 {
		if hover.Get() && !pressed.Get() {
			if _, ok := chorusUnder(choruses, pointerX.Get(), 0, size.Get().Width, dur); ok {
				return 1
			}
		}
		return 0
	}, ui.Animation{Duration: 120 * time.Millisecond})
	near := ui.AnimateTo(func() float32 {
		if hover.Get() || pressed.Get() {
			return 1
		}
		return 0
	}, motionHover)
	chorusIn := chorusColor(fill, smoke)
	ui.Effect(func() {
		thick.Get()
		knob.Get()
		smoking.Get()
		named.Get()
		near.Get()
		s.Repaint()
	})
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		thickV, knobV := thick.Peek(), knob.Peek()
		at := v.Peek()
		if !st.active {
			at = pl.Position().Seconds()
		}
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		y := r.Y + (r.H-thickV)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		namedAt, namedOK := chorusUnder(choruses, pointerX.Peek(), 0, r.W, dur)
		// In a room, the listener's drop, gliding where the song jumped.
		drops := false
		if st == &a.npScrub && !st.active && !pressed.Peek() {
			head, drops = a.stepTogetherDrops(p, st, r, head, dur)
		} else {
			st.drops.set = false
		}
		if st.wave {
			drawWave(p, r, head, cy, height, thickV, pl)
		}
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thickV}, track, thickV/2)
		// What has downloaded, a shade lighter.
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: thickV}, track, thickV/2)
		}
		if len(choruses) > 0 {
			in := a.chorusAlpha(chorusSince, p.Now())
			if in < 1 {
				p.AnimationFrame()
			}
			for _, ch := range choruses {
				if x0, x1, ok := chorusSpan(ch, r.X, r.W, dur); ok {
					hot := near.Peek() * 0.5
					if ch == namedAt {
						hot = max(hot, named.Peek())
					}
					drawChorus(p, x0, x1, y, thickV, chorusIn, in, hot)
				}
			}
		}
		played := ui.Rect{X: r.X, Y: y, W: max(thickV, head-r.X), H: thickV}
		if st.lamp {
			drawBarGlow(p, played, cy, a.glowColor, a.glowGain())
		}
		if smoking.Peek() > 0.01 {
			lv, live := pl.Levels()
			st.level.step(p.Now(), lv, live)
			drawStreak(p, played, head, cy, thickV, st.level.group(0, 6), fill, smoke, smoking.Peek())
		} else {
			p.Fill(played, fill, thickV/2)
		}
		if drops {
			a.drawTogetherDrops(p, st, r, cy, fill, knobV)
		} else if st.lens && knobV > 0.01 {
			w, h := 30*knobV, 18*knobV
			k := ui.Rect{X: head - w/2, Y: cy - h/2, W: w, H: h}
			p.Fill(k, white, h/2)
		} else if knobV > 0.01 {
			k := 12 * knobV
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, solid(fill), k/2)
		}
		if pressed.Peek() || st.active {
			// Dragged, the time it would go to, over the knob.
			drawScrubTime(p, r, head, cy-max(thickV, 12*knobV)/2, at)
		} else if named.Peek() > 0.01 && namedOK {
			if x0, x1, ok := chorusSpan(namedAt, r.X, r.W, dur); ok {
				drawChorusName(p, r, (x0+x1)/2, cy-thickV/2, namedAt, named.Peek())
			}
		}
		switch {
		case smoking.Peek() > 0.01:
			// The smoke drifts slowly, under a point a frame at 30 frames
			// a second, which show it smooth for a quarter of what a 120 Hz
			// display would draw.
			p.RepaintAfter(time.Second / 30)
		case pl.Playing() && !st.active && dur > 0:
			// Again when the fill has moved a pixel of the screen, which
			// takes a good part of a second, rather than every frame.
			perPixel := dur / float64(r.W*p.Scale())
			p.RepaintAfter(max(16*time.Millisecond, secs(perPixel)))
		}
	})
	return s
}

// drawWave draws the loudness of the track playing along r as its
// waveform: an outline swelling over and under the bar where the music
// is loud and narrowing where it is quiet, measured against the track's
// own loudest, what has played (left of head) lighter; as far as it is
// measured yet.
func drawWave(p *ui.Painter, r ui.Rect, head, cy, height, thick float32, pl *player.Player) {
	vals, filled := pl.Wave()
	if filled < 2 {
		if pl.Current() != nil {
			p.RepaintAfter(300 * time.Millisecond)
		}
		return
	}
	drawWaveOf(p, r, head, cy, height, thick, &vals, filled)
	if filled < player.WaveBuckets {
		// Measuring still: it fills in as it goes.
		p.RepaintAfter(250 * time.Millisecond)
	}
}

// drawWaveOf is drawWave of vals, measured as far as filled.
func drawWaveOf(p *ui.Painter, r ui.Rect, head, cy, height, thick float32, vals *[player.WaveBuckets]float32, filled int) {
	// Against the loud parts of the song, not its one loudest moment,
	// which would flatten the rest.
	sorted := slices.Clone(vals[:filled])
	slices.Sort(sorted)
	loudest := sorted[int(0.97*float32(filled-1))]
	if loudest <= 0 {
		return
	}
	// Eased over its neighbors, for an outline rather than a comb, and
	// curved, for the swells and the quiet parts to stand apart.
	full := height + 16
	at := func(i int) (x, h float32) {
		var v, wsum float32
		for d, wt := range [5]float32{0.1, 0.2, 0.4, 0.2, 0.1} {
			if j := i + d - 2; j >= 0 && j < filled {
				v += vals[j] * wt
				wsum += wt
			}
		}
		v /= wsum
		k := float32(math.Pow(float64(clamp01(v/loudest)), 2.2))
		// The quiet goes thinner than the bar, the loud well over it.
		return r.X + r.W*(float32(i)+0.5)/player.WaveBuckets, 1.5 + k*(full-1.5)
	}
	var path ui.Path
	x0, h0 := at(0)
	path.MoveTo(r.X, cy-h0/2)
	path.LineTo(x0, cy-h0/2)
	for i := 1; i < filled; i++ {
		x, h := at(i)
		path.LineTo(x, cy-h/2)
	}
	for i := filled - 1; i >= 0; i-- {
		x, h := at(i)
		path.LineTo(x, cy+h/2)
	}
	path.LineTo(r.X, cy+h0/2).Close()
	p.FillPath(&path, white.Alpha(0.14))
	if head > r.X {
		p.Clip(ui.Rect{X: r.X, Y: cy - full, W: head - r.X, H: 2 * full}, 0, func() { p.FillPath(&path, white.Alpha(0.3)) })
	}
}

// drawScrubTime draws the time at, in seconds, in a little bubble over
// (x, top), kept within r's width.
func drawScrubTime(p *ui.Painter, r ui.Rect, x, top float32, at float64) {
	// To the second, as the times either side show it (the user,
	// 1.3.7-test.6: tenths were more than anyone drags to).
	s := int(max(0, at))
	text := fmt.Sprintf("%d:%02d", s/60, s%60)
	sp := ui.Span{Text: text, Style: style.Of(style.FontSize(12), style.FontWeight(700), style.TextColor(white), style.FontFeatures("tnum"))}
	l := p.ShapeText(sp.Text, sp.Style, 200)
	tw, th := l.Width, l.Height
	w, h := tw+16, th+8
	bx := min(max(x-w/2, r.X), r.X+r.W-w)
	b := ui.Rect{X: bx, Y: top - 8 - h, W: w, H: h}
	p.Shadow(b, h/2, 0, 2, 8, 0, style.RGBA(0, 0, 0, 0.3))
	p.Fill(b, style.RGBA(24, 24, 28, 0.92), h/2)
	p.RichText(b.X+8, b.Y+4, 200, sp)
}

// solid is c with no transparency: a knob's color, the bar not showing
// through it.
func solid(c style.Color) style.Color { return style.RGB(c.R, c.G, c.B) }

// drawStreak draws what has played, as music plays: a streak of light,
// brightest at its head, with the smoke of the head and its glow, swelling
// with the bass.
func drawStreak(p *ui.Painter, played ui.Rect, head, cy, thick, bass float32, fill, smoke style.Color, smoking float32) {
	p.FillGradient(played, ui.LinearGradient{Angle: 90, Oklab: true,
		From: fill.Mix(smoke, smoking).Alpha(0.3), To: fill.Mix(smoke, 0.8*smoking)}, thick/2)
	drawSmoke(p, head, cy, p.Now(), bass, smoke, smoking)
	glow := 9 + 8*bass
	p.Shadow(ui.Rect{X: head, Y: cy}, 0, 0, 0, glow, 2.5+2.5*bass, smoke.Alpha(0.95*smoking))
	core := thick * (1 + 0.25*bass)
	p.Fill(ui.Rect{X: head - core/2, Y: cy - core/2, W: core, H: core}, white.Mix(smoke, 0.15).Alpha(smoking), core/2)
}

// Smoke from the playhead: wisps shed one after another, each drifting
// back along the bar and rising, growing and fading over its life. Where a
// wisp is follows from the time alone, so nothing is kept between frames.
const (
	smokeLife  = 1.4 // seconds
	smokeWisps = 36  // alive at once, at most
)

// drawSmoke draws the smoke of a playhead at (x, y) at now, thicker as
// loud (0 to 1) is higher, at opacity shown.
func drawSmoke(p *ui.Painter, x, y float32, now time.Time, loud float32, color style.Color, shown float32) {
	t := float64(now.UnixMilli()) / 1000
	interval := smokeLife / smokeWisps
	first := math.Floor(t / interval)
	for j := range smokeWisps {
		k := first - float64(j)
		age := float32(t - k*interval)
		if age < 0 || age > smokeLife {
			continue
		}
		// A wisp of its own: how fast it drifts and rises, how it curls,
		// how large it grows. Quiet music sheds fewer of them.
		r := func(o float64) float32 { return lineRandom(k, o) }
		if r(5) > 0.6+0.4*loud {
			continue
		}
		f := age / smokeLife
		wx := x - age*(12+22*r(1))
		wy := y - age*(12+18*r(2)) + float32(math.Sin(float64(age)*(2.5+2*float64(r(3)))+float64(r(4))*2*math.Pi))*6*f
		size := 3 + f*(12+10*r(4))
		alpha := 0.5 * float32(math.Pow(float64(1-f), 1.4)) * shown * (0.75 + 0.5*loud)
		p.Shadow(ui.Rect{X: wx, Y: wy}, 0, 0, 0, size, size*0.45, color.Alpha(alpha))
	}
}

// playerTick changes as the player's time does: what shows a time follows it.
var playerTick = ui.NewSignal(uint64(0))

// tickTimes ticks as the next second of the track begins, for the times
// shown: the labels follow playerTick. One chain only, kept of the
// app: every rebuild (the bar on a resize, the stage, the notch)
// called this, and each started another self-renewing chain that
// never died, ticking the same labels ever more times per second.
func (a *app) tickTimes() {
	if !a.pl.Ready() || a.timeTickLive {
		return
	}
	a.timeTickLive = true
	a.timeTickGen++
	gen := a.timeTickGen
	var beat func()
	beat = func() {
		if gen != a.timeTickGen || !a.pl.Ready() {
			a.timeTickLive = false
			return
		}
		playerTick.Set(playerTick.Peek() + 1)
		// Beats on while ready, playing or paused: a seek while
		// paused is picked up at the next second.
		c := ui.Current()
		pos := a.pl.Position()
		c.After(time.Second-pos%time.Second+10*time.Millisecond, beat)
	}
	beat()
}

// volumeButton is the speaker, which opens the volume in a popover above
// it, as an AppKit popover: a native slider standing up, the volume in
// percent over it. It opens as the pointer comes over the speaker, which
// shows that the wheel there turns it, and closes a moment after the
// pointer has left both; a click keeps it open until a click elsewhere.
func (a *app) volumeButton(color style.Color, size float32) {
	c := ui.Current()
	b := iconButton(crisp(volumeIcon(a.volume)), size, color, "音量").Style(style.Width(size+18), style.Height(size+18))
	// The speaker follows the volume signal (muting, the wheel,
	// the keys), where the icon built with it stood wrong after.
	b.Children(func() {
		ui.DynamicOn(func() float64 { return a.volumeSignal().Get() }, func(v float64) {
			ui.Icon(crisp(volumeIcon(v))).Style(style.Width(size), style.Height(size))
		})
	})
	h := &a.volumeHover
	open := ui.NewSignal(a.volumeOpen)
	ui.Watch(open.Get, func(on, _ bool) { a.volumeOpen = on })
	b.OnClick(func() {
		// A click mutes, and another brings the volume back; the slider
		// opens under the pointer.
		a.toggleMute()
	})
	// Opened by the pointer, it closes a moment after the pointer left
	// the speaker and the popover both.
	closeSoon := func() {
		if !h.byHover {
			return
		}
		left := c.Now().Sub(h.at)
		c.After(volumeLinger-left, func() {
			if h.byHover && c.Now().Sub(h.at) >= volumeLinger {
				open.Set(false)
				h.byHover = false
			}
		})
	}
	b.OnHover(func(in bool) {
		if in {
			h.at = c.Now()
			if !open.Peek() {
				open.Set(true)
				h.byHover = true
			}
			return
		}
		closeSoon()
	})
	b.OnScroll(func(ev ui.ScrollEvent) bool { return a.scrollVolume(ev.DY) })
	pop := popoverColors(a.pal.dark)
	ui.Show(open, func() {
		ui.AttachTo(b, ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: 10}, func(panel ui.Element) {
			a.pane(panel, 26, false)
			panel.Style(style.Width(52), style.Height(172), style.Padding(11, 0, 12, 0), style.Gap(8), style.Align(style.Center), style.Background(pop.fill), style.BorderWidth(1), style.BorderColor(pop.edge)).Label("音量")
			panel.OnHover(func(in bool) {
				if in {
					h.at = c.Now()
				} else {
					closeSoon()
				}
			})
			// A press outside the speaker mutes it, and keeps nothing open.
			panel.OnPressOutside(func() {
				open.Set(false)
				h.byHover = false
			})
			panel.OverlayShortcut(0, ui.KeyEscape, func() {
				open.Set(false)
				h.byHover = false
			})
			panel.Children(func() {
				ui.Text(func() string {
					return fmt.Sprintf("%d%%", int(a.volumeSignal().Get()*100+0.5))
				}).Style(style.FontSize(11), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(a.pal.muted))
				a.nativeVolumeSlider(pop)
			})
		})
	})
}

// hoverOpen is how a popover the pointer opens stays open: whether the
// pointer opened it rather than a click, and when the pointer was last
// over it or what opened it.
type hoverOpen struct {
	byHover bool
	at      time.Time
}

// volumeLinger is how long the volume stays after the pointer left it, for
// a pointer passing from the speaker up to the slider, or out a moment.
const volumeLinger = 350 * time.Millisecond

// popover holds the colors of a popover as AppKit draws them.
type popover struct {
	fill, edge, track, knob style.Color
}

func popoverColors(dark bool) popover {
	if dark {
		return popover{fill: style.Hex("#2b2b2e"), edge: style.RGBA(255, 255, 255, 0.14), track: style.RGBA(255, 255, 255, 0.16), knob: style.Hex("#ececec")}
	}
	return popover{fill: style.Hex("#f6f6f6"), edge: style.RGBA(0, 0, 0, 0.12), track: style.RGBA(0, 0, 0, 0.12), knob: style.Hex("#ffffff")}
}

// nativeVolumeSlider is a vertical slider as AppKit draws one: a thin
// track, filled with the accent from the foot to a round knob.
func (a *app) nativeVolumeSlider(pop popover) {
	const knob, track = 20, 4
	// The app's volume signal, the one every volume control shows
	// it by: a local copy here desynced from the wheel and from
	// muting while the popover stood open.
	vol := a.volumeSignal()
	// A watch fires at registration: the first callback would write
	// the signal's seed back over a volume set since it was made
	// (a boot setting, the volume keys), so only later changes
	// write through.
	first := true
	ui.Watch(vol.Get, func(v, _ float64) {
		if first {
			first = false
			return
		}
		a.volume = v
		a.pl.SetVolume(v)
		a.keepVolume()
	})
	pressed := ui.NewSignal(false)
	s := ui.SliderBase(vol, 0, 1, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.01}).Key("volume").Style(style.Width(knob+8), style.Height(124), style.Padding(knob/2, 0, knob/2, 0)).
		OnPress(pressed.Set).FocusRing(false).Label("音量")
	// Opened by a click, the keys move it; opened by the pointer passing,
	// it leaves the keys where they were, as in the search field.
	if !a.volumeHover.byHover {
		s.AutoFocus()
	}
	s.OnScroll(func(ev ui.ScrollEvent) bool { return a.scrollVolumeSignal(vol, ev.DY) })
	accent := a.pal.accent
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		v := float32(vol.Peek())
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*v
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, style.RGBA(0, 0, 0, 0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, style.RGBA(0, 0, 0, 0.12))
		fill := pop.knob
		if pressed.Peek() {
			fill = fill.Mix(style.RGB(0, 0, 0), 0.06)
		}
		p.Fill(k, fill, knob/2)
		p.Border(k, style.RGBA(0, 0, 0, 0.08), 0.5, knob/2)
	})
	ui.Effect(func() {
		vol.Get()
		pressed.Get()
		s.Repaint()
	})
}

// scrollVolume turns the volume up as the wheel or the fingers scroll up.
func (a *app) scrollVolume(dy float32) bool {
	return a.scrollVolumeSignal(a.volumeSignal(), dy)
}

// volumeIcon is the speaker for volume v: silent, or with one or two waves.
func volumeIcon(v float64) *ui.SVG {
	switch {
	case v == 0:
		return iconMute
	case v < 0.4:
		return iconVolumeLow
	default:
		return iconVolume
	}
}

// muteButton is the speaker, which mutes and unmutes. Its glyph
// follows the volume signal, as the bar's speaker does: chosen at
// build it stood at its first value through every mute.
func (a *app) muteButton(color style.Color) {
	// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
	b := iconButton(iconVolume, 16, color, "静音")
	b.Children(func() {
		ui.DynamicOn(a.volumeSignal().Get, func(v float64) {
			ui.Icon(crisp(volumeIcon(v))).Style(style.Width(16), style.Height(16))
		})
	})
	b.OnClick(func() {
		a.toggleMute()
	})
}

func (a *app) toggleMute() {
	if a.volume > 0 {
		a.mutedFrom, a.volume = a.volume, 0
	} else if a.mutedFrom > 0 {
		a.volume = a.mutedFrom
	} else {
		a.volume = 0.5
	}
	// In step with the signal every volume control shows it by.
	a.volumeSignal().Set(a.volume)
	a.pl.SetVolume(a.volume)
	a.keepVolume()
}

// transport is the row of controls: the play mode, previous, play, next.
func (a *app) transport(color, dim, on style.Color, size float32) {
	a.transportRow(color, dim, on, size, false)
}

// transportRow keeps only previous/play/next in a bar too narrow for the
// play mode (noMode): it moves to the details menu then, instead of
// squeezing the song's title. A compact bar keeps it: listeners missed
// 单曲循环 most of what a compact bar puts away.
// setMode sets the play mode, and what the button shows of it.
func (a *app) setMode(m player.PlayMode) {
	a.pl.SetMode(m)
	a.modeUI.Set(m)
}

func (a *app) transportRow(color, dim, on style.Color, size float32, noMode bool) {
	pl := a.pl
	ui.Row().Style(style.Gap(size*0.5), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		// One button goes through the modes, lit but in order.
		if !noMode {
			// One button goes through the modes, lit but in order: its icon,
			// name and tint follow the mode, so it stays the one button.
			b := roundButton(size*0.62, on, "").Key("mode")
			a.modeBtn = b
			b.Label(func() string { return a.modeUI.Get().Name() })
			b.Style(style.TextColor(func() style.Color {
				if a.modeUI.Get() == player.ModeOrder {
					return dim
				}
				return on
			}))
			b.Children(func() {
				ui.DynamicOn(a.modeUI.Get, func(mode player.PlayMode) {
					ui.Icon(modeIcon(mode)).Style(style.Width(size*0.62), style.Height(size*0.62))
				})
			})
			b.OnClick(func() {
				a.setMode(pl.CycleMode())
				a.say("mode", pl.Mode().Name())
			})
		}
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(iconPrev, size*0.85, color, "上一首").OnClick(func() {
			pl.Prev()
		})
		// TODO(mygo 1.0): playButton no longer takes a context: give the key to the element it makes with .Key
		play := a.playButton(size*1.25, color)
		playSize := play.Size()
		ui.Watch(func() ui.Size { return playSize.Get() }, func(sz, _ ui.Size) {
			if sz.Width > 0 {
				a.playSpot = play.Bounds()
			}
		})
		if a.playFlies != nil {
			a.playFlies(play)
		}
		play.OnClick(func() {
			pl.TogglePlay()
		})
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(iconNext, size*0.85, color, "下一首").OnClick(func() {
			pl.Next()
		})
		// As wide as the mode's button, for play to stay in the middle.
		if !noMode {
			ui.Box().Style(style.Width(size*0.62+16), style.Height(1))
		}
	})
}

// modeIcon is the icon of play mode m.
func modeIcon(m player.PlayMode) *ui.SVG {
	switch m {
	case player.ModeLoop:
		return iconRepeat
	case player.ModeOne:
		return iconRepeat1
	case player.ModeShuffle:
		return iconShuffle
	}
	return iconOrder
}

// barNoModeWidth is the room in the player bar under which its play mode
// button moves into the details menu.
const barNoModeWidth = 620

// barCenteredMiddle is the least middle, controls over the progress, kept
// centered between sides of one width.
const barCenteredMiddle = 400

// The bar of glass floats as a capsule, its corners concentric with those of
// the cover it holds, in the room the bar along the foot takes: pages don't
// change for it.
const (
	glassBarSide  = 14
	glassBarFoot  = 12
	glassBarInset = 12 // around the cover
)

// playerBar runs along the foot of the content: what plays, its controls
// and its progress, and the volume. With LiquidGlass, it floats over the
// page as a capsule of glass, which what scrolls under it bends through.
func (a *app) playerBar(foreground func() float32) {
	c := ui.Current()
	// The song playing changes what the bar shows: made again with
	// it. Whether it plays is followed inside (the play glyph, the
	// subline, the speaker), not by remaking the bar: the queue
	// popover and the song menus float over it and would be
	// rebuilt under the pointer on every sync.
	ui.DynamicOn(a.trackRev.Get, func(int) { a.playerBarNow(c, foreground) })
}

// subKey is what the bar's subline shows: whether playing syncs, and
// what, if anything, it waits on or apologizes for.
type subKey struct {
	rev     int
	picked  bool
	loading bool
	err     string
}

// playerBarNow shows the player bar, as the song is now.
func (a *app) playerBarNow(c *ui.Context, foreground func() float32) {
	// As wide as the window is, the bar lays out differently: made again
	// as it resizes.
	ui.DynamicOn(func() float32 {
		if frozen, ok := a.frozenSize(); ok {
			return frozen.Width
		}
		return c.Size().Get().Width
	}, func(float32) {
		a.playerBarLayout(c, foreground)
	})
}

// playerBarLayout shows the player bar, at the window's width.
func (a *app) playerBarLayout(c *ui.Context, foreground func() float32) {
	p := a.pal
	pl := a.pl
	tr := pl.Current()
	a.tickTimes()
	if a.picked.id != 0 && (tr == nil || tr.ID != a.picked.id || pl.Playing()) {
		// Played, or gone: it says what it is again.
		a.picked = pickedUp{}
	}
	liquid := a.settings.playerGlass()
	// Floating is the bar's shape, glass its material: a capsule may be
	// plain, where glass is off or the desktop asks for opaque (#69).
	floats := a.settings.barFloats()
	a.barScrub.lens = liquid && floats
	// Glass shows anything through: what is on it keeps its contrast by
	// being stronger than over the plain page.
	muted, faint, track, cover := p.muted, p.faint, p.press, float32(8)
	glassH := float32(playerBarHeight - glassBarFoot)
	if liquid {
		muted, faint, track = p.text.Alpha(0.84), p.text.Alpha(0.74), p.text.Alpha(0.22)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if floats {
		cover = glassH/2 - glassBarInset - 8
	} else {
		// Over the foot of the page: while content is under it, its edge
		// frosts it, with a hairline along the top.
		edge := ui.Box().Key("bottom-edge").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight)).
			Material(glass.ScrollEdge{Hard: true, Bottom: true, Background: p.bg})
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		edge.Style(ui.LiveOpacity(edgeShown(edge, a.underBottom)))
	}
	// A record, as it turns.
	spinning := tr != nil && a.spins()
	if spinning {
		cover = 24
	}
	// Budget the room INSIDE the bar, not the window (whose sidebar can
	// grow). The title gets its own share before progress takes the rest.
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	ww, _ := sz.Width, sz.Height
	available := ww - a.sideWidth(ww) - 40
	if floats {
		available = ww - a.sideWidth(ww) - 2*glassBarSide - glassBarInset - 20
	}
	compact := available < 840
	// The play mode goes into the menu only well under that.
	noMode := available < barNoModeWidth
	// The controls and the progress keep the middle, between sides that
	// share what is left, as up to 1.2.12: in 1.3.0 the song took a fixed
	// share with the counts beside its heart, which squeezed the progress
	// and pushed the controls off center. The counts sit in notches of the
	// icons now, and a compact bar keeps them in the tooltips.
	// The song side keeps its cover, a readable title (96), the heart and
	// the comments. The queue always sits with the tools on the other side.
	const toolIcon, toolGap = 18, 4
	const toolButton = toolIcon + 16 // icon and the padding of roundButton
	// What the tools draw in their room: 16 in a 2-point stroke (crisp),
	// sharp on a screen at 150 %, as heavy as 18 in 1.75.
	const toolGlyph = 16
	gap := float32(20)
	tools := float32(6*toolButton + 5*toolGap)
	songMin := 48 + 12 + 96 + 2*(countSlot(16, true)+4)
	if compact {
		gap = 12
		tools = 4*toolButton + 3*toolGap // translation, the queue, the speaker, the details
		songMin = 48 + 12 + 96 + 2*(countSlot(16, false)+4)
	}
	if a.inTogether() {
		// The two of the room, before the tools (togetherAvatars).
		tools += togetherAvatarsWidth(toolIcon+2) + toolGap
	}
	// Sides of one width keep the controls centered when that leaves the
	// middle a long progress; short of it, the sides keep only what they
	// need and the middle takes the rest, off center but longest.
	middle := min(float32(600), max(available*0.45, barCenteredMiddle))
	centered := available-2*gap-2*max(songMin, tools) >= barCenteredMiddle
	sideGrow := float32(1)
	if centered {
		middle = min(middle, available-2*gap-2*max(songMin, tools))
	} else {
		middle, sideGrow = 160, 0
	}
	bar := ui.Row().Style(style.Position(style.Absolute), style.Gap(gap), style.Align(style.Center))
	// Where the bar is, read once it is laid out.
	barSz := bar.Size()
	ui.Watch(func() ui.Size { return barSz.Get() }, func(sz, _ ui.Size) {
		if sz.Width > 0 {
			a.barBox = bar.Bounds()
		}
	})
	if floats {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		bar.Style(style.Left(glassBarSide), style.Right(glassBarSide), style.Bottom(glassBarFoot), style.Height(glassH), style.Padding(0, 20, 0, glassBarInset), style.Radius(glassH/2), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 24, Spread: -6, Color: style.RGBA(0, 0, 0, 0.3)}))
		// The bar's material is bound live: a glass choice made in the
		// settings (LiquidGlass, BarFrost, GlobalGlass, opaque) must
		// re-material this bar, made once, at once. The plain fill
		// plainPane sets is the nil material's Background, and
		// barMaterialFunc yields nil with playerGlass off, so it shows
		// then; with glass on, the material paints over it.
		a.plainPane(bar, false)
		bar.MaterialFunc(a.barMaterialFunc(p.dark))
	} else {
		// TODO(mygo 1.0): .PaddingX is an attribute now: put s.PaddingX(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		bar.Style(style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight), style.PaddingX(20))
	}
	bar.Children(func() {
		// What plays, with the heart and the comments.
		// TODO(mygo 1.0): .MinWidth(songMin) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("song-info").Style(style.Grow(sideGrow), style.Basis(0), style.MinWidth(songMin), style.Gap(4), style.Align(style.Center), style.Opacity(foreground)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if tr == nil {
				ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(48), style.Height(48), style.Radius(cover), style.Background(p.hover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(iconNote).Style(style.Width(18), style.Height(18), style.TextColor(faint))
					})
					// TODO(mygo 1.0): .TextColor(muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("未在播放").Style(style.FontSize(13), style.TextColor(muted))
				})
				return
			}
			info := ui.ButtonBase().Key("info").Style(style.Grow(1), style.Gap(12), style.Align(style.Center), style.MinWidth(0)).FocusRing(false).Label("打开正在播放")
			hovered := ui.NewSignal(false)
			info.OnHover(hovered.Set)
			info.Children(func() {
				art := ui.Box().Style(style.Width(48), style.Height(48), style.NoShrink(true)).Label("播放栏封面")
				// Its menu makes the cover clickable, which takes the click
				// from info: it opens Now Playing itself.
				a.coverContext(art, tr)
				art.OnClick(func() {
					a.nowPlaying.Set(true)
				})
				artSize := art.Size()
				ui.Watch(func() ui.Size { return artSize.Get() }, func(sz, _ ui.Size) {
					if sz.Width > 0 {
						a.barSpot.cover = art.Bounds()
					}
				})
				a.lifted(art)
				art.Children(func() {
					// Another song's comes in over the last one's.
					var shown ui.Element
					if spinning {
						shown = a.barDisc(tr, 48, discFrame)
					} else {
						// TODO(mygo 1.0): cover no longer takes a context: give the key to the element it makes with .Key
						shown = a.cover(tr.Album.PicURL, 120, 48, cover)
					}
					// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
					// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
					shown.Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: p.cardShade})).
						Style(appear(motionPane, false, &motion{Scale: 0.9}, &motion{Scale: 0.9})...)
					ui.Show(hovered, func() {
						ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(cover), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35)), style.TextColor(style.RGB(255, 255, 255))).Children(func() {
							ui.Icon(iconDown).Style(style.Width(18), style.Height(18), style.Rotate(180))
						})
					})
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					// TODO(mygo 1.0): marqueeLine no longer takes a context: give the key to the element it makes with .Key
					line, title := a.marqueeLine("bar-title", tr.Name, 13.5, 600, 0)
					line.Label("播放栏歌名").Tooltip(tr.Name).
						Style(appear(motionPane, false, &motion{Y: 10}, &motion{Y: -10})...)
					titleSize := title.Size()
					ui.Watch(func() ui.Size { return titleSize.Get() }, func(sz, _ ui.Size) {
						if sz.Width > 0 {
							a.barSpot.title = title.Bounds()
						}
					})
					if a.npTitleFlying() {
						title.Style(ui.LiveOpacity(float32(0)))
					}
					// What it is waiting on shows in place of the artists,
					// made again as playing syncs (playRev): the bar
					// itself is not, so what floats over it (the queue
					// popover, a menu) is not rebuilt under the pointer.
					ui.DynamicOn(func() subKey {
						return subKey{a.playRevSig().Get(), a.picked.id == tr.ID, pl.Loading(), pl.Err()}
					}, func(k subKey) {
						var sub string
						color := muted
						switch {
						case k.picked:
							sub = a.picked.heard
						case k.loading:
							sub = "正在缓冲…"
						case k.err != "":
							sub, color = k.err, p.accent
						}
						if sub == "" {
							a.artistLinks(tr, muted, p.text).Style(style.FontSize(12), style.SingleLine(true)).Label("播放栏歌手").Tooltip(tr.ArtistNames())
						} else {
							ui.Text(sub).Style(style.FontSize(12), style.TextColor(color), style.SingleLine(true))
						}
					})
				})
			})
			// TODO(mygo 1.0): this handler changes a.nowPlaying.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			info.OnClick(func() {
				a.nowPlaying.Set(true)
			})
			// Each in a slot of one width, so that they stand at even
			// steps; roomy, the counts sit in notches of their icons.
			// TODO(mygo 1.0): countedHeart no longer takes a context: give the key to the element it makes with .Key
			a.countedHeart(tr, 16, muted, !compact).Style(style.NoShrink(true))
			// TODO(mygo 1.0): barCommentButton no longer takes a context: give the key to the element it makes with .Key
			a.barCommentButton(tr, 16, muted, !compact).Style(style.NoShrink(true))
		})

		// Controls over the progress.
		// TODO(mygo 1.0): .Width(middle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("transport").Style(style.Width(middle), style.Grow(1-sideGrow), style.NoShrink(true), style.Gap(0), style.Align(style.Stretch), style.Opacity(foreground)).Children(func() {
			a.playFlies = a.lifted
			a.transportRow(p.text, muted, p.accent, 21, noMode)
			a.playFlies = nil
			a.barSpot.play = a.playSpot
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if tr == nil {
				// Nothing to show the progress of: what to do, where the
				// times and an empty bar said 0:00 of nothing.
				ui.Row().Style(style.Height(14), style.Margin(-4, 0, 0, 0), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("从左侧挑一张歌单，或搜索一首歌开始播放").Style(style.FontSize(10.5), style.TextColor(faint), style.SingleLine(true))
				})
				return
			}
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(-4, 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(func() string {
					playerTick.Get()
					return clock(pl.Position())
				}).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(faint), style.Width(34), style.TextAlign(style.End))
				// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
				scrub := a.scrubber(&a.barScrub, track, p.text.Alpha(0.75), 14, p.accent).Style(style.Grow(1))
				scrubSize := scrub.Size()
				ui.Watch(func() ui.Size { return scrubSize.Get() }, func(sz, _ ui.Size) {
					if sz.Width > 0 {
						a.barSpot.scrub = scrub.Bounds()
					}
				})
				a.barSpot.radius, a.barSpot.track, a.barSpot.fill, a.barSpot.smoke = cover, track, p.text.Alpha(0.75), p.accent
				a.lifted(scrub)
				// TODO(mygo 1.0): .TextColor(faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(clock(pl.Duration())).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(faint), style.Width(34))
			})
		})

		// The floating windows, the volume, and the song's details.
		ui.Row().Key("bar-tools").Style(style.Grow(sideGrow), style.Basis(0), style.MinWidth(tools), style.Justify(style.End), style.Align(style.Center), style.Gap(toolGap), style.Opacity(foreground)).Children(func() {
			if a.inTogether() {
				// In a room, the two, first: what opens it.
				// TODO(mygo 1.0): togetherAvatars no longer takes a context: give the key to the element it makes with .Key
				a.togetherAvatars(toolIcon+2, p.text, p.bg)
			}
			if !compact {
				// Lit while the desktop lyrics show, in a binding
				// as the translation button's: built with the
				// colour, it kept its first through every toggle.
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				deskBtn := iconButton(crisp(iconSubtitles), toolGlyph, muted, "桌面歌词").Style(style.Width(toolButton), style.Height(toolButton), style.TextColor(func() style.Color {
					_ = a.settingsRev.Get()
					if a.settings.DeskLyrics {
						return p.accent
					}
					return muted
				}))
				a.deskBtn = deskBtn.LayoutBounds()
				deskBtn.OnClick(func() {
					a.toggleDeskLyrics()
				})
			}
			// The song's translation under each line of its lyrics, lit
			// while it shows: Now Playing's and the desktop lyrics'.
			// The lit colour follows the setting in a binding, where
			// the button built with it from the build's value kept
			// its first colour through every later change.
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(crisp(iconTranslate), toolGlyph, muted, "歌词翻译").Style(style.Width(toolButton), style.Height(toolButton), style.TextColor(func() style.Color {
				_ = a.settingsRev.Get()
				if a.settings.LyricTrans {
					return p.accent
				}
				return muted
			})).OnClick(func() {
				a.toggleLyricTrans()
			})
			if !compact && tr != nil && tr.ProgramID == 0 && tr.ID > 0 {
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				add := iconButton(crisp(iconBarAdd), toolGlyph, muted, "添加到歌单").Style(style.Width(toolButton), style.Height(toolButton))
				add.OnClick(func() {
					a.addToPlaylistMenu(add, tr)
				})
			}
			a.queueButton(muted, toolGlyph)
			a.volumeButton(p.text.Alpha(0.75), toolGlyph)
			if tr != nil {
				if compact {
					// TODO(mygo 1.0): songMenuLabeled no longer takes a context: give the key to the element it makes with .Key
					a.songMenuLabeled(tr, false, toolGlyph, muted, "歌曲详情", func() []menuAction { return a.compactPlayerActions(tr) }).Style(style.Width(toolButton), style.Height(toolButton))
				} else {
					// TODO(mygo 1.0): songMenuLabeled no longer takes a context: give the key to the element it makes with .Key
					a.songMenuLabeled(tr, false, toolGlyph, muted, "歌曲详情", nil).Style(style.Width(toolButton), style.Height(toolButton))
				}
			}
		})
	})
}
