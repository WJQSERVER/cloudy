package app

import (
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

	settling  bool
	settleAt  time.Time
	jumped    bool         // the card's way to where it settles began
	settleOff *ui.Animated // how far it still is from its row, on its way there
	watching  bool         // whether the list's drag is followed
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
	if !d.watching && a.trackList != nil {
		// The list drags its rows itself in 1.0 (ListElement.Reorder), drawing
		// the row that follows the pointer and the line where it goes: the app
		// keeps what goes on and where the rows are, for what else asks.
		d.watching = true
		a.trackList.OnDragging(func(on bool) {
			d.on, d.pid = on, pl.ID
			if first, _ := a.trackList.Visible(); first >= 0 {
				d.base = float32(first) * songRowH
			}
		})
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

// settle lets the song go where it is.
func (d *songDrag) settle() { d.settling, d.settleAt, d.jumped = true, time.Now(), false }

// dropSongs moves the songs dragged to where the one grabbed would be.
func (a *app) dropSongs(pl *netease.Playlist) {
	a.listRev.Set(a.listRev.Get() + 1)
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
// between top and bottom is where the list shows. It follows itself frame by
// frame while it settles, a branch of what it shows now.
func (a *app) songCard(pl *netease.Playlist, top, bottom float32, cells func(card ui.Element, tr *netease.Track, at int, lift float32)) {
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
	over := ui.Box().Key("song-drag").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).IgnoreInput(true).AccessHidden(true)
	frame := ui.NewSignal(0)
	over.Children(func() {
		ui.DynamicOn(frame.Get, func(_ int) {
			o := over.Bounds()
			card := ui.Box().Key(d.n).Style(s.Position(s.Absolute), s.Height(songRowH), s.Width(d.width), s.Left(d.left-o.X))
			// Where it is: in the hand, or on its way to its row, wherever the
			// list scrolls that meanwhile.
			y, away := d.y, float32(0)
			shown := d.slot
			if d.settling {
				home := d.base + float32(at)*songRowH
				if d.settleOff == nil {
					d.settleOff = ui.NewAnimated(d.y-home, motionLand)
					d.settleOff.Set(0)
				}
				off := d.settleOff.Get()
				y, away = home+off, abs32(off)
			}
			// Settling, the pane stays until the song is nearly home, so that the
			// two end together.
			lift := float32(1)
			if d.settling {
				lift = clamp01(away / 6)
			}
			if d.settling && lift < 0.01 && away < 0.5 {
				d.on, d.settleOff = false, nil
				a.redraw()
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
	ui.OnFrame(func(ui.Frame) bool {
		frame.Update(func(n int) int { return n + 1 })
		return d.on
	})
}
