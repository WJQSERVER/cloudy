package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The order mode of the listener's own playlist, from its three dots: its
// rows are there to be dragged, a press on one chooses it rather than plays
// it, and those chosen are dragged together. Each move is kept as it is made;
// 完成 or Escape only leaves.

// startOrder enters the order mode of pl, its songs in view.
func (a *app) startOrder(pl *netease.Playlist) {
	a.batch = batchSelection{on: true, order: true, playlist: pl.ID, selected: map[int64]bool{}}
	// In the playlist's own order, all of it.
	v := &a.plView
	v.sort, v.query, v.album = 0, "", ""
	a.orderGlide = 4
	a.redraw()
}

// ordering reports whether the order of playlist id is being changed.
func (a *app) ordering(id int64) bool { return a.batch.order && a.batchActive(id) }

// orderGlides brings the songs up under the window's top as the order mode
// begins at the head of the page, which leaves room for few of them. The
// list takes a scroll state a frame after it is given one, and says then
// where it is (listFloats).
func (a *app) orderGlides(top float32) {
	c := ui.Current()
	if a.orderGlide <= 0 {
		return
	}
	// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
	c.AnimationFrame()
	a.orderGlide--
	switch a.orderGlide {
	case 2:
		if first, _ := a.trackList.Visible(); first > 0 || a.songDrag.base <= top {
			a.orderGlide = 0
			return
		}
		a.listLocate, a.listAim = -1, 0
		// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
		a.listScroll = ui.ScrollState{}
		a.listScroll.ScrollTo(0, 0, ui.Animation{Delay: time.Hour, Duration: time.Millisecond})
	case 0:
		// The line over the songs stays in view with them.
		y := a.listScroll.Y + a.songDrag.base - top - 60
		a.listScroll.ScrollTo(0, max(0, min(y, a.listScroll.MaxY)), listGlide)
	}
}

// songGrip is what a row is dragged by, as it shows: two columns of dots.
func songGrip(p palette, held bool) {
	ink := p.faint
	if held {
		ink = p.muted
	}
	grip := ui.Box().Key("grip").Style(s.Width(16), s.Height(20), s.NoShrink(true))
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	ink = grip.AnimateColor("ink", ink, motionHover)
	grip.Draw(func(pt *ui.Painter, b ui.Rect) {
		for x := range 2 {
			for y := range 3 {
				pt.Fill(ui.Rect{X: b.X + 4 + float32(x)*6, Y: b.Y + 3 + float32(y)*6, W: 2.5, H: 2.5}, ink, 1.25)
			}
		}
	})
}

// orderBar is the row over the player bar in the order mode: what to do, or
// how many are chosen, and 完成.
func (a *app) orderBar(pl *netease.Playlist, foreground float32) {
	pal := a.pal
	n := a.batchCount(pl)
	// TODO(mygo 1.0): floatBar no longer takes a context: give the key to the element it makes with .Key
	bar := a.floatBar().Style(s.Opacity(foreground))
	bar.Children(func() {
		// TODO(mygo 1.0): .TextColor(pal.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconReorder).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(pal.accent))
		words := "拖动歌曲调整顺序，松手即保存"
		if n > 0 {
			words = "拖动其中一首，选中的会一起移动"
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if n > 0 {
			// TODO(mygo 1.0): .TextColor(pal.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("已选 %d 首", n).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text), s.SingleLine(true), s.NoShrink(true))
		}
		// TODO(mygo 1.0): .TextColor(pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(words).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if n > 0 && pillButton(nil, "取消选择", pal.hover.Over(pal.bg), pal.text).Clicked() {
			a.batch.selected = map[int64]bool{}
		}
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(iconCheck, "完成", pal.accent, pal.onAccent).OnClick(func() {
			a.cancelBatch()
		})
	})
}
