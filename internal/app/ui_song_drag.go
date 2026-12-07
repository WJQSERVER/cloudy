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
)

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

	settling bool
	settleAt time.Time
	jumped   bool // the card's way to where it settles began
}

// moving reports whether the song is in the pointer's hand.
func (d *songDrag) moving() bool { return d.on && !d.settling }

// follow takes the drag of the list's rows as of its last frame: one that
// began, goes on, or was given up.
func (a *app) followSongDrag(pl *netease.Playlist, lowest float32) {
	d := &a.songDrag
	if d.on && (pl == nil || pl.ID != d.pid) {
		d.on = false
	}
	if pl == nil {
		return
	}
	rd, dragging := a.trackList.Drag()
	if !dragging {
		if d.moving() {
			d.settle()
		}
		return
	}
	if !d.moving() {
		i := rd.Row - 1
		if i < 0 || i >= len(pl.Tracks) {
			return
		}
		*d = songDrag{on: true, pid: pl.ID, id: pl.Tracks[i].ID, from: i, slot: i, n: d.n + 1, base: d.base, left: d.left, width: d.width}
		d.ids = []int64{d.id}
		if a.batchActive(pl.ID) && a.batch.selected[d.id] {
			d.ids = nil
			for _, tr := range a.chosenOf(pl.Tracks) {
				d.ids = append(d.ids, tr.ID)
			}
		}
	}
	// Along the list alone, and no further than it shows.
	d.y = rd.Y - rd.GrabY
	if lowest > 0 {
		d.y = min(d.y, lowest-songRowH)
	}
	d.slot = int(math.Round(float64((d.y - d.base) / songRowH)))
	d.slot = min(max(d.slot, 0), len(pl.Tracks)-1)
}

// settle lets the song go where it is.
func (d *songDrag) settle() { d.settling, d.settleAt, d.jumped = true, time.Now(), false }

// dropSongs moves the songs dragged to where the one grabbed would be.
func (a *app) dropSongs(pl *netease.Playlist) {
	d := &a.songDrag
	if !d.moving() || d.pid != pl.ID {
		return
	}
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

// noteRow notes where the rows are, from row, the song's listed at i.
func (d *songDrag) noteRow(row ui.Element, i int) {
	if d.on && i == d.from && !d.settling {
		// Kept though it scrolled out of view.
		return
	}
	if r := row.LayoutBounds(); r.H > 0 {
		d.base, d.left, d.width = r.Y-float32(i)*songRowH, r.X, r.W
	}
}

// songCard shows the song dragged over the list, with cells, the columns of
// its row, the place in the list it is at, and how far it is lifted. The room
// between top and bottom is where the list shows.
func (a *app) songCard(pl *netease.Playlist, top, bottom float32, cells func(card ui.Element, tr *netease.Track, at int, lift float32)) {
	c := ui.Current()
	d := &a.songDrag
	if !d.on || pl == nil {
		return
	}
	at := slices.IndexFunc(pl.Tracks, func(tr netease.Track) bool { return tr.ID == d.id })
	if at < 0 || d.settling && a.motion != motionFull {
		d.on = false
		a.redraw()
		return
	}
	p := a.pal
	tr := &pl.Tracks[at]
	// TODO(mygo 1.0): .Inert is not in 1.0: see docs/ui/migration.md
	over := ui.Box().Key("song-drag").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).Inert()
	o := over.LayoutBounds()
	if o.H <= 0 {
		// Not laid out yet: its place is known in the next frame.
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
	}
	over.Children(func() {
		// TODO(mygo 1.0): .Width(d.width) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Left(d.left - o.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		card := ui.Box().Key(d.n).Style(s.Position(s.Absolute), s.Height(songRowH), s.Width(d.width), s.Left(d.left-o.X))
		// Where it is: in the hand, or on its way to its row, wherever the
		// list scrolls that meanwhile.
		y, shown, away := d.y, at, float32(0)
		if d.settling {
			home := d.base + float32(at)*songRowH
			if !d.jumped {
				d.jumped = true
				// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
				card.Jump("settle", d.y-home)
			}
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			off := card.AnimateTo("settle", 0, motionLand)
			y, away = home+off, float32(math.Abs(float64(off)))
		} else {
			shown = d.slot
		}
		// Settling, the pane stays until the song is nearly home, so that the
		// two end together.
		lift := b2f(!d.settling || away > 6)
		if a.motion != motionOff {
			lift = clamp01(card.AnimateTo("lift", lift, motionFast))
		}
		if d.settling && lift < 0.01 && away < 0.5 {
			d.on = false
			a.redraw()
			return
		}
		y = min(max(y, top-songRowH), bottom)
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		card.Style(s.Top(y - o.Y))
		card.Children(func() {
			reach := lift
			if a.motion != motionFull {
				reach = 0
			}
			// The sheets of those that go along, peeking out under it.
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := min(len(d.ids)-1, 2); i >= 1; i-- {
				in, down := float32(i)*10-songLiftOut*reach, float32(i)*5
				// TODO(mygo 1.0): .Left(in) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Right(in) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Top(down) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.hover.Over(p.bg)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Opacity(lift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key(-i).Style(s.Position(s.Absolute), s.Left(in), s.Right(in), s.Top(down), s.Height(songRowH), s.Radius(14), s.Background(p.hover.Over(p.bg)), s.BorderWidth(0.5), s.BorderColor(p.hairline), s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: -4, Color: s.RGBA(0, 0, 0, 0.18)}), s.Opacity(lift))
			}
			// The pane reaches out from under the row: by layout, as glass
			// under a transform turns opaque.
			// TODO(mygo 1.0): .Left(-songLiftOut * reach) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Right(-songLiftOut * reach) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(-songLiftUp * reach) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Bottom(-songLiftUp * reach) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Opacity(lift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			pane := ui.Box().Key("pane").Style(s.Position(s.Absolute), s.Left(-songLiftOut*reach), s.Right(-songLiftOut*reach), s.Top(-songLiftUp*reach), s.Bottom(-songLiftUp*reach), s.Opacity(lift))
			a.paneSurface(pane, 14, false).Style(s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -10, Color: s.RGBA(0, 0, 0, 0.36)}))
			pane.Children(func() {
				// Its words are read over the rows it passes.
				wash := p.bg.Alpha(0.55)
				if tint, ok := a.rowTint(tr.Album.PicURL); ok {
					wash = tint.Alpha(0.16).Over(p.bg).Alpha(0.62)
				}
				// TODO(mygo 1.0): .Background(wash) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Radius(14), s.Background(wash))
			})
			cells(card, tr, shown, lift)
		})
	})
}
