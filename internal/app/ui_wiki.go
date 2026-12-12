package app

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The 百科 pane of Now Playing: what NetEase's song wiki says of the song
// playing, as its app shows it, with the songs and playlists like it.

var fetchSongWiki = netease.SongWikiOf

// wikiState is the wiki of one song, as it loads.
type wikiState struct {
	track   int64
	wiki    *netease.SongWiki
	loading bool
	err     string
	scroll  *ui.ScrollState
	opening int64 // the similar song being looked up to play

	introOpen  *ui.Signal[bool] // 创作信息 shown whole
	artistOpen map[int64]bool   // the artists whose introductions show whole
}

// wikiShown reports whether tr has a wiki: a song of NetEase's.
func wikiShown(tr *netease.Track) bool {
	return tr != nil && tr.ID > 0 && tr.LocalPath == "" && tr.ProgramID == 0
}

// wikiFor returns the wiki of tr, loading it the first time.
func (a *app) wikiFor(tr *netease.Track) *wikiState {
	ws := &a.more.wiki
	if ws.track != tr.ID {
		*ws = wikiState{track: tr.ID, scroll: ui.NewScrollState(), introOpen: ui.NewSignal(false)}
		a.loadWiki()
	}
	return ws
}

func (a *app) loadWiki() {
	ws := &a.more.wiki
	if ws.loading {
		return
	}
	id := ws.track
	ws.loading, ws.err = true, ""
	go func() {
		w, err := fetchSongWiki(id)
		a.post(func() {
			if ws.track != id {
				return
			}
			ws.loading = false
			if err != nil {
				ws.err = "百科加载失败"
			} else {
				ws.wiki = w
			}
			// The pane follows it: a redraw alone kept the skeleton.
			if a.wikiRev == nil {
				a.wikiRev = ui.NewSignal(0)
			}
			a.wikiRev.Set(a.wikiRev.Peek() + 1)
		})
	}()
}

// playSimilar plays a song the wiki says is like the one playing, once
// NetEase has said what it is.
func (a *app) playSimilar(s netease.WikiSong) {
	ws := &a.more.wiki
	if ws.opening != 0 {
		return
	}
	ws.opening = s.ID
	req := a.requestPlay()
	go func() {
		tracks, err := trackDetails([]int64{s.ID})
		a.post(func() {
			ws.opening = 0
			if !a.acceptPlay(req) {
				return
			}
			if err != nil || len(tracks) == 0 {
				a.say("wiki", "没能播放「"+s.Name+"」")
				return
			}
			a.pl.PlayNext(tracks[:1])
			a.pl.Next()
		})
	}()
}

func (a *app) wikiPane(tr *netease.Track) {
	if !wikiShown(tr) {
		wikiNote("本地歌曲和节目没有百科")
		return
	}
	// Made again as the wiki arrives: the skeleton, the error and
	// the content each replace what the last run made, where a
	// redraw alone kept the first of them up forever.
	if a.wikiRev == nil {
		a.wikiRev = ui.NewSignal(0)
	}
	ui.DynamicOn(a.wikiRev.Get, func(int) { a.wikiPaneNow(tr) })
}

func (a *app) wikiPaneNow(tr *netease.Track) {
	if !wikiShown(tr) {
		wikiNote("本地歌曲和节目没有百科")
		return
	}
	ws := a.wikiFor(tr)
	w := ws.wiki
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if w == nil {
		if ws.err != "" {
			ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(14)).Children(func() {
				ui.Text(ws.err).Style(style.FontSize(15), style.TextColor(white.Alpha(0.5)))
				pillButton(iconInfo, "重试", white.Alpha(0.14), white).OnClick(func() {
					a.loadWiki()
				})
			})
			return
		}
		ui.Column().Style(style.Grow(1), style.Padding(4, 8, 0, 0), style.Gap(10)).Children(func() {
			s := npShimmer()
			s.text(13, 1.3).Style(style.Width(72), style.Margin(18, 12, 6, 12))
			for i := 0; i < 5; i++ {
				s.text(14, 1.4).Style(style.Width(float32(220+40*(i%3))), style.Margin(0, 12, 0, 12))
			}
		})
		return
	}
	if w.Empty() {
		wikiNote("这首歌还没有百科")
		return
	}
	if ws.scroll == nil {
		ws.scroll = ui.NewScrollState()
	}
	if ws.introOpen == nil {
		ws.introOpen = ui.NewSignal(false)
	}
	scroll := ui.ScrollView().Key("wiki").Style(style.Grow(1), style.Padding(4, 8, 48, 0)).TrackScroll(ws.scroll)
	cols, cardW := wikiGrid(a.more.npPaneW)
	scroll.Children(func() {
		ui.Column().Style(style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(w.Memory) > 0 {
				commentHeading("回忆坐标")
				ui.Row().Key("memory").Style(style.Wrap(true), style.Gap(8), style.Padding(0, 12)).Children(func() {
					for _, l := range w.Memory {
						wikiTile(l, cardW*float32(min(2, cols))/2)
					}
				})
			}
			if w.Album != nil || len(w.Facts) > 0 || len(w.Shows) > 0 || w.Sheets > 0 {
				commentHeading("歌曲详情")
				if w.Album != nil {
					a.wikiAlbum(*w.Album)
				}
				for _, f := range w.Facts {
					wikiFact(f.Label, f.Values)
				}
				if len(w.Shows) > 0 {
					wikiFact("影视节目", w.Shows)
				}
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if w.Intro != "" || len(w.Credits) > 0 {
				commentHeading("创作信息")
				if w.Intro != "" {
					wikiMore(w.Intro, 4, ws.introOpen)
				}
				ui.Column().Key("credits").Style(style.Margin(4, 12, 0, 12), style.Padding(4, 14), style.Radius(14), style.Background(white.Alpha(0.05))).Children(func() {
					for i, cr := range w.Credits {
						a.wikiCredit(cr, i > 0)
					}
				})
			}
			if len(w.Awards) > 0 || len(w.AlbumAwards) > 0 {
				commentHeading("获奖成就")
				for _, l := range w.Awards {
					wikiLine(l.Title, l.Detail)
				}
				for _, l := range w.AlbumAwards {
					wikiLine(l.Title, "专辑 · "+l.Detail)
				}
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if w.Review != nil {
				commentHeading("乐评")
				ui.Column().Style(style.Padding(12), style.Margin(0, 12, 0, 12), style.Gap(8), style.Radius(14), style.Background(white.Alpha(0.06))).Children(func() {
					ui.Text(w.Review.Text).Style(style.FontSize(14), style.LineHeight(1.6), style.TextColor(white.Alpha(0.86)))
					if w.Review.By != "" {
						ui.Text("—— "+w.Review.By).Style(style.FontSize(12), style.TextColor(white.Alpha(0.5)), style.AlignSelf(style.End))
					}
				})
			}
			if len(w.Artists) > 0 {
				commentHeading("关于艺人")
				for _, ar := range w.Artists {
					a.wikiArtist(ar, ws)
				}
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(w.Similar) > 0 {
				commentHeading("相似歌曲")
				ui.Row().Key("similar").Style(style.Wrap(true), style.Gap(10), style.Padding(0, 12)).Children(func() {
					for _, s := range w.Similar {
						a.wikiSong(s, ws.opening == s.ID, cardW)
					}
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(w.Versions) > 0 {
				commentHeading("更多版本")
				ui.Row().Key("versions").Style(style.Wrap(true), style.Gap(8), style.Padding(0, 12)).Children(func() {
					for _, s := range w.Versions {
						a.wikiVersion(s, ws.opening == s.ID, cardW*float32(min(2, cols))/2-4)
					}
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(w.Playlists) > 0 {
				commentHeading("相关歌单")
				ui.Row().Key("playlists").Style(style.Wrap(true), style.Gap(10), style.Padding(0, 12)).Children(func() {
					for _, p := range w.Playlists {
						a.wikiPlaylist(p, cardW)
					}
				})
			}
		})
	})
}

// wikiCoverPx is the size the wiki's cards ask their covers at, whatever
// their width: a size of their own for each width had them load anew, and
// show blank meanwhile, each time the pane changed width (#201).
const wikiCoverPx = 300

// wikiGrid is how many cards go in a row of the wiki pane width wide, and
// how wide each is: those of songs and playlists, a cover and two lines.
// Each is a whole DIP wide, rounded down: the layout puts the cards on whole
// pixels, a fraction wider each, and a row that came out wider than the pane
// wrapped its last card under the others. Dragging the window's edge, the
// cards jumped between that and the rows they were meant to be in (#201).
func wikiGrid(width float32) (int, float32) {
	const gap, pad = 10, 2*12 + 8
	inner := max(200, width-pad)
	cols := max(2, min(6, int((inner+gap)/(130+gap))))
	return cols, float32(math.Floor(float64((inner - gap*float32(cols-1)) / float32(cols))))
}

// wikiTile is a moment of the listener's history, as a small card: what it
// is over what it says.
func wikiTile(l netease.WikiLine, width float32) {
	ui.Column().Style(style.Width(width-4), style.Padding(12, 14), style.Gap(4), style.Radius(14), style.Background(white.Alpha(0.07))).Children(func() {
		ui.Text(l.Title).Style(style.FontSize(12), style.TextColor(white.Alpha(0.55)))
		ui.Text(l.Detail).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(white.Alpha(0.9)), style.MaxLines(2))
	})
}

// wikiMore is text cut to lines lines, with 展开 to show it all.
func wikiMore(text string, lines int, open *ui.Signal[bool]) {
	ui.Column().Style(style.Padding(4, 12, 6, 12), style.Gap(4)).Children(func() {
		ui.Text(text).Style(style.FontSize(13.5), style.LineHeight(1.6), style.TextColor(white.Alpha(0.8)),
			style.MaxLines(func() int {
				if open.Get() {
					return 0
				}
				return lines
			}))
		if utf8.RuneCountInString(text) > lines*28 {
			b := ui.ButtonBase().Key("more").FocusRing(false).Label(func() string {
				if open.Get() {
					return "收起"
				}
				return "展开"
			}).Style(style.AlignSelf(style.End))
			b.OnClick(func() { open.Set(!open.Peek()) })
			b.Children(func() {
				ui.Text(func() string {
					if open.Get() {
						return "收起"
					}
					return "展开"
				}).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(white.Alpha(0.6)))
			})
		}
	})
}

// wikiCredit is a row of the credits table: a part in making the song,
// in a column of its own, and everyone who had it after it, wrapping under
// one another rather than under the part, those with a page as links.
func (a *app) wikiCredit(cr netease.WikiCredit, rule bool) {
	row := ui.Row().Style(style.Padding(9, 0), style.Gap(14), style.Align(style.Start))
	if rule {
		row.Style(style.BorderWidth(1, 0, 0, 0), style.BorderColor(white.Alpha(0.07)))
	}
	row.Children(func() {
		ui.Text(cr.Role).Style(style.FontSize(12.5), style.LineHeight(1.5), style.TextColor(white.Alpha(0.5)), style.Width(76), style.NoShrink(true), style.SingleLine(true))
		ui.RichText(func() {
			for i, p := range cr.People {
				if i > 0 {
					ui.Text("  ·  ").Key(-1 - i).Style(style.TextColor(white.Alpha(0.35)))
				}
				if p.ID > 0 {
					a.link(p.Name, white.Alpha(0.88), white, route{page: pageArtist, id: p.ID})
				} else {
					ui.Text(p.Name).Key(i)
				}
			}
		}).Key("people").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.FontSize(13), style.LineHeight(1.5), style.FontWeight(600), style.TextColor(white.Alpha(0.88)))
	})
}

// wikiAlbum is the album the song is on, as a row that opens it.
func (a *app) wikiAlbum(al netease.WikiSong) {
	row := ui.ButtonBase().Style(style.Padding(8, 12), style.Margin(0, 0, 4, 0), style.Gap(12), style.Radius(14), style.Align(style.Center),
		style.Hover(style.Background(white.Alpha(0.06))), ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).FocusRing(false).Label("打开专辑 " + al.Name)
	row.Children(func() {
		a.cover(al.CoverURL, 96, 44, 8).Style(style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text("专辑").Style(style.FontSize(12), style.TextColor(white.Alpha(0.5)))
			ui.Text(al.Name).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(white.Alpha(0.9)), style.SingleLine(true))
		})
		ui.Icon(iconForward).Style(style.Width(14), style.Height(14), style.TextColor(white.Alpha(0.45)))
	})
	row.OnClick(func() {
		a.openPage(route{page: pageAlbum, id: al.ID})
	})
}

// wikiArtist introduces an artist of the song: who, in what parts, and
// what their page says, cut short until 展开.
func (a *app) wikiArtist(ar netease.WikiArtist, ws *wikiState) {
	ui.Column().Style(style.Margin(0, 12, 8, 12), style.Padding(12), style.Gap(10), style.Radius(14), style.Background(white.Alpha(0.06))).Children(func() {
		head := ui.ButtonBase().Key("head").Style(style.Gap(12), style.Align(style.Center)).FocusRing(false).Label("打开艺人 " + ar.Name)
		head.Children(func() {
			a.avatar(ar.AvatarURL, 44, white.Alpha(0.1))
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text(ar.Name).Style(style.FontSize(15), style.FontWeight(700), style.TextColor(white.Alpha(0.92)), style.SingleLine(true),
					style.Dynamic(func() style.Attr {
						if head.Focused() {
							return style.TextColor(white)
						}
						return style.Attr{}
					}))
				if len(ar.Roles) > 0 {
					ui.Text(strings.Join(ar.Roles, " · ")).Style(style.FontSize(12), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
				}
			})
			ui.Icon(iconForward).Style(style.Width(14), style.Height(14), style.TextColor(white.Alpha(0.45)))
		})
		head.OnClick(func() {
			if ar.ID > 0 {
				a.openArtist(ar.ID)
			}
		})
		if ar.Brief != "" {
			if ws.artistOpen == nil {
				ws.artistOpen = map[int64]bool{}
			}
			open := ui.NewSignal(ws.artistOpen[ar.ID])
			ui.Watch(open.Get, func(v bool, _ bool) { ws.artistOpen[ar.ID] = v })
			wikiMore(ar.Brief, 3, open)
		}
	})
}

func wikiNote(text string) {
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(14)).Children(func() {
		ui.Icon(iconInfo).Style(style.Width(40), style.Height(40), style.TextColor(white.Alpha(0.3)))
		ui.Text(text).Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.45)))
	})
}

// wikiFact is a label and its values, the values as chips.
func wikiFact(label string, values []string) {
	ui.Row().Style(style.Padding(8, 12), style.Gap(14), style.Align(style.Start)).Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.TextColor(white.Alpha(0.5)), style.Width(64), style.NoShrink(true), style.Margin(4, 0, 0, 0))
		ui.Row().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Wrap(true), style.Gap(6)).Children(func() {
			for _, v := range values {
				ui.Text(v).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.88)), style.Padding(3, 10), style.Radius(999), style.Background(white.Alpha(0.08)))
			}
		})
	})
}

func wikiLine(title, detail string) {
	ui.Column().Style(style.Padding(8, 12), style.Gap(3)).Children(func() {
		ui.Text(title).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(white.Alpha(0.88)))
		if detail != "" {
			ui.Text(detail).Style(style.FontSize(12.5), style.TextColor(white.Alpha(0.55)))
		}
	})
}

// wikiSong is a song like the one playing, as a card: its cover, name and
// artist; a click plays it next.
func (a *app) wikiSong(s netease.WikiSong, opening bool, width float32) {
	card := ui.ButtonBase().Style(style.Width(width), style.Direction(style.Vertical), style.Gap(6), style.Padding(0, 0, 4, 0)).FocusRing(false).
		Label("播放 " + s.Name).Tooltip(s.Name + " - " + s.Artist)
	hot := ui.NewSignal(false)
	card.OnHover(hot.Set)
	card.Children(func() {
		ui.Box().Key("art").Style(style.Width(width), style.Height(width)).Children(func() {
			if s.CoverURL != "" {
				a.cover(s.CoverURL, wikiCoverPx, width, 14)
			} else {
				ui.Column().Style(style.Width(width), style.Height(width), style.Radius(14), style.Background(white.Alpha(0.08)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(iconNote).Style(style.Width(width*0.28), style.Height(width*0.28), style.TextColor(white.Alpha(0.35)))
				})
			}
			ui.Show(func() bool { return hot.Get() || opening }, func() {
				ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(width), style.Height(width), style.Radius(14), style.Background(style.RGBA(0, 0, 0, 0.35)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					if opening {
						ui.Text("正在打开…").Style(style.FontSize(12), style.TextColor(white))
					} else {
						ui.Icon(iconPlay).Style(style.Width(26), style.Height(26), style.TextColor(white))
					}
				})
			})
		})
		ui.Text(s.Name).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.9)), style.SingleLine(true))
		ui.Text(strings.ReplaceAll(s.Artist, "/", " / ")).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
	})
	card.OnClick(func() {
		a.playSimilar(s)
	})
}

// wikiVersion is another version of the song, as a small card without a
// cover (NetEase gives none): its name and who sings it.
func (a *app) wikiVersion(s netease.WikiSong, opening bool, width float32) {
	card := ui.ButtonBase().Style(style.Width(width), style.Padding(10, 12), style.Gap(10), style.Radius(14), style.Align(style.Center)).FocusRing(false).
		Label("播放 " + s.Name)
	card.Style(style.Background(white.Alpha(0.06)), style.Hover(style.Background(white.Alpha(0.11))), ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).Children(func() {
		icon := iconPlay
		if opening {
			icon = iconReload
		}
		ui.Icon(icon).Style(style.Width(14), style.Height(14), style.TextColor(white.Alpha(0.6)), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(s.Name).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.9)), style.SingleLine(true))
			ui.Text(strings.ReplaceAll(s.Artist, "/", " / ")).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
		})
	})
	card.OnClick(func() {
		a.playSimilar(s)
	})
}

// wikiPlaylist is a playlist with the song in it, as a card that opens it.
func (a *app) wikiPlaylist(p netease.WikiPlaylist, width float32) {
	card := ui.ButtonBase().Style(style.Width(width), style.Direction(style.Vertical), style.Gap(6), style.Padding(0, 0, 4, 0)).FocusRing(false).Label("打开歌单 " + p.Name).Tooltip(p.Name)
	hot := ui.NewSignal(false)
	card.OnHover(hot.Set)
	card.Children(func() {
		art := a.cover(p.CoverURL, wikiCoverPx, width, 14)
		art.Style(style.Opacity(func() float32 {
			if hot.Get() {
				return 0.85
			}
			return 1
		}), ui.Animate(&ui.Transition{Opacity: true, Animation: motionHover}))
		ui.Text(p.Name).Style(style.FontSize(12.5), style.FontWeight(600), style.LineHeight(1.35), style.TextColor(white.Alpha(0.9)), style.MaxLines(2))
	})
	card.OnClick(func() {
		a.openPage(route{page: pagePlaylist, id: p.ID})
	})
}
