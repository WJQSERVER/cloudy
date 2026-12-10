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
	// The glide to the song playing went where the rows' heights put it:
	// where that fell short of it (album titles are taller), the list
	// steps the rest once it stops.
	ui.Watch(a.listScroll.Scrolling, func(scrolling, _ bool) {
		if scrolling || a.listLocate <= 0 || a.trackList == nil {
			return
		}
		first, last := a.trackList.Visible()
		if row := a.listLocate; row < first || row > last {
			a.trackList.ScrollTo(row, s.Center)
		}
		a.listLocate = -1
	})
	// The buttons follow the list as it scrolls, and the song playing.
	ui.Dynamic(func() {
		a.listScroll.Y()
		if a.trackRev != nil {
			a.trackRev.Get()
		}
		if a.listMade != nil {
			// The list, made after the page is: its rows are known then.
			a.listMade.Get()
		}
		if a.trackList == nil {
			return
		}
		first, last := a.trackList.Visible()
		if last < first {
			return
		}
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
				b := ui.ButtonBase().Key(key).Style(s.Width(40), s.Height(40), s.Align(s.Center), s.Justify(s.Center), s.Radius(999), s.TextColor(p.text.Alpha(0.8)), s.Hover(s.TextColor(p.text))).
					FocusRing(false).Label(label).Tooltip(label)
				a.pane(b, 20, false).Style(s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: -4, Color: s.RGBA(0, 0, 0, 0.3)}))
				b.Style(appear(motionPane, false, &motion{Scale: 0.6}, &motion{Scale: 0.6})...)
				b.Children(func() {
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
	})
}

// listGlide is how the list glides to the top or to the song playing.
var listGlide = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.EaseInOut}
