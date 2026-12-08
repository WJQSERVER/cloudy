package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A row taken out of a list leaves quietly: it stops taking room at once,
// drawn where it was for a moment as it fades, a little smaller and
// softer, while the rows after it slide up into its place, together, on
// the curve the songs of a list move on as they close a gap (#304). The item
// is gone at once: what is drawn is only its picture going. In Lite it
// fades as the rows slide, shorter; with motion off it is simply gone.

// The times of a row leaving, and in Lite.
const (
	rowLeaveFade      = 180 * time.Millisecond
	rowLeaveClose     = 280 * time.Millisecond
	rowLeaveLiteFade  = 150 * time.Millisecond
	rowLeaveLiteClose = 150 * time.Millisecond
)

// rowLeave is a row on its way out of a list: before which of the items
// left it shows, how tall it was, since when, its key and how it was
// drawn.
type rowLeave struct {
	at    int
	h     float32
	since time.Time
	close *ui.Animated // from 0 as it starts to 1 as the rows have closed up
	key   any
	item  any // what it shows, for a list drawing it itself
	draw  func()
}

// rowGone is a row taken out of a list: where it was among the items,
// how tall it was, its key (as the list keys its rows), and how to draw it
// as it was, with the item as it was.
type rowGone struct {
	index int
	h     float32
	key   any
	item  any
	draw  func()
}

// leaveKey keys a row leaving apart from the rows of the items left.
type leaveKey struct{ key any }

// rowsLeave notes that the rows gone have just been taken out of list,
// their items gone already, at now, the time of the frame being built:
// they leave as the list is built.
func (a *app) rowsLeave(list string, now time.Time, gone ...rowGone) {
	if a.motion == motionOff || len(gone) == 0 {
		return
	}
	if a.leaves == nil {
		a.leaves = map[string][]*rowLeave{}
	}
	slices.SortFunc(gone, func(x, y rowGone) int { return x.index - y.index })
	ls := a.leaves[list]
	for k, g := range gone {
		// Before the item that was after it: the rows gone before it took
		// their places with them.
		at := g.index - k
		// Those leaving already after it stand after it still.
		for _, l := range ls {
			if l.at > at {
				l.at--
			}
		}
		ls = append(ls, &rowLeave{at: at, h: g.h, since: now, key: g.key, item: g.item, draw: g.draw})
	}
	slices.SortStableFunc(ls, func(x, y *rowLeave) int { return x.at - y.at })
	a.leaves[list] = ls
	a.redraw()
}

// rowLeaveTimes are how long a row takes to fade, and the rows after it to
// close up, in the motion a.
func rowLeaveTimes(m int) (fade, close time.Duration) {
	if m == motionLite {
		return rowLeaveLiteFade, rowLeaveLiteClose
	}
	return rowLeaveFade, rowLeaveClose
}

// leavingRows returns the rows on their way out of list, those whose way
// is over gone, in the order they show, and asks for the frames they move
// in.
func (a *app) leavingRows(list string) []*rowLeave {
	// Each leaving row's gap closes in an animated value the rows after it
	// bind to: made here, in the view, as they are built, for a value made
	// in the handler that noted the leave would die with it, and one made in
	// a binding again each frame.
	if ls, ok := a.leaves[list]; ok {
		for _, l := range ls {
			if l.close == nil {
				_, close := rowLeaveTimes(a.motion)
				l.close = ui.NewAnimated(0, ui.Animation{Duration: close, Ease: rowCloseEase})
				l.close.Set(1)
				// Closed up, it is gone for good, and the list is made again
				// without its ghost.
				ui.Watch(l.close.Get, func(v, _ float32) {
					if v < 1 {
						return
					}
					a.leaves[list] = slices.DeleteFunc(a.leaves[list], func(x *rowLeave) bool { return x == l })
					if list == "queue" {
						a.queueRev.Set(a.queueRev.Get() + 1)
					} else if a.listRev != nil {
						a.listRev.Set(a.listRev.Get() + 1)
					}
				})
			}
		}
		// Closed up, a row is gone for good.
		a.leaves[list] = slices.DeleteFunc(ls, func(l *rowLeave) bool {
			if l == nil {
				println("NIL LEAVE", list)
				return true
			}
			return l.close != nil && l.close.Get() >= 1
		})
	}
	c := ui.Current()
	ls := a.leaves[list]
	if len(ls) == 0 {
		return nil
	}
	now := c.Now()
	fade, close := rowLeaveTimes(a.motion)
	ls = slices.DeleteFunc(ls, func(l *rowLeave) bool { return now.Sub(l.since) >= max(fade, close) || a.motion == motionOff })
	if len(ls) == 0 {
		delete(a.leaves, list)
		return nil
	}
	a.leaves[list] = ls
	return ls
}

// leaveRow is what row r of a list of n items with ls leaving shows: the
// item at index item, or l, a row leaving. Rows leaving after the end show
// after the last item.
func leaveRow(ls []*rowLeave, r int) (item int, l *rowLeave) {
	item = r
	for _, x := range ls {
		switch {
		case x.at+countBefore(ls, x) == r:
			return -1, x
		case x.at+countBefore(ls, x) < r:
			item--
		}
	}
	return item, nil
}

// countBefore is how many of ls show before l.
func countBefore(ls []*rowLeave, l *rowLeave) int {
	return slices.Index(ls, l)
}

// leaveKeyOf keys row r of a list keyed by key, with ls leaving.
func leaveKeyOf(ls []*rowLeave, r int, key func(item int) any) any {
	item, l := leaveRow(ls, r)
	if l != nil {
		return leaveKey{l.key}
	}
	return key(item)
}

// rowLeaveClosing is how far a row stands below its place as the rows
// before it leave, k of the way closed: 0 closed.
func (a *app) rowLeaveClosing(l *rowLeave, _ time.Time) float32 {
	if a.motion == motionOff {
		return 0
	}
	if l.close == nil {
		return 0
	}
	return 1 - l.close.Get()
}

// rowCloseEase is the curve the rows after one leaving close up on: the
// one the songs of a list slide on into a gap (trackRowShift).
func rowCloseEase(t float32) float32 {
	return ui.CubicBezier(0.22, 0.8, 0.25, 1)(t)
}

// leaveShift is how far down the item at index item stands from its place,
// the rows leaving before it, gap apart, closing up.
func (a *app) leaveShift(ls []*rowLeave, item int, gap float32, now time.Time) float32 {
	y := float32(0)
	for _, l := range ls {
		if l.at <= item {
			y += (l.h + gap) * a.rowLeaveClosing(l, now)
		}
	}
	return y
}

// leaveGhost draws l, one of ls leaving, in a list whose rows are gap
// apart: taking no room, the rows after it rising over it, it fades where
// it was, a little smaller and softer, and takes neither the pointer nor
// the focus.
func (a *app) leaveGhost(ls []*rowLeave, l *rowLeave, gap float32) {
	c := ui.Current()
	now := c.Now()
	fade, _ := rowLeaveTimes(a.motion)
	k := easeOutCubic(clamp01(float32(now.Sub(l.since)) / float32(fade)))
	// Where it was: moved as the rows before it are, by those leaving
	// before it closing up.
	shift := float32(0)
	for _, x := range ls {
		if x == l {
			break
		}
		shift += (x.h + gap) * a.rowLeaveClosing(x, now)
	}
	// The ghost goes on fading by itself: an animated value asks for the
	// frames it moves in, and its style follows it.
	// At least a millisecond apart: At rounds toward zero near the end.
	gone := ui.Keyframes([]ui.Keyframe{{Value: k}, {At: max(time.Millisecond, time.Duration(float32(fade)*(1-k))), Value: 1, Ease: ui.EaseOut}}, ui.KeyframeOptions{NonMotion: true})
	// The list puts gap on both sides of a row: it takes none of them.
	ui.Box().Key(leaveKey{l.key}).Style(style.Height(0), style.Margin(-gap, 0, 0, 0)).Children(func() {
		ghost := ui.Column().Key("ghost").Style(style.Position(style.Absolute), style.Top(shift+gap), style.Left(0), style.Right(0), style.Height(l.h),
			style.Opacity(func() float32 { return 1 - gone.Get() }),
			style.Scale(func() float32 { return 1 - 0.03*gone.Get() })).
			Blur(func() float64 { return 3 * float64(gone.Get()) }).
			PassThrough(true).AccessHidden(true)
		ghost.Children(func() { l.draw() })
	})
}

// keyedSeen is what a list keyed by its items showed last: which list, as
// sorted and filtered (view), its items' keys in order, the items, and the
// heights their rows were laid out at.
type keyedSeen struct {
	view  string
	keys  []any
	items map[any]any
	h     map[any]float32
}

// keyedRowsLeaving notes the items of list gone since the frame before,
// the list showing the same view, its items now keyed by keys, item(i)
// the item i is, and returns the rows on their way out of it: those gone,
// if the rest are there in their order and nothing came, no more than
// most, each leaving as its row was laid out last.
func (a *app) keyedRowsLeaving(list, view string, keys []any, item func(i int) any, most int) []*rowLeave {
	c := ui.Current()
	if a.seen == nil {
		a.seen = map[string]*keyedSeen{}
	}
	s := a.seen[list]
	if s == nil {
		s = &keyedSeen{}
		a.seen[list] = s
	}
	switch {
	case s.view != view:
		delete(a.leaves, list)
	case !slices.Equal(s.keys, keys):
		gone, ok := rowsGone(s.keys, keys)
		if ok && len(gone) > 0 && len(gone) <= most {
			var leave []rowGone
			for _, n := range gone {
				k := s.keys[n]
				if h, laid := s.h[k]; laid && h > 0 {
					leave = append(leave, rowGone{index: n, h: h, key: k, item: s.items[k]})
				}
			}
			a.rowsLeave(list, c.Now(), leave...)
		}
	}
	if s.view != view || !slices.Equal(s.keys, keys) {
		items := make(map[any]any, len(keys))
		h := make(map[any]float32, len(keys))
		for i, k := range keys {
			items[k] = item(i)
			if x, ok := s.h[k]; ok {
				h[k] = x
			}
		}
		*s = keyedSeen{view: view, keys: slices.Clone(keys), items: items, h: h}
	}
	return a.leavingRows(list)
}

// keyedRowLaid notes that the row of key in list was laid out h tall.
func (a *app) keyedRowLaid(list string, key any, h float32) {
	if s := a.seen[list]; s != nil && s.h != nil {
		s.h[key] = h
	}
}

// rowsGone returns where the keys of was gone from is were, if the rest
// are there in their order and nothing came.
func rowsGone(was, is []any) ([]int, bool) {
	var gone []int
	j := 0
	for i := range was {
		if j < len(is) && was[i] == is[j] {
			j++
			continue
		}
		gone = append(gone, i)
	}
	return gone, j == len(is)
}
