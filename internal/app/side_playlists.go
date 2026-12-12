package app

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const sidePlaylistGap = 4

type mineSidebar struct {
	rev        *ui.Signal[int] // counts the section's own changes, which its rows follow
	expanded   *bool           // nil follows the sidebar setting
	revealMore bool            // keep the footer in view when it moves up on collapse
	drag       int64           // playlist ID, 0 when idle
	released   bool
	// moved is how far the pointer moved the dragged one down since it
	// took hold of it, scroll0 where the sidebar was scrolled then; to is
	// the place it would go to, as of the last frame.
	moved   float32
	scroll0 float32
	to      int
	shown   int // how many rows the sidebar showed as the drag began
	// The drag itself: where Draggable holds the row, whether it drags it,
	// where the pointer is, and what each row was laid out as last.
	off      *ui.Signal[ui.Point]
	dragging *ui.Signal[bool]
	pointer  ui.Point
	places   map[int64]*sideRowPlace
	// The press under way, kept here rather than in a grip's closure
	// or a Draggable's state: the rows are made again as the drag
	// moves them (rev), and a grip made again mid-drag must carry
	// the press on, which element-bound drag state cannot.
	pressed bool
	dragID  int64
	// The edge-scroll tick's context, as last built: started at a
	// press (a loop registered at build would stop at once, no drag
	// being under way yet), ticking while the drag lasts.
	tickRows  ui.Element
	navList   ui.Element // the sidebar's scroll view, for its viewport bounds
	tickLists []netease.Playlist
	tickFirst int
	tickShown int
	tickOn    bool
}

// revSignal is the section's revision, made as first asked for.
func (d *mineSidebar) revSignal() *ui.Signal[int] {
	if d.rev == nil {
		d.rev = ui.NewSignal(0)
	}
	return d.rev
}

// bump has the section made again, for a change its builders read as
// plain fields (expanded while toggling, the drag while moving).
func (d *mineSidebar) bump() {
	rev := d.revSignal()
	rev.Set(rev.Get() + 1)
}

// sideRowPlace is where a row of the listener's playlists was laid out
// last, and in which order of them, for it to glide from there as the
// order changes rather than jump (as songs do in a playlist, trackRowShift):
// how far it is moved off its place, and how far it is lifted.
type sideRowPlace struct {
	top   float32
	order uint64
	shift *ui.Animated
	lift  *ui.Animated
}

// sideRowShift is how far row id, laid out at top in the order order, is moved
// off its place: part of a row's step, to make room for one dragged past
// it, gliding there; after the order changed, from where it showed to its
// new place. One in the hand (follow) is where the pointer has it. What it
// returns is followed by the row's style.
func (a *app) sideRowShift(id int64, top, part float32, order uint64, follow bool, live ...func() float32) *ui.Animated {
	d := &a.mineSidebar
	if d.places == nil {
		d.places = map[int64]*sideRowPlace{}
	}
	place := d.places[id]
	anim := ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.CubicBezier(0.22, 0.8, 0.25, 1)}
	if a.mineSidebar.drag != 0 {
		anim = motionLand
	}
	if place == nil {
		place = &sideRowPlace{top: top, order: order, shift: ui.NewAnimated(part, anim), lift: ui.NewAnimated(0, motionFast)}
		d.places[id] = place
	}
	switch {
	case follow || a.motion != motionFull:
		place.shift.Jump(part)
	case place.order != order && place.top != top:
		place.shift.Jump(place.shift.Get() + place.top - top)
		place.shift.Animate(part, motionLand)
	default:
		place.shift.Animate(part, anim)
	}
	place.top, place.order = top, order
	if !follow && len(live) > 0 && live[0] != nil {
		// The part while a drag is under way: followed from the
		// drag's own signals, so rows make room as it moves
		// without being made again (which would lose the grip's
		// press mid-drag).
		ui.Effect(func() {
			target := live[0]()
			move := anim
			if a.mineSidebar.drag != 0 {
				move = motionLand
			}
			place.shift.Animate(target, move)
		})
	}
	return place.shift
}

// sideOrderPrint tells one order of playlists from another.
func sideOrderPrint(lists []netease.Playlist) uint64 {
	h := uint64(14695981039346656037)
	for _, pl := range lists {
		h = (h ^ uint64(pl.ID)) * 1099511628211
	}
	return h
}

// orderedMine keeps the sidebar's local order independent of the main page.
func (a *app) orderedMine(lists []netease.Playlist) []netease.Playlist {
	if a.profile == nil {
		return lists
	}
	if a.settings.SidebarRecent {
		return a.recentMine(lists)
	}
	order := a.settings.SidebarPlaylistOrder[a.profile.UserID]
	if len(order) == 0 {
		return lists
	}
	byID := make(map[int64]netease.Playlist, len(lists))
	out := make([]netease.Playlist, 0, len(lists))
	for _, pl := range lists {
		if pl.SpecialType == 5 {
			out = append(out, pl)
		} else {
			byID[pl.ID] = pl
		}
	}
	for _, id := range order {
		if pl, ok := byID[id]; ok {
			out = append(out, pl)
			delete(byID, id)
		}
	}
	for _, pl := range lists {
		if _, ok := byID[pl.ID]; ok {
			out = append(out, pl)
		}
	}
	return out
}

func (a *app) minePlaylistRows(rows ui.Element, lists []netease.Playlist) {
	lists = a.orderedMine(lists)
	expanded := a.settings.SidebarAll
	if a.mineSidebar.expanded != nil {
		expanded = *a.mineSidebar.expanded
	}
	shown := len(lists)
	if !expanded {
		shown = min(shown, sidebarShown)
	}
	first := 0
	for first < shown && lists[first].SpecialType == 5 {
		first++
	}
	// The one dragged lifts off the list and follows the pointer; those it
	// passes make room for it, as songs do in a playlist; let go, it
	// settles into that room (ui_song_drag.go).
	d := &a.mineSidebar
	step := a.side().row + sidePlaylistGap
	d.shown = shown
	from, dy := -1, float32(0)
	d.to = -1
	if d.drag != 0 && a.profile != nil && shown-first > 1 {
		from = slices.IndexFunc(lists[:shown], func(pl netease.Playlist) bool { return pl.ID == d.drag })
	}
	if from >= first {
		dy = a.mineDragAt(from, first, shown, step)
	} else {
		from = -1
	}
	order := sideOrderPrint(lists[:shown])
	for i := range shown {
		sortable := a.profile != nil && shown-first > 1 && lists[i].SpecialType != 5 && !a.settings.SidebarRecent
		live := func() float32 { return a.mineDragPart(lists, i, first, shown, step) }
		if i == from {
			// Its room, where it lifted off.
			ui.Box().Key("lifted-room").Style(s.Height(a.side().row))
			continue
		}
		part := float32(0)
		switch {
		case from < 0:
		case from < i && i <= d.to:
			part = -step
		case d.to <= i && i < from:
			part = step
		}
		a.minePlaylistRow(&lists[i], sortable, float32(i)*step, part, order, false, live)
	}
	if from >= 0 {
		// Last, to show over those it passes.
		a.minePlaylistRow(&lists[from], true, float32(from)*step, dy, order, true)
	}
	if len(lists) > sidebarShown {
		a.minePlaylistFooter(len(lists), expanded)
	}
	a.finishMinePlaylistDrag(rows, lists, first, shown)
	d.tickRows, d.tickLists, d.tickFirst, d.tickShown = rows, lists, first, shown
}

// mineDragPart is how far row i is moved off its place while playlist
// d.drag is being dragged: a step toward the room it leaves, or, for
// the dragged row itself, how far the pointer has it from its place.
func (a *app) mineDragPart(lists []netease.Playlist, i, first, shown int, step float32) float32 {
	d := &a.mineSidebar
	if d.off != nil {
		_ = d.off.Get()
	}
	if d.drag == 0 {
		return 0
	}
	from := slices.IndexFunc(lists[:shown], func(pl netease.Playlist) bool { return pl.ID == d.drag })
	if from < first {
		return 0
	}
	if i == from {
		return a.mineDragAt(from, first, shown, step)
	}
	to := d.to
	switch {
	case from < i && i <= to:
		return -step
	case to <= i && i < from:
		return step
	}
	return 0
}

// dragEdgeScroll keeps the sidebar scrolling while a drag holds
// against its edge, and notes where the dragged row would go.
func (a *app) dragEdgeScroll(rows ui.Element, lists []netease.Playlist, first, shown int) {
	c := ui.Current()
	d := &a.mineSidebar
	if d.drag == 0 {
		return
	}
	from := slices.IndexFunc(lists[:shown], func(pl netease.Playlist) bool { return pl.ID == d.drag })
	if a.profile == nil || from < first || shown-first < 2 {
		return
	}
	sz := c.Size().Get()
	sideW := a.sideWidth(sz.Width)
	step := a.side().row + sidePlaylistGap
	a.mineDragAt(from, first, shown, step)
	pointer := d.pointer
	const edge = 32
	if sz.Height <= 2*edge || pointer.X < 0 || pointer.X >= sideW {
		return
	}
	// Against the list's own edges, not the window's: the list ends
	// above the window's foot (the player bar's room below it).
	top, bottom := float32(0), sz.Height
	if d.navList.Valid() {
		lb := d.navList.Bounds()
		top, bottom = lb.Y, lb.Y+lb.H
	}
	yScroll := a.navScroll.Y()
	lo := min(yScroll, max(0, yScroll+top-edge))
	hi := max(yScroll, min(a.navScroll.MaxY(), yScroll+top+float32(shown)*step-(bottom-top)+edge))
	switch {
	case pointer.Y < top+edge:
		a.navScroll.ScrollTo(0, max(lo, yScroll-min(16, (top+edge-pointer.Y)/2)))
	case pointer.Y > bottom-edge:
		a.navScroll.ScrollTo(0, min(hi, yScroll+min(16, (pointer.Y-(bottom-edge))/2)))
	}
	// No redraw to schedule: the scroll offset's own change lays
	// out again, and the drag tick runs the next frame.
}

// mineDragAt notes where the playlist dragged, listed at from, would go
// among first to shown, rows step apart, as the pointer over rows has it,
// and returns how far it is off its place: as far as the pointer moved
// since it took hold of it, along the list, no further than its ends.
func (a *app) mineDragAt(from, first, shown int, step float32) float32 {
	d := &a.mineSidebar
	// The sidebar scrolling under the pointer moves it along the list too.
	y := float32(from)*step + d.moved + a.navScroll.Y() - d.scroll0
	top := min(max(y, float32(first)*step), float32(shown-1)*step)
	d.to = min(max(int(math.Round(float64(top/step))), first), shown-1)
	return top - float32(from)*step
}

// minePlaylistRow is a row of the listener's own playlists in the sidebar,
// laid out at top, moved part off it; lifted, out of the list's flow and
// in the pointer's hand, on a pane over the rows it passes.
func (a *app) minePlaylistRow(pl *netease.Playlist, sortable bool, top, part float32, order uint64, lifted bool, live ...func() float32) {
	row := ui.Box().Key(pl.ID).Style(s.Height(a.side().row))
	if lifted {
		row.Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(top))
	}
	shift := a.sideRowShift(pl.ID, top, part, order, lifted, live...)
	place := a.mineSidebar.places[pl.ID]
	place.lift.Set(b2f(lifted))
	row.Style(s.Y(func() float32 { return shift.Get() }))
	// A solid sheet under it, not glass, which is laid over what is in it,
	// painted under its row as positioned elements paint over it: in the
	// hand it hides the rows it passes; it fades only as it settles, where
	// none is under it.
	p := a.pal
	fill, edge := p.hover.Over(p.bg), p.hairline
	row.Draw(func(pt *ui.Painter, r ui.Rect) {
		lift := clamp01(place.lift.Get())
		if lift <= 0.01 {
			return
		}
		sheet := float32(1)
		if !lifted {
			sheet = lift
		}
		reach := lift * 4
		k := ui.Rect{X: r.X - reach, Y: r.Y - lift, W: r.W + 2*reach, H: r.H + 2*lift}
		pt.Shadow(k, 10, 0, 8*lift, 22*lift, -8, s.RGBA(0, 0, 0, 0.3*lift*sheet))
		pt.Fill(k, fill.Alpha(float32(fill.A)/255*sheet), 10)
		pt.Border(k, edge.Alpha(float32(edge.A)/255*sheet), 0.5, 10)
	})
	ui.Effect(func() {
		place.lift.Get()
		row.Repaint()
	})
	row.Children(func() {
		b := a.playlistButton(pl, true, sortable)
		if sortable {
			a.minePlaylistGrip(pl, b)
		}
	})
}

func (a *app) minePlaylistFooter(total int, expanded bool) {
	c := ui.Current()
	sz := c.Size().Get()
	width, _ := sz.Width, sz.Height
	sideWidth := a.sideWidth(width)
	all := fmt.Sprintf("查看全部 %d 个", total)
	more := fmt.Sprintf("向下展开 %d 个", total)
	allWords, moreWords := all, more
	if sideWidth < 216 {
		allWords, moreWords = fmt.Sprintf("查看全部%d个", total), fmt.Sprintf("向下展开%d个", total)
	}
	forward, arrow := iconForward, iconDown
	if expanded {
		more, moreWords, arrow = "收起", "收起", iconUp
	}
	if sideWidth < 244 {
		forward, arrow = nil, nil
	}
	actions := ui.Row().Key("mine-actions")
	if a.mineSidebar.revealMore {
		actions.ScrollIntoView(ui.ScrollIntoViewOptions{})
		a.mineSidebar.revealMore = false
	}
	actions.Children(func() {
		a.sideMoreButton("more", all, allWords, forward).Style(s.Width(s.Percent(50)), s.Padding(0, 6, 0, 6), s.Gap(4)).Tooltip(all).OnClick(func() {
			a.openMine(mineMade)
		})
		toggle := a.sideMoreButton("expand", more, moreWords, arrow).Style(s.Width(s.Percent(50)), s.Padding(0, 6, 0, 6), s.Gap(4)).
			Role(ui.RoleDisclosure).Expanded(expanded).Tooltip(more)
		// TODO(mygo 1.0): this handler changes a.mineSidebar.expanded, a.mineSidebar.revealMore, a.mineSidebar.drag, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		toggle.OnClick(func() {
			a.mineSidebar.expanded = new(!expanded)
			a.mineSidebar.revealMore = expanded
			a.mineSidebar.drag = 0
			a.mineSidebar.bump()
		})
		ui.Box().Key("divider").Style(s.Position(s.Absolute), s.Left(s.Percent(50)), s.Top(8), s.Bottom(8), s.Width(1), s.Background(a.pal.hairline)).PassThrough(true)
	})
}

func (a *app) minePlaylistGrip(pl *netease.Playlist, button ui.Element) {
	d := &a.mineSidebar
	if d.off == nil {
		d.off = ui.NewSignal(ui.Point{})
		d.dragging = ui.NewSignal(false)
	}
	grip := ui.Box().Key("grip").Style(
		s.Position(s.Absolute), s.Right(2), s.Top(0), s.Bottom(0), s.Width(24),
		s.Cursor(func() s.CursorShape {
			if d.dragging.Get() {
				return s.CursorGrabbing
			}
			return s.CursorGrab
		}),
		s.Dynamic(func() s.Attr {
			if d.dragging.Get() {
				return s.Opacity(1)
			}
			return s.Opacity(0)
		}),
		s.Hover(s.Opacity(1)), s.GroupHover(s.Opacity(1)),
	).Label("拖动排序 " + pl.Name)
	var finishDrag func()
	// Framework drags the grip: its press state lives in the element,
	// so the grip must not be made again mid-drag (rows follow the
	// drag by their live parts instead, see sideRowShift).
	grip.Draggable(d.off, ui.DraggableOptions{
		Axis:      s.Vertical,
		Dragging:  d.dragging,
		OnDragEnd: func(ui.Point) { finishDrag() },
	})
	finishDrag = func() {
		id := d.drag
		d.pressed, d.dragID = false, 0
		d.dragging.Set(false)
		d.off.Set(ui.Point{})
		if id == 0 {
			return
		}
		d.drag = 0
		if place := d.places[id]; place != nil {
			place.lift.Set(0)
		}
		lists := a.orderedMine(a.mine)
		if d.shown > 0 && d.shown < len(lists) {
			lists = lists[:d.shown]
		}
		i := slices.IndexFunc(lists, func(pl netease.Playlist) bool { return pl.ID == id })
		if i < 0 {
			return
		}
		step := a.side().row + sidePlaylistGap
		first := 0
		for first < len(lists) && lists[first].SpecialType == 5 {
			first++
		}
		// Where it would go, as the drag's own maths has it (the
		// list scrolling under the pointer included), not the raw
		// pointer travel alone.
		a.mineDragAt(i, first, len(lists), step)
		to := min(max(d.to, first), len(lists)-1)
		if to != i {
			a.keepMinePlaylistOrder(lists, i, to)
			a.redraw()
		}
		d.moved = 0
		d.bump()
	}
	// The press on the grip, kept in the sidebar state: which row is
	// being dragged (the offset watch takes only its), and where the
	// pointer is, for the edge it scrolls at while dragging. The
	// drag itself (offset, release) is the framework's, above.
	grip.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				d.pressed, d.dragID = true, pl.ID
				d.pointer = ev.Window
				if !d.tickOn {
					d.tickOn = true
					a.startDragTick()
				}
			}
		case ui.PointerMove, ui.PointerRelease:
			d.pointer = ev.Window
		}
	})
	// The first fire is registration's, with the offset as it stands:
	// acting on it would rebuild the grip, register again, and wake
	// each other for good.
	firstOff := true
	ui.Watch(d.off.Get, func(p ui.Point, _ ui.Point) {
		if firstOff {
			firstOff = false
			return
		}
		if p.Y == 0 {
			return
		}
		if d.dragID != pl.ID {
			return
		}
		if d.drag != pl.ID {
			d.moved, d.scroll0 = 0, a.navScroll.Y()
			if place := d.places[pl.ID]; place != nil {
				place.lift.Set(1)
			}
		}
		d.drag, d.moved = pl.ID, p.Y
	})
	grip.Draw(func(p *ui.Painter, r ui.Rect) {
		for x := range 2 {
			for y := range 3 {
				p.Fill(ui.Rect{X: r.X + r.W/2 - 4 + float32(x)*5, Y: r.Y + r.H/2 - 6 + float32(y)*5, W: 2.5, H: 2.5}, a.pal.muted, 1.25)
			}
		}
	})
}

func (a *app) finishMinePlaylistDrag(rows ui.Element, lists []netease.Playlist, first, shown int) {
	c := ui.Current()
	d := &a.mineSidebar
	if d.drag == 0 {
		return
	}
	from := slices.IndexFunc(lists[:shown], func(pl netease.Playlist) bool { return pl.ID == d.drag })
	if a.profile == nil || from < first || shown-first < 2 {
		d.drag, d.released = 0, false
		return
	}
	box := rows.Bounds()
	sz := c.Size().Get()
	sideW := a.sideWidth(sz.Width)
	step := a.side().row + sidePlaylistGap
	if d.to < 0 {
		// Taken hold of in this frame: where it would go, at once.
		a.mineDragAt(from, first, shown, step)
	}
	to := d.to
	pointer := d.pointer
	inside := pointer.X >= 0 && pointer.X < sideW && pointer.Y >= 0 && pointer.Y < sz.Height
	if d.released {
		d.drag, d.released = 0, false
		if inside && from != to {
			a.keepMinePlaylistOrder(lists, from, to)
		}
		return
	}
	// Continue scrolling while the pointer stays against an edge, stopping
	// once the start or end of this playlist group can be reached.
	const edge = 32
	if sz.Height <= 2*edge || pointer.X < 0 || pointer.X >= sideW {
		return
	}
	yScroll := a.navScroll.Y()
	lo := min(yScroll, max(0, yScroll+box.Y-edge))
	hi := max(yScroll, min(a.navScroll.MaxY(), yScroll+box.Y+float32(shown)*step-sz.Height+edge))
	switch {
	case pointer.Y < edge:
		a.navScroll.ScrollTo(0, max(lo, yScroll-min(16, (edge-pointer.Y)/2)))
	case pointer.Y > sz.Height-edge:
		a.navScroll.ScrollTo(0, min(hi, yScroll+min(16, (pointer.Y-(sz.Height-edge))/2)))
	}
	// No redraw to schedule: the scroll offset's own change lays
	// out again, and the drag tick runs the next frame.
}

// startDragTick ticks while a drag is under way: where it would go
// and the sidebar's edge scrolling, which no build runs to do (the
// rows follow the drag by their live parts).
func (a *app) startDragTick() {
	d := &a.mineSidebar
	ui.OnFrame(func(ui.Frame) bool {
		if !d.pressed && d.drag == 0 {
			d.tickOn = false
			return false
		}
		a.dragEdgeScroll(d.tickRows, d.tickLists, d.tickFirst, d.tickShown)
		return true
	})
}

func (a *app) keepMinePlaylistOrder(lists []netease.Playlist, from, to int) {
	order := make([]int64, len(lists))
	for i, pl := range lists {
		order[i] = pl.ID
	}
	id := order[from]
	order = slices.Insert(slices.Delete(order, from, from+1), to, id)
	if a.settings.SidebarPlaylistOrder == nil {
		a.settings.SidebarPlaylistOrder = make(map[int64][]int64)
	}
	a.settings.SidebarPlaylistOrder[a.profile.UserID] = order
	if a.settings.save() != nil {
		a.say("sidebar-playlist-order", "未能保存侧栏歌单顺序")
	}
}

// recentMine is lists by when each was last played on this computer, the
// latest first (#195): the one the queue plays now, then those left, as
// where each was left says (resume.go); those never played after, in their
// own order. 我喜欢的音乐 stays at the top.
func (a *app) recentMine(lists []netease.Playlist) []netease.Playlist {
	a.loadResume()
	r := &a.resume
	when := func(pl netease.Playlist) int64 {
		if pl.ID == r.from && r.from != 0 {
			return math.MaxInt64
		}
		return r.spots[pl.ID].When
	}
	out := slices.Clone(lists)
	slices.SortStableFunc(out, func(x, y netease.Playlist) int {
		if lx, ly := x.SpecialType == 5, y.SpecialType == 5; lx != ly {
			if lx {
				return -1
			}
			return 1
		}
		return cmp.Compare(when(y), when(x))
	})
	return out
}
