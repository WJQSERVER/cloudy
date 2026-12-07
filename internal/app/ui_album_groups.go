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
			// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			title := ui.RichText(func() {}).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(p.text), s.SingleLine(true))
			title.Children(func() {
				switch {
				case g.id > 0:
					// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
					a.link(g.name, p.text, p.accent, route{page: pageAlbum, id: g.id})
				case g.artistID > 0:
					// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
					a.link(g.name, p.text, p.accent, route{page: pageArtist, id: g.artistID})
				default:
					ui.Text(g.name)
				}
			})
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	b := ui.ButtonBase().Key("album-index").Style(s.Height(32), s.Padding(0, 12, 0, 12), s.Gap(6), s.Radius(999), s.Align(s.Center), s.MaxWidth(240)).FocusRing(false).
		Label(indexName(v))
	bg := p.hover
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case chosen != "":
		bg = p.accent.Alpha(0.14)
	case b.Hovered():
		bg = p.press
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(s.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond})))
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconAlbum).Style(s.Width(13), s.Height(13), s.TextColor(p.muted), s.NoShrink(true))
		if chosen != "" {
			ui.Text(chosen).Style(s.FontSize(12.5), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		} else {
			ui.Textf("%s %d", indexName(v), len(v.all)).Style(s.FontSize(12.5), s.SingleLine(true))
		}
	})
	// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if chosen != "" && iconButton(iconX, 11, p.muted, "显示全部").Style(s.Width(24), s.Height(24)).Clicked() {
		a.chooseAlbum(v, "")
	}
	// TODO(mygo 1.0): this handler changes v.indexOpen, v.indexQuery, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		v.indexOpen = !v.indexOpen
		v.indexQuery = ""
	})
	// It grows down out of its chip, and goes back into it: the popover
	// builds it no more once it closes, so it goes as built where it was,
	// its search a line of text (growGhost).
	open := v.indexOpen
	grown := a.growK("album-index", open, growOpen)
	from := b.Bounds()
	ink := a.inkOn(false)
	fill := func(live bool) func(body ui.Element) {
		return func(body ui.Element) {
			body.Style(s.Padding(6)).Style(s.Gap(4)).Style(s.TextColor(ink.text))
			body.Children(func() {
				// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				field := ui.Row().Style(s.Height(32), s.Padding(0, 10, 0, 10), s.Gap(7), s.Radius(14), s.Align(s.Center), s.Background(ink.hover))
				field.Children(func() {
					// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(iconSearch).Style(s.Width(13), s.Height(13), s.TextColor(ink.muted))
					if !live {
						shown, color := v.indexQuery, ink.text
						if shown == "" {
							shown, color = indexSearch(v), ink.faint
						}
						// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(shown).Style(s.FontSize(12.5), s.TextColor(color), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
						return
					}
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep v.indexQuery in a *ui.Signal and pass it
					ui.TextInputBase(&v.indexQuery).
						Placeholder(indexSearch(v)).Key("album-search").AutoFocus().Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5)).Label(indexSearch(v))
					// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if v.indexQuery != "" && iconButton(iconX, 11, ink.muted, "清除搜索").Style(s.Width(20), s.Height(20)).Clicked() {
						v.indexQuery = ""
					}
				})
				q := strings.ToLower(strings.TrimSpace(v.indexQuery))
				// TODO(mygo 1.0): .MaxHeight(max(min(menuTallest, a.winHeight()-200), 150)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.ScrollView().Key("album-index-list").Style(s.MaxHeight(max(min(menuTallest, a.winHeight()-200), 150)), s.Gap(1)).Children(func() {
					if q == "" {
						all, unit := "全部专辑", "张"
						if v.sort == sortArtist {
							all, unit = "全部歌手", "位"
						}
						a.albumRow(ink, all, fmt.Sprintf("%d %s", len(v.all), unit), "", v.album == "", true).OnClick(func() {
							a.chooseAlbum(v, "")
						})
					}
					found := 0
					for _, g := range v.all {
						if q != "" && !strings.Contains(strings.ToLower(g.name+" "+g.artist), q) {
							continue
						}
						found++
						// TODO(mygo 1.0): albumRow no longer takes a context: give the key to the element it makes with .Key
						a.albumRow(ink, g.name, fmt.Sprintf("%s · %d 首", g.artist, g.n), g.cover, g.key == v.album, false).OnClick(func() {
							a.chooseAlbum(v, g.key)
						})
					}
					if found == 0 {
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("没有找到").Style(s.FontSize(12.5), s.TextColor(ink.muted), s.Padding(14, 10))
					}
				})
			})
		}
	}
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep v.indexOpen in a *ui.Signal and pass it
	ui.PopoverBase(b, &v.indexOpen, func(panel ui.Element) {
		panel.AttachTo(b, s.AnchorBottomEnd, s.AnchorTopEnd).Margin(6, 0, 0, 0).Width(320).
			TextColor(ink.text).Label(indexName(v))
		a.growInside(panel, "album-index", grown, true, from, 16, 20, 320, 0, fill(true))
	}).Key("album-index-pop")

	if !open {
		a.growGhost("album-index", grown, from, 16, 20, 320, 0, fill(false))
	}
}

// indexName names the index of a list's groups: of its albums or artists.
func indexName(v *plView) string {
	if v.sort == sortArtist {
		return "歌手目录"
	}
	return "专辑目录"
}

// indexSearch is what the search of the index finds.
func indexSearch(v *plView) string {
	if v.sort == sortArtist {
		return "搜索歌手"
	}
	return "搜索专辑或歌手"
}

// albumRow is an album in the album index: its cover, name and what it
// holds, checked when it is the one shown.
func (a *app) albumRow(ink paneInk, name, note, cover string, checked, all bool) ui.Element {
	b := ui.ButtonBase().Key(name).Label(name).Style(s.Height(46), s.Padding(0, 8, 0, 8), s.Gap(10), s.Radius(14), s.Align(s.Center)).FocusRing(false)
	bg := s.Transparent
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case b.Pressed():
		bg = ink.press
	case b.Hovered() || b.FocusVisible():
		bg = ink.hover
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Style(s.Background(bg))
	b.Children(func() {
		if all {
			// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(8), s.Background(ink.hover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconAlbum).Style(s.Width(15), s.Height(15), s.TextColor(ink.muted))
			})
		} else {
			a.cover(cover, 64, 32, 8)
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(500), s.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(s.FontSize(11.5), s.TextColor(ink.muted), s.SingleLine(true))
		})
		if checked {
			// TODO(mygo 1.0): .TextColor(a.pal.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	_, h := sz.Width, sz.Height
	return h
}
