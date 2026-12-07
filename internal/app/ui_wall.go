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
		scale := float32(1)
		if !pl.Playing() {
			scale = 0.92
		}
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		cov.AnimatePose(s.Transform{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
		in := artIn(cov, bitmap(art))
		if in < 1 {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			cov.Style(s.Background(white.Alpha(0.08)))
		}
		cov.Children(func() { artImage(bitmap(art), 14, in) })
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
			pos := pl.Position()
			cur := lyrics.Index(lines, pos)
			// Redraw as the next line begins.
			if pl.Playing() && cur+1 < len(lines) {
				// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
				c.After(lines[cur+1].At - pos + 20*time.Millisecond)
			}
			sung := ""
			if cur >= 0 {
				sung = lines[cur].Text
			}
			ui.Text(sung).Style(s.FontSize(17), s.FontWeight(700), s.TextColor(white.Alpha(0.85)), s.MaxLines(2), s.Margin(14, 0, 0, 0))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if cur+1 < len(lines) {
				ui.Text(lines[cur+1].Text).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(white.Alpha(0.38)), s.SingleLine(true))
			}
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

	// Covers go only into the frost, never past it over the song: the area
	// clips them, standing still as they move in it.
	area := ui.Box().Key("wall").Style(s.Position(s.Absolute), s.Top(y), s.Left(0), s.Right(0), s.Bottom(0), s.Overflow(s.Clip))
	// The trackpad and the wheel move it at once: the fingers carry it,
	// and their momentum, as far as it goes.
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	area.HandleInput(func(ev ui.InputEvent) bool {
		// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
		if ev.Kind != ui.InputScroll {
			return false
		}
		ws.off = ws.shown // a glide stops where it shows
		at := addPoint(ws.shown, ws.pan)
		ws.pan = subPoint(l.clamp(ui.Point{X: at.X - ev.DX, Y: at.Y - ev.DY}), ws.shown)
		return true
	})
	area.Children(func() {
		bounds := l.bounds
		bounds.X -= ws.pan.X
		bounds.Y -= ws.pan.Y
		// TODO(mygo 1.0): .Size(float32(l.cols) * wallPitch) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(…), s.Height(…), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Draggable takes a *ui.Signal[ui.Point] in 1.0, not a pointer: keep ws.off in a signal and pass it
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		plane := ui.Box().Key("wall-plane").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(float32(l.cols)*wallPitch), s.Height(float32(l.rows)*wallPitch)).
			Translate(ws.pan.X, ws.pan.Y).
			Draggable(&ws.off, ui.DraggableOptions{Bounds: &bounds, Snap: func(p ui.Point) ui.Point { return p }, Animation: glide})
		// TODO(mygo 1.0): DragOffset is gone: .Draggable(offset, options) writes the offset, a *ui.Signal[ui.Point]
		ws.shown = plane.DragOffset()
		at := addPoint(ws.shown, ws.pan)
		// The rows sway while the song plays, and settle while it is paused.
		swaying := pl.Playing() && !c.Preferences().ReduceMotion
		now := c.Now()
		if swaying {
			_, turn := rowSwayTarget(0, now)
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(turn)
		}
		// The covers take no press of their own, which would keep it from
		// dragging the wall: the wall finds the one under the pointer, in
		// the row under it, where that row showed in the last frame. Not one
		// under the controls, nor deep in the frost, nor one a control over
		// it takes the pointer from.
		pointRow, pointX := -1, float32(0)
		// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
		if px, py, over := plane.PointerPosition(); over && plane.Hovered() && !plane.Dragging() && px >= 0 && py >= 0 &&
			at.Y+py > frost/2 && at.Y+py < h-foot && py-float32(int(py/wallPitch))*wallPitch < wallTile {
			pointRow, pointX = int(py/wallPitch), px
		}
		planeX := plane.Bounds().X
		hover := -1
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		pressed := plane.Pressed()
		// Only the covers in view, or nearly, as far as the rows sway.
		c0 := max(0, int(math.Floor(float64((-at.X-wallSway)/wallPitch))))
		c1 := min(l.cols-1, int(math.Floor(float64((w-at.X+wallSway)/wallPitch))))
		r0 := max(0, int(math.Floor(float64(-at.Y/wallPitch))))
		r1 := min(l.rows-1, int(math.Floor(float64((h-at.Y)/wallPitch))))
		plane.Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for r := r0; r <= r1; r++ {
				// Under the frost's opaque top, a row is not built.
				if at.Y+float32(r)*wallPitch+wallTile < frost*0.1 {
					continue
				}
				// A row sways as a pose, in frames that only paint.
				// TODO(mygo 1.0): .Top(float32(r) * wallPitch) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Size(float32(l.cols) * wallPitch) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(…), s.Height(…), or the style s.Dynamic(func() s.Attr {…})
				row := ui.Box().Key(wallRow(r)).Style(s.Position(s.Absolute), s.Top(float32(r)*wallPitch), s.Left(0), s.Width(float32(l.cols)*wallPitch), s.Height(wallTile))
				if swaying {
					to, _ := rowSwayTarget(r, now)
					row.AnimatePose(s.Transform{X: to}, ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut})
				} else {
					row.AnimatePose(s.Transform{}, ui.Animation{Spring: ui.SpringOptions{Duration: 1200 * time.Millisecond}})
				}
				if r == pointRow {
					x := pointX
					if b := row.Bounds(); b.W > 0 {
						x -= b.X - planeX // how far it had swayed
					}
					col := int(math.Floor(float64(x / wallPitch)))
					if i := r*l.cols + col; x >= 0 && col < l.cols && i < len(queue) && x-float32(col)*wallPitch < wallTile {
						hover = i
						// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
						plane.Cursor(s.CursorPointer)
					}
				}
				row.Children(func() {
					for col := c0; col <= c1; col++ {
						i := r*l.cols + col
						if i >= len(queue) {
							break
						}
						lift := float32(1)
						switch {
						case i == playing || finding && i == foundAt:
							lift = 1.08
						case i == hover && pressed:
							lift = 0.96
						case i == hover:
							lift = 1.04
						}
						look := wallLook{playing: i == playing, caption: i == hover, lift: lift}
						if finding {
							look.match, look.at = f.hit[i], i == foundAt
							look.dim = !look.match && i != hover
							look.caption = look.caption || look.at
						}
						a.wallTile(&queue[i], i, float32(col)*wallPitch, look)
					}
				})
			}
		})
		if hover >= 0 {
			a.songContext(plane, &queue[hover], 0)
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if plane.Clicked() && hover >= 0 && hover != playing && queue[hover].Playable() {
			if finding {
				a.closeWallFind()
			}
			pl.Jump(hover)
		}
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

// wallLook is how a cover of the wall shows: the song playing ringed, the
// one under the pointer saying what it is, and searched, those that match
// glowing, the one the wall is at the most, and the others dim.
type wallLook struct {
	playing, caption bool
	match, at, dim   bool
	lift             float32
}

// wallTile is the cover of the i-th song of the queue, tr, x along its row.
func (a *app) wallTile(tr *netease.Track, i int, x float32, look wallLook) {
	playing, ring := look.playing, float32(0.9)
	if look.dim {
		ring = 0.35 // what is found stands out, not what plays
	}
	tile := ui.Box().Key(i).Style(s.Position(s.Absolute), s.Left(x), s.Top(0), s.Width(wallTile), s.Height(wallTile), s.Radius(14)).
		Label(tr.Name)
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	tile.AnimatePose(s.Transform{Scale: look.lift}, ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2}})
	if !tr.Playable() {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		tile.Style(ui.LiveOpacity(0.4))
	}
	if playing {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
		tile.Style(s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 30, Spread: -8, Color: s.RGBA(0, 0, 0, 0.6)}))
	}
	tile.Children(func() {
		if a.wallState.find.used {
			a.wallGlow(tr, look.match, look.at)
		}
		// It dims apart from the pose of the tile, whose spring overshoots.
		art := ui.Box().Key("art").Style(s.Width(wallTile), s.Height(wallTile))
		fade := float32(0)
		if look.dim {
			fade = 1 - wallDim
		}
		// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade fade was left out)
		art.AnimatePose(s.Transform{}, a.wallFade())
		art.Children(func() { a.cover(tr.Album.PicURL, 240, wallTile, 14) })
		if look.caption {
			// Its name and artists over a shade along its foot, on the
			// cover, so that they move with it.
			ui.Column().Key("caption").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(14), s.Padding(8), s.Gap(1), s.Justify(s.End), s.TextColor(white), ui.GradientFill(ui.LinearGradient{From: s.RGBA(0, 0, 0, 0.78), To: s.Transparent, Angle: 0})).PassThrough(true).
				Children(func() {
					ui.Text(tr.Name).Style(s.FontSize(12), s.FontWeight(700), s.SingleLine(true))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if names := tr.ArtistNames(); names != "" {
						ui.Text(names).Style(s.FontSize(10.5), s.TextColor(white.Alpha(0.7)), s.SingleLine(true))
					}
				})
		}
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
				ui.Text(clock(pl.Position())).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
			a.transport(white, white.Alpha(0.45), white, 22)
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)).Children(func() {
				ui.Text("-"+clock(pl.Duration()-pl.Position())).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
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
