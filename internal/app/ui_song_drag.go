package app

import (
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A song dragged to another place in the listener's own playlist lifts off
// the list, on a pane washed in its cover's color, and the songs it passes
// make room for it, their numbers with them; let go, it settles into that
// room, and the pane with it. Of songs chosen, the one grabbed stands for
// all, the others' sheets under it.

const (
	songRowH = 54 // a song row's height
	// songLiftOut is how far the pane of a song lifted reaches out past its
	// row, on each side, and songLiftUp over and under it.
	songLiftOut, songLiftUp = 8, 1
	// songDragEdge is how near the list's top or bottom the pointer scrolls
	// it, and songDragSpeed how far it scrolls in a frame there.
	songDragEdge  = 24
	songDragSpeed = 12
)

// songDragValue is what a song's row drags: the app's own, so that the drag
// follows where it is as the rows of the list make room, rather than the
// list moving its rows itself.
type songDragValue struct{}

// songDrag is the song being dragged, or settling where it was let go.
type songDrag struct {
	on   bool
	pid  int64
	id   int64   // the song grabbed
	ids  []int64 // all that move, in their order
	from int     // where it was listed
	slot int     // where it would be
	n    int     // counts drags, to start each card's motion anew
	y    float32 // the top of its card, in the window

	base        float32 // where the first song's row is, in the window, as it scrolls
	left, width float32 // where the rows are

	settling   bool
	settleAt   time.Time
	jumped     bool    // the card's way to where it settles began
	settleFrom float32 // how far from its row it was as it settled
	dropped    bool    // let go over the list, where it goes
	grabY      float32 // where the row was grabbed, from its top
	pressed    int     // the song whose row was pressed, and where
	pressedY   float32
	pressedAt  bool
	list       *ui.ListElement[int, any] // the list whose drag is followed
	rows       map[int]ui.Element        // the rows built, by the song listed at each
	loop       *ui.FrameLoop             // asks for the frames the card moves in
}

// moving reports whether the song is in the pointer's hand.
func (d *songDrag) moving() bool { return d.on && !d.settling }

// follow takes the drag of the list's rows as of its last frame: one that
// began, goes on, or was given up.
func (a *app) followSongDrag(pl *netease.Playlist, lowest float32) {
	d := &a.songDrag
	if d.on && (pl == nil || pl.ID != d.pid) {
		d.reset()
	}
	if pl == nil {
		return
	}
	if !d.moving() {
		return
	}
	// Along the list alone, and no further than it shows.
	if lowest > 0 {
		d.y = min(d.y, lowest-songRowH)
	}
	d.slot = min(max(d.slot, 0), len(pl.Tracks)-1)
}

// reset lets go of a drag.
func (d *songDrag) reset() {
	d.on, d.settling, d.dropped = false, false, false
	d.jumped = false
}

// settle lets the song go where it is, its card gliding from where it is to
// its row.
func (d *songDrag) settle() {
	if d.settling {
		return
	}
	d.settling, d.settleAt, d.jumped = true, ui.Current().Now(), false
}

// settleTime is how long a settling card takes: the motion's own length.
func settleTime() time.Duration {
	if motionLand.Duration > 0 {
		return motionLand.Duration
	}
	return motionLand.Spring.Duration
}

// dragBegan starts dragging the song listed at from, the row of which the
// pointer grabbed y below its top, in pl.
func (a *app) dragBegan(pl *netease.Playlist, from int, y float32) {
	d := &a.songDrag
	if from < 0 || from >= len(pl.Tracks) {
		return
	}
	*d = songDrag{
		on: true, pid: pl.ID, id: pl.Tracks[from].ID, from: from, slot: from,
		n: d.n + 1, base: d.base, left: d.left, width: d.width,
		grabY: y, list: d.list, rows: d.rows, loop: d.loop,
	}
	d.ids = []int64{d.id}
	if a.batchActive(pl.ID) && a.batch.selected[d.id] {
		d.ids = d.ids[:0]
		for _, tr := range a.chosenOf(pl.Tracks) {
			d.ids = append(d.ids, tr.ID)
		}
	}
	if d.loop != nil {
		d.loop.Start()
	}
	a.redraw()
}

// dragMoved follows the pointer dragging rows of pl to at: the song's row
// and the place it would take among the songs.
func (a *app) dragMoved(pl *netease.Playlist, at ui.Point) {
	d := &a.songDrag
	if d.on && d.pid != pl.ID {
		d.reset()
	}
	base, ok := d.rowBase()
	if !ok {
		return
	}
	if !d.on {
		from := d.pressed
		if !d.pressedAt {
			from = int(math.Floor(float64((at.Y - base) / songRowH)))
		}
		from = min(max(from, 0), len(pl.Tracks)-1)
		y := at.Y - base - float32(from)*songRowH
		if d.pressedAt {
			y = d.pressedY - base - float32(from)*songRowH
		}
		d.pressedAt = false
		a.dragBegan(pl, from, y)
	} else if d.settling && !d.dropped {
		// Back over the list before it settled: it goes on.
		d.settling, d.jumped = false, false
	}
	if !d.moving() {
		return
	}
	d.y = at.Y - d.grabY
	slot := int(math.Round(float64((d.y - base) / songRowH)))
	d.slot = min(max(slot, 0), len(pl.Tracks)-1)
	// Near the list's top or bottom it scrolls, as the list's own reorder does.
	if r := a.trackList.LayoutBounds(); r.H > 0 {
		switch {
		case at.Y < r.Y+songDragEdge:
			a.trackList.ScrollBy(-songDragSpeed * min((r.Y+songDragEdge-at.Y)/songDragEdge, 1))
		case at.Y > r.Y+r.H-songDragEdge:
			a.trackList.ScrollBy(songDragSpeed * min((at.Y-(r.Y+r.H-songDragEdge))/songDragEdge, 1))
		}
	}
}

// dragOver notes that what pl drags came over the list, or left it, as it
// is let go or given up.
func (a *app) dragOver(pl *netease.Playlist, over bool) {
	d := &a.songDrag
	if over || !d.on || d.pid != pl.ID || d.dropped {
		return
	}
	d.settle()
}

// noteRow notes where the rows are, from row, the song's listed at i, and
// what the row drags, the app following the drag itself.
func (d *songDrag) noteRow(row ui.Element, i int) {
	row.DragFrom(func() any { return songDragValue{} })
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 0 {
			return
		}
		d.pressed, d.pressedY, d.pressedAt = i, ev.Window.Y, true
		// A press while the last card settles starts another drag.
		if d.settling {
			d.on, d.settling, d.dropped, d.jumped = false, false, false, false
		}
	})
	if r := row.LayoutBounds(); r.H > 0 {
		d.base, d.left, d.width = r.Y-float32(i)*songRowH, r.X, r.W
	}
	if d.rows == nil {
		d.rows = map[int]ui.Element{}
	}
	d.rows[i] = row
}

// rowBase finds where the first song's row is now, as the list scrolls:
// from any row built, which stands the songs apart by their height.
func (d *songDrag) rowBase() (float32, bool) {
	for i, row := range d.rows {
		if !row.Valid() {
			delete(d.rows, i)
			continue
		}
		if r := row.LayoutBounds(); r.H > 0 {
			d.base, d.left, d.width = r.Y-float32(i)*songRowH, r.X, r.W
			return d.base, true
		}
	}
	return d.base, d.rows != nil
}

// dropSongs moves the songs dragged to where the one grabbed would be.
func (a *app) dropSongs(pl *netease.Playlist) {
	d := &a.songDrag
	if !d.on || d.pid != pl.ID {
		return
	}
	d.dropped = true
	d.settle()
	if d.slot == d.from && len(d.ids) == 1 {
		return
	}
	// Before the first song from there on that stays.
	before, at := netease.AtEnd, 0
	for _, tr := range pl.Tracks {
		if tr.ID == d.id {
			continue
		}
		if at >= d.slot && !slices.Contains(d.ids, tr.ID) {
			before = tr.ID
			break
		}
		at++
	}
	a.moveSongs(pl.ID, d.ids, before)
	// After the songs changed: the list is made again from them.
	a.listRev.Set(a.listRev.Get() + 1)
}

// part is how many rows up or down the song listed at i moves to make room
// for the one dragged.
func (d *songDrag) part(i int) int {
	switch {
	case !d.moving() || i == d.from:
	case d.from < i && i <= d.slot:
		return -1
	case d.slot <= i && i < d.from:
		return 1
	}
	return 0
}

// goesAlong reports whether the song id moves with the one grabbed.
func (d *songDrag) goesAlong(id int64) bool {
	return d.moving() && id != d.id && slices.Contains(d.ids, id)
}

// songCard shows the song dragged over the list, with cells, the columns of
// its row, the place in the list it is at, and how far it is lifted. The room
// between top and bottom is where the list shows. It follows itself frame by
// frame while it settles, a branch of what it shows now.
func (a *app) songCard(pl *netease.Playlist, top, bottom float32, cells func(card ui.Element, tr *netease.Track, at int, lift float32)) {
	d := &a.songDrag
	if pl == nil {
		if d.on {
			d.reset()
			a.redraw()
		}
		return
	}
	// The rows drag what the app follows itself (songDragValue): where the
	// pointer is and where the rows are.
	if d.list != a.trackList {
		d.list = a.trackList
		a.trackList.OnDragMove(func(_ songDragValue, at ui.Point) { a.dragMoved(pl, at) })
		a.trackList.OnDragOver(func(_ songDragValue, over bool) { a.dragOver(pl, over) })
		a.trackList.OnDrop(func(_ songDragValue, at ui.Point) {
			if d.on {
				a.dragMoved(pl, at)
				a.dropSongs(pl)
			}
		})
	}
	p := a.pal
	over := ui.Box().Key("song-drag").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).IgnoreInput(true).AccessHidden(true)
	frame := ui.NewSignal(0)
	over.Children(func() {
		ui.DynamicOn(frame.Get, func(_ int) {
			if !d.on {
				return
			}
			at := slices.IndexFunc(pl.Tracks, func(tr netease.Track) bool { return tr.ID == d.id })
			if at < 0 {
				d.on = false
				return
			}
			tr := &pl.Tracks[at]
			o := over.Bounds()
			card := ui.Box().Key(d.n).Style(s.Position(s.Absolute), s.Height(songRowH), s.Width(d.width), s.Left(d.left-o.X))
			// Where it is: in the hand, or on its way to its row, wherever the
			// list scrolls that meanwhile.
			y, away := d.y, float32(0)
			shown := d.slot
			if d.settling {
				home := d.base + float32(at)*songRowH
				if !d.jumped {
					d.jumped = true
					d.settleFrom = d.y - home
				}
				k := clamp01(float32(ui.Current().Now().Sub(d.settleAt)) / float32(settleTime()))
				off := d.settleFrom * (1 - easeOutCubic(k))
				y, away = home+off, abs32(off)
			}
			// Settling, the pane stays until the song is nearly home, so that the
			// two end together.
			lift := float32(1)
			if d.settling {
				lift = clamp01(away / 6)
			}
			if d.settling && lift < 0.01 && away < 0.5 {
				d.on = false
				return
			}
			y = min(max(y, top-songRowH), bottom)
			card.Style(s.Top(y - o.Y))
			card.Children(func() {
				reach := lift
				if a.motion != motionFull {
					reach = 0
				}
				// The sheets of those that go along, peeking out under it.
				for i := min(len(d.ids)-1, 2); i >= 1; i-- {
					in, down := float32(i)*10-songLiftOut*reach, float32(i)*5
					ui.Box().Key(-i).Style(s.Position(s.Absolute), s.Left(in), s.Right(in), s.Top(down), s.Height(songRowH), s.Radius(14), s.Background(p.hover.Over(p.bg)), s.BorderWidth(0.5), s.BorderColor(p.hairline), s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: -4, Color: s.RGBA(0, 0, 0, 0.18)}), s.Opacity(lift))
				}
				// The pane reaches out from under the row: by layout, as glass
				// under a transform turns opaque.
				pane := ui.Box().Key("pane").Style(s.Position(s.Absolute), s.Left(-songLiftOut*reach), s.Right(-songLiftOut*reach), s.Top(-songLiftUp*reach), s.Bottom(-songLiftUp*reach), s.Opacity(lift))
				a.paneSurface(pane, 14, false).Style(s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -10, Color: s.RGBA(0, 0, 0, 0.36)}))
				pane.Children(func() {
					// Its words are read over the rows it passes.
					wash := p.bg.Alpha(0.55)
					if tint, ok := a.rowTint(tr.Album.PicURL); ok {
						wash = tint.Alpha(0.16).Over(p.bg).Alpha(0.62)
					}
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Radius(14), s.Background(wash))
				})
				cells(card, tr, shown, lift)
			})
		})
	})
	d.loop = ui.OnFrame(func(ui.Frame) bool {
		frame.Update(func(n int) int { return n + 1 })
		return d.on
	})
}
