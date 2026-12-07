package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// An album of a list sorted by album — the local music's, the downloads',
// a playlist's — opens as a page of its own within the list, as the
// albums of the listener's own page open theirs: its cover flies from its
// card to the head of the page, its songs come in from the right, and
// going back (the button, the mouse's back button) shows the albums as
// they were, scrolled where they were, the cover flying back to its card.
// Before 1.3.2 the list was kept to the album in place, at once, the
// album index's chip turned into its name, and leaving it went to the top
// (a viewer, 1.3.1).

// albumOpen is the album the list is opened to, if one is.
func (a *app) albumOpen() (albumGroup, bool) {
	v := &a.plView
	if v.sort != sortAlbum || v.album == "" || !a.albumGridPage() || len(v.groups) != 1 || v.groups[0].key != v.album {
		return albumGroup{}, false
	}
	return v.groups[0], true
}

// openAlbum opens the album of key from the albums of the list, its cover
// flying from from, where its card shows it, if it is. It does so as the
// next frame builds the list (albumMoved): a click on a card comes while
// the list builds its rows, from the state it would swap.
func (a *app) openAlbum(key, cover string, from ui.Rect) {
	a.plView.move = &albumMove{key: key, cover: cover, from: from}
	a.redraw()
}

// closeAlbum goes back from the album open to the albums, as they were.
func (a *app) closeAlbum() {
	if a.plView.album != "" {
		// Where the head's cover is now, for it to fly back from: the frame
		// that closes it builds no head.
		a.plView.move = &albumMove{from: a.headAt}
		a.redraw()
	}
}

// An albumMove is an album to open, or with no key, the albums to go back
// to, as the list builds next.
type albumMove struct {
	key, cover string
	from       ui.Rect
}

// albumMoved opens or closes the album asked for, before the list builds.
// The list stays the same, its rows' contents keyed by the album
// (listView), so that the new come in over the old as a transition does,
// as the list and the grid switch; the albums come back scrolled to the
// row they showed at the top.
func (a *app) albumMoved(now time.Time) {
	v := &a.plView
	m := v.move
	if m == nil {
		return
	}
	v.move, v.indexOpen = nil, false
	switch {
	case m.key == v.album:
	case m.key != "":
		if v.album == "" {
			// The albums as they show, to come back to: the first row the
			// list counts is under the bar over it, the next at its top.
			if first, _ := a.trackList.Visible(); first > 0 {
				v.backRow = first + 1
			} else {
				v.backRow = 0
			}
		}
		v.album = m.key
		a.trackList.ScrollTo(0, s.Start)
		a.albumSlide(48, now)
		if m.cover != "" && m.from.W > 0 && a.motion == motionFull {
			a.flight = coverFlight{url: m.cover, from: m.from, rFrom: 14}
		}
	default:
		g, open := a.albumOpen()
		v.album = ""
		a.trackList.ScrollTo(max(0, v.backRow), s.Start)
		v.backRow = 0
		a.albumSlide(-48, now)
		if open && g.cover != "" && a.motion == motionFull && m.from.W > 0 {
			a.flight = coverFlight{url: g.cover, from: m.from, rTo: 14, back: true}
		}
	}
}

// albumSlide has the rows coming in slide from dx, as an album opens or
// closes.
func (a *app) albumSlide(dx float32, now time.Time) {
	a.more.switchedAt, a.more.slideX = now, dx
}

// albumHeadIn has e, the head of the list, come in as the rows do while an
// album opens or closes.
func (a *app) albumHeadIn(e ui.Element) {
	c := ui.Current()
	if a.motion == motionOff || a.more.slideX == 0 || c.Now().Sub(a.more.switchedAt) > 600*time.Millisecond {
		return
	}
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	e.Style(appear(viewSlide, false, &motion{X: a.more.slideX}, nil)...)
}

// albumHead heads the album open: back to the albums, its cover, name and
// what it holds, and what plays it.
func (a *app) albumHead(g albumGroup, tracks []netease.Track) {
	p := a.pal
	// It slides in with the rows under it (the list's head, albumSlideIn).
	head := ui.Column().Key("album-open-"+g.key).Style(s.Gap(14), s.Padding(0, 0, 26, 0))
	head.Children(func() {
		back := ui.ButtonBase().Key("album-back").Style(s.Height(30), s.Padding(0, 10, 0, 10), s.Gap(4), s.Radius(999), s.Align(s.Center), s.AlignSelf(s.Start), s.Margin(0, 0, 0, -10)).FocusRing(false).Label("返回全部专辑")
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if back.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			back.Style(s.Background(p.hover))
		}
		back.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			ui.Icon(iconDown).Style(s.Width(14), s.Height(14), s.TextColor(p.muted)).Style(s.Rotate(90))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("全部专辑").Style(s.FontSize(12.5), s.TextColor(p.muted))
		})
		back.OnClick(func() {
			a.closeAlbum()
		})
		ui.Row().Style(s.Gap(28), s.Align(s.End)).Children(func() {
			if g.cover != "" {
				a.headCover(g.cover)
			} else {
				// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(212), s.Height(212), s.Radius(14), s.Background(p.hover), s.Align(s.Center), s.Justify(s.Center), s.AlignSelf(s.Start)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(iconAlbum).Style(s.Width(64), s.Height(64), s.TextColor(p.muted))
				})
			}
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("专辑").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.accent))
				ui.Text(g.name).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%s · %d 首 · %s", g.artist, g.n, albumLength(g.length)).Style(s.FontSize(13), s.TextColor(p.muted), s.SingleLine(true))
				ui.Row().Style(s.Gap(10), s.Margin(10, 0, 0, 0)).Children(func() {
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
						a.playList(tracks, false)
					})
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
						a.playList(tracks, true)
					})
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if g.id > 0 && pillButton(iconAlbum, "网易云专辑页", p.hover.Over(p.bg), p.text).Clicked() {
						a.open(route{page: pageAlbum, id: g.id})
					}
				})
			})
		})
	})
}
