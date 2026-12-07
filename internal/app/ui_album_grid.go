package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The albums of a list of songs sorted by album, a playlist's, the local
// music's, the downloads', those played lately…, can show as a grid of
// their covers, as the albums of the listener's own page do, rather than
// as one long list (settings.AlbumGrid). A cover opens its album's songs,
// the list kept to it, and the chip of the album index goes back to the
// grid. Switching keeps the albums in view where they were, and the new
// view comes in over a moment rather than at once.

// albumGridShown reports whether the songs of this page show as a grid of
// their albums now: sorted by album, no album chosen, and the listener
// asked for it.
func (a *app) albumGridShown() bool {
	v := &a.plView
	return a.settings.AlbumGrid && a.albumGridPage() && v.sort.Get() == sortAlbum && v.album.Get() == "" && len(v.all) > 1 && !a.rowsBatchActive()
}

// albumGridPage reports whether this page can show its albums as a grid:
// any list of songs but an album's own.
func (a *app) albumGridPage() bool {
	return a.route.Get().page != pageAlbum
}

// switchView shows the albums as a grid, or their songs as a list, keeping
// the album at the top of the view at the top of the other.
func (a *app) switchView(grid bool) {
	v := &a.plView
	first, _ := a.trackList.Visible()
	row := 0
	cols := max(1, a.more.gridCols)
	if grid {
		// From the list: the album of the row at the top, as a line of cards.
		if first >= 1 {
			g := 0
			for k, r := range a.groupRow {
				if r <= first {
					g = k
				}
			}
			row = 1 + g/cols
		}
	} else if first >= 1 && len(v.groups) > 0 {
		// From the grid: the first album of the line at the top, by its title.
		g := min((first-1)*cols, len(v.groups)-1)
		row = 1 + v.groups[g].start + g
	}
	a.settings.AlbumGrid = grid
	a.changed()
	a.more.switchedAt, a.more.slideX = time.Now(), 0
	if row > 0 {
		a.trackList.ScrollTo(row, s.Start)
	}
	a.redraw()
}

// slideIn slides in a row of the list just switched to, as a page of a
// switch does: the grid from the right, where its button is, and the songs
// from the left, fading in as they come.
func (a *app) slideIn(e ui.Element, grid bool) {
	c := ui.Current()
	if a.motion == motionOff || c.Now().Sub(a.more.switchedAt) > 600*time.Millisecond {
		return
	}
	dx := float32(56)
	if !grid {
		dx = -56
	}
	if a.more.slideX != 0 {
		// An album opening, or closing (albumSlide).
		dx = a.more.slideX
	}
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	e.Style(appear(viewSlide, false, &motion{X: dx}, nil)...)
}

// viewSlide is how the rows slide in as the view switches.
var viewSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.08}}

// albumViewSwitch switches the albums of a list sorted by album between the
// list and the grid: two icons in a track, the one chosen raised on a
// capsule that slides to the other as it changes, as the segmented
// controls of the settings do.
func (a *app) albumViewSwitch() {
	p := a.pal

	const seg, segH, inset = segIconW, segHeight - 2*segInset, segInset
	trackInk, capsule, _ := segmentColors(p.dark)
	chosen := float32(b2f(a.settings.AlbumGrid))
	track := ui.Row().Key("album-view").Style(s.Height(segH+2*inset), s.Padding(inset), s.Radius(999), s.Background(trackInk), s.Align(s.Center))
	// The capsule glides to the other choice as it changes, its own
	// animation asking for the frames it moves in.
	glide := ui.NewAnimated(chosen, ui.Animation{Spring: ui.SpringOptions{Duration: capsuleGlide, Bounce: 0.08}})
	track.Draw(func(pt *ui.Painter, r ui.Rect) {
		pill := ui.Rect{X: r.X + inset + glide.Peek()*seg, Y: r.Y + inset, W: seg, H: segH}
		pt.Shadow(pill, segH/2, 0, 1, 3, 0, p.cardShade)
		pt.Fill(pill, capsule, segH/2)
	})
	ui.Watch(glide.Get, func(_, _ float32) { track.Repaint() })
	track.Children(func() {
		for i, opt := range []struct {
			icon  *ui.SVG
			label string
			grid  bool
		}{{iconViewList, "列表", false}, {iconViewGrid, "网格", true}} {
			on := a.settings.AlbumGrid == opt.grid
			b := ui.ButtonBase().Key(i).Style(s.Width(seg), s.Height(segH), s.Radius(999), s.Align(s.Center), s.Justify(s.Center)).FocusRing(false).Label(opt.label + "视图").Tooltip(opt.label)
			hover := ui.NewSignal(false)
			b.OnHover(func(in bool) { hover.Set(in) })
			// Lit as the capsule comes under it, and fully under the pointer.
			col := func() s.Color {
				k := 1 - min(1, abs32(glide.Get()-float32(i)))
				if hover.Get() && !on {
					return p.text
				}
				return p.muted.Mix(p.text, k)
			}
			b.Children(func() {
				ui.Icon(opt.icon).Style(s.Width(15), s.Height(15), s.TextColor(col))
			})
			b.OnClick(func() {
				if !on {
					glide.Set(float32(b2f(opt.grid)))
					a.switchView(opt.grid)
				}
			})
		}
	})
}

// albumGridLine is a line of the grid of albums: the cards of groups from
// line×cols on.
func (a *app) albumGridLine(line, cols int, groups []albumGroup, tracks []netease.Track) {
	ui.Box().Key(line).Style(s.Columns(s.Repeat(cols, s.Fr(1))), s.GapX(20), s.Padding(0, 12, 28, 12)).Children(func() {
		for k := line * cols; k < min(len(groups), (line+1)*cols); k++ {
			// TODO(mygo 1.0): albumGroupCard no longer takes a context: give the key to the element it makes with .Key
			a.albumGroupCard(groups[k], tracks)
		}
	})
}

// albumGroupCard is an album of the listener's songs as a card: its cover,
// lifting under the pointer, a button over it playing the album, and its
// name and what it holds. A click shows its songs.
func (a *app) albumGroupCard(g albumGroup, tracks []netease.Track) ui.Element {
	p := a.pal
	card := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Gap(10), s.Align(s.Stretch)).FocusRing(false).Label(g.name).Group()
	hovered := ui.NewSignal(false)
	card.OnHover(func(in bool) { hovered.Set(in) })
	var artAt ui.Rect
	card.Children(func() {
		art := ui.Box().Style(
			s.AspectRatio(1), s.Radius(14),
			s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}),
			s.GroupHover(s.Y(-3), s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade})),
			s.GroupPressed(s.Y(-1), s.Scale(0.97)),
			ui.Animate(&ui.Transition{Pose: true, Shadow: true, Animation: motionPress}),
		)
		artAt = art.Bounds()
		// Its cover flies back here as its album closes.
		a.landBack(art, g.cover)
		art.Children(func() {
			if g.cover != "" {
				a.coverFill(g.cover, 400, 14)
			} else {
				ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(14), s.Background(p.hover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(iconAlbum).Style(s.Width(40), s.Height(40), s.TextColor(p.muted))
				})
			}
			ui.Show(hovered.Get, func() {
				a.coverPlayButton(true, func() {
					if g.start+g.n <= len(tracks) {
						a.playList(tracks[g.start:g.start+g.n], false)
					}
				})
			})
		})
		ui.Text(g.name).Style(s.FontSize(13), s.FontWeight(500), s.MaxLines(2), s.LineHeight(1.35))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%s · %d 首", g.artist, g.n).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true), s.Margin(-6, 0, 0, 0))
	})
	card.OnClick(func() {
		a.openAlbum(g.key, g.cover, artAt)
	})
	return card
}

var (
	iconViewList = strokeIcon(`<path d="M8 6h13"/><path d="M8 12h13"/><path d="M8 18h13"/><path d="M3.5 6h.01"/><path d="M3.5 12h.01"/><path d="M3.5 18h.01"/>`)
	iconViewGrid = strokeIcon(`<rect x="3.5" y="3.5" width="7" height="7" rx="1.8"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.8"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.8"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.8"/>`)
)

// capsuleGlide is how long the capsule of the list/grid switch glides.
const capsuleGlide = 300 * time.Millisecond
