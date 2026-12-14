package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// searchResults and searchSuggest search NetEase; tests replace them.
var (
	searchResults = netease.SearchPage
	searchSuggest = netease.SearchSuggest
)

// searchLimit is how many results load at a time.
const searchLimit = 60

// searchKinds are the kinds of search, as their tabs show them.
var searchKinds = []struct {
	kind        netease.SearchType
	label, unit string
}{
	{netease.SearchSongs, "单曲", "首单曲"},
	{netease.SearchArtists, "歌手", "位歌手"},
	{netease.SearchAlbums, "专辑", "张专辑"},
	{netease.SearchPlaylists, "歌单", "个歌单"},
	{netease.SearchUsers, "用户", "位用户"},
	{netease.SearchPodcasts, "播客", "个播客"},
}

// searchData is what a search found, as far as its pages have loaded.
type searchData struct {
	pageData // the revision its page follows
	res      netease.SearchResult
	page     paged
}

// search searches for q, of the kind last searched for.
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	kind := a.searched.kind
	if kind == 0 {
		kind = netease.SearchSongs
	}
	a.searchFor(route{page: pageSearch, query: q, kind: kind})
}

// searchFor opens the page of a search, remembering its query. Searched
// for again, it loads anew.
func (a *app) searchFor(r route) {
	a.rememberSearch(r.query)
	a.dismissSuggestions()
	if r == a.route.Get() {
		a.nowPlaying.Set(false)
		a.loadSearch(r, true)
		return
	}
	a.open(r)
}

// loadSearch loads the first page of a search, unless it has, or again.
func (a *app) loadSearch(r route, again bool) {
	if old := a.searches[r]; old != nil {
		if !again {
			return
		}
		// The page showing follows the new search, which replaces this
		// one.
		old.moved()
	}
	d := &searchData{}
	a.searches[r] = d
	a.moreResults(r, d)
}

// moreResults loads the next page of a search. A search done again has
// new data, so the last one's pages land where nothing shows them.
func (a *app) moreResults(r route, d *searchData) {
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	offset := d.res.Len()
	go func() {
		res, err := searchResults(r.query, r.kind, searchLimit, offset)
		a.post(func() {
			defer d.moved()
			d.page.loading = false
			if err != nil {
				d.page.err = "搜索失败，请稍后再试"
				return
			}
			d.res.Append(res)
			// A server can claim more while sending none.
			d.page.loaded, d.page.more = true, res.Len() > 0 && d.res.Len() < d.res.Total
		})
	}()
}

// searchHistoryLimit is how many searches the history keeps.
const searchHistoryLimit = 20

// searchHistoryRev counts changes of the searches remembered, which the
// search field's popup follows: it lists them as plain reads.
var searchHistoryRev = ui.NewSignal(0)

// rememberSearch puts q first in the history of searches, once.
func (a *app) rememberSearch(q string) {
	history := []string{q}
	for _, s := range a.settings.SearchHistory {
		if s != q && len(history) < searchHistoryLimit {
			history = append(history, s)
		}
	}
	a.settings.SearchHistory = history
	a.settings.save()
	searchHistoryRev.Set(searchHistoryRev.Get() + 1)
}

func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
	searchHistoryRev.Set(searchHistoryRev.Get() + 1)
}

// i2key2 is a page revision with the current track (ui_search.go).
type i2key2 struct {
	rev, track int
}

func (a *app) searchPage() {
	r := a.route.Get()
	d := a.searches[r]
	if d == nil {
		return
	}
	// Made again as the search's pages land, as it is searched again,
	// and as the song playing changes (which row is lit).
	ui.DynamicOn(func() i2key2 { return i2key2{d.at().Get(), a.trackRev.Get()} }, func(i2key2) {
		if d := a.searches[r]; d != nil {
			a.searchPageNow(r, d)
		}
	})
}

// searchPageNow shows the search, as its data is now.
func (a *app) searchPageNow(r route, d *searchData) {
	header := func() { a.searchHeader(d) }
	more := func() { a.moreResults(r, d) }
	if r.kind == netease.SearchSongs {
		if !d.page.loaded && d.page.loading {
			a.trackSkeleton(a.pageShimmer(), true, header)
			return
		}
		a.trackRows(d.res.Songs, true, header, func() {
			a.inViewMore(&d.page, more)
			a.pageFoot(&d.page, more)
			a.searchEmpty(d)
		})
		return
	}
	a.scrollPage(func() {
		header()
		res := &d.res
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch r.kind {
		case netease.SearchArtists:
			// TODO(mygo 1.0): .Columns(a.columns(132)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(132), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range res.Artists {
					// TODO(mygo 1.0): artistCard no longer takes a context: give the key to the element it makes with .Key
					a.artistCard(&res.Artists[i])
				}
			})
		case netease.SearchAlbums:
			a.albumGrid(res.Albums)
		case netease.SearchPlaylists:
			// TODO(mygo 1.0): .Columns(a.columns(156)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(156), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range res.Playlists {
					// TODO(mygo 1.0): foundPlaylistCard no longer takes a context: give the key to the element it makes with .Key
					a.foundPlaylistCard(&res.Playlists[i])
				}
			})
		case netease.SearchUsers:
			for i := range res.Users {
				// TODO(mygo 1.0): userRow no longer takes a context: give the key to the element it makes with .Key
				a.userRow(&res.Users[i])
			}
		case netease.SearchPodcasts:
			for i := range res.Podcasts {
				// TODO(mygo 1.0): podcastRow no longer takes a context: give the key to the element it makes with .Key
				a.podcastRow(&res.Podcasts[i])
			}
		}
		if !d.page.loaded && d.page.loading {
			a.playlistCardsSkeleton(a.pageShimmer(), a.columns(156), 156, false)
			return
		}
		a.inViewMore(&d.page, more)
		a.pageFoot(&d.page, more)
		a.searchEmpty(d)
	})
}

// inViewMore asks for the next page once the marker before a page's foot
// shows: a list builds its foot as it nears, a page builds all of it.
func (a *app) inViewMore(pg *paged, next func()) {
	mark := ui.Box().Key("more").Style(style.Width(style.Fill), style.Height(1))
	shown := mark.InView(ui.InViewOptions{})
	ui.Effect(func() {
		if !shown.Get() {
			return
		}
		if pg.more && !pg.loading && pg.err == "" {
			next()
		}
	})
}

func (a *app) searchEmpty(d *searchData) {
	if d.page.loaded && d.res.Len() == 0 {
		a.empty("没有找到相关结果")
	}
}

// searchHeader is what was searched for, how many it found, and the tabs
// of what it may look for instead.
func (a *app) searchHeader(d *searchData) {
	r := a.route.Get()
	sub := "搜索"
	at := 0
	for i, k := range searchKinds {
		if k.kind == r.kind {
			at = i
			if d.page.loaded {
				sub = fmt.Sprintf("搜索 · 找到 %d %s", d.res.Total, k.unit)
			}
		}
	}
	a.heading("“"+r.query+"”", sub)
	ui.Row().Style(style.Margin(0, 0, 18, 0), style.Align(style.Center)).Children(func() {
		labels := make([]string, len(searchKinds))
		for i, k := range searchKinds {
			labels[i] = k.label
		}
		sel := ui.NewSignal(at)
		a.segmentedSig(sel, labels, func(int) {
			// The pick gets the value before the choice (segmentedAt's
			// Watch): the signal holds the one chosen.
			r.kind = searchKinds[sel.Peek()].kind
			a.show(r)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if r.kind == netease.SearchSongs && len(d.res.Songs) > 0 {
			ui.Spacer()
			a.batchEntry()
		}
	})
}

// artistCard is an artist's round photo over their name, opening their page.
func (a *app) artistCard(ar *netease.ArtistProfile) {
	p := a.pal
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch)).FocusRing(false).Label(ar.Name)
	hover := ui.NewSignal(false)
	card.OnHover(func(in bool) { hover.Set(in) })
	card.Children(func() {
		photo := ar.Avatar
		if photo == "" {
			photo = ar.PicURL
		}
		art := ui.Box().Style(style.AspectRatio(1), style.Radius(999), style.Shadow(func() style.BoxShadow {
			if hover.Get() {
				return style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}
			}
			return style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}
		}))
		art.Children(func() { a.coverFill(photo, 400, 999) })
		ui.Text(ar.Name).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.AlignSelf(style.Center))
	})
	card.OnClick(func() {
		a.open(route{page: pageArtist, id: ar.ID})
	})
}

// foundPlaylistCard is a playlist a search found: its card, with how many
// songs it has and who made it under its name, as strangers' playlists
// are told apart by their makers.
func (a *app) foundPlaylistCard(pl *netease.Playlist) {
	sub := fmt.Sprintf("%d 首", pl.TrackCount)
	if pl.Creator.Nickname != "" {
		sub += " · " + pl.Creator.Nickname
	}
	a.coverCard(pl.Name, pl.Cover(), pl.PlayCount, sub,
		func() { a.loadPlaylist(pl.ID, true) }, func() { a.open(route{page: pagePlaylist, id: pl.ID}) })
}
