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

// playlistFilterRevision counts the changes to the category playlists
// shown: a category picked, its playlists loading or arrived.
var playlistFilterRevision = ui.NewSignal(0)

// playlistFilterMoved has what shows of the categories made again.
func playlistFilterMoved() { playlistFilterRevision.Set(playlistFilterRevision.Peek() + 1) }

// playlistFilterSignal is the filter chosen as the menu showing it follows
// it: the app's, kept in a signal as it changes under the view.
func (a *app) playlistFilterSignal() *ui.Signal[int] {
	if a.playlistFilterUI == nil {
		a.playlistFilterUI = ui.NewSignal(a.playlistFilter)
	}
	return a.playlistFilterUI
}

// playlistFilterWidth is how wide the button of filter i is: its words and
// the padding around them.
func playlistFilterWidth(i int) float32 {
	return ui.ShapeText(playlistFilters[i].label, s.FontSize(13.5), 0).Width + 30
}

// playlistFilterAt is where the button of filter i starts, past those
// before it and the gaps between.
func playlistFilterAt(i int) float32 {
	const gap = 8
	x := float32(0)
	for j := 0; j < i && j < len(playlistFilters); j++ {
		x += playlistFilterWidth(j) + gap
	}
	return x
}

// playlistFilterMenu keeps all eight destinations on their own line.
func (a *app) playlistFilterMenu() {
	p := a.pal
	chosen := a.playlistFilterSignal()
	move := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}}
	tint := s.RGBA(255, 255, 255, 0.82)
	if p.dark {
		tint = s.RGBA(255, 255, 255, 0.16)
	}
	ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(38), s.NoShrink(true), s.Margin(0, 0, 18, 0)).Key("playlist-filters").Children(func() {
		row := ui.Row().Style(s.Height(34), s.Gap(8), s.Align(s.Center))
		row.Children(func() {
			// The flat selection tint under the labels, gliding to the one
			// chosen as it changes.
			ui.Box().Key("pill").PassThrough(true).Style(
				s.Position(s.Absolute), s.Top(0), s.Height(34), s.Radius(999),
				s.Background(tint),
				s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: -2, Color: p.cardShade}),
				s.Left(func() s.Length { return s.Px(playlistFilterAt(chosen.Get())) }),
				s.Width(func() s.Length {
					i := chosen.Get()
					if i < 0 || i >= len(playlistFilters) {
						return 0
					}
					return s.Px(playlistFilterWidth(i))
				}),
				ui.Animate(&ui.Transition{Position: true, Size: true, Animation: move}),
			)
			for i, filter := range playlistFilters {
				i := i
				button := ui.ButtonBase().Key(i).
					Style(s.Height(34), s.Padding(0, 15, 0, 15), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
						s.When(func() bool { return chosen.Get() != i }, s.Hover(s.Background(p.hover)))).
					Label("歌单分类：" + filter.label).
					Selected(func() bool { return chosen.Get() == i })
				button.Children(func() {
					ui.Text(filter.label).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true), s.TextColor(func() s.Color {
						if chosen.Get() == i {
							return p.text
						}
						return p.muted
					}))
				})
				button.OnClick(func() {
					a.choosePlaylistFilter(i)
				})
			}
		})
	})
}

func (a *app) choosePlaylistFilter(filter int) {
	a.playlistFilter = filter
	a.playlistFilterSignal().Set(filter)
	a.loadPlaylistFilter(filter)
}

// loadPlaylistFilter caches each result separately, including an empty result or error.
func (a *app) loadPlaylistFilter(filter int) {
	if filter == 0 || a.filteredPlaylists[filter] != nil {
		return
	}
	data := &playlistBrowseData{loading: true}
	a.filteredPlaylists[filter] = data
	playlistFilterMoved()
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
	playlistFilterMoved()
}

// recommendedPlaylists changes only the grid below the category menu.
func (a *app) recommendedPlaylists() {
	a.section("推荐歌单")
	a.playlistFilterMenu()
	// The grid follows the category picked and what it loads.
	ui.DynamicOn(func() [2]int {
		return [2]int{a.playlistFilterSignal().Get(), playlistFilterRevision.Get()}
	}, func(key [2]int) {
		filter := key[0]
		lists := a.featured
		if filter == 0 && len(lists) == 0 && a.homeLoading {
			a.playlistCardsSkeleton(a.pageShimmer(), a.columns(168)*2, 168, false)
			return
		}
		if filter != 0 {
			a.loadPlaylistFilter(filter)
			data := a.filteredPlaylists[filter]
			if data.loading {
				a.playlistCardsSkeleton(a.pageShimmer(), a.columns(168)*2, 168, false)
				return
			}
			if data.err != "" || len(data.lists) == 0 {
				text := data.err
				if text == "" {
					text = "这个分类暂时没有歌单"
				}
				ui.Row().Key("category-status").Style(s.Gap(14), s.Padding(18, 0), s.Align(s.Center)).Children(func() {
					ui.Text(text).Style(s.FontSize(13), s.TextColor(a.pal.muted))
					ui.Button("重新加载").Key("retry").OnClick(func() {
						a.filteredPlaylists[filter] = nil
						a.loadPlaylistFilter(filter)
					})
				})
				return
			}
			lists = data.lists
		}
		ui.Box().Key(filter).Style(s.Columns(s.Repeat(a.columns(168), s.Fr(1))), s.GapX(20), s.GapY(28)).Children(func() {
			for i := range lists {
				a.playlistCard(&lists[i])
			}
		})
	})
}
