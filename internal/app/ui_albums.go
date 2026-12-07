package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The albums the listener saved, which the sidebar lists under their
// playlists, and which the album's page saves and unsaves. Tests replace
// the two calls.

var (
	subscribedAlbums = netease.SubscribedAlbums
	subscribeAlbum   = netease.SubscribeAlbum
)

// loadMyAlbums loads the albums the listener saved.
func (a *app) loadMyAlbums() {
	gen := a.accountGen
	a.myAlbumsBusy, a.myAlbumsErr = true, ""
	go func() {
		albums, err := subscribedAlbums()
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			a.myAlbumsBusy = false
			if err != nil {
				a.myAlbumsErr = "专辑加载失败"
				return
			}
			a.myAlbums, a.myAlbumsErr = albums, ""
		})
	}()
}

// albumSorts are the orders the saved albums may be listed in.
var albumSorts = []struct{ id, label string }{
	{"time", "按收藏时间"},
	{"name", "按专辑名"},
	{"artist", "按艺人"},
}

// albumSort returns the order chosen, the time for the settings kept before
// there was one.
func (a *app) albumSort() string {
	switch a.settings.AlbumSort {
	case "name", "artist":
		return a.settings.AlbumSort
	}
	return "time"
}

// sortedAlbums returns the saved albums in the order chosen.
func (a *app) sortedAlbums() []netease.AlbumProfile {
	albums := slices.Clone(a.myAlbums)
	switch a.albumSort() {
	case "name":
		slices.SortStableFunc(albums, func(x, y netease.AlbumProfile) int {
			return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
		})
	case "artist":
		slices.SortStableFunc(albums, func(x, y netease.AlbumProfile) int {
			return strings.Compare(strings.ToLower(x.ArtistNames()), strings.ToLower(y.ArtistNames()))
		})
	default:
		slices.SortStableFunc(albums, func(x, y netease.AlbumProfile) int {
			switch {
			case x.SubTime == y.SubTime:
				return 0
			case x.SubTime > y.SubTime:
				return -1
			}
			return 1
		})
	}
	return albums
}

// albumSaved reports whether the listener saved the album id.
func (a *app) albumSaved(id int64) bool {
	return slices.ContainsFunc(a.myAlbums, func(al netease.AlbumProfile) bool { return al.ID == id })
}

// toggleAlbum saves the album for the listener, or unsaves it.
func (a *app) toggleAlbum(al netease.AlbumProfile) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	saved := a.albumSaved(al.ID)
	gen := a.accountGen
	go func() {
		err := subscribeAlbum(al.ID, !saved)
		a.post(func() { a.albumToggled(gen, al, saved, err) })
	}()
}

// albumToggled applies what NetEase said of saving al, or of unsaving it.
func (a *app) albumToggled(gen int, al netease.AlbumProfile, saved bool, err error) {
	if gen != a.accountGen {
		return
	}
	if err != nil {
		a.toast = "操作失败，请稍后再试"
		a.redraw()
		return
	}
	a.setAlbumSaved(al, !saved)
}

// setAlbumSaved adds the album to those saved, at their head, or takes it
// out of them.
func (a *app) setAlbumSaved(al netease.AlbumProfile, saved bool) {
	if saved {
		if a.albumSaved(al.ID) {
			return
		}
		al.SubTime = time.Now().UnixMilli()
		a.myAlbums = slices.Insert(a.myAlbums, 0, al)
	} else {
		if !a.albumSaved(al.ID) {
			return
		}
		a.myAlbums = slices.DeleteFunc(a.myAlbums, func(x netease.AlbumProfile) bool { return x.ID == al.ID })
	}
	if d := a.albums[al.ID]; d != nil {
		d.savedCounted(saved)
	}
	a.redraw()
}

// myAlbumsSection lists the albums the listener saved, a row each as their
// playlists, with a menu of how to order them.
func (a *app) myAlbumsSection() {
	if a.profile == nil {
		return
	}
	if len(a.myAlbums) == 0 && !a.myAlbumsBusy {
		return
	}
	p := a.pal
	const title = "我的专辑"
	ui.Row().Key(title).Style(style.Align(style.Center), style.Margin(18, 0, 6, 0)).Children(func() {
		b := ui.ButtonBase().Key("toggle").Style(style.Grow(1), style.Height(28), style.Padding(0, 10, 0, 10), style.Gap(6), style.Radius(8), style.Align(style.Center), style.Justify(style.Start)).Role(ui.RoleDisclosure).Label(title)
		// TODO(mygo 1.0): this handler changes a.albumsCollapsed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			a.albumsCollapsed = !a.albumsCollapsed
		})
		a.contextMenu(b, false, func() [][]menuAction { return a.sideMenu(title) }, nil)
		b.Expanded(!a.albumsCollapsed)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Style(style.Background(p.hover))
		}
		b.Children(func() {
			// TODO(mygo 1.0): .FontSize(a.side().title) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(a.side().title), style.FontWeight(600), style.TextColor(p.faint), style.Grow(1))
			turn := float32(0)
			if a.albumsCollapsed {
				turn = -90
			}
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			ui.Icon(iconDown).Style(style.Width(12), style.Height(12), style.TextColor(p.faint)).Style(style.Rotate(b.AnimateTo("turn", turn, motionFast)))
		})
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		more := iconButton(iconMore, 13, p.faint, "专辑排序").Style(style.Width(26), style.Height(26), style.Radius(8))
		more.OnClick(func() {
			a.menuBelow(more, false, a.albumSortMenu(), nil)
		})
	})
	if a.albumsCollapsed {
		return
	}
	rows := ui.Column().Key(title + "-rows").Style(style.Gap(4))
	if a.motion > motionOff {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		rows.Style(appear(motionPane, false, &motion{Collapse: true}, &motion{Collapse: true})...)
	}
	rows.Children(func() {
		albums := a.sortedAlbums()
		shown := a.sideShown(len(albums))
		a.albumRows(albums[:shown])
		if shown < len(albums) {
			a.sideMore(len(albums), mineAlbums)
		}
	})
}

// albumSortMenu is the menu of the orders, and of loading the albums again.
func (a *app) albumSortMenu() [][]menuAction {
	var orders []menuAction
	for _, s := range albumSorts {
		id := s.id
		orders = append(orders, menuAction{
			label:   s.label,
			checked: a.albumSort() == id,
			do: func() {
				a.settings.AlbumSort = id
				a.changed()
			},
		})
	}
	return [][]menuAction{orders, {{label: "重新同步", do: a.loadMyAlbums}}}
}

// albumRows lists saved albums in the sidebar.
func (a *app) albumRows(albums []netease.AlbumProfile) {
	p := a.pal
	if len(albums) == 0 {
		label := "还没有收藏专辑"
		if a.myAlbumsErr != "" {
			label = a.myAlbumsErr
		}
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(12), style.TextColor(p.faint), style.Padding(6, 10, 6, 10))
		return
	}
	for i := range albums {
		al := &albums[i]
		selected := a.route.page == pageAlbum && a.route.id == al.ID && !a.nowPlaying
		d := a.side()
		// TODO(mygo 1.0): .Height(d.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := ui.ButtonBase().Key(al.ID).Style(style.Height(d.row), style.Radius(8)).FocusRing(false).Label(al.Name)
		bg := style.Transparent
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if (b.Hovered() || a.menuHeld(b)) && !selected {
			bg = p.hover
		}
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		b.Style(style.Background(b.AnimateColor("bg", bg, motionHover)))
		a.navRowContent(b, selected, 8, func() {
			a.cover(al.PicURL, 96, d.cover, d.coverRadius)
			// TODO(mygo 1.0): .FontSize(d.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			label := ui.Text(al.Name).Style(style.FontSize(d.text), style.TextColor(p.text), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			if selected {
				// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
				label.Style(style.FontWeight(600))
			}
		})
		a.contextMenu(b, false, func() [][]menuAction {
			return [][]menuAction{{
				{label: "取消收藏", icon: iconX, do: func() { a.toggleAlbum(*al) }},
			}}
		}, nil)
		b.OnClick(func() {
			a.open(route{page: pageAlbum, id: al.ID})
		})
	}
}
