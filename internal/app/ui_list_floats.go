package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// listFloatAway is how many rows a list is scrolled past before its button
// back to the top shows.
const listFloatAway = 12

// listFloats are the two small round buttons at the lower right of a list
// of songs, over the rows: back to the top, once scrolled well away from
// it, and under it, to the song playing, when it is in the list and out of
// view. Long playlists and the daily songs had no way back but scrolling
// (viewers, 1.3.1).
func (a *app) listFloats(bottom float32, grid bool) {
	first, last := a.trackList.Visible()
	if last < first {
		return
	}
	// The glide to the song playing went where the rows' heights put it:
	// where that fell short of it (album titles are taller), the list
	// steps the rest once it stops.
	ui.Watch(a.listScroll.Scrolling, func(scrolling, _ bool) {
		if scrolling || a.listLocate <= 0 {
			return
		}
		first, last := a.trackList.Visible()
		if row := a.listLocate; row < first || row > last {
			a.trackList.ScrollTo(row, s.Center)
		}
		a.listLocate = -1
	})
	top := first > listFloatAway
	locate := -1
	if cur := a.pl.Current(); cur != nil && !grid {
		for i, tr := range a.shownTracks {
			if tr.ID == cur.ID && i < len(a.trackRow) {
				if row := a.trackRow[i]; row < first || row > last {
					locate = row
				}
				break
			}
		}
	}
	if !top && locate < 0 {
		return
	}
	p := a.pal
	ui.Column().Key("list-floats").Style(s.Position(s.Absolute), s.Right(pagePad), s.Bottom(bottom+16), s.Gap(10)).Children(func() {
		float := func(key string, label string, icon *ui.SVG, turn float32) ui.Element {
			// TODO(mygo 1.0): .TextColor(p.text.Alpha(0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key(key).Style(s.Width(40), s.Height(40), s.Align(s.Center), s.Justify(s.Center), s.Radius(999), s.TextColor(p.text.Alpha(0.8)), s.Hover(s.TextColor(p.text))).
				FocusRing(false).Label(label).Tooltip(label)
			a.pane(b, 20, false).Style(s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: -4, Color: s.RGBA(0, 0, 0, 0.3)}))
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
			// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
			b.Style(appear(motionPane, false, &motion{Scale: 0.6}, &motion{Scale: 0.6})...)
			b.Children(func() {
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				ui.Icon(icon).Style(s.Width(16), s.Height(16)).Style(s.Rotate(turn))
			})
			return b
		}
		// Both glide there, rather than jump (the user, 1.3.2-test.1).
		// The list takes a ScrollState only while it glides (trackRowsGrouped),
		// which starts from where it shows.
		if top {
			float("to-top", "回到顶部", iconDown, 180).OnClick(func() {
				a.listLocate, a.listAim = -1, 0
				a.listScroll.ScrollTo(0, 0, listGlide)
			})
		}
		if locate >= 0 {
			float("to-playing", "定位到正在播放", iconLocate, 0).OnClick(func() {
				// The glide heads where the rows' heights put it, the
				// exact row stepped to once it stops (listLocate).
				a.listLocate = locate
				first, last := a.trackList.Visible()
				if last < first || a.listBox.H <= 0 {
					return
				}
				rowH := a.listBox.H / float32(last-first+1)
				y := a.listScroll.Y() + (float32(locate)-float32(first+last)/2)*rowH
				a.listScroll.ScrollTo(0, max(0, min(y, a.listScroll.MaxY())), listGlide)
			})
		}
	})
}

// listGlide is how the list glides to the top or to the song playing.
var listGlide = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.EaseInOut}
