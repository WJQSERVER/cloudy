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
	items   []suggestion
	loading bool
	failed  bool
	timer   *time.Timer // waiting for typing to pause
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
	s := &a.suggestions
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
	s.items = suggestionList(res)
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = suggestState{gen: s.gen + 1}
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
func searchButton(color style.Color, on bool) ui.Element {
	b := ui.Row().Style(style.Width(24), style.Height(28), style.NoShrink(true), style.Margin(0, -5, 0, 0), style.Align(style.Center), style.Justify(style.Center), style.Radius(999), style.TextColor(color)).Role(ui.RoleButton).Label("提交搜索").KeepFocus()
	bg, pose := style.Transparent, style.Transform{}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if on && b.Hovered() {
		bg = style.RGBA(128, 128, 128, 0.14)
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if on && b.Pressed() {
		pose.Scale = 0.88
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(style.Background(b.AnimateColor("bg", bg, motionHover))).AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(iconSearch).Style(style.Width(14), style.Height(14)) })
	return b
}

// searchField is the search field atop the sidebar, which suggests what
// its query may be after as it is typed, and, empty, lists the searches
// before.
func (a *app) searchField() {
	c := ui.Current()
	p := a.pal
	field := ui.Row().Style(style.Height(34), style.Padding(0, 12, 0, 7), style.Gap(7), style.Radius(17), style.Align(style.Center), style.Margin(0, 0, 14, 0))
	// TODO(mygo 1.0): c.Focused(h) is gone: el.Focused() in a binding, or .OnFocus(fn), on the ui.Element itself
	if c.Focused(a.searchBox) {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		field.Style(style.Background(p.bg)).Style(style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.25)})).Style(style.BorderWidth(1), style.BorderColor(p.accent.Alpha(0.6)))
	} else {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		field.Style(style.Background(p.hover)).Style(style.BorderWidth(1), style.BorderColor(p.hairline))
	}
	field.Children(func() {
		// TODO(mygo 1.0): searchButton no longer takes a context: give the key to the element it makes with .Key
		submit := searchButton(p.muted, strings.TrimSpace(a.query) != "")
		// TODO(mygo 1.0): ui.ComboboxBase takes a signal in 1.0, not a pointer: keep a.query in a *ui.Signal and pass it
		cb := ui.ComboboxBase(&a.query).Key("search")
		in := cb.Input.Ref(&a.searchBox).Grow(1).MinWidth(0).
			Placeholder("搜索歌曲、歌手、播客").FontSize(13).Label("搜索")
		q := strings.TrimSpace(a.query)
		a.songRecognitionButton(field)
		s := &a.suggestions
		if in.Focused() && cb.Open() && q != "" {
			a.suggest(q)
		}
		// Empty, it lists the searches before, if any.
		if q == "" && len(a.settings.SearchHistory) == 0 {
			cb.SetOpen(false)
		}
		// It grows down out of the field's foot, as Spotlight's, from a
		// sliver under it as wide as it: over the field, it hid what is
		// typed. It goes back into it as rows built where it was, as it
		// last showed (growGhost): the combobox builds it no more.
		open := cb.Open()
		grown := a.growK("suggest", open, growOpen)
		from := field.Bounds()
		from.Y, from.H = from.Y+from.H+8, 10
		cb.Popup(func(panel ui.Element) {
			panel.AttachTo(field, style.AnchorBottomStart, style.AnchorTopStart).Width(360).Margin(8, 0, 0, 0)
			shown := suggestShown{q: q}
			if q == "" {
				panel.Label("搜索历史")
				shown.history = a.settings.SearchHistory
			} else {
				panel.Label("搜索建议")
				if s.query == q {
					shown.items = s.items
				}
			}
			a.suggestShown = shown
			a.growInside(panel, "suggest", grown, true, from, 8, 20, 360, 0, a.suggestList(shown, func(key, label string) ui.Element {
				row := cb.Item(key).Label(label)
				if row.Highlighted() {
					row.Background(p.hover)
				}
				return row
			}, func() {
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				iconButton(iconTrash, 14, p.muted, "清空搜索历史").KeepFocus().OnClick(a.clearSearchHistory)
			}))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !open {
			a.growGhost("suggest", grown, from, 8, 20, 360, 0, a.suggestList(a.suggestShown, func(key, _ string) ui.Element {
				return ui.Row().Key(key)
			}, func() {
				ui.Box().Style(style.Width(30), style.Height(30))
			}))
		}
		// Enter on an option closes the combobox before Chosen reports it.
		// Keep the suggestions until the choice has been resolved.
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if key, ok := cb.Chosen(); ok {
			a.choose(key, q)
		} else if q != "" && (in.Submitted() || submit.Clicked()) {
			cb.SetOpen(false)
			a.search(q)
		}
		if s.query != "" && (!in.Focused() || !cb.Open() || q == "") {
			a.dismissSuggestions()
		}
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	for _, sg := range a.suggestions.items {
		if sg.key != key {
			continue
		}
		if sg.route.page == pageSearch {
			a.query = sg.route.query
			a.searchFor(sg.route)
			return
		}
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
func (a *app) suggestList(shown suggestShown, option func(key, label string) ui.Element, clear func()) func(body ui.Element) {
	p := a.pal
	return func(body ui.Element) {
		body.Style(style.Padding(6))
		body.Children(func() {
			row := func(key, label string) ui.Element {
				return option(key, label).Style(style.MinHeight(36)).Style(style.Padding(6, 10)).Style(style.Gap(10)).Style(style.Radius(14)).AlignItems(style.Center)
			}
			if shown.q == "" {
				ui.Row().Style(style.Padding(2, 4, 2, 10), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("搜索历史").Style(style.FontSize(12), style.TextColor(p.muted), style.Grow(1))
					clear()
				})
				for _, h := range shown.history {
					row("history:"+h, h).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(p.muted))
						ui.Text(h).Style(style.FontSize(13), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
					})
				}
				return
			}
			// The query first, which Enter searches as typed.
			q := shown.q
			row("query", "搜索“"+q+"”").Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(p.muted))
				ui.Text("搜索“"+q+"”").Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			for _, sg := range shown.items {
				row(sg.key, sg.kind+"："+sg.name).Children(func() {
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(sg.name).Style(style.FontSize(13), style.SingleLine(true))
						if sg.detail != "" {
							// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(sg.detail).Style(style.FontSize(11.5), style.TextColor(p.muted), style.SingleLine(true))
						}
					})
					// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sg.kind).Style(style.FontSize(11.5), style.TextColor(p.faint))
				})
			}
		})
	}
}
