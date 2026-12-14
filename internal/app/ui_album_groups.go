package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// albumTitle heads an album's songs in a list sorted by album: its cover,
// its name, which opens it when NetEase knows it, and what it holds.
func (a *app) albumTitle(g albumGroup, first bool) {
	p := a.pal
	top := float32(22)
	if first {
		top = 8
	}
	ui.Row().Key(fmt.Sprint("album-title-", g.start)).Style(s.Padding(top, 12, 8, 12), s.Gap(12), s.Align(s.Center)).Children(func() {
		a.cover(g.cover, 96, 40, 8)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			title := ui.RichText(func() {}).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(p.text), s.SingleLine(true))
			title.Children(func() {
				switch {
				case g.id > 0:
					a.link(g.name, p.text, p.accent, route{page: pageAlbum, id: g.id})
				case g.artistID > 0:
					a.link(g.name, p.text, p.accent, route{page: pageArtist, id: g.artistID})
				default:
					ui.Text(g.name)
				}
			})
			ui.Textf("%s · %d 首 · %s", g.artist, g.n, albumLength(g.length)).
				Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true))
		})
	})
}

// albumLength says how long an album's songs in a list are, as its title
// does: minutes, or hours and minutes.
func albumLength(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	if m < 60 {
		return fmt.Sprintf("%d 分钟", max(m, 1))
	}
	return fmt.Sprintf("%d 小时 %d 分钟", m/60, m%60)
}

// albumIndexButton opens the albums of a list sorted by album, which a
// search narrows: the one chosen is all the list shows, until 全部专辑.
func (a *app) albumIndexButton(v *plView) {
	p := a.pal
	// An album chosen opens as a page of its own (albumHead), whose head
	// says which and goes back: the chip stays the index, not a filter.
	chosen := ""
	// The index's own state, which the widgets show and follow: the
	// page's keeps what they change.
	open := ui.NewSignal(v.indexOpen)
	query := ui.NewSignal(v.indexQuery)
	ui.Watch(open.Get, func(cur, _ bool) { v.indexOpen = cur })
	ui.Watch(query.Get, func(cur, _ string) { v.indexQuery = cur })
	b := ui.ButtonBase().Key("album-index").Style(
		s.Height(32), s.Padding(0, 12, 0, 12), s.Gap(6), s.Radius(999), s.Align(s.Center), s.MaxWidth(240),
		s.Background(p.hover),
		s.Hover(s.Background(p.press)),
		s.When(chosen != "", s.Background(p.accent.Alpha(0.14))),
		ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}),
	).FocusRing(false).Label(indexName(v))
	b.Children(func() {
		ui.Icon(iconAlbum).Style(s.Width(13), s.Height(13), s.TextColor(p.muted), s.NoShrink(true))
		ui.Show(func() bool { return chosen != "" }, func() {
			ui.Text(chosen).Style(s.FontSize(12.5), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		}, func() {
			ui.Textf("%s %d", indexName(v), len(v.all)).Style(s.FontSize(12.5), s.SingleLine(true))
		})
	})
	ui.Show(func() bool { return chosen != "" }, func() {
		iconButton(iconX, 11, p.muted, "显示全部").Style(s.Width(24), s.Height(24)).OnClick(func() {
			a.chooseAlbum(v, "")
		})
	})
	b.OnClick(func() {
		open.Set(!open.Peek())
		query.Set("")
	})
	ink := a.inkOn(false)
	fill := func(live bool) func(body ui.Element) {
		return func(body ui.Element) {
			body.Style(s.Padding(6)).Style(s.Gap(4)).Style(s.TextColor(ink.text))
			body.Children(func() {
				field := ui.Row().Style(s.Height(32), s.Padding(0, 10, 0, 10), s.Gap(7), s.Radius(14), s.Align(s.Center), s.Background(ink.hover))
				field.Children(func() {
					ui.Icon(iconSearch).Style(s.Width(13), s.Height(13), s.TextColor(ink.muted))
					if !live {
						ui.Text(func() string {
							if shown := query.Get(); shown != "" {
								return shown
							}
							return indexSearch(v)
						}).Style(s.FontSize(12.5), s.TextColor(func() s.Color {
							if query.Get() != "" {
								return ink.text
							}
							return ink.faint
						}), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						return
					}
					ui.TextInputBase(query).
						Placeholder(indexSearch(v)).AutoFocus().Key("album-search").
						Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5)).Label(indexSearch(v))
					ui.Show(func() bool { return query.Get() != "" }, func() {
						iconButton(iconX, 11, ink.muted, "清除搜索").Style(s.Width(20), s.Height(20)).OnClick(func() {
							query.Set("")
						})
					})
				})
				ui.Dynamic(func() {
					q := strings.ToLower(strings.TrimSpace(query.Get()))
					ui.ScrollView().Key("album-index-list").Style(s.MaxHeight(func() float32 { return max(min(menuTallest, a.winHeight()-200), 150) }), s.Gap(1)).Children(func() {
						if q == "" {
							all, unit := "全部专辑", "张"
							if v.sort.Get() == sortArtist {
								all, unit = "全部歌手", "位"
							}
							a.albumRow(ink, all, fmt.Sprintf("%d %s", len(v.all), unit), "", v.album.Get() == "", true).OnClick(func() {
								a.chooseAlbum(v, "")
							})
						}
						found := 0
						for _, g := range v.all {
							if q != "" && !strings.Contains(strings.ToLower(g.name+" "+g.artist), q) {
								continue
							}
							found++
							a.albumRow(ink, g.name, fmt.Sprintf("%s · %d 首", g.artist, g.n), g.cover, g.key == v.album.Get(), false).OnClick(func() {
								a.chooseAlbum(v, g.key)
							})
						}
						if found == 0 {
							ui.Text("没有找到").Style(s.FontSize(12.5), s.TextColor(ink.muted), s.Padding(14, 10))
						}
					})
				})
			})
		}
	}
	// It grows down out of its chip, and goes back into it: the popover
	// builds it no more once it closes, so it goes as built where it was,
	// its search a line of text (growGhost).
	ui.PopoverBase(b, open, func(panel ui.Element) {
		panel.Style(s.Margin(6, 0, 0, 0), s.Width(320), s.TextColor(ink.text)).Label(indexName(v))
		a.growInside(panel, "album-index", a.growK("album-index", true, growOpen), true, b.Bounds(), 16, 20, 320, 0, fill(true))
	}, ui.Placement{Side: ui.SideBottom, Align: s.End})
	if !open.Peek() {
		a.growGhost("album-index", a.growK("album-index", false, growOpen), b.Bounds(), 16, 20, 320, 0, fill(false))
	}
}

// indexName names the index of a list's groups: of its albums or artists.
func indexName(v *plView) string {
	if v.sort.Get() == sortArtist {
		return "歌手目录"
	}
	return "专辑目录"
}

// indexSearch is what the search of the index finds.
func indexSearch(v *plView) string {
	if v.sort.Get() == sortArtist {
		return "搜索歌手"
	}
	return "搜索专辑或歌手"
}

// albumRow is an album in the album index: its cover, name and what it
// holds, checked when it is the one shown.
func (a *app) albumRow(ink paneInk, name, note, cover string, checked, all bool) ui.Element {
	b := ui.ButtonBase().Key(name).Label(name).Style(
		s.Height(46), s.Padding(0, 8, 0, 8), s.Gap(10), s.Radius(14), s.Align(s.Center),
		s.Background(s.Transparent),
		s.Hover(s.Background(ink.hover)),
		s.Pressed(s.Background(ink.press)),
		s.FocusVisible(s.Background(ink.hover)),
		ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}),
	).FocusRing(false)
	b.Children(func() {
		if all {
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(8), s.Background(ink.hover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconAlbum).Style(s.Width(15), s.Height(15), s.TextColor(ink.muted))
			})
		} else {
			a.cover(cover, 64, 32, 8)
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(500), s.SingleLine(true))
			ui.Text(note).Style(s.FontSize(11.5), s.TextColor(ink.muted), s.SingleLine(true))
		})
		if checked {
			ui.Icon(iconCheck).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(a.pal.accent))
		}
	})
	return b
}

// chooseAlbum opens the album of key, or with "" goes back to all of them
// (ui_album_open.go).
func (a *app) chooseAlbum(v *plView, key string) {
	if key == "" {
		a.closeAlbum()
		return
	}
	a.openAlbum(key, "", ui.Rect{})
}

// winHeight is how tall the window is.
func (a *app) winHeight() float32 {
	c := ui.Current()
	return c.Size().Get().Height
}
