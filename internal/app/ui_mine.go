package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The listener's own page is where they keep what they keep: the playlists
// they made and saved, the albums they saved, the artists they follow and
// the podcasts they subscribe to. Each kind shows a row, and the rest as
// it is opened, for there may be hundreds; a search over the page finds in
// all of them at once, the albums by their artists too. The sidebar lists
// the first few of its groups, and opens the page for the rest.

// TODO(mygo 1.0): ui.Element is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// mineView is the search on the listener's page and the kinds opened on
// it, kept while it is away.
type mineView struct {
	query    string
	querySig *ui.Signal[string] // the search field's text, for the view to follow
	box      ui.Element
	open     map[string]bool // by the key of the kind
	// locateSaved reveals the saved playlist section once.
	locateSaved bool
	// only is the kind the page is narrowed to, of mineFilters: 0 for all.
	only    int
	onlySig *ui.Signal[int] // the kind chosen, which the view follows
}

// queryText is the search field's text as a signal, the field following it;
// query keeps it too, for what reads it outside the view.
func (v *mineView) queryText() *ui.Signal[string] {
	if v.querySig == nil {
		v.querySig = ui.NewSignal(v.query)
		ui.Watch(v.querySig.Get, func(q, _ string) { v.query = q })
	}
	return v.querySig
}

// onlyKind is the kind the page is narrowed to, as a signal the view
// follows; only keeps it too, for what reads it outside the view.
func (v *mineView) onlyKind() *ui.Signal[int] {
	if v.onlySig == nil {
		v.onlySig = ui.NewSignal(v.only)
		ui.Watch(v.onlySig.Get, func(k, _ int) { v.only = k })
	}
	return v.onlySig
}

// mineFilters are the kinds the page may be narrowed to, the podcasts
// showing only among all.
var mineFilters = []string{"全部", "歌单", "专辑", "歌手"}

const (
	onlyAll = iota
	onlyPlaylists
	onlyAlbums
	onlyArtists
)

// shown reports whether the page shows kind, as it is narrowed.
func (v *mineView) shown(kind string) bool { return v.shownAt(v.only, kind) }

// shownAt reports whether the page narrowed to only shows kind.
func (v *mineView) shownAt(only int, kind string) bool {
	switch only {
	case onlyPlaylists:
		return kind == mineMade || kind == mineSaved
	case onlyAlbums:
		return kind == mineAlbums
	case onlyArtists:
		return kind == mineArtists
	}
	return true
}

// The kinds the page lists, by the keys their opening is kept under.
const (
	mineMade     = "made"
	mineSaved    = "saved"
	mineAlbums   = "albums"
	minePodcasts = "podcasts"
	mineArtists  = "artists"
)

// playlistSorts are the orders the page may list playlists in.
var playlistSorts = []struct{ id, label string }{
	{"", "默认顺序"},
	{"name", "按名称"},
	{"songs", "按歌曲数"},
}

// sidebarShown is how many of each group the sidebar lists, unless it is
// set to list all of them.
const sidebarShown = 8

// mineOnly is the filter that narrows the listener's page to kind, or
// onlyAll for a kind that shows only among all.
func mineOnly(kind string) int {
	switch kind {
	case mineMade, mineSaved:
		return onlyPlaylists
	case mineAlbums:
		return onlyAlbums
	case mineArtists:
		return onlyArtists
	}
	return onlyAll
}

// openMine opens the listener's page narrowed to kind, as from the sidebar
// for the rest of a group. It also marks kind open so switching the filter
// back to all keeps it expanded.
func (a *app) openMine(kind string) {
	if a.profile == nil {
		return
	}
	v := &a.mineView
	if v.open == nil {
		v.open = map[string]bool{}
	}
	v.open[kind], v.query, v.only = true, "", mineOnly(kind)
	if v.querySig != nil {
		v.querySig.Set("")
	}
	v.onlyKind().Set(mineOnly(kind))
	v.locateSaved = kind == mineSaved
	r := route{page: pageUser, id: a.profile.UserID}
	if a.route.Get() == r && !v.locateSaved {
		a.pageScroll.ScrollTo(0, 0)
	}
	a.open(r)
}

// sideShown is how many of n rows the sidebar lists.
func (a *app) sideShown(n int) int {
	if a.settings.SidebarAll {
		return n
	}
	return min(n, sidebarShown)
}

// sideMore is the sidebar's row under a group it lists only the first few
// of, to the listener's page with them all.
func (a *app) sideMore(n int, kind string) {
	label := fmt.Sprintf("查看全部 %d 个", n)
	if kind == mineAlbums {
		label = fmt.Sprintf("查看全部 %d 张", n)
	}
	a.sideMoreButton("more", label, label, iconForward).OnClick(func() {
		a.openMine(kind)
	})
}

func (a *app) sideMoreButton(key, label, words string, icon *ui.SVG) ui.Element {
	p := a.pal
	hovered := ui.NewSignal(false)
	color := func() style.Color {
		if hovered.Get() {
			return p.text
		}
		return p.muted
	}
	b := ui.ButtonBase().Key(key).Style(style.Height(30), style.Padding(0, 10, 0, 10), style.Gap(6), style.Radius(8), style.Align(style.Center),
		style.Background(func() style.Color {
			if hovered.Get() {
				return p.hover
			}
			return style.Transparent
		}),
		ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).FocusRing(false).Label(label)
	b.OnHover(hovered.Set)
	b.Children(func() {
		ui.Text(words).Style(style.FontSize(12), style.TextColor(color), style.Grow(1), style.MinWidth(0), style.SingleLine(true))
		if icon != nil {
			ui.Icon(icon).Style(style.Width(11), style.Height(11), style.TextColor(color), style.NoShrink(true))
		}
	})
	return b
}

// mineQuery is what a search matches, in lower case.
func mineQuery(q string) string {
	return strings.ToLower(strings.TrimSpace(q))
}

// filterPlaylists returns the playlists whose name or creator has q in it.
func filterPlaylists(lists []netease.Playlist, q string) []netease.Playlist {
	if q == "" {
		return lists
	}
	var out []netease.Playlist
	for _, pl := range lists {
		if strings.Contains(strings.ToLower(pl.Name), q) || strings.Contains(strings.ToLower(pl.Creator.Nickname), q) {
			out = append(out, pl)
		}
	}
	return out
}

// sortPlaylists returns the playlists in the order by, the liked songs
// first whatever it is, as NetEase lists them.
func sortPlaylists(lists []netease.Playlist, by string) []netease.Playlist {
	if by == "" {
		return lists
	}
	out := slices.Clone(lists)
	slices.SortStableFunc(out, func(x, y netease.Playlist) int {
		if lx, ly := x.SpecialType == 5, y.SpecialType == 5; lx != ly {
			if lx {
				return -1
			}
			return 1
		}
		if by == "songs" {
			return y.TrackCount - x.TrackCount
		}
		return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
	return out
}

// filterAlbums returns the albums q is in: those of an artist it is in
// first, as one searching an artist looks for theirs, then those by their
// own name, each in the order they come.
func filterAlbums(albums []netease.AlbumProfile, q string) []netease.AlbumProfile {
	if q == "" {
		return albums
	}
	var byArtist, byName []netease.AlbumProfile
	for _, al := range albums {
		switch {
		case slices.ContainsFunc(al.Artists, func(ar netease.Artist) bool { return strings.Contains(strings.ToLower(ar.Name), q) }):
			byArtist = append(byArtist, al)
		case strings.Contains(strings.ToLower(al.Name), q):
			byName = append(byName, al)
		}
	}
	return append(byArtist, byName...)
}

// filterArtists returns the artists whose name, or a name they go by, has
// q in it.
func filterArtists(artists []netease.ArtistProfile, q string) []netease.ArtistProfile {
	if q == "" {
		return artists
	}
	var out []netease.ArtistProfile
	for _, ar := range artists {
		names := append([]string{ar.Name, ar.Trans}, ar.Alias...)
		if slices.ContainsFunc(names, func(n string) bool { return n != "" && strings.Contains(strings.ToLower(n), q) }) {
			out = append(out, ar)
		}
	}
	return out
}

// filterPodcasts returns the podcasts whose name or host has q in it.
func filterPodcasts(pods []netease.Podcast, q string) []netease.Podcast {
	if q == "" {
		return pods
	}
	var out []netease.Podcast
	for _, pod := range pods {
		if strings.Contains(strings.ToLower(pod.Name), q) || strings.Contains(strings.ToLower(pod.DJ.Nickname), q) {
			out = append(out, pod)
		}
	}
	return out
}

// mineSearch is the search over the listener's page, under who they are.
func (a *app) mineSearch() {
	v := &a.mineView
	ui.Row().Style(style.Align(style.Center), style.Gap(14), style.Margin(28, 0, 0, 0)).Children(func() {
		a.mineField()
		// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
		a.segmentedSig(v.onlyKind(), mineFilters, func(int) { v.box.Focus() })
	})
}

// mineField is the search field over the listener's page, saying what it
// finds in the kind the page is narrowed to.
func (a *app) mineField() {
	p := a.pal
	v := &a.mineView
	query := v.queryText()
	field := ui.Row().Style(style.Width(300), style.Height(34), style.Padding(0, 12, 0, 12), style.Gap(7), style.Radius(999), style.Align(style.Center)).
		Style(style.Dynamic(func() style.Attr {
			if v.box.Focused() {
				return style.Of(style.Background(p.bg), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.25)}), style.BorderWidth(1), style.BorderColor(p.accent.Alpha(0.6)))
			}
			return style.Of(style.Background(p.hover), style.BorderWidth(1), style.BorderColor(p.hairline))
		}))
	hint := [...]string{"搜索歌单、专辑、歌手和播客", "搜索歌单名或创建者", "搜索专辑名或歌手名", "搜索歌手名"}[v.onlyKind().Get()]
	field.Children(func() {
		ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(p.muted))
		ui.TextInputBase(query).
			Placeholder(hint).Key("mine-filter").Ref(&v.box).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12.5)).Label(hint)
		ui.Show(func() bool { return query.Get() != "" }, func() {
			iconButton(iconX, 11, p.muted, "清除搜索").Style(style.Width(20), style.Height(20)).OnClick(func() {
				query.Set("")
			})
		})
	})
}

// foldHead is the title of a kind on the page, with how many there are, a
// control of their order if order is set, and the button that shows those
// past the first row, or hides them again. It reports whether they show:
// all do while the page is searched.
func (a *app) foldHead(kind, title string, n, perRow int, order func()) *ui.Signal[bool] {
	p := a.pal
	v := &a.mineView
	// Searched or narrowed to it, a kind shows all it has.
	searching := mineQuery(v.queryText().Peek()) != "" || v.onlyKind().Peek() != onlyAll
	open := ui.NewSignal(searching || v.open[kind])
	ui.Watch(open.Get, func(on, _ bool) {
		if v.open == nil {
			v.open = map[string]bool{}
		}
		v.open[kind] = on
	})
	ui.Row().Key("head-"+kind).Style(style.Align(style.Center), style.Gap(10), style.Margin(34, 0, 14, 0)).Children(func() {
		ui.Text(title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3))
		ui.Text(fmt.Sprint(n)).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.faint), style.Margin(3, 0, 0, 0))
		ui.Box().Style(style.Grow(1))
		if order != nil && n > 1 {
			order()
		}
		if !searching && n > perRow {
			a.foldButton(open, n)
		}
	})
	return open
}

// foldGridBy lays n things out as grid does, the first row of them, and
// the rest under it while open, opening and closing as the sidebar's
// groups do.
func (a *app) foldGridBy(kind string, open *ui.Signal[bool], n, perRow int, gapY float32, grid func() ui.Element, item func(i int)) {
	first := min(n, perRow)
	grid().Key(kind + "-first").Children(func() {
		for i := range first {
			item(i)
		}
	})
	if n <= first {
		return
	}
	ui.Show(open, func() {
		rest := ui.Column().Key(kind + "-rest").Style(style.Margin(gapY, 0, 0, 0))
		if a.motion > motionOff {
			rest.Style(appear(motionPane, false, &motion{Collapse: true}, &motion{Collapse: true})...)
		}
		rest.Children(func() {
			grid().Children(func() {
				for i := first; i < n; i++ {
					item(i)
				}
			})
		})
	})
}

// foldGrid lays n things out as grid does, the first row of them, and the
// rest under it while open, opening and closing as the sidebar's groups do.
func (a *app) foldGrid(kind string, open bool, n, perRow int, gapY float32, grid func() ui.Element, item func(i int)) {
	first := min(n, perRow)
	grid().Key(kind + "-first").Children(func() {
		for i := range first {
			item(i)
		}
	})
	if n <= first || !open {
		return
	}
	rest := ui.Column().Key(kind + "-rest").Style(style.Margin(gapY, 0, 0, 0))
	if a.motion > motionOff {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		rest.Style(appear(motionPane, false, &motion{Collapse: true}, &motion{Collapse: true})...)
	}
	rest.Children(func() {
		grid().Children(func() {
			for i := first; i < n; i++ {
				item(i)
			}
		})
	})
}

// playlistOrder is the control of how the page lists playlists.
func (a *app) playlistOrder() {
	label := playlistSorts[0].label
	var acts []menuAction
	for _, s := range playlistSorts {
		id := s.id
		if id == a.settings.PlaylistSort {
			label = s.label
		}
		acts = append(acts, menuAction{label: s.label, checked: id == a.settings.PlaylistSort, do: func() {
			a.settings.PlaylistSort = id
			a.changed()
		}})
	}
	a.orderChip(label, [][]menuAction{acts})
}

// albumOrder is the control of how the page lists albums, which the
// sidebar keeps to too.
func (a *app) albumOrder() {
	label := albumSorts[0].label
	for _, s := range albumSorts {
		if s.id == a.albumSort() {
			label = s.label
		}
	}
	a.orderChip(label, a.albumSortMenu())
}

// orderChip is the button of an order, which opens the menu of the others.
func (a *app) orderChip(label string, menu [][]menuAction) {
	p := a.pal
	hovered := ui.NewSignal(false)
	color := func() style.Color {
		if hovered.Get() {
			return p.text
		}
		return p.muted
	}
	b := ui.ButtonBase().Key("order").Style(style.Height(28), style.Padding(0, 10, 0, 10), style.Gap(5), style.Radius(999), style.Align(style.Center),
		style.Background(func() style.Color {
			if hovered.Get() {
				return p.hover
			}
			return style.Transparent
		}),
		ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).FocusRing(false).Label("排序：" + label)
	b.OnHover(hovered.Set)
	b.Children(func() {
		ui.Icon(iconUpDown).Style(style.Width(12), style.Height(12), style.TextColor(color))
		ui.Text(label).Style(style.FontSize(12.5), style.TextColor(color), style.SingleLine(true))
	})
	b.OnClick(func() {
		a.menuBelow(b, false, menu, nil)
	})
}

// minePage is the part of the listener's own page under who they are.
func (a *app) minePage(d *userData) {
	// The signals, with what keeps the plain fields in step, are the
	// page's, not of the part made again under it.
	a.mineView.queryText()
	a.mineView.onlyKind()
	// Made again as the search, the kind chosen, or a setting it
	// reads changes (its sort order from the order chip's menu).
	ui.Dynamic(func() {
		_ = a.settingsRev.Get()
		a.minePageNow(d)
	})
}

// minePageNow is the page as the search and the kind chosen are now.
func (a *app) minePageNow(d *userData) {
	q := mineQuery(a.mineView.queryText().Get())
	only := a.mineView.onlyKind().Get()
	a.mineSearch()
	cardCols := a.columns(168)
	cardGrid := func() ui.Element {
		// TODO(mygo 1.0): .Columns(cardCols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		return ui.Box().Style(style.Columns(style.Repeat(cardCols, style.Fr(1))), style.GapX(20), style.GapY(28))
	}
	found := 0
	// Searched, a kind with nothing found is left out.
	shows := func(n int) bool {
		found += n
		return q == "" || n > 0
	}

	// The playlists come a moment after the page; had the sidebar's not
	// come, those the page loaded show.
	made, saved := a.mine, a.saved
	if made == nil && saved == nil && d.loading == 0 {
		made = d.playlists
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if made == nil && saved == nil && d.loading > 0 && a.mineView.shownAt(only, mineMade) {
		a.section("创建的歌单")
		a.playlistCardsSkeleton(a.pageShimmer(), cardCols, 168, false)
	} else {
		for _, kind := range []string{mineMade, mineSaved} {
			mine := kind == mineMade
			all, title := made, "创建的歌单"
			if !mine {
				all, title = saved, "收藏的歌单"
			}
			lists := sortPlaylists(filterPlaylists(all, q), a.settings.PlaylistSort)
			if !a.mineView.shownAt(only, kind) || !shows(len(lists)) || !mine && len(all) == 0 {
				continue
			}
			group := ui.Column().Key(kind)
			if a.mineView.locateSaved && kind == mineSaved {
				// Scroll to the saved group once it is laid out,
				// and only then stop locating it: this part is made
				// again as the page's data lands (userPage's
				// revision), and a locate consumed at build died
				// with the tree it was laid out in. The effect runs
				// after layout, with the group's bounds in hand:
				// scroll the page's state to it at once, rather
				// than asking the container to find it in a frame
				// the next rebuild may replace.
				gs := group.Size()
				ui.Effect(func() {
					_ = gs.Get()
					// Once served: this effect reruns as the group is
					// laid out again, and must not scroll again.
					if !a.mineView.locateSaved {
						return
					}
					if b := group.Bounds(); b.H > 0 {
						a.pageScroll.ScrollTo(0, max(0, a.pageScroll.Y()+b.Y))
						a.mineView.locateSaved = false
					}
				})
			}
			group.Children(func() {
				open := a.foldHead(kind, title, len(lists), cardCols, a.playlistOrder)
				if len(all) == 0 {
					a.empty("还没有创建歌单")
					return
				}
				a.foldGridBy(kind, open, len(lists), cardCols, 28, cardGrid, func(i int) {
					a.minePlaylistCard(&lists[i], mine)
				})
			})
		}
	}

	albums := filterAlbums(a.sortedAlbums(), q)
	if a.mineView.shownAt(only, mineAlbums) && len(a.myAlbums) > 0 && shows(len(albums)) {
		open := a.foldHead(mineAlbums, "收藏的专辑", len(albums), cardCols, a.albumOrder)
		a.foldGridBy(mineAlbums, open, len(albums), cardCols, 28, cardGrid, func(i int) {
			al := &albums[i]
			// TODO(mygo 1.0): albumCard no longer takes a context: give the key to the element it makes with .Key
			card := a.albumCard(al)
			a.contextMenu(card, false, func() [][]menuAction {
				return [][]menuAction{{{label: "取消收藏", icon: iconX, do: func() { a.toggleAlbum(*al) }}}}
			}, nil)
		})
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d.artistsShown && a.mineView.shownAt(only, mineArtists) {
		artists := filterArtists(d.artists, q)
		if shows(len(artists)) {
			cols := a.columns(132)
			open := a.foldHead(mineArtists, "关注的歌手", len(artists), cols, nil)
			if len(d.artists) == 0 {
				a.empty("还没有关注歌手")
			}
			a.foldGridBy(mineArtists, open, len(artists), cols, 28, func() ui.Element {
				// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				return ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(28))
			}, func(i int) {
				// TODO(mygo 1.0): artistCard no longer takes a context: give the key to the element it makes with .Key
				a.artistCard(&artists[i])
			})
		}
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if d.podcastsShown && a.mineView.shownAt(only, minePodcasts) {
		pods := filterPodcasts(d.podcasts, q)
		if shows(len(pods)) {
			cols := a.columns(340)
			open := a.foldHead(minePodcasts, "订阅的播客", len(pods), cols, nil)
			if len(d.podcasts) == 0 {
				a.empty("还没有订阅播客")
			}
			a.foldGridBy(minePodcasts, open, len(pods), cols, 4, func() ui.Element {
				// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				return ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(8), style.GapY(4), style.Margin(0, -12))
			}, func(i int) {
				// TODO(mygo 1.0): podcastRow no longer takes a context: give the key to the element it makes with .Key
				a.podcastRow(&pods[i])
			})
		}
	}

	if q != "" && found == 0 {
		what := [...]string{"歌单、专辑、歌手或播客", "歌单", "专辑", "歌手"}[only]
		a.empty(fmt.Sprintf("没有找到包含「%s」的%s", strings.TrimSpace(a.mineView.queryText().Peek()), what))
	}
}

// minePlaylistCard is a playlist on the listener's page, with the menu the
// sidebar has for it.
func (a *app) minePlaylistCard(pl *netease.Playlist, mine bool) {
	sub := fmt.Sprintf("%d 首", pl.TrackCount)
	if !mine && pl.Creator.Nickname != "" {
		sub = pl.Creator.Nickname + " · " + sub
	}
	// TODO(mygo 1.0): coverCardOf no longer takes a context: give the key to the element it makes with .Key
	card, clicked := a.coverCardOf(pl.Name, pl.Cover(), pl.PlayCount, sub, func() { a.loadPlaylist(pl.ID, true) })
	switch {
	case mine && pl.SpecialType != 5:
		a.contextMenu(card, false, func() [][]menuAction { return a.playlistMenu(pl) }, a.playlistDetailsHead(pl))
	case !mine:
		a.contextMenu(card, false, func() [][]menuAction {
			return [][]menuAction{{{label: "取消收藏", icon: iconX, do: func() { a.toggleSaved(*pl) }}, a.shareAction(pl)}}
		}, a.playlistDetailsHead(pl))
	}
	if clicked {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}
