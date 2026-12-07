package app

import (
	"math"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"netease-music-mygo/internal/netease"
)

// The cover of Now Playing is a thing to touch. It tilts toward the
// pointer in depth, a glare following the pointer over it as light over a
// card held up. Dragged or swiped across, it swings as it goes, and flung
// far enough it flies off: to the left for the next song, to the right
// for the one before, and the new cover comes in from the other side. A
// fling too weak springs back. Another song played by the buttons, the
// keys or the queue slides in the same way, the cover before sliding off.
// Asked for less motion, it neither tilts nor swings, and a song coming
// fades in over the one going.

// coverState is the cover as the pointer and the trackpad move it.
type coverState struct {
	off   *ui.Signal[ui.Point] // where Draggable rests it, from its place
	gen   int                  // counts the flings, each cover after one a new element
	flung int                  // 1 flying off for the next song, -1 for the one before
	enter float32              // where the next cover comes in from, 0 for none
	// A trackpad's swipe: how far it has gone, when it last moved, and
	// whether it was decided, the momentum after it swallowed.
	swipe   float32
	swipeAt time.Time
	decided bool
	// The song the cover shows, where it is in the play order, and where
	// its cover goes as another comes (exit).
	track int64
	at    int
	exit  *motion
	// What follows the pointer and the drag, made once with the cover:
	// its tilt in depth, the glare's center, its shine, and whether the
	// pointer is over it or dragging it.
	rx, ry, gx, gy, shine *ui.Animated
	over, dragging        *ui.Signal[bool]
}

type coverKey struct {
	id  int64
	gen int
}

// glareSource paints the glare as the shadow of a point, grown by Core
// and blurred by Sigma, would be: the blur of a square Core from Center
// each way. It rounds the cover's corners itself, where a clip would be
// rasterized anew each frame the cover tilts in depth.
const glareSource = `package main

var Center vec2
var Core float
var Sigma float
var Alpha float

// erf approximates the error function, within 0.0002.
func erf(x float) float {
	x2 := x * x
	return sign(x) * sqrt(1.0-exp(-x2*(1.2732395+0.147*x2)/(1.0+0.147*x2)))
}

// spread is how much of a line of length 2*Core around 0, blurred, is at d.
func spread(d float) float {
	k := 0.70710678 / Sigma
	return 0.5 * (erf((d+Core)*k) - erf((d-Core)*k))
}

func Fragment(dst vec4, pos vec2) vec4 {
	d := pos - Center
	a := Alpha * spread(d.x) * spread(d.y)
	return vec4(a, a, a, a)
}
`

var glareShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(glareSource) })

// coverSwing is how the cover goes to rest, or off.
var coverSwing = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.18}}

// coverSlide is how a cover slides in, or off, as the song changes.
var coverSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// swipeRest is how long a swipe is still before it is let go, for a
// trackpad that sends no momentum after it.
const swipeRest = 140 * time.Millisecond

// npCover shows the cover of tr, size across, which the pointer tilts,
// drags and flings.
func (a *app) npCover(tr *netease.Track, art *artwork, size float32) {
	c := ui.Current()
	cs, pl := &a.npCoverState, a.pl
	tilt := ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}
	if cs.off == nil {
		cs.off = ui.NewSignal(ui.Point{})
		cs.over = ui.NewSignal(false)
		cs.dragging = ui.NewSignal(false)
		cs.rx = ui.NewAnimated(0, tilt)
		cs.ry = ui.NewAnimated(0, tilt)
		cs.gx = ui.NewAnimated(size/2, tilt)
		cs.gy = ui.NewAnimated(size/2, tilt)
		cs.shine = ui.NewAnimated(0, ui.Animation{Duration: 300 * time.Millisecond})
	}
	far := size * 1.5 // where a cover flies off to
	fling := func(dir int) {
		cs.flung = dir
		cs.off.Set(ui.Point{X: -float32(dir) * far})
	}
	wrap := ui.Box().Key(coverKey{tr.ID, cs.gen}).Style(s.Width(size), s.Height(size), s.AlignSelf(s.Start)).Label("专辑封面")
	a.coverContext(wrap, tr)
	a.flown(wrap)
	entering := cs.enter != 0
	if entering {
		// A new cover's first frame: it shows where it comes in from, and
		// the frame after it goes to its place.
		cs.off.Set(ui.Point{X: cs.enter})
		cs.enter = 0
		c.After(time.Millisecond, func() { cs.off.Set(ui.Point{}) })
	}
	// Another song, not flung to, comes in from the side it is on in the
	// play order, and the cover before goes off the other way.
	var enter *motion
	if order, at := pl.PlayOrder(); cs.track != tr.ID {
		if cs.exit != nil && !entering {
			dir := float32(stepDir(cs.at, at, len(order)))
			// Its copy leaves from this frame on, which first knows the way.
			cs.exit.X = -dir * size * 0.5
			enter = &motion{X: dir * size * 0.5, Scale: 0.92}
		}
		cs.track, cs.at, cs.exit = tr.ID, at, &motion{Scale: 0.92}
	}
	exit := cs.exit
	if cs.flung != 0 {
		// Flown off already.
		exit = nil
	}
	wrap.Style(appear(coverSlide, true, enter, exit)...)
	wrap.Draggable(cs.off, ui.DraggableOptions{
		Axis:     s.Horizontal,
		Dragging: cs.dragging,
		Snap: func(p ui.Point) ui.Point {
			switch {
			case p.X < -size*0.4:
				fling(1)
			case p.X > size*0.4:
				fling(-1)
			default:
				return ui.Point{}
			}
			return cs.off.Peek()
		},
		Animation: coverSwing,
	})
	// Two fingers swiping across the trackpad move it as a drag does.
	wrap.OnScroll(func(ev ui.ScrollEvent) bool {
		if !ev.Precise || cs.flung != 0 {
			return false
		}
		if ev.Momentum {
			if cs.swipe != 0 {
				a.letSwipeGo(size, fling)
			}
			return cs.decided
		}
		if cs.swipe == 0 && math.Abs(float64(ev.DX)) <= math.Abs(float64(ev.DY)) {
			return false
		}
		cs.decided = false
		cs.swipe -= ev.DX
		cs.swipeAt = c.Now()
		cs.off.Set(ui.Point{X: rubber(cs.swipe, size)})
		return true
	})
	if cs.swipe != 0 {
		if c.Now().Sub(cs.swipeAt) >= swipeRest {
			a.letSwipeGo(size, fling)
		} else {
			c.After(swipeRest, func() {
				if cs.swipe != 0 && c.Now().Sub(cs.swipeAt) >= swipeRest {
					a.letSwipeGo(size, fling)
				}
				a.redraw()
			})
		}
	}

	// A tap, which a drag never is, closes the view, as the chevron does.
	wrap.OnClick(func() {
		if cs.flung == 0 && cs.swipe == 0 {
			a.nowPlaying = false
		}
	})

	// Gone far enough, the next cover comes in from the other side.
	ui.Watch(cs.off.Get, func(at ui.Point, _ ui.Point) {
		if cs.flung == 0 || math.Abs(float64(at.X)) < float64(far)*0.97 {
			return
		}
		dir := cs.flung
		cs.flung, cs.gen, cs.enter = 0, cs.gen+1, float32(dir)*far
		if dir > 0 {
			pl.Next()
		} else {
			pl.Prev()
		}
	})

	// It tilts toward the pointer, and swings as it is dragged.
	reduced := c.Preferences().ReduceMotion
	wrap.OnPointerMove(func(x, y float32) {
		if reduced || a.npFlying() {
			return
		}
		cs.rx.Set(-clamp1(y/size*2-1) * 7)
		cs.ry.Set(clamp1(x/size*2-1)*7 + clamp1(cs.off.Peek().X/size)*16)
		cs.gx.Set(x)
		cs.gy.Set(y)
	})
	wrap.OnHover(func(in bool) {
		cs.over.Set(in)
		cs.shine.Set(b2f(in))
	})
	wrap.Style(s.Cursor(func() s.CursorShape {
		if cs.over.Get() || cs.dragging.Get() {
			return s.CursorGrab
		}
		return s.CursorDefault
	}))
	ui.Watch(func() ui.Point { return ui.Point{X: cs.rx.Get(), Y: cs.ry.Get()} }, func(p, _ ui.Point) { a.npSpot.tilt = p })
	ui.Watch(func() ui.Point { return ui.Point{X: cs.gx.Get(), Y: cs.gy.Get()} }, func(p, _ ui.Point) { a.npSpot.glare = p })
	ui.Watch(cs.shine.Get, func(v, _ float32) { a.npSpot.shine = v })
	ui.Watch(func() ui.Size { return wrap.Size().Get() }, func(ui.Size, ui.Size) { a.npSpot.cover = wrap.Bounds() })
	// Flying off, it fades.
	wrap.Style(s.Dynamic(func() s.Attr {
		f := abs32(cs.off.Get().X) / far
		if f <= 0.01 {
			return s.Attr{}
		}
		return ui.LiveOpacity(1 - 0.85*min(f, 1))
	}))

	wrap.Children(func() {
		// The cover breathes: smaller while paused, a little nearer under
		// the pointer.
		scale := float32(1)
		if !pl.Playing() {
			scale = 0.88
		}
		if cs.over.Get() {
			scale *= 1.02
		}
		if a.npFlying() && !a.npOpen && a.npCoverScale > 0 {
			scale = a.npCoverScale
		}
		a.npCoverScale = scale
		box := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(14))
		if !a.npFlying() {
			// During a flight one independent shadow follows both images.
			// At rest retain the original shadow, including its pose.
			box.Style(s.Shadow(s.BoxShadow{X: 0, Y: 30, Blur: 60, Spread: -12, Color: s.RGBA(0, 0, 0, 0.55)}))
		}
		box.Style(
			s.Pose(s.Transform{Scale: scale}),
			// In depth only while tilted: flat, it draws as an image does.
			ui.LivePose(func() s.Transform {
				rx, ry := cs.rx.Get(), cs.ry.Get()
				if math.Abs(float64(rx))+math.Abs(float64(ry)) <= 0.05 {
					return s.Transform{}
				}
				return s.Transform{RotateX: rx, RotateY: ry, Perspective: 900}
			}),
		)
		in := artIn(bitmap(art))
		// The bar's holds its place, for the flight to land on, until the
		// larger one comes in over it.
		small := bitmap(a.art.peek(netease.Sized(tr.Album.PicURL, 120)))
		if !in && small == nil {
			box.Style(s.Background(white.Alpha(0.08)))
		}
		box.Children(func() {
			if !in {
				artImage(small, 14)
			}
			artImage(bitmap(art), 14)
			drawCoverGlare(
				func() float32 { return cs.gx.Get() },
				func() float32 { return cs.gy.Get() },
				14,
				func() float32 { return cs.shine.Get() },
			)
		})
	})
}

func drawCoverGlare(gx, gy func() float32, radius float32, shine func() float32) {
	box := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).PassThrough(true)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		glareShader().Draw(p, r, shader.Options{Radius: radius, Uniforms: map[string]any{
			"Center": [2]float32{gx(), gy()}, "Core": r.W * 0.16, "Sigma": r.W * 0.225, "Alpha": 0.26 * shine(),
		}})
	})
	// Drawn again as the glare moves or its shine changes.
	ui.Effect(func() {
		gx()
		gy()
		shine()
		box.Repaint()
	})
}

// letSwipeGo ends a trackpad's swipe: flung if it went far enough,
// springing back if not.
func (a *app) letSwipeGo(size float32, fling func(int)) {
	cs := &a.npCoverState
	switch {
	case cs.swipe < -size*0.3:
		fling(1)
	case cs.swipe > size*0.3:
		fling(-1)
	default:
		cs.off.Set(ui.Point{})
	}
	cs.swipe, cs.decided = 0, true
}

// stepDir tells which way the play order went from from to to, of n
// songs: 1 on, -1 back, around its end as Next and Prev go.
func stepDir(from, to, n int) int {
	switch {
	case n > 2 && from == n-1 && to == 0:
		return 1
	case n > 2 && from == 0 && to == n-1:
		return -1
	case to < from:
		return -1
	}
	return 1
}

// rubber holds a swipe's travel back past where it would fling, as a
// drag past an edge.
func rubber(d, size float32) float32 {
	return ui.Rubberband(d, -size*0.5, size*0.5, size)
}

func clamp1(v float32) float32 { return max(-1, min(v, 1)) }
