package app

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Now Playing grows calm while it is left alone: the pointer still for
// npCalmStill, or out of the window for npCalmAway. The controls fade away,
// but the play button, and those of them that take room in the cover's
// column fold up, so the cover grows into it; the pointer moving, or a
// touch, brings them back. Nothing calms while something is held or open.

const (
	npCalmStill = 3 * time.Second
	npCalmAway  = 1200 * time.Millisecond
)

// npCalmState follows the pointer over Now Playing.
type npCalmState struct {
	at    mygo.Point // the pointer on the screen
	size  ui.Point   // of the window, as last built
	woke  bool       // pressed, scrolled or typed on while calm
	in    bool
	calm  bool      // calm, or growing so, as calmS says
	moved time.Time // the pointer last moved, came in or went out
	// calmS is whether it is calm, which the look follows, and inS
	// whether the pointer is over it: what is made once reads them in
	// bindings rather than at build time.
	calmS, inS *ui.Signal[bool]
	// rev counts the pointer's changes, so a timer for an older one is
	// dropped.
	rev int
	// folded is how tall each piece that folds up was, open.
	folded map[string]float32
	// infoH is how tall what plays (title and artist) came out, and
	// under how tall what goes under it, last laid out awake.
	infoH, under float32
	// cardA and cardC are whether the cover went beside the title last,
	// awake and calm.
	cardA, cardC bool
}

// npCalmSignals makes what follows the calm state, once.
func (st *npCalmState) npCalmSignals(in bool) {
	if st.calmS != nil {
		return
	}
	st.calmS = ui.NewSignal(false)
	st.inS = ui.NewSignal(in)
	st.in = in
}

// npCalmNow is how calm Now Playing is now, 0 to 1.
func (a *app) npCalmNow() float32 {
	if a.calmAnim == nil {
		return 0
	}
	return clamp01(a.calmAnim.Get())
}

// npSetCalm sets whether Now Playing is calm, and starts its look there.
func (a *app) npSetCalm(calm bool) {
	st := &a.more.npCalm
	if st.calmS == nil {
		st.npCalmSignals(true)
	}
	st.calm = calm
	if st.calmS.Peek() == calm {
		return
	}
	st.calmS.Set(calm)
	// Calming is slow and even, nothing in a hurry; waking is quicker, for
	// the controls to be there as soon as they are wanted, but not abrupt.
	anim := ui.Animation{Duration: 1100 * time.Millisecond, Ease: npCalmEase}
	if !calm {
		anim = ui.Animation{Duration: 800 * time.Millisecond, Ease: npWakeEase}
	}
	if a.motion == motionOff {
		anim = ui.Animation{}
	}
	target := float32(0)
	if calm {
		target = 1
	}
	if a.calmAnim != nil {
		a.calmAnim.Animate(target, anim)
	}
}

// npCalmWait schedules the calm after wait, unless the pointer moves
// again first.
func (a *app) npCalmWait(wait time.Duration) {
	st := &a.more.npCalm
	st.rev++
	rev := st.rev
	ui.Current().After(wait, func() {
		if st.rev != rev {
			return
		}
		if !a.settings.NpCalm || a.npBusy() || a.pl.Current() == nil || a.npPane == paneWall {
			return
		}
		a.npSetCalm(true)
	})
}

// npCalmTouch starts the wait again: the pointer moved, came in or went
// out, or something was pressed, scrolled or typed on.
func (a *app) npCalmTouch(now time.Time) {
	st := &a.more.npCalm
	st.moved = now
	a.npSetCalm(false)
	wait := npCalmAway
	if st.in {
		wait = npCalmStill
	}
	a.npCalmWait(wait)
}

// npCalmPointerIn tells that the pointer came in or went out of the view.
func (a *app) npCalmPointerIn(in bool) {
	st := &a.more.npCalm
	if st.inS == nil || st.in == in {
		return
	}
	st.in = in
	st.inS.Set(in)
	a.npCalmTouch(ui.Current().Now())
}

// foldedTotal is how much room the pieces that fold up take, open.
func (st *npCalmState) foldedTotal() float32 {
	var sum float32
	for _, h := range st.folded {
		sum += h
	}
	return sum
}

// npCalmness is how calm Now Playing is, 0 to 1, animated, for root, the
// view: it hides the pointer while calm over it. The value it returns is
// read in bindings, so the look follows it frame by frame.
func (a *app) npCalmness(root ui.Element, pointerIn *ui.Signal[bool]) func() float32 {
	c := ui.Current()
	st := &a.more.npCalm
	st.npCalmSignals(pointerIn.Peek())
	// A move of the pointer over it starts the wait again, and wakes it.
	root.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerMove {
			a.npCalmTouch(c.Now())
		}
	})
	p := npCursor()
	// Out of the window the pointer moves over other apps, which is no
	// sign of anyone wanting the controls: only going in or out counts.
	// Resizing the window is being busy with it too: the pointer is on its
	// edge, out of the view, and the column calming as it is dragged made
	// the dragging stutter.
	sz := c.Size().Get()
	size := ui.Point{X: sz.Width, Y: sz.Height}
	// As the view is made, once: a size or pointer change starts the wait
	// again, a rebuilt view not.
	if a.settings.NpCalm && (st.moved.IsZero() || size != st.size || st.woke) {
		st.moved = c.Now()
		a.npCalmWait(npCalmWaitFor(st.in))
	}
	st.size, st.woke, st.at = size, false, p
	return a.npCalmNow
}

// npCalmWaitFor is how long the pointer is left alone before Now Playing calms.
func npCalmWaitFor(in bool) time.Duration {
	if in {
		return npCalmStill
	}
	return npCalmAway
}

// npCalmEase starts and ends gently; npWakeEase starts sooner, for the
// controls to answer the pointer, but not with the jump of motionEase,
// whose first frames did most of the way (the layout, which follows only
// part of the curve, went in a tenth of a second).
var (
	npCalmEase = ui.CubicBezier(0.45, 0, 0.2, 1)
	npWakeEase = ui.CubicBezier(0.3, 0, 0.15, 1)
)

// npCalmFade is how far the controls have faded at calmness k: they are
// gone by its middle, before anything moves much.
// The calmness is eased already: these take their part of it as it is,
// for a second ease on top would hurry its middle.
func npCalmFade(k float32) float32 { return clamp01(k / 0.5) }

// npCalmLay is how far the layout has gone to its calm one at calmness k:
// it starts once the controls are mostly faded, so nothing moves while it
// can still be read.
func npCalmLay(k float32) float32 { return clamp01((k - 0.2) / 0.8) }

// npCalmCover lies over a calm Now Playing, under its top strip (which
// drags the window), with no pointer: the pointer over a button or a line
// of lyrics took theirs, a hand, and stayed. The first press, wheel or key
// on it wakes the view, and does nothing else: what was under it is
// faded and may not be where it looks. It shows while it is calm, followed
// as that changes, the view around it made once.
func (a *app) npCalmCover() {
	st := &a.more.npCalm
	if st.calmS == nil {
		return
	}
	ui.Show(func() bool { return st.calmS.Get() && st.inS.Get() }, func() {
		cover := ui.Box().Key("np-calm-cover").Style(s.Position(s.Absolute), s.Top(topBar()), s.Left(0), s.Right(0), s.Bottom(0), s.Cursor(s.CursorNone))
		wake := func() {
			st.woke = true
			a.npSetCalm(false)
			a.npCalmTouch(ui.Current().Now())
		}
		cover.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerMove {
				wake()
			}
		}).OnKey(func(ui.KeyEvent) bool {
			wake()
			return true
		}).OnScroll(func(ui.ScrollEvent) bool {
			wake()
			return true
		}).OnTouch(func(ui.Touch) { wake() })
	})
}

// npBusy reports whether something in Now Playing is in use: a menu, a
// dialog or a popover open, or the progress held.
func (a *app) npBusy() bool {
	return a.menu.open || a.npScrub.held || a.npScrub.active || a.more.queue.open.Get() || a.npCommentsOut()
}

// npFade fades e as Now Playing calms, and lets the pointer through it once
// mostly gone: a first touch then wakes the view rather than pressing what
// was there.
func npFade(e ui.Element, calm float32) ui.Element {
	return npFadeLive(e, func() float32 { return calm })
}

// npFadeLive is npFade with the calmness read as it paints, for a view made
// once.
func npFadeLive(e ui.Element, calm func() float32) ui.Element {
	e.Style(ui.LiveOpacity(func() float32 { return 1 - npCalmFade(calm()) }))
	e.PassThrough(func() bool { return calm() > 0.5 })
	return e
}

// npFold is a piece of the cover's column that folds up as Now Playing
// calms, fading as it goes: as tall as body is, open, and none at all once
// calm.
func (a *app) npFold(key string, calm float32, body func()) {
	a.npFoldLive(key, func() float32 { return calm }, body)
}

// npFoldLive is npFold with the calmness read as it paints.
func (a *app) npFoldLive(key string, calm func() float32, body func()) {
	st := &a.more.npCalm
	outer := npFadeLive(ui.Box().Key(key), calm)
	// Clipped only as it folds: awake, what stands out of it shows whole,
	// as the volume's percent over its slider and the quality's badge,
	// taller than its row.
	outer.Style(s.Overflow(func() s.OverflowMode {
		if calm() > 0 {
			return s.ClipY
		}
		return s.Visible
	}))
	outer.Style(s.MaxHeight(func() float32 {
		h := st.folded[key]
		if h <= 0 {
			return 1e9 // none to fold: no limit
		}
		return h * (1 - npCalmLay(calm()))
	}))
	outer.Children(func() {
		inner := ui.Column().Key("open").Children(body)
		// Measured open, however calm it is drawn: what it is clipped to
		// is the layout's, not what shows.
		if b := inner.LayoutBounds(); b.H > 0 {
			if st.folded == nil {
				st.folded = map[string]float32{}
			}
			st.folded[key] = b.H
		}
	})
}

// npCursor is where the pointer is on the screen; tests, with no app
// running to ask, replace it.
var npCursor = func() mygo.Point { return mygo.Screen.CursorScreenPoint() }
