package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

var playlistFilters = [...]struct {
	label, category string
	quality         bool
}{
	{"推荐", "", false},
	{"精品", "", true},
	{"华语", "华语", false},
	{"R&B", "R&B/Soul", false},
	{"轻音乐", "轻音乐", false},
	{"电子", "电子", false},
	{"学习", "学习", false},
	{"运动", "运动", false},
}

var (
	categoryPlaylists = netease.CategoryPlaylists
	qualityPlaylists  = netease.HighQualityPlaylists
)

type playlistBrowseData struct {
	lists   []netease.Playlist
	loading bool
	err     string
}

// playlistFilterMenu keeps all eight destinations on their own line.
func (a *app) playlistFilterMenu() {
	c := ui.Current()
	p := a.pal
	chosen := a.playlistFilter
	ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(38), s.NoShrink(true), s.Margin(0, 0, 18, 0)).Key("playlist-filters").Children(func() {
		row := ui.Row().Style(s.Height(34), s.Gap(8), s.Align(s.Center))
		x, width, height := a.playlistPill.X, a.playlistPill.W, a.playlistPill.H
		if a.motion == motionFull {
			move := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}}
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			x = row.AnimateTo("pill-x", x, move)
			width = row.AnimateTo("pill-width", width, move)
		}
		tint := s.RGBA(255, 255, 255, 0.82)
		if p.dark {
			tint = s.RGBA(255, 255, 255, 0.16)
		}
		// Paint the flat selection tint under the labels.
		row.Draw(func(painter *ui.Painter, r ui.Rect) {
			if width <= 0 || height <= 0 {
				return
			}
			pill := ui.Rect{X: r.X + x, Y: r.Y + (r.H-height)/2, W: width, H: height}
			painter.Shadow(pill, height/2, 0, 2, 6, -2, p.cardShade)
			painter.Fill(pill, tint, height/2)
		})
		row.Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, filter := range playlistFilters {
				selected := chosen == i
				button := ui.ButtonBase().Key(i).Style(s.Height(34), s.Padding(0, 15, 0, 15), s.Radius(999), s.Align(s.Center), s.Justify(s.Center)).Label("歌单分类：" + filter.label).Selected(selected)
				bg, fg := s.Transparent, p.muted
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if selected {
					fg = p.text
				} else if button.Hovered() {
					bg, fg = p.hover, p.text
				}
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
				button.Style(s.Background(button.AnimateColor("bg", bg, motionHover)))
				button.Children(func() {
					// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(filter.label).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(fg), s.SingleLine(true))
				})
				if selected {
					b, r := button.LayoutBounds(), row.LayoutBounds()
					if at := (ui.Rect{X: b.X - r.X, W: b.W, H: b.H}); at != a.playlistPill && b.W > 0 {
						a.playlistPill = at
						// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
						c.AnimationFrame()
					}
				}
				button.OnClick(func() {
					a.choosePlaylistFilter(i)
				})
			}
		})
	})
}

func (a *app) choosePlaylistFilter(filter int) {
	a.playlistFilter = filter
	a.loadPlaylistFilter(filter)
}

// loadPlaylistFilter caches each result separately, including an empty result or error.
func (a *app) loadPlaylistFilter(filter int) {
	if filter == 0 || a.filteredPlaylists[filter] != nil {
		return
	}
	data := &playlistBrowseData{loading: true}
	a.filteredPlaylists[filter] = data
	gen := a.accountGen
	pick := playlistFilters[filter]
	go func() {
		var lists []netease.Playlist
		var err error
		if pick.quality {
			lists, err = qualityPlaylists(30)
		} else {
			lists, err = categoryPlaylists(pick.category, 30)
		}
		a.post(func() { a.playlistFilterAnswered(gen, filter, data, lists, err) })
	}()
}

func (a *app) playlistFilterAnswered(gen, filter int, data *playlistBrowseData, lists []netease.Playlist, err error) {
	if gen != a.accountGen || a.filteredPlaylists[filter] != data {
		return
	}
	data.loading, data.lists = false, lists
	if err != nil {
		data.err = "歌单加载失败，请重试"
	}
}

// recommendedPlaylists changes only the grid below the category menu.
func (a *app) recommendedPlaylists() {
	a.section("推荐歌单")
	a.playlistFilterMenu()
	filter := a.playlistFilter
	lists := a.featured
	if filter == 0 && len(lists) == 0 && a.homeLoading {
		// TODO(mygo 1.0): playlistCardsSkeleton no longer takes a context: give the key to the element it makes with .Key
		a.playlistCardsSkeleton(a.pageShimmer(), a.columns(168)*2, 168, false)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if filter != 0 {
		a.loadPlaylistFilter(filter)
		data := a.filteredPlaylists[filter]
		if data.loading {
			// TODO(mygo 1.0): playlistCardsSkeleton no longer takes a context: give the key to the element it makes with .Key
			a.playlistCardsSkeleton(a.pageShimmer(), a.columns(168)*2, 168, false)
			return
		}
		if data.err != "" || len(data.lists) == 0 {
			text := data.err
			if text == "" {
				text = "这个分类暂时没有歌单"
			}
			ui.Row().Key("category-status").Style(s.Gap(14), s.Padding(18, 0), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(text).Style(s.FontSize(13), s.TextColor(a.pal.muted))
				// TODO(mygo 1.0): this handler changes a.filteredPlaylists[filter], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button("重新加载").Key("retry").OnClick(func() {
					a.filteredPlaylists[filter] = nil
					a.loadPlaylistFilter(filter)
				})
			})
			return
		}
		lists = data.lists
	}
	// TODO(mygo 1.0): .Columns(a.columns(168)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key(filter).Style(s.Columns(s.Repeat(a.columns(168), s.Fr(1))), s.GapX(20), s.GapY(28)).Children(func() {
		for i := range lists {
			// TODO(mygo 1.0): playlistCard no longer takes a context: give the key to the element it makes with .Key
			a.playlistCard(&lists[i])
		}
	})
}
