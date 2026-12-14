package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// suggestDelay is how long typing pauses before suggestions are asked for.
const suggestDelay = 220 * time.Millisecond

// suggestState is what a search may be after, as its query is typed.
type suggestState struct {
	gen     uint64 // changes even when the same query is typed again
	query   string // what they are for
	items   *ui.Signal[[]suggestion]
	field   *ui.Signal[string] // the search field's text
	loading bool
	failed  bool
	timer   *time.Timer // waiting for typing to pause
}

// suggestSignals makes sure the suggestions' state is there.
func (a *app) suggestSignals() *suggestState {
	s := &a.suggestions
	if s.items == nil {
		s.items = ui.NewSignalFunc[[]suggestion](nil, nil)
	}
	return s
}

// fieldSig is the search field's text, made as first asked for: what is
// typed sets a.query, and choosing elsewhere sets it back.
func (a *app) fieldSig() *ui.Signal[string] {
	s := a.suggestSignals()
	if s.field == nil {
		s.field = ui.NewSignal(a.query)
	}
	return s.field
}

// suggestion is a page a query may be after: a song's search, or an
// artist's, album's or playlist's page.
type suggestion struct {
	key          string // its option in the popup
	name, detail string
	kind         string
	route        route
}

// suggest asks for suggestions for q, once typing pauses.
func (a *app) suggest(q string) {
	s := a.suggestSignals()
	if q == s.query {
		return
	}
	a.dismissSuggestions()
	s.query, s.loading = q, true
	gen, fetch := s.gen, searchSuggest
	s.timer = time.AfterFunc(suggestDelay, func() {
		res, err := fetch(q)
		a.post(func() { s.receive(gen, res, err) })
	})
}

func (s *suggestState) receive(gen uint64, res netease.Suggestions, err error) {
	if gen != s.gen {
		return
	}
	s.timer, s.loading, s.failed = nil, false, err != nil
	s.items.Set(suggestionList(res))
}

func (a *app) dismissSuggestions() {
	s := a.suggestSignals()
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = suggestState{gen: s.gen + 1, items: s.items, field: s.field}
}

// suggestionList is the first ten suggestions, the kinds in the order
// chosen for them.
func suggestionList(res netease.Suggestions) []suggestion {
	byKind := map[string][]suggestion{}
	for _, t := range res.Songs {
		byKind["songs"] = append(byKind["songs"], suggestion{fmt.Sprint("song:", t.ID), t.Name, t.ArtistNames(), "单曲",
			route{page: pageSearch, query: t.Name, kind: netease.SearchSongs}})
	}
	for _, ar := range res.Artists {
		byKind["artists"] = append(byKind["artists"], suggestion{fmt.Sprint("artist:", ar.ID), ar.Name, "", "歌手",
			route{page: pageArtist, id: ar.ID}})
	}
	for _, al := range res.Albums {
		byKind["albums"] = append(byKind["albums"], suggestion{fmt.Sprint("album:", al.ID), al.Name, al.ArtistNames(), "专辑",
			route{page: pageAlbum, id: al.ID}})
	}
	for _, pl := range res.Playlists {
		byKind["playlists"] = append(byKind["playlists"], suggestion{fmt.Sprint("playlist:", pl.ID), pl.Name, pl.Creator.Nickname, "歌单",
			route{page: pagePlaylist, id: pl.ID}})
	}
	var out []suggestion
	for _, kind := range append(res.Order, "songs", "artists", "albums", "playlists") {
		out = append(out, byKind[kind]...)
		delete(byKind, kind) // listed once, if also in the order
	}
	return out[:min(len(out), 10)]
}

// searchButton is the magnifier of the search field, which searches as Enter
// does. Tab passes it by, for Enter is there in the field already; and with
// nothing to search for it is the plain icon of the field.
func searchButton(color style.Color, on func() bool) ui.Element {
	b := ui.Row().Style(style.Width(24), style.Height(28), style.NoShrink(true), style.Margin(0, -5, 0, 0), style.Align(style.Center), style.Justify(style.Center), style.Radius(999), style.TextColor(color),
		style.When(on, style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14)))),
		style.Pressed(style.Scale(0.88)),
		ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: motionHover}),
	).Role(ui.RoleButton).Label("提交搜索").KeepFocus()
	b.Children(func() { ui.Icon(iconSearch).Style(style.Width(14), style.Height(14)) })
	return b
}

// searchField is the search field atop the sidebar, which suggests what
// its query may be after as it is typed, and, empty, lists the searches
// before.
func (a *app) searchField() {
	p := a.pal
	q := a.fieldSig()
	ui.Watch(q.Get, func(v, _ string) { a.query = v })
	on := func() bool { return strings.TrimSpace(q.Get()) != "" }
	field := ui.Row().Style(style.Height(34), style.Padding(0, 12, 0, 7), style.Gap(7), style.Radius(17), style.Align(style.Center), style.Margin(0, 0, 14, 0))
	field.Children(func() {
		submit := searchButton(p.muted, on)
		cb := ui.ComboboxBase(q).HighlightFirst(false)
		in := cb.Input
		in.Key("search")
		in.Placeholder("搜索歌曲、歌手、播客").Label("搜索")
		in.Style(style.Grow(1), style.MinWidth(0), style.FontSize(13))
		in.Ref(&a.searchBox)
		field.Style(style.Dynamic(func() style.Attr {
			if in.Focused() {
				return style.Of(style.Background(p.bg), style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.25)}), style.BorderWidth(1), style.BorderColor(p.accent.Alpha(0.6)))
			}
			return style.Of(style.Background(p.hover), style.BorderWidth(1), style.BorderColor(p.hairline))
		}))
		a.songRecognitionButton(field)
		s := a.suggestSignals()
		ui.Watch(func() string { return strings.TrimSpace(q.Get()) }, func(v, _ string) { a.suggest(v) })
		cb.Popup(func(panel ui.Element) {
			panel.Style(
				style.Width(360), style.Margin(8, 0, 0, 0), style.Padding(6),
				style.Enter(style.Opacity(0), style.Y(-8)),
				style.Exit(style.Opacity(0), style.Y(-8)),
				ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: growOpen}),
			)
			panel.Children(func() {
				// The panel shows while it has rows to show: the query's,
				// which is no option, or the suggestions'.
				cb.Empty(func() {})
				a.suggestList(q, s.items, func(key, value, label string) ui.Element {
					it := cb.Item(value).Label(label)
					// The query as the row was made: choosing it sets the
					// field to its value before this runs.
					typed := strings.TrimSpace(q.Peek())
					it.OnClick(func() { a.choose(key, typed) })
					return it
				}, func() {
					iconButton(iconTrash, 14, p.muted, "清空搜索历史").KeepFocus().OnClick(func() {
						a.clearSearchHistory()
					})
				})(panel)
			})
		})
		searchNow := func() {
			cb.Close()
			a.search(q.Peek())
		}
		in.OnSubmit(searchNow)
		submit.OnClick(searchNow)
		in.OnChange(func() {
			// Empty, with no searches before: nothing to show.
			if q.Peek() == "" && len(a.settings.SearchHistory) == 0 {
				cb.Close()
			}
		})
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	field := a.fieldSig()
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		field.Set(h)
		a.query = h
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	for _, sg := range a.suggestSignals().items.Peek() {
		if sg.key != key {
			continue
		}
		if sg.route.page == pageSearch {
			field.Set(sg.route.query)
			a.query = sg.route.query
			a.searchFor(sg.route)
			return
		}
		// The field keeps the query, not the suggestion's name the
		// option set.
		field.Set(q)
		a.rememberSearch(q)
		a.dismissSuggestions()
		a.open(sg.route)
		return
	}
}

// suggestShown is what the search field's popup showed: the searches
// before, with no query, or the suggestions for q.
type suggestShown struct {
	q       string
	history []string
	items   []suggestion
}

// suggestList fills the search field's popup with what shown holds, each
// option a row option makes, which the popup's items are, and clear the
// button clearing the searches before.
func (a *app) suggestList(q *ui.Signal[string], items *ui.Signal[[]suggestion], option func(key, value, label string) ui.Element, clear func()) func(body ui.Element) {
	p := a.pal
	rowStyle := func(el ui.Element) ui.Element {
		return el.Style(style.MinHeight(36), style.Padding(6, 10), style.Gap(10), style.Radius(14), style.Align(style.Center))
	}
	row := func(key, value, label string) ui.Element {
		return rowStyle(option(key, value, label))
	}
	return func(body ui.Element) {
		body.Children(func() {
			ui.Show(func() bool { return q.Get() == "" }, func() {
				// Made again as they are remembered or cleared: the
				// list is read as plain values.
				ui.DynamicOn(searchHistoryRev.Get, func(int) {
					ui.Row().Style(style.Padding(2, 4, 2, 10), style.Align(style.Center)).Children(func() {
						ui.Text("搜索历史").Style(style.FontSize(12), style.TextColor(p.muted), style.Grow(1))
						clear()
					})
					for _, h := range a.settings.SearchHistory {
						row("history:"+h, h, h).Children(func() {
							ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(p.muted))
							ui.Text(h).Style(style.FontSize(13), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
						})
					}
				})
			})
			ui.Show(func() bool { return q.Get() != "" }, func() {
				// The query first, which Enter searches as typed. It is no
				// option, so the arrows go to the suggestions.
				rowStyle(ui.Row().Role(ui.RoleButton).Label("搜索").OnClick(func() { a.search(q.Peek()) })).Children(func() {
					ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(p.muted))
					ui.Text(func() string { return "搜索“" + q.Get() + "”" }).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
				ui.For(items, func(sg suggestion) string { return sg.key }, func(sg suggestion) {
					row(sg.key, sg.name, sg.kind+"："+sg.name).Children(func() {
						ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
							ui.Text(sg.name).Style(style.FontSize(13), style.SingleLine(true))
							if sg.detail != "" {
								ui.Text(sg.detail).Style(style.FontSize(11.5), style.TextColor(p.muted), style.SingleLine(true))
							}
						})
						ui.Text(sg.kind).Style(style.FontSize(11.5), style.TextColor(p.faint))
					})
				})
			})
		})
	}
}
