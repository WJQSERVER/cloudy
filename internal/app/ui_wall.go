package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The wall lays the queue out as a wall of its covers, under the song
// playing: dragged, it moves every way and, thrown, glides on; swiped
// across the trackpad, it follows the fingers; a click on a cover plays
// it. Where the wall meets the song above, its covers fade into a frost
// as they go under it.

// The wall's covers, the gaps between them, and how far one is from the
// next.
const (
	wallTile  = 112
	wallGap   = 14
	wallPitch = wallTile + wallGap
)

// wallGlide is how the wall glides on once thrown, and to the song
// playing.
var wallGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 800 * time.Millisecond}}

// wallState is the wall as the pointer and the trackpad move it.
type wallState struct {
	off   ui.Point // where Draggable rests it
	pan   ui.Point // where the trackpad moved it, besides
	shown ui.Point // where Draggable showed it in the last frame
	// The song the wall last brought into view, 0 until it shows.
	track int64
	find  wallFind
	// The covers built, by song, as the plane's own press finds them.
	tiles map[int]ui.Element
	downs map[int]*ui.Signal[bool]
}

// wallLayout is how the wall lays out its covers in an area: as many
// columns as rows, and the offsets it rests at, within bounds.
type wallLayout struct {
	cols, rows int
	bounds     ui.Rect
}

// layWall lays n covers out in an area w×h, keeping the first row top
// down from the area's top, out of the frost, and the last foot up from
// its foot, above the controls. A long queue makes a wall wider than tall,
// and wider than the area, which the pointer then moves along both axes;
// a short one is centered, as wide as it needs.
func layWall(n int, w, h, top, foot float32) wallLayout {
	const pad = 48
	fit := max(1, int((w-2*pad+wallGap)/wallPitch))
	cols := max(min(n, fit), int(math.Ceil(math.Sqrt(float64(n)*2.5))))
	cols = max(1, min(cols, n))
	rows := (n + cols - 1) / cols
	cw, ch := float32(cols)*wallPitch-wallGap, float32(rows)*wallPitch-wallGap
	b := ui.Rect{X: w - pad - cw, W: cw + 2*pad - w, Y: h - foot - ch, H: ch + top + foot - h}
	if b.W < 0 {
		b.X, b.W = (w-cw)/2, 0
	}
	if b.H < 0 {
		b.Y, b.H = top, 0
	}
	return wallLayout{cols, rows, b}
}

// clamp returns p held within the offsets the wall rests at.
func (l wallLayout) clamp(p ui.Point) ui.Point {
	b := l.bounds
	return ui.Point{X: max(b.X, min(p.X, b.X+b.W)), Y: max(b.Y, min(p.Y, b.Y+b.H))}
}

// cell returns where the cover of the i-th song is on the wall.
func (l wallLayout) cell(i int) ui.Point {
	return ui.Point{X: float32(i%l.cols) * wallPitch, Y: float32(i/l.cols) * wallPitch}
}

// centre returns the offset that brings the i-th song's cover to the
// middle of the area w×h between top and foot, as near as the wall goes.
func (l wallLayout) centre(i int, w, h, top, foot float32) ui.Point {
	at := l.cell(i)
	return l.clamp(ui.Point{X: w/2 - at.X - wallTile/2, Y: (top+h-foot)/2 - at.Y - wallTile/2})
}

// shows reports whether the i-th song's cover is wholly in the area w×h
// between top and foot, with the wall at off.
func (l wallLayout) shows(i int, off ui.Point, w, h, top, foot float32) bool {
	at := l.cell(i)
	x, y := off.X+at.X, off.Y+at.Y
	return x >= 0 && x+wallTile <= w && y >= top && y+wallTile <= h-foot
}

// wallPane fills Now Playing with the wall, the song playing over it and
// the controls along its foot.
func (a *app) wallPane(tr *netease.Track, art *artwork, accent s.Color, w, h float32, pointerIn bool) {
	// The song starts under the tabs, which are over its left.
	top := topBar() + npTabsHeight
	songH := min(max(h*0.36, 200), 320)
	// The wall goes on under the foot of the song, into the frost; at
	// rest, its first row is clear of the frost and its last of the
	// controls' blur, which only covers going by pass under.
	const frost, foot = 72, 112
	wallY := top + songH - frost/2
	a.wall(wallY, w, h-wallY, frost, foot, frost)
	// Up into the frost, covers blur more and more and fade into the
	// backdrop, painted again over them, opaque by the frost's top: there
	// it shows what shows above it, so that no edge does.
	// TODO(mygo 1.0): .Top(wallY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key("wall-frost").Style(s.Position(s.Absolute), s.Top(wallY), s.Left(0), s.Right(0), s.Height(frost)).PassThrough(true).
		Material(glass.Blur{Radius: 16, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 {
				return 1 - smoothstep(0.1, 0.85, t)
			})
		})
	// Down under the controls, they blur and fade most of the way, for
	// the controls to read over them.
	ui.Box().Key("wall-foot").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(foot)).PassThrough(true).
		Material(glass.Blur{Radius: 14, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 0}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 { return 0.7 * smoothstep(0, 0.9, t) })
		})
	a.wallSong(tr, art, top, songH)
	a.wallBar(accent)
	tabs := npTabsRow(w)
	// Searching, they show with the pointer out of the window too.
	reveal(tabs, pointerIn || a.wallState.find.open).Children(func() {
		a.paneTabs(tabs)
		a.wallFindField()
	})
}

// wallSong is the song playing, over the wall: its cover, which breathes
// as Now Playing's does, its name, and the line of its lyrics sung, with
// the next.
func (a *app) wallSong(tr *netease.Track, art *artwork, top, h float32) {
	c := ui.Current()
	pl := a.pl
	ui.Row().Key("wall-song").Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(0), s.Height(h), s.Padding(0, 72), s.Gap(36), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		// Not Now Playing's cover, which the pointer tilts and flings: here
		// the wall is what the pointer moves.
		size := h - 48
		cov := ui.Box().Key(coverKey{tr.ID, 0}).Style(s.Width(size), s.Height(size), s.Radius(14), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, 0.55)}))
		// Bigger while it plays, in a binding on the syncs: built
		// with the build's value, a pause without a track change
		// never shrank it.
		cov.Style(s.Scale(func() float32 {
			_ = a.playRevSig().Get()
			if !pl.Playing() {
				return 0.92
			}
			return 1
		}), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}}}))
		if !artIn(bitmap(art)) {
			cov.Style(s.Background(white.Alpha(0.08)))
		}
		cov.Children(func() { artImage(bitmap(art), 14) })
		ui.Column().Style(s.Width(440), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			if r := pl.Radio(); r != "" {
				a.radioChip(r)
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(tr.Name).Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.4), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
				a.likeButton(tr, 20, white.Alpha(0.7))
				// TODO(mygo 1.0): songMenu no longer takes a context: give the key to the element it makes with .Key
				a.songMenu(tr, 20, white.Alpha(0.7)).Style(s.Margin(0, -8, 0, 0))
			})
			a.artistLinks(tr, white.Alpha(0.6), white, true).Style(s.FontSize(14), s.SingleLine(true))
			lines, _ := pl.Lyrics()
			if len(lines) == 0 {
				return
			}
			// The line sung and the next follow the song: a timer at each
			// line sets them, and stops with the view.
			sung, next := ui.NewSignal(""), ui.NewSignal("")
			var stop func()
			var follow func()
			follow = func() {
				if !pl.Playing() {
					return
				}
				pos := pl.Position()
				lines, _ := pl.Lyrics()
				cur := lyrics.Index(lines, pos)
				if cur >= 0 {
					sung.Set(lines[cur].Text)
				} else {
					sung.Set("")
				}
				if cur+1 < len(lines) {
					next.Set(lines[cur+1].Text)
					stop = c.After(lines[cur+1].At-pos+20*time.Millisecond, follow)
				} else {
					next.Set("")
				}
			}
			stop = c.After(0, follow)
			ui.OnCleanup(func() {
				if stop != nil {
					stop()
				}
			})
			ui.Text(sung).Style(s.FontSize(17), s.FontWeight(700), s.TextColor(white.Alpha(0.85)), s.MaxLines(2), s.Margin(14, 0, 0, 0))
			ui.Show(func() bool { return next.Get() != "" }, func() {
				ui.Text(next).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(white.Alpha(0.38)), s.SingleLine(true))
			})
		})
	})
}

// wall lays the queue's covers out in an area from y down to the
// window's foot, w×h, its first row top down from the area's top and its
// last foot above its foot, frost the height of the frost over its top.
func (a *app) wall(y, w, h, top, foot, frost float32) {
	c := ui.Current()
	pl, ws := a.pl, &a.wallState
	queue := pl.Queue()
	l := layWall(len(queue), w, h, top, foot)
	playing := -1
	if order, at := pl.PlayOrder(); at >= 0 && at < len(order) {
		playing = order[at]
	}
	// Shown, the wall brings the song playing to its middle; after, it
	// glides to the next as little as shows it, unless held.
	if tr := pl.Current(); tr != nil && tr.ID != ws.track && playing >= 0 {
		if ws.track == 0 {
			ws.pan, ws.off = ui.Point{}, l.centre(playing, w, h, top, foot)
		} else if ws.find.finding() {
			// The wall is where the search took it.
		} else if !l.shows(playing, addPoint(ws.shown, ws.pan), w, h, top, foot) {
			ws.off = subPoint(l.centre(playing, w, h, top, foot), ws.pan)
		}
		ws.track = tr.ID
	}
	// Searched, it goes to the song found, its cover to the middle, and
	// from there as the pointer moves it.
	f := &ws.find
	f.search(queue)
	finding, foundAt := f.finding(), f.current()
	if !finding {
		f.shown = -1
	} else if foundAt >= 0 && foundAt != f.shown {
		ws.off = subPoint(l.centre(foundAt, w, h, top, foot), ws.pan)
		f.shown = foundAt
	}
	glide := wallGlide
	if a.motion == motionOff {
		glide = ui.Animation{Duration: time.Millisecond}
	}

	// The drag's offset and the trackpad's pan are followed as signals;
	// the fields keep them for what reads them outside the view.
	off := ui.NewSignal(ws.off)
	shown := ui.NewSignal(ws.shown)
	pan := ui.NewSignal(ws.pan)
	ui.Watch(off.Get, func(p, _ ui.Point) { ws.off = p })
	ui.Watch(shown.Get, func(p, _ ui.Point) { ws.shown = p })
	// A song played from elsewhere (the queue, a search): glide to
	// it as little as shows it, unless the wall is held or searching.
	if a.trackRev != nil {
		ui.Watch(a.trackRev.Get, func(n, _ int) {
			tr := pl.Current()
			if tr == nil || tr.ID == ws.track {
				return
			}
			at := -1
			if order, i := pl.PlayOrder(); i >= 0 && i < len(order) {
				at = order[i]
			}
			if at >= 0 && !ws.find.finding() && !l.shows(at, addPoint(shown.Peek(), pan.Peek()), w, h, top, foot) {
				off.Set(subPoint(l.centre(at, w, h, top, foot), pan.Peek()))
			}
			ws.track = tr.ID
		})
	}
	ui.Watch(pan.Get, func(p, _ ui.Point) { ws.pan = p })
	// Searched (typed, stepped): glide to the song the wall is at.
	ui.Watch(ws.find.revSig().Get, func(_, _ int) {
		ws.find.search(pl.Queue())
		if at := ws.find.current(); ws.find.finding() && at >= 0 && at != ws.find.shown {
			off.Set(subPoint(l.centre(at, w, h, top, foot), pan.Peek()))
			ws.find.shown = at
		}
	})

	// Covers go only into the frost, never past it over the song: the area
	// clips them, standing still as they move in it.
	area := ui.Box().Key("wall").Style(s.Position(s.Absolute), s.Top(y), s.Left(0), s.Right(0), s.Bottom(0), s.Overflow(s.Clip))
	// The trackpad and the wheel move it at once: the fingers carry it,
	// and their momentum, as far as it goes.
	area.OnScroll(func(ev ui.ScrollEvent) bool {
		off.Set(shown.Peek()) // a glide stops where it shows
		at := addPoint(shown.Peek(), pan.Peek())
		pan.Set(subPoint(l.clamp(ui.Point{X: at.X - ev.DX, Y: at.Y - ev.DY}), shown.Peek()))
		return true
	})
	// The covers take no press of their own, which would keep it from
	// dragging the wall: the plane finds the cover under the pointer
	// (where it shows in the last frame) for a click and for its menu.
	ws.tiles, ws.downs = map[int]ui.Element{}, map[int]*ui.Signal[bool]{}
	tileAt := func(p ui.Point) (int, bool) {
		for i, el := range ws.tiles {
			if !el.Valid() {
				continue
			}
			if r := el.Bounds(); p.X >= r.X && p.X < r.X+r.W && p.Y >= r.Y && p.Y < r.Y+r.H {
				return i, true
			}
		}
		return -1, false
	}
	area.Children(func() {
		bounds := l.bounds
		bounds.X -= pan.Peek().X
		bounds.Y -= pan.Peek().Y
		plane := ui.Box().Key("wall-plane").Style(s.Position(s.Absolute), s.Top(0), s.Left(0),
			s.Width(float32(l.cols)*wallPitch), s.Height(float32(l.rows)*wallPitch),
			s.X(func() float32 { return pan.Get().X }), s.Y(func() float32 { return pan.Get().Y })).
			Draggable(off, ui.DraggableOptions{Bounds: &bounds, Snap: func(p ui.Point) ui.Point { return p }, Animation: glide, Shown: shown})
		var pressAt ui.Point
		pressed := false
		plane.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 1 {
					if i, ok := tileAt(ev.Window); ok {
						tile := ws.tiles[i]
						if a.menu.open && a.menu.source == tile.ID() {
							a.dismissMenu()
							return
						}
						a.openMenu(ev.Window.X, ev.Window.Y, ev.Window.Y, false, a.songActions(&queue[i], 0), a.songHead(&queue[i]))
						a.menu.source = tile.ID()
						tile.Ref(&a.menu.src)
					}
					return
				}
				if ev.Button != 0 {
					return
				}
				pressed, pressAt = true, ev.Window
				if i, ok := tileAt(ev.Window); ok && ws.downs[i] != nil {
					ws.downs[i].Set(true)
				}
			case ui.PointerRelease:
				if ev.Button != 0 || !pressed {
					return
				}
				pressed = false
				for _, d := range ws.downs {
					d.Set(false)
				}
				dx, dy := ev.Window.X-pressAt.X, ev.Window.Y-pressAt.Y
				if dx*dx+dy*dy > 36 {
					return
				}
				i, ok := tileAt(ev.Window)
				if !ok {
					return
				}
				tr := &queue[i]
				if cur := pl.Current(); cur != nil && cur.ID == tr.ID {
					return
				}
				if !tr.Playable() {
					return
				}
				if ws.find.finding() {
					a.closeWallFind()
				}
				pl.Jump(i)
			}
		})
		// The rows sway while the song plays, and settle while it is paused.
		// Playing and the sway's turn are followed as signals: the wall is
		// made once, and play/pause comes long after.
		reduce := c.Preferences().ReduceMotion
		sway := ui.NewSignal(0)
		if !reduce {
			var stop func()
			var turn func()
			turn = func() {
				_, after := rowSwayTarget(0, c.Now())
				stop = c.After(after, func() {
					sway.Set(sway.Peek() + 1)
					turn()
				})
			}
			turn()
			ui.OnCleanup(func() {
				if stop != nil {
					stop()
				}
			})
		}
		// Only the covers in view, or nearly, as far as the rows sway:
		// made again as the wall moves (dragged, gliding, searched),
		// as the covers entering it are there when they arrive.
		type wallRange struct{ c0, c1, r0, r1, findRev, trackRev int }
		plane.Children(func() {
			ui.DynamicOn(func() wallRange {
				at := addPoint(shown.Get(), pan.Get())
				rg := wallRange{
					c0:      max(0, int(math.Floor(float64((-at.X-wallSway)/wallPitch)))),
					c1:      min(l.cols-1, int(math.Floor(float64((w-at.X+wallSway)/wallPitch)))),
					r0:      max(0, int(math.Floor(float64(-at.Y/wallPitch)))),
					r1:      min(l.rows-1, int(math.Floor(float64((h-at.Y)/wallPitch)))),
					findRev: f.revSig().Get(),
				}
				if a.trackRev != nil {
					rg.trackRev = a.trackRev.Get()
				}
				return rg
			}, func(rg wallRange) {
				ws.tiles, ws.downs = map[int]ui.Element{}, map[int]*ui.Signal[bool]{}
				c0, c1, r0, r1 := rg.c0, rg.c1, rg.r0, rg.r1
				at := addPoint(shown.Peek(), pan.Peek())
				playingNow := -1
				if order, i := pl.PlayOrder(); i >= 0 && i < len(order) {
					playingNow = order[i]
				}
				findingNow, foundAtNow := f.finding(), f.current()
				for r := r0; r <= r1; r++ {
					// Under the frost's opaque top, a row is not built.
					if at.Y+float32(r)*wallPitch+wallTile < frost*0.1 {
						continue
					}
					row := ui.Box().Key(wallRow(r)).Style(s.Position(s.Absolute), s.Top(float32(r)*wallPitch), s.Left(0), s.Width(float32(l.cols)*wallPitch), s.Height(wallTile))
					row.Style(s.Dynamic(func() s.Attr {
						_ = a.playRevSig().Get()
						sway.Get()
						if pl.Playing() && !reduce {
							to, _ := rowSwayTarget(r, c.Now())
							return s.Of(s.X(to), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut}}))
						}
						return s.Of(s.X(0), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 1200 * time.Millisecond}}}))
					}))
					row.Children(func() {
						for col := c0; col <= c1; col++ {
							i := r*l.cols + col
							if i >= len(queue) {
								break
							}
							look := wallLook{playing: i == playingNow}
							if findingNow {
								look.match, look.at = f.hit[i], i == foundAtNow
								look.dim = !look.match
							}
							a.wallTile(&queue[i], i, float32(col)*wallPitch, look)
						}
					})
				}
			})
		})
	})
}

// wallRow keys a row of the wall.
type wallRow int

// How far the rows sway across, either way, and how long one takes to
// sway from one side to the other.
const (
	wallSway     = 36
	wallSwayHalf = 7 * time.Second
)

// rowSwayTarget returns the side row r sways to at now, rows next to each
// other going opposite ways, and when it turns for the other.
func rowSwayTarget(r int, now time.Time) (float32, time.Duration) {
	half := int64(wallSwayHalf)
	k := now.UnixNano() / half
	to := float32(wallSway)
	if (k+int64(r))%2 != 0 {
		to = -to
	}
	return to, time.Duration(half - now.UnixNano()%half)
}

// wallLook is how a cover of the wall shows: the song playing ringed, and
// searched, those that match glowing, the one the wall is at the most, and
// the others dim.
type wallLook struct {
	playing, match, at, dim bool
}

// wallTile is the cover of the i-th song of the queue, tr, x along its row.
func (a *app) wallTile(tr *netease.Track, i int, x float32, look wallLook) {
	playing, ring := look.playing, float32(0.9)
	if look.dim {
		ring = 0.35 // what is found stands out, not what plays
	}
	over, down := ui.NewSignal(false), ui.NewSignal(false)
	tile := ui.Box().Key(i).Style(s.Position(s.Absolute), s.Left(x), s.Top(0), s.Width(wallTile), s.Height(wallTile), s.Radius(14),
		s.Scale(func() float32 {
			switch {
			case over.Get() && down.Get():
				return 0.96
			case over.Get():
				return 1.04
			case playing:
				return 1.08
			}
			return 1
		}),
		s.Hover(s.Cursor(s.CursorPointer)),
		ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2}}})).Label(tr.Name)
	tile.OnHover(over.Set)
	// No press of its own (see wall): the plane's pointer finds this
	// cover for a click, its menu, and the press's scale.
	if a.wallState.tiles == nil {
		a.wallState.tiles, a.wallState.downs = map[int]ui.Element{}, map[int]*ui.Signal[bool]{}
	}
	a.wallState.tiles[i], a.wallState.downs[i] = tile, down
	if !tr.Playable() {
		tile.Style(s.Opacity(0.4))
	}
	if playing {
		tile.Style(s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 30, Spread: -8, Color: s.RGBA(0, 0, 0, 0.6)}))
	}
	tile.Children(func() {
		if a.wallState.find.used {
			a.wallGlow(tr, look.match, look.at)
		}
		// It dims apart from the pose of the tile, whose spring overshoots.
		art := ui.Box().Key("art").Style(s.Width(wallTile), s.Height(wallTile), ui.Animate(&ui.Transition{Opacity: true, Animation: a.wallFade()}))
		if look.dim {
			art.Style(s.Opacity(wallDim))
		}
		art.Children(func() { a.cover(tr.Album.PicURL, 240, wallTile, 14) })
		// Its name and artists over a shade along its foot, on the
		// cover, as the pointer comes over it.
		ui.Column().Key("caption").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(14), s.Padding(8), s.Gap(1), s.Justify(s.End), s.TextColor(white),
			ui.GradientFill(ui.LinearGradient{From: s.RGBA(0, 0, 0, 0.78), To: s.Transparent, Angle: 0}),
			s.Opacity(func() float32 {
				if over.Get() {
					return 1
				}
				return 0
			}),
			ui.Animate(&ui.Transition{Opacity: true, Animation: motionHover})).PassThrough(true).
			Children(func() {
				ui.Text(tr.Name).Style(s.FontSize(12), s.FontWeight(700), s.SingleLine(true))
				if names := tr.ArtistNames(); names != "" {
					ui.Text(names).Style(s.FontSize(10.5), s.TextColor(white.Alpha(0.7)), s.SingleLine(true))
				}
			})
		if playing {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(14), s.BorderWidth(2), s.BorderColor(white.Alpha(ring))).PassThrough(true)
		}
	})
}

// wallBar is the controls along the foot of the wall: where the song is,
// and the transport between how far it has gone and how far it has left.
func (a *app) wallBar(accent s.Color) {
	a.tickTimes()
	pl := a.pl
	ui.Column().Key("wall-bar").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, 48, 24, 48), s.Gap(10)).Children(func() {
		// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
		a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Text(func() string {
					playerTick.Get()
					return clock(pl.Position())
				}).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
			a.transport(white, white.Alpha(0.45), white, 22)
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)).Children(func() {
				ui.Text(func() string {
					playerTick.Get()
					return "-" + clock(pl.Duration()-pl.Position())
				}).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func addPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X + q.X, Y: p.Y + q.Y} }

func subPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X - q.X, Y: p.Y - q.Y} }

// smoothstep goes from 0 at a to 1 at b, easing in and out.
func smoothstep(a, b, t float32) float32 {
	t = clamp01((t - a) / (b - a))
	return t * t * (3 - 2*t)
}
