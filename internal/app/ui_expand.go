package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// How things move across the app: three speeds, for one hand. What follows
// the pointer is on a spring, which keeps going as it is turned; the rest are
// on a curve that ends at rest, for nothing to land with speed left, overshoot
// what it lands on, or creep over its last pixels one at a time.
var (
	motionEase = ui.CubicBezier(0.22, 0.8, 0.24, 1)
	motionFast = ui.Animation{Spring: ui.SpringOptions{Duration: 200 * time.Millisecond}} // what follows the pointer
	motionPane = ui.Animation{Duration: 280 * time.Millisecond, Ease: motionEase}         // what comes over the app
	motionPage = ui.Animation{Duration: 340 * time.Millisecond, Ease: motionEase}         // what changes the view
)

// How much the app moves (settings.Motion).
const (
	motionOff = iota
	motionLite
	motionFull
)

// motionLevel is how much the app moves: not at all while the system asks
// for less motion.
func (a *app) motionLevel() int {
	c := ui.Current()
	switch {
	case c.Preferences().ReduceMotion || a.settings.Motion == "off":
		return motionOff
	case a.settings.Motion == "lite":
		return motionLite
	}
	return motionFull
}

// motionNow is motionLevel from the window's kept context, for
// bindings layout evaluates without a current one.
func (a *app) motionNow() int {
	if a.mainC == nil {
		return a.motion
	}
	switch {
	case a.mainC.Preferences().ReduceMotion || a.settings.Motion == "off":
		return motionOff
	case a.settings.Motion == "lite":
		return motionLite
	}
	return motionFull
}

// A flightSpot is where what stays through Now Playing opening is, and how it
// looks there: in the bar it grows out of, and in the view it grows into.
type flightSpot struct {
	cover, title, scrub, play ui.Rect
	radius                    float32     // of the cover
	tilt                      ui.Point    // the cover's current depth tilt
	glare                     ui.Point    // the cover's current glare center
	shine                     float32     // the cover's current glare opacity
	track, fill, smoke        style.Color // of the progress
}

// lerpRect is the rectangle k of the way from a to b.
func lerpRect(a, b ui.Rect, k float32) ui.Rect {
	return ui.Rect{X: lerp(a.X, b.X, k), Y: lerp(a.Y, b.Y, k), W: lerp(a.W, b.W, k), H: lerp(a.H, b.H, k)}
}

// easeRange is 0 up to from and 1 from to, smoothly between.
func easeRange(k, from, to float32) float32 {
	t := clamp01((k - from) / (to - from))
	return t * t * (3 - 2*t)
}

// What stays goes over to what flies, and back, within the last half a percent of
// the way at either end, where the two are a few pixels apart: any sooner, and
// both show, side by side. The last thousandth is where they are one.
const (
	flightEnd   = 0.005
	flightTouch = 0.001
	// coverEnd is where the cover's own flight begins and ends: within it the
	// two covers are so near that it holds at one, for no edge to show as
	// the other takes over. Wider than the rest: the first frame of a
	// transition already moves the animation a few percent.
	coverEnd = 0.05
)

// npFlying reports whether what stays is on its way, drawn by flights.
func (a *app) npFlying() bool {
	return a.motion == motionFull && a.npK > 0 && a.npK < 1 && a.barSpot.cover.W > 0 && a.npSpot.cover.W > 0
}

// npTitleFlying reports whether flights owns the song title this frame.
// Antialiased glyphs thicken and flash if both the flying title and the
// resting title paint over each other during the handover, so ownership
// switches cleanly where the two coincide.
func (a *app) npTitleFlying() bool {
	return a.npTitleAt(a.npK)
}

// npTitleAt is npTitleFlying at k, for a binding to read as it paints.
func (a *app) npTitleAt(k float32) bool {
	return a.motion == motionFull && k > flightTouch && k < 1-flightTouch && a.barSpot.cover.W > 0 && a.npSpot.cover.W > 0 && a.barSpot.title.W > 0 && a.npSpot.title.W > 0
}

// npTitleLive is whether the flight draws the title as it is now, followed
// in a binding rather than read once as the view is made.
func (a *app) npTitleLive() bool {
	k := a.npK
	if a.npAnim != nil {
		k = clamp01(a.npAnim.Get())
	}
	return a.npTitleAt(k)
}

// flights draws what stays through Now Playing opening, at k of the way from
// the bar, over the view: the cover, the title, the progress and the play
// button. They are the same things going somewhere else, which is what ties
// the view to the bar it grew from: as those of the bar leave it, and until
// those of the view are there, they are all there is of them. So they look
// at either end as what they take over from does.
func (a *app) flights(tr *netease.Track, k float32) {
	c := ui.Current()
	if k < 0.99 {
		// Landing, the cover's own shadow takes over.
		a.npFlightShadow(k)
	}
	if !a.npFlying() {
		return
	}
	from, to := a.barSpot, a.npSpot
	// Match Now Playing's dark backdrop fade-in (easeRange(k, 0, 0.3)) so the
	// title and play button reach white as soon as the backdrop is opaque,
	// instead of shifting from gray to white after arriving in the view.
	ink := a.pal.text.Mix(white, easeRange(k, 0, 0.3))
	shown := easeRange(k, 0, flightTouch) * (1 - easeRange(k, 1-flightTouch, 1))
	// The cover stands smaller while paused, and larger under the pointer.
	s := a.npCoverScale
	land := to.cover
	land = ui.Rect{X: land.X + land.W*(1-s)/2, Y: land.Y + land.H*(1-s)/2, W: land.W * s, H: land.H * s}
	// At either end it is exactly the cover it takes over from or hands
	// back to, for no edge of one to show beside the other.
	ck := easeRange(k, coverEnd, 1-coverEnd)
	cover := lerpRect(from.cover, land, ck)
	if ck >= 1 {
		cover = land
	} else if ck <= 0 {
		cover = from.cover
	}
	radius := lerp(from.radius, to.radius, ck)
	if ck >= 1 {
		radius = to.radius
	} else if ck <= 0 {
		radius = from.radius
	}
	bmp := bitmap(a.art.get(netease.Sized(tr.Album.PicURL, 600), true))
	if bmp == nil {
		bmp = bitmap(a.art.get(netease.Sized(tr.Album.PicURL, 120), false))
	}
	box := ui.Box().Key("fly-cover").Style(style.Position(style.Absolute), style.Left(cover.X), style.Top(cover.Y), style.Width(cover.W), style.Height(cover.H), style.Radius(radius), style.Opacity(shown)).PassThrough(true)
	if a.spins() {
		// Unwinding the short way, from however the record stood.
		box.Style(style.Rotate(float32(math.Remainder(float64(a.spin.at(c.Now())), 360)) * (1 - k)))
	}
	if tx, ty := to.tilt.X*ck, to.tilt.Y*ck; math.Abs(float64(tx))+math.Abs(float64(ty)) > 0.05 {
		box.Style(style.RotateX(tx), style.RotateY(ty), style.Perspective(900))
	}
	if bmp == nil {
		box.Style(style.Background(white.Alpha(0.08)))
	}
	box.Children(func() {
		artImage(bmp, radius)
		if glare := to.shine * ck; glare > 0.01 && to.cover.W > 0 && to.cover.H > 0 {
			drawCoverGlare(
				func() float32 { return to.glare.X * cover.W / to.cover.W },
				func() float32 { return to.glare.Y * cover.H / to.cover.H },
				radius,
				func() float32 { return glare },
			)
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.npTitleFlying() {
		t := lerpRect(from.title, to.title, k)
		s := lerp(13.5/22, 1, k)
		// As wide as it is where it is, for it to break off as it does there.
		weight := 700
		if k < 0.3 {
			weight = 600
		}
		ui.Text(tr.Name).Key("fly-title").PassThrough(true).Style(style.Position(style.Absolute), style.Left(t.X), style.Top(t.Y), style.Width(t.W/s), style.FontSize(22), style.FontWeight(weight), style.LetterSpacing(lerp(0, -0.3, k)), style.SingleLine(true), style.TextColor(ink), style.Origin(0, 0), style.Scale(s),
			// Gone as the title at rest takes over, followed as it paints:
			// this tree is made a step of the flight at a time, and its
			// last step is not the end of it.
			style.Opacity(func() float32 {
				if a.npTitleLive() {
					return 1
				}
				return 0
			}))
	}
	if to.scrub.W > 0 {
		// The gray track keeps the playback view's color throughout its flight.
		a.flyScrub(lerpRect(from.scrub, to.scrub, k), to.track, from.fill.Mix(to.fill, k), from.smoke.Mix(to.smoke, k), k, shown)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if to.play.W > 0 {
		r := lerpRect(from.play, to.play, k)
		icon := iconPlay
		if a.pl.Playing() {
			icon = iconPause
		}
		// A round button has its icon 8 DIPs in, whatever its size.
		ui.Icon(icon).Key("fly-play").PassThrough(true).Style(style.Position(style.Absolute), style.Left(r.X+8), style.Top(r.Y+8), style.Width(r.W-16), style.Height(r.H-16), style.TextColor(ink), style.Opacity(shown))
	}
}

// npFlightShadow owns the shadow for the whole flight, independently of the
// two images fading into one another. Keep its pose alive even at rest, so a
// pause or hover spring has the same history as the real cover's pose. At the
// endpoint its caster, tilt and scaled shadow meet that original cover exactly.
func (a *app) npFlightShadow(k float32) {
	c := ui.Current()
	from, to, s := a.barSpot, a.npSpot, a.npCoverScale
	if from.cover.W <= 0 || to.cover.W <= 0 || s <= 0 {
		return
	}
	// Scaling this caster by s follows the image's existing flight rectangle.
	start := from.cover
	start = ui.Rect{X: start.X + start.W*(1-1/s)/2, Y: start.Y + start.H*(1-1/s)/2, W: start.W / s, H: start.H / s}
	r := lerpRect(start, to.cover, k)
	opacity := b2f(a.npFlying())
	if !a.npOpen {
		// Closing, the cover at rest keeps its shadow until this one has
		// come to match it.
		opacity *= 1 - easeRange(k, coverEnd, 0.99)
	}
	shadow := ui.Box().Key("fly-cover-shadow").Style(style.Position(style.Absolute), style.Left(r.X), style.Top(r.Y), style.Width(r.W), style.Height(r.H), style.Radius(lerp(from.radius/s, 14, k)), style.Opacity(opacity), style.Shadow(style.BoxShadow{X: 0, Y: 30, Blur: 60, Spread: -12, Color: style.RGBA(0, 0, 0, 0.55)})).PassThrough(true)

	pose := style.Transform{Scale: s}
	if a.spins() {
		pose.Rotate = float32(math.Remainder(float64(a.spin.at(c.Now())), 360)) * (1 - k)
	}
	if tx, ty := to.tilt.X*k, to.tilt.Y*k; math.Abs(float64(tx))+math.Abs(float64(ty)) > 0.05 {
		pose.RotateX, pose.RotateY, pose.Perspective = tx, ty, 900
	}
	shadow.Style(style.Pose(pose), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}}}))
}

// flyScrub draws the progress on its way at r, as a scrubber draws it,
// choruses and all: they go with it from the player bar to Now Playing and
// back, stretching as it does, rather than leave with the bar and show up
// on Now Playing once it is there (#94).
func (a *app) flyScrub(r ui.Rect, track, fill, smoke style.Color, k, shown float32) {
	c := ui.Current()
	track = flyScrubTrack(track, k)
	pl, st := a.pl, &a.npScrub
	dur := pl.Duration().Seconds()
	choruses, chorusSince := a.choruses(c.Now())
	at := float32(0)
	if dur > 0 {
		at = float32(pl.Position().Seconds() / dur)
	}
	smoking := float32(0)
	if a.settings.Smoke && pl.Playing() && !pl.Loading() {
		smoking = 1
	}
	ui.Box().Key("fly-scrub").PassThrough(true).Style(style.Position(style.Absolute), style.Left(r.X), style.Top(r.Y), style.Width(r.W), style.Height(r.H), style.Opacity(shown)).Draw(func(p *ui.Painter, b ui.Rect) {
		// Where the flight is now, not as the view was made: it paints
		// each frame of it.
		live := k
		if a.npAnim != nil {
			live = a.npAnim.Get()
		}
		if a.npAnim != nil && !a.npAnim.Settled() {
			p.AnimationFrame()
		}
		const thick = 4
		y := b.Y + (b.H-thick)/2
		head, cy := b.X+b.W*at, b.Y+b.H/2
		p.Fill(ui.Rect{X: b.X, Y: y, W: b.W, H: thick}, track, thick/2)
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: b.X, Y: y, W: b.W * float32(got), H: thick}, track, thick/2)
		}
		st.flownChoruses = 0
		if len(choruses) > 0 {
			in := a.chorusAlpha(chorusSince, p.Now())
			if in < 1 {
				p.AnimationFrame()
			}
			in *= flyChorusIn(live, 0.34*in) // drawChorus washes at 0.34 of in
			for _, ch := range choruses {
				if x0, x1, ok := chorusSpan(ch, b.X, b.W, dur); ok {
					drawChorus(p, x0, x1, y, thick, chorusColor(fill, smoke), in, 0)
					st.flownChoruses++
				}
			}
		}
		played := ui.Rect{X: b.X, Y: y, W: max(thick, head-b.X), H: thick}
		if st.lamp {
			drawBarGlow(p, played, cy, a.glowColor, a.glowGain()*k)
		}
		if smoking > 0 {
			lv, live := pl.Levels()
			st.level.step(p.Now(), lv, live)
			drawStreak(p, played, head, cy, thick, st.level.group(0, 6), fill, smoke, smoking)
		} else {
			p.Fill(played, fill, thick/2)
		}
	})
}

// flyScrubTrack hands the gray track to the real scrubber before the flight
// fades. Alpha-over must stay at a, not rise to a+a*(1-a) as both tracks show:
// a*land + flight*(1-a*land) = a. The played fill keeps its original fade.
func flyScrubTrack(track style.Color, k float32) style.Color {
	land := easeRange(k, 1-flightEnd, 1-flightTouch)
	if land == 1 {
		return track.Alpha(0)
	}
	return track.Alpha((1 - land) / (1 - float32(track.A)/255*land))
}

// flyChorusIn keeps the choruses of the flight, a faint, as faint as they
// are while the scrubber at either end, which draws them too, takes over:
// the two together make a, not more, as flyScrubTrack keeps the track.
func flyChorusIn(k, a float32) float32 {
	land := max(easeRange(k, 1-flightEnd, 1-flightTouch), 1-easeRange(k, flightTouch, flightEnd))
	if land >= 1 {
		return 0
	}
	return (1 - land) / (1 - a*land)
}

// flown hides e, what stays in the view, until the flight that draws it is
// about to land on it.
func (a *app) flown(e ui.Element) {
	if a.npFlying() {
		e.Style(ui.LiveOpacity(easeRange(a.npK, 1-flightEnd, 1-flightTouch)))
	}
}

// lifted hides e, what stays in the bar, once the flight that draws it has
// lifted off it, and until it is about to land on it again.
func (a *app) lifted(e ui.Element) {
	if a.npFlying() {
		e.Style(ui.LiveOpacity(1 - easeRange(a.npK, flightTouch, flightEnd)))
	}
}

// pageLevel is how deep a page is: those of the sidebar, and what opens from
// them.
func pageLevel(r route) int {
	switch r.page {
	case pagePlaylist, pageArtist, pageAlbum, pageUser, pagePodcast, pageStyle, pageHistoryDaily:
		return 1
	}
	return 0
}

// pageMotion moves a page as it comes and goes: in further or back out the
// way it went, a little, and across with a small rise, which is all a change
// made many times over should take.
func (a *app) pageMotion(page ui.Element) {
	if a.motionLevel() == motionOff {
		return
	}
	// With no exit: two pages showing through each other read as neither.
	// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	in := &motion{}
	// Under a cover flying to it, the page stays where the cover lands.
	if a.motionLevel() == motionFull && a.flight.url == "" {
		switch {
		case a.pageDir > 0:
			in.X = 34
		case a.pageDir < 0:
			in.X = -24
		default:
			in.Y = 10
		}
	}
	// Its size follows the window and the comments' drawer at once: eased
	// again, the page ran behind the drawer it makes room for.
	page.Style(appear(motionPage, true, in, nil)...)
}

// scalingBody holds what is in a dialog's panel. While the panel grows in,
// it is painted once into a layer that the panel's scale only moves: the
// clips of the scrolling, rounded and inset parts under a scale were drawn
// on the CPU at every frame, and opening the settings stuttered (#20). The
// panel keeps its glass, which sees through as it goes. Flying out of what
// opened it, the content shows once the glass has come some way.
func (a *app) scalingBody(fn func()) {
	body := ui.Column().Key("scaling-body").Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch))
	if kAnim := a.dialogKAnim; kAnim != nil {
		// Cached only while the panel grows (in or out): at rest
		// its text is painted as text, not sampled from the layer
		// the growth kept.
		body.Cache()
		ui.Watch(kAnim.Get, func(k, _ float32) {
			body.Cache(k < 0.999)
		})
		if a.dialogFlying {
			body.Style(ui.LiveOpacity(func() float32 { return smoothstep(0.15, 0.6, kAnim.Get()) }))
		}
	} else if a.dialogScaling {
		body.Cache()
	}
	body.Children(fn)
}

// dialog is DialogBase coming and going. A panel is as new as the backdrop it
// is on, and a Transition moves only what appears in a parent that was there,
// so a dialog's Enter and Exit never show: it moves by hand. The backdrop fades
// by its color, dim at most, not its opacity: that would take the panel with
// it, whose glass would see nothing through it until the last frame.
func (a *app) dialog(key string, dim float32, open *ui.Signal[bool], fn func(panel ui.Element)) {
	a.dialogProgress(key, dim, open, func(panel ui.Element, _ float32, _ bool) { fn(panel) })
}

// Progress belongs to the same channel that paints the dialog. The result
// reports whether the panel was built, including during its exit. A dialog
// opened from a control (growFrom with its key) flies out of it, its glass
// growing as it goes, and back into it as it closes.
func (a *app) dialogProgress(key string, dim float32, open *ui.Signal[bool], fn func(panel ui.Element, progress float32, dismissed bool)) bool {
	if open == nil {
		return false // no state to open it with: it cannot be open
	}
	// Made again as it opens or closes: the view runs once.
	built := false
	ui.DynamicOn(open.Get, func(o bool) { built = a.dialogProgressAt(key, dim, o, open, fn) })
	return built
}

// dialogProgressAt is dialogProgress for the pane key, open or not.
func (a *app) dialogProgressAt(key string, dim float32, open bool, openSig *ui.Signal[bool], fn func(panel ui.Element, progress float32, dismissed bool)) bool {
	from, fromR, fly := a.growSource(key, open)
	fly = fly && a.motion == motionFull
	// One animated value, grown whichever way, which the pane's look binds
	// to: read once, it would stop at its first frame.
	k := a.growK(key, open, growOpen)
	kAnim := a.growKeep(key).kAnim
	// Kept across the builds that animate it: made anew, a closing dialog
	// would come back live. Whether it was open is noted even when this
	// build makes nothing (closed and settled): skipped, wasOpen would
	// still say open at the next opening, shown would never be set
	// again, and the dialog would stay gone.
	g := a.growKeep(key)
	wasOpen := g.wasOpen
	g.wasOpen = open
	if kAnim != nil {
		// Keeping where the value got to, for the next build to start
		// from there: bindings read it as it moves, builds do not.
		ui.Watch(kAnim.Get, func(v, _ float32) { g.kLast = v })
	}
	if k <= 0 && !open || fly && k <= growGone && !open {
		return false
	}
	// dialogsUp counts the dialogs whose layer stands, for the seek
	// keys: counted as one comes up and let go as its layer goes (the
	// watch below), not per build. A view made again resets the count
	// in viewNow, and a dialog whose layer stands counts again here.
	if g.shownSig == nil {
		g.shownSig = ui.NewSignal(true)
		a.dialogsUp++
		g.counted = true
	} else if g.shownSig.Peek() && !g.counted {
		// A view made again reset the count: this dialog's layer
		// stands, so it counts again.
		a.dialogsUp++
		g.counted = true
	} else if open && !wasOpen && !g.shownSig.Peek() {
		a.dialogsUp++
		g.counted = true
	}
	if open && !wasOpen {
		g.shownSig.Set(true)
	}
	shown := g.shownSig
	// Only a true-to-false change is the framework dismissing the
	// dialog: registering the watch computes it once with what shown
	// was, and the Set(true) above has not landed yet inside this
	// build, which would read as a dismissal of a dialog just opened.
	ui.Watch(shown.Get, func(v, was bool) {
		if !v && was {
			if g.counted {
				g.counted = false
				if a.dialogsUp > 0 {
					a.dialogsUp--
				}
			}
			if open {
				openSig.Set(false)
				a.redraw()
			}
		}
	})
	// Gone at the end of its exit: the layer is let go, taking the
	// panel with it (a build alone would keep it, made once).
	if kAnim != nil {
		ui.Watch(kAnim.Get, func(k, _ float32) {
			if !open && k <= growGone {
				// The pane's own watch on this value goes with the
				// panel this lets go: what it held is let go here.
				if key == "private-messages" {
					a.privatePresentationGone()
				}
				shown.Set(false)
			}
		})
	}
	ui.DialogBase(shown, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(func() style.Color {
			kk := k
			if kAnim != nil {
				kk = kAnim.Get()
			}
			return style.RGBA(0, 0, 0, dim*clamp01(kk))
		}))
		// The look follows the growth's animated value in its bindings:
		// opacity, scale and the backdrop's shade. Read at the build
		// they would stop at their first frame, the panel having no
		// box yet then either.
		a.dialogScaling = k < 1 && a.motion == motionFull || fly && (k < 0.999 || k > 1.001)
		a.dialogFlying, a.dialogFlyK = fly, k
		prevKAnim := a.dialogKAnim
		a.dialogKAnim = kAnim
		fn(panel, clamp01(k), !shown.Peek())
		a.dialogKAnim = prevKAnim
		a.dialogScaling, a.dialogFlying = false, false
		if fly {
			flyPanel(panel, from, fromR, k, kAnim, open)
		} else {
			a.stylePaneProgress(panel, k, kAnim)
		}
	})

	return true
}

// flyPanel moves panel, k of the way out of from, rounded by fromR: scaled
// from the size that covers from to its own, its middle from from's to its
// place, its corners as round as from's at the start, its glass coming in
// first. The growth and the panel's box are read as it paints: a panel
// opening has no box at the build, and the growth moves after it.
func flyPanel(panel ui.Element, from ui.Rect, fromR, k float32, an *ui.Animated, open bool) {
	now := func() float32 {
		if an != nil {
			return an.Get()
		}
		return k
	}
	// Before its box or grown, nothing moves it; a panel opening
	// has no box at the build, so the box is followed, not read once.
	// The binding reads the panel's size, as growInside does.
	sz := panel.Size()
	at := func() (full ui.Rect, kk float32) {
		_ = sz.Get()
		full = panel.LayoutBounds()
		return full, now()
	}
	panel.Style(ui.LivePose(func() style.Transform {
		full, kk := at()
		if full.W <= 0 || full.H <= 0 || kk >= 1 {
			return style.Transform{}
		}
		s0 := min(max(from.W/full.W, from.H/full.H, 0.06), 1)
		s := lerp(s0, 1, clamp01(kk))
		t := 1 - clamp01(kk)
		return style.Transform{
			Scale:   s,
			X:       (from.X + from.W/2 - full.X - full.W/2) * t,
			Y:       (from.Y + from.H/2 - full.Y - full.H/2) * t,
			OriginX: style.Frac(0.5),
			OriginY: style.Frac(0.5),
		}
	}))
	// The corners as round, on screen, as from's, then the panel's own.
	panel.Style(style.Dynamic(func() style.Attr {
		full, kk0 := at()
		kk := clamp01(kk0)
		if full.W <= 0 || full.H <= 0 || kk >= 1 {
			return style.Attr{}
		}
		s0 := min(max(from.W/full.W, from.H/full.H, 0.06), 1)
		s := lerp(s0, 1, kk)
		if s >= 1 {
			return style.Attr{}
		}
		r := lerp(fromR, 26, kk) / s
		return style.Radius(min(r, min(full.W, full.H)/2))
	}))
	// Opening, it shows at once, a chip of glass over what opened it, for
	// the click to be answered as the panel's first frame is drawn; going,
	// it fades out of sight as it reaches it. Before its box: nothing.
	panel.Style(ui.LiveOpacity(func() float32 {
		full, kk := at()
		if full.W <= 0 {
			return 0
		}
		f := smoothstep(0, 0.2, kk)
		if open {
			f = 0.35 + 0.65*f
		}
		return f
	}))
}

// animAt is the animated value kept at key of the app, going to v along
// anim: made once, it moves on as frames come, and the styles bound to it
// follow. The app's own, so a pane left open in one window is not open in
// another.
func (a *app) animAt(key string, v float32, anim ui.Animation) *ui.Animated {
	if a.paneAnims == nil {
		a.paneAnims = map[string]*ui.Animated{}
	}
	an := a.paneAnims[key]
	if an == nil {
		an = ui.NewAnimated(v, anim)
		a.paneAnims[key] = an
	}
	an.Animate(v, anim)
	return an
}

func (a *app) paneProgress(key string, open bool, again ...bool) float32 {
	if a.motion == motionOff {
		return b2f(open)
	}
	if len(again) > 0 && again[0] {
		if an := a.paneAnims[key]; an != nil {
			an.Jump(0) // opening again, from closed, not where it was left
		}
	}
	return clamp01(a.animAt(key, b2f(open), motionPane).Get())
}

func (a *app) stylePaneProgress(panel ui.Element, k float32, an *ui.Animated) {
	if an != nil {
		// Follows the value as it moves. All but grown it is opaque: at
		// 0.99 a group's opacity lets what is behind the panel bleed a
		// percent through, where the panel alone should show.
		panel.Style(ui.LiveOpacity(func() float32 {
			v := an.Get()
			if v >= 0.99 {
				return 1
			}
			return v
		}))
		if a.motion == motionFull {
			panel.Style(style.Scale(func() float32 { return lerp(0.92, 1, an.Get()) }))
		}
		return
	}
	if k < 1 {
		panel.Style(ui.LiveOpacity(k))
		if a.motion == motionFull {
			panel.Style(style.Scale(lerp(0.92, 1, k)))
		}
	}
}

// A coverFlight is a cover on its way from a card to the page it opens, or
// back. It is drawn over the window, for a Match doesn't fly to an element of a
// new page.
type coverFlight struct {
	url        string
	from, to   ui.Rect
	rFrom, rTo float32   // its corners there, 14 if unset
	back       bool      // it is going back to its card
	asked      time.Time // when it was clicked
	at         time.Time // when its way began, the page laid out
	here       bool      // this frame's page has a place for it
}

// A cardOrigin is the card a page was opened from, for going back to it.
type cardOrigin struct {
	route  route
	url    string
	y      float32 // how far its page was scrolled
	radius float32
}

// startCoverFlight sends fl flying, making the flight's view as it goes.
func (a *app) startCoverFlight(fl coverFlight) {
	a.flight = fl
	a.landed.Set(false)
	if a.flightRev != nil {
		a.flightRev.Set(a.flightRev.Get() + 1)
	}
}

// flyFrom sends a cover from its card, at from, to the page about to open.
func (a *app) flyFrom(url string, from ui.Rect, radius float32) {
	c := ui.Current()
	a.cameFrom = cardOrigin{route: a.route.Get(), url: url, y: a.pageScroll.Y(), radius: radius}
	if a.motion == motionFull {
		a.startCoverFlight(coverFlight{url: url, from: from, rFrom: radius, asked: c.Now()})
	}
}

// flyBack sends the cover of the page left to the card that opened it, on r,
// if the header it is in shows, and has r come back as it was scrolled.
func (a *app) flyBack(r route) {
	o := a.cameFrom
	if o.route != r || o.url == "" {
		return
	}
	a.cameFrom, a.restoreY = cardOrigin{}, o.y
	if a.motion == motionFull && a.headAt.W > 0 && a.headGone < 160 {
		a.startCoverFlight(coverFlight{url: o.url, from: a.headAt, rTo: o.radius, back: true})
	}
}

// landBack gives a cover going back its card, e, the card of url.
func (a *app) landBack(e ui.Element, url string) {
	if a.flight.back && a.flight.url == url {
		a.landCover(e)
	}
}

// How long a cover takes, and how long it waits for a place to land: a page
// without one, as a podcast's, leaves its cover where it is.
const (
	coverFlightTime = 460 * time.Millisecond
	coverFlightWait = 300 * time.Millisecond
)

// heldCover is the cover of the page opening, known from its card before the
// rest of it has loaded.
func (a *app) heldCover() string {
	if url := a.flight.url; url != "" {
		a.heldRoute, a.heldURL = a.route.Get(), url
		return url
	}
	if a.heldRoute == a.route.Get() {
		return a.heldURL
	}
	return ""
}

// landCover gives the flight of a cover, if there is one, where it lands: e,
// wherever e is by now, which it hides until it has.
func (a *app) landCover(e ui.Element) {
	f := &a.flight
	if f.url == "" {
		return
	}
	// Where it lands is read as it paints, which a body cannot: the box it
	// draws in is the one laid out.
	e.DrawOver(func(p *ui.Painter, _ ui.Rect) {
		// Where it shows, in the window's DIPs: the rect a Draw gets is in
		// the space of the layer it paints in, which a page's transition
		// may paint it into, offset by the room beside the page; the
		// element's bounds are the window's.
		r := e.Bounds()
		if f.url == "" || f.to.W > 0 || r.W <= 0 || r.H <= 0 {
			return
		}
		f.at, f.to = p.Now(), r
		a.landed.Set(true)
	})
	f.here = true
	// The page's cover going takes the flight's place with it.
	ui.OnCleanup(func() { f.here = false })
	// Hidden once the flight has found it, so the two are not shown at
	// once: hidden before, it would not paint, and the flight would never
	// find it.
	e.Style(ui.LiveOpacity(func() float32 {
		if a.landed.Get() {
			return 0
		}
		return 1
	}))
}

// coverFlightView draws the cover on its way, if one is. It draws the frame
// it lands on too, which still hides what it lands on: a drawing advanced by
// a frame loop, which repaints it while it flies.
func (a *app) coverFlightView() {
	// Made as a flight starts, its box not there before.
	ui.DynamicOn(a.flightRev.Get, func(int) { a.coverFlightBox() })
}

// coverFlightBox is the flight's box, drawn while it goes.
func (a *app) coverFlightBox() {
	f := &a.flight
	if f.url == "" {
		return
	}
	bmp := bitmap(a.art.get(netease.Sized(f.url, 600), false))
	if bmp == nil {
		bmp = bitmap(a.art.peek(netease.Sized(f.url, 400)))
	}
	box := ui.Box().Key("cover-flight").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true)
	box.Draw(func(p *ui.Painter, _ ui.Rect) {
		if f.url == "" {
			return
		}
		now := p.Now()
		if f.asked.IsZero() || f.asked.After(now) {
			// Never from the future, by a clock set back or another's time.
			f.asked = now
		}
		k, shown, done := float32(0), float32(1), false
		switch {
		case f.to.W > 0 && !f.here:
			// Its page has gone.
			*f = coverFlight{}
			return
		case f.to.W > 0:
			t := min(float32(now.Sub(f.at))/float32(coverFlightTime), 1)
			k, done = t*t*(3-2*t), t == 1
		case !f.here:
			// Nowhere to land yet: it fades where it was, if that stays so.
			// Not before it was asked: a clock set back would hold it for ever.
			t := min(float32(max(now.Sub(f.asked), 0))/float32(coverFlightWait), 1)
			shown, done = 1-t, t == 1
		}
		r := lerpRect(f.from, f.to, k)
		if f.to.W == 0 {
			r = f.from
		}
		corner := lerp(or14(f.rFrom), or14(f.rTo), k)
		p.Shadow(r, corner, 0, lerp(12, 18, k), lerp(28, 40, k), lerp(-6, -10, k), a.pal.cardShade.Alpha(shown))
		if bmp != nil {
			p.Clip(r, corner, func() {
				p.ImageRegion(bmp, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(shown)})
			})
		}
		if done {
			*f = coverFlight{}
			a.landed.Set(false)
		}
	})
	ui.OnFrame(func(ui.Frame) bool {
		box.Repaint()
		return f.url != ""
	})
}

func or14(r float32) float32 {
	if r == 0 {
		return 14
	}
	return r
}

// A discState is how far the bar's cover has turned. The cover turns as it is
// painted, at the rate of discFrame, and the view isn't built for it: this
// says how far, for that and for the flight out of the bar to start from it.
type discState struct {
	on    bool
	angle float32
	since time.Time
}

// How the cover turns: slowly, in degrees a second, far below a record's 200,
// for what shows on it to stay readable, which a few frames a second keep
// smooth; and how long it takes to stop, in seconds, as music pauses.
const (
	discRate   = 30
	discCoast  = 0.35
	discFrame  = time.Second / 15
	discSmooth = time.Second / 40 // where it is large enough to be looked at
)

// at is how far it has turned by now.
func (s *discState) at(now time.Time) float32 {
	t := now.Sub(s.since).Seconds()
	if s.on {
		return s.angle + discRate*float32(t)
	}
	return s.angle + discRate*discCoast*float32(1-math.Exp(-t/discCoast))
}

// spins reports whether the bar's cover turns.
func (a *app) spins() bool { return a.settings.BarSpin && a.motion == motionFull }

// barDisc is the cover in the bar as a record, which turns as music plays and
// coasts to a stop as it pauses. It is drawn alone, a few times a second, for
// nothing else to be painted for it. Its picture is taken at build:
// while it is still loading the disc is grey, and its arrival --
// the key's signal (artwork.go), which the covers that follow take
// as the others do -- takes the picture then and paints again, so
// it no longer waits to be remade with the bar (TestBarDiscShowsLatePicture).
func (a *app) barDisc(tr *netease.Track, size float32, frame time.Duration) ui.Element {
	c := ui.Current()
	s, now, playing := &a.spin, c.Now(), a.pl.Playing()
	if playing != s.on {
		s.angle, s.since, s.on = s.at(now), now, playing
	}
	key := netease.Sized(tr.Album.PicURL, 120)
	bmp := bitmap(a.art.get(key, false))
	box := ui.Box().Key(tr.ID).Style(style.Width(size), style.Height(size), style.Radius(999))
	in := artIn(bmp)
	if !in {
		box.Style(style.Background(a.pal.hover))
		// Its picture is on its way: the arrival takes it and
		// asks for a frame, as coverBox's group does, rather
		// than leaving the disc grey until it is remade.
		ui.Watch(a.art.keyAt(key).Get, func(_, _ int) {
			if bmp == nil {
				if got := bitmap(a.art.peek(key)); got != nil {
					bmp, in = got, true
					box.Style(style.Background(style.Transparent))
				}
			}
			box.Repaint()
		})
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		now := p.Now()
		if s.on || now.Sub(s.since) < time.Duration(4*discCoast*float64(time.Second)) {
			p.RepaintAfter(frame)
		}
		if bmp == nil {
			// Still loading, or arrived since this disc was made:
			// take it now, rather than waiting for the bar to be
			// remade (the Watch above asks for the same frame).
			if got := bitmap(a.art.peek(key)); got != nil {
				bmp, in = got, true
				box.Style(style.Background(style.Transparent))
			} else {
				return
			}
		}
		p.Clip(r, r.W/2, func() {
			p.Transform(ui.Rotation(s.at(now)).Around(r.X+r.W/2, r.Y+r.H/2), func() {
				p.ImageRegion(bmp, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(b2f(in))})
			})
		})
	})
	return box
}

// pageCover fills a page's header with its cover: the card's, which a cover
// flying here shows, holds its place until the larger one comes in over it.
func (a *app) pageCover(url string) {
	big, small := bitmap(a.art.get(netease.Sized(url, 600), false)), bitmap(a.art.peek(netease.Sized(url, 400)))
	box := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(14))
	in := artIn(big)
	if !in && small == nil {
		box.Style(style.Background(a.pal.hover))
	}
	box.Children(func() {
		if !in {
			artImage(small, 14)
		}
		artImage(big, 14)
	})
}

// navPillMatch is the pill behind the page chosen in the sidebar.
type navPillMatch struct{}

// navRowContent keeps row content above the flat selection tint.
// selected is asked as the row shows, not once as it is made: the
// route it was made with is not the route it is opened with, and
// a tint keyed to the build stayed on the page left behind.
func (a *app) navRowContent(button ui.Element, selected func() bool, padding float32, content func()) {
	button.Style(style.AlignSelf(style.Stretch)).Children(func() {
		ui.Show(selected, func() { a.navPill() })
		ui.Row().Key("nav-content").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, padding, 0, padding), style.Gap(10), style.Align(style.Center)).PassThrough(true).Children(content)
	})
}

// navMotion is how the pill goes, and the colors of the rows it goes
// between with it.
func navMotion(level int) ui.Animation {
	if level == motionFull {
		return motionPane
	}
	return motionHover
}

// navPill is that pill, which slides from the page chosen before.
func (a *app) navPill() {
	alpha := float32(0.12)
	if a.pal.dark {
		alpha = 0.16
	}
	pill := ui.Box().Key("nav-pill").Label("选中").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(8), style.Background(a.pal.accent.Alpha(alpha))).PassThrough(true)
	if a.motion == motionFull {
		anim := navMotion(a.motion)
		pill.Style(ui.Animate(&ui.Transition{Animation: anim, Match: navPillMatch{}}))
	}
}

// coverAccent is the accent the cover playing gives, if it gives one: a
// color of its hue, as rich as an accent needs to be.
func (a *app) coverAccent() (style.Color, bool) {
	art := a.npArt
	if art == nil || art.failed {
		return style.Color{}, false
	}
	h, s, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
	if s < 0.12 {
		return style.Color{}, false
	}
	return hsvColor(h, min(max(s, 0.5), 0.8), 0.8), true
}

// followCover takes the cover playing, which the colors that follow it read
// whether Now Playing shows or not. They stay the last song's while its cover
// loads, rather than going gray between the two. The view is made once, so it
// follows the song change, which the app counts, rather than reading the
// player as it happened to be.
func (a *app) followCover() {
	ui.Effect(func() {
		if a.trackRev != nil {
			a.trackRev.Get()
		}
		tr := a.pl.Current()
		if tr == nil {
			a.setNpArt(nil)
			return
		}
		// Its own key, so the cover arriving (600px, with backdrop)
		// runs this once, not every picture anywhere.
		if tr.Album.PicURL != "" {
			_ = a.art.keyAt(netease.Sized(tr.Album.PicURL, 600)).Get()
			_ = a.art.keyAt(netease.Sized(tr.Album.PicURL, 600) + "#backdrop").Get()
		}
		if art := a.art.get(netease.Sized(tr.Album.PicURL, 600), true); art != nil || tr.Album.PicURL == "" {
			a.setNpArt(art)
		}
	})
}

// setNpArt is npArt set, counting the change: the colors read from it are
// in views made once, which follow the count rather than the field.
func (a *app) setNpArt(art *artwork) {
	if a.npArt == art {
		return
	}
	a.npArt = art
	a.npArtSig().Set(a.npArtSig().Peek() + 1)
}

// npArtSig counts the cover playing changing, made as first asked for.
func (a *app) npArtSig() *ui.Signal[int] {
	if a.npArtRev == nil {
		a.npArtRev = ui.NewSignal(0)
	}
	return a.npArtRev
}

// sidebarColor is the color of the sidebar: the theme's own. It used to take
// a little of the cover playing, which tinted the sidebar with whatever was
// on, so that it changed color with every song.
func (a *app) sidebarColor() style.Color {
	return a.pal.sidebar
}

// rowGlow lights the row of the song playing from the bars at its start, a
// little more on the beat, as the progress is lit.
func (a *app) rowGlow(row ui.Element) {
	if !a.settings.NpLight {
		return
	}
	accent, gain := a.pal.accent, a.glowGain()
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		bass := a.rowBars.group(0, 6)
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: min(r.W, 280), H: r.H}, ui.LinearGradient{Angle: 90, Oklab: true,
			From: accent.Alpha(min((0.1+0.14*bass)*gain, 1)), To: accent.Alpha(0)}, 14)
	})
}
