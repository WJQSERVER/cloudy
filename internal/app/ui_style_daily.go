package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The day's songs in the styles the listener picked, the official client's
// 风格推荐: a page of the home page's calendar under the daily card, opening a page of the
// songs, whose styles a dialog changes.

// styleState is the day's style songs, and the dialog that picks their
// styles. The page follows rev (its songs landing, a save landing);
// the dialog follows its own signals, kept here and reseeded at open,
// where signals made in the dialog's builder were seeded from plain
// fields openStylePicker then rewrote — the dialog kept its first
// build's tab and picks forever, and its loading face never lifted.
type styleState struct {
	songs   netease.StyleSongs
	loaded  bool
	loading bool
	err     string
	rev     *ui.Signal[int] // counts the page's data changing

	// The dialog: the categories of styles, the one shown, and the tags
	// picked, all of one category.
	open        *ui.Signal[bool]
	cats        []netease.StyleCategory
	catsLoading *ui.Signal[bool]
	catsErr     *ui.Signal[string]
	tab         *ui.Signal[int64]
	cat         int64
	picked      *ui.Signal[[]int64]
	saving      *ui.Signal[bool]
	saveErr     *ui.Signal[string]
}

// bumpPage counts one more change of the style page's data.
func (s *styleState) bumpPage() {
	if s.rev == nil {
		s.rev = ui.NewSignal(0)
	}
	s.rev.Set(s.rev.Peek() + 1)
}

var (
	dailyStyleSongs = netease.DailyStyleSongs
	styleCategories = netease.StyleCategories
	saveStyleTags   = netease.SaveStyleTags
)

// loadStyle loads the day's style songs for whoever is signed in.
func (a *app) loadStyle() {
	if a.profile == nil {
		// Its revision is kept: the page's view follows it, and a
		// fresh signal would leave it following the old one.
		a.style = styleState{rev: a.style.rev}
		return
	}
	if a.style.loading {
		return
	}
	a.style.loading, a.style.err = true, ""
	gen := a.accountGen
	go func() {
		songs, err := dailyStyleSongs()
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			s := &a.style
			defer s.bumpPage()
			s.loading = false
			if err != nil {
				s.err = "风格推荐加载失败"
				return
			}
			s.songs, s.loaded = songs, true
		})
	}()
}

// styleNames names the styles picked, as "R&B · 欧美流行".
func styleNames(picked netease.StyleCategory) string {
	names := make([]string, 0, len(picked.Tags))
	for _, t := range picked.Tags {
		names = append(names, t.Name)
	}
	return strings.Join(names, " · ")
}

// styleCover is the cover of the style songs: their first song's.
func styleCover(songs []netease.Track) string {
	for _, tr := range songs {
		if tr.Album.PicURL != "" {
			return tr.Album.PicURL
		}
	}
	return ""
}

// styleCardShown reports whether the home page has the style songs' page.
func (a *app) styleCardShown() bool {
	return a.profile != nil && a.style.loaded && len(a.style.songs.Songs) > 0
}

// recommendedGrid is the day's playlists picked for the listener, two rows
// of them.
func (a *app) recommendedGrid() {
	cols := a.columns(168)
	// 私人雷达 shows in the radars' section, under this one.
	recs := slices.DeleteFunc(slices.Clone(a.recPlaylists), func(pl netease.Playlist) bool { return isRadar(pl.ID) })
	// Two rows of them, and all NetEase picked unfolded: 20 a day, the
	// radars among them.
	open := ui.NewSignal(a.recOpen)
	ui.Watch(open.Get, func(v bool, _ bool) { a.recOpen = v })
	ui.Row().Key("daily-head").Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(10), mygostyle.Margin(34, 0, 14, 0)).Children(func() {
		ui.Text("今日为你推荐").Style(mygostyle.FontSize(19), mygostyle.FontWeight(700), mygostyle.LetterSpacing(-0.3))
		ui.Box().Style(mygostyle.Grow(1))
		if len(recs) > cols*2 {
			a.foldButton(open, len(recs))
		}
	})
	grid := func() ui.Element {
		return ui.Box().Style(mygostyle.Columns(mygostyle.Repeat(cols, mygostyle.Fr(1))), mygostyle.GapX(20), mygostyle.GapY(28))
	}
	first := min(len(recs), cols*2)
	grid().Key("daily-first").Children(func() {
		for i := range first {
			a.playlistCard(&recs[i])
		}
	})
	ui.Show(func() bool { return len(recs) > first && open.Get() }, func() {
		ui.Column().Key("daily-rest").Style(mygostyle.Margin(28, 0, 0, 0), mygostyle.Enter(mygostyle.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: motionPane})).Children(func() {
			grid().Children(func() {
				for i := first; i < len(recs); i++ {
					a.playlistCard(&recs[i])
				}
			})
		})
	})
}

// The style page's measures, beside the daily card's.
const (
	styleFan      = 150 // its first cover, the others a little smaller
	styleFanWidth = 280 // the room they fan out in
)

// styleCard is the style songs' page of the home page's calendar, laid out
// as the daily card is, in the colors of their first cover: the styles, a
// button that plays the songs and one that changes the styles; on wide
// pages the first songs, each of which plays from there; at the right
// their first three covers, fanned, spreading under the pointer. The rest
// of it opens their page. Lying under another page (back), it keeps still
// and takes no pointer.
func (a *app) styleCard(back bool) {
	c := ui.Current()
	s := &a.style
	songs := s.songs.Songs
	cover := styleCover(songs)
	sz := c.Size().Get()
	w, _ := sz.Width, sz.Height
	inner := w - a.sideWidth(w) - 2*pagePad
	still := c.Preferences().ReduceMotion
	art := a.art.get(netease.Sized(cover, 600), true)
	card := ui.ButtonBase().Key("style").Style(mygostyle.Height(dailyHeight), mygostyle.Radius(dailyRadius), mygostyle.TextColor(white)).FocusRing(false).Label("风格推荐")
	hover := ui.NewSignal(false)
	card.OnHover(func(in bool) { hover.Set(in && !back) })
	a.deckGrip(card, deckStyle)
	deep, rich, glow := dailyColors(art)
	card.Style(mygostyle.Background(deep), ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 600 * time.Millisecond}}))
	lift := ui.AnimateTo(func() float32 {
		if hover.Get() {
			return 1
		}
		return 0
	}, ui.Snappy)
	sweep := ui.AnimateTo(func() float32 {
		if hover.Get() && !still {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	if a.deckFlat(deckStyle) {
		card.Style(mygostyle.Dynamic(func() mygostyle.Attr {
			k := lift.Get()
			return mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 14 + 8*k, Blur: 34 + 12*k, Spread: -14, Color: a.pal.cardShade})
		}))
	}
	blurred := backdrop(art)
	ours := a.queueIs(songs)
	playing := ours && a.pl.Playing()
	showFan, showSongs := inner >= 620, inner >= 1040
	var fanArt ui.Element

	card.Draw(func(p *ui.Painter, r ui.Rect) {
		// The glow is behind the covers.
		cx := r.X + r.W - dailyPadX - 12 - deckSmallCover/2
		if showFan {
			cx = r.X + r.W - dailyPadX - styleFanWidth/2
		}
		drawStyleBackdrop(p, r, blurred, deep, rich, glow, true, cx, r.Y+r.H/2, lift.Peek(), sweep.Peek())
	})
	// The drawing reads the animated values as it paints: paint it again as they move.
	ui.Effect(func() {
		lift.Get()
		sweep.Get()
		card.Repaint()
	})
	card.Children(func() {
		ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Padding(0, dailyPadX), mygostyle.Gap(28), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(6)).Children(func() {
				ui.Row().Style(mygostyle.Gap(6), mygostyle.Align(mygostyle.Center), mygostyle.TextColor(white.Alpha(0.66))).Children(func() {
					ui.Icon(iconWand).Style(mygostyle.Width(13), mygostyle.Height(13))
					ui.Textf("风格推荐 · 今日 %d 首", len(songs)).Style(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.LetterSpacing(0.3), mygostyle.MaxLines(1))
				})
				title := styleNames(s.songs.Picked)
				if title == "" {
					title = "按你选的风格挑选"
				}
				ui.Text(title).Style(mygostyle.FontSize(32), mygostyle.FontWeight(800), mygostyle.LetterSpacing(-0.8), mygostyle.LineHeight(1.15), mygostyle.MaxLines(1))
				ui.Text(dailyArtists(songs)).Style(mygostyle.FontSize(13), mygostyle.TextColor(white.Alpha(0.8)), mygostyle.MaxLines(1))
				ui.Row().Style(mygostyle.Gap(10), mygostyle.Margin(12, 0, 0, 0)).Children(func() {
					a.dailyPlayButton(songs, ours, playing)
					pillButton(iconWand, "换风格", white.Alpha(0.16), white).OnClick(func() {
						a.openStylePicker()
					})
				})
			})
			if showSongs {
				a.dailyPicks(songs, ours)
			}
			switch {
			case showFan:
				fanArt = a.styleFanned(songs, hover, !still, func() { a.playList(songs, false) })
			case inner >= deckSmallMin:
				a.deckCoverArt("small", cover, iconWand, false, deckSmallCover)
			}
		})
	})
	card.OnClick(func() {
		if a.deckClicked() {
			a.flyFrom(cover, fanArt.Bounds(), 14)
			a.open(route{page: pageStyle})
		}
	})
}

// styleFanned is the style songs' first three covers, the first in front,
// the next two behind it at either side; fanned, they spread and the first
// shows a button that plays. It returns the first.
func (a *app) styleFanned(songs []netease.Track, fanned *ui.Signal[bool], moving bool, play func()) ui.Element {
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}}
	var front ui.Element
	ui.Box().Key("fan").Style(mygostyle.Width(styleFanWidth), mygostyle.Height(styleFan), mygostyle.NoShrink(true)).Children(func() {
		// The covers behind, then the first.
		for _, i := range []int{2, 1, 0} {
			if i >= len(songs) {
				continue
			}
			side := float32(0)
			switch i {
			case 1:
				side = -1
			case 2:
				side = 1
			}
			size := float32(styleFan)
			if i > 0 {
				size -= 22
			}
			pose := func() mygostyle.Transform {
				on := fanned.Get() && moving
				t := mygostyle.Transform{X: 44 * side, Rotate: 7 * side, Y: 4}
				if on {
					t = mygostyle.Transform{X: 64 * side, Rotate: 12 * side, Y: 8}
				}
				if i == 0 {
					t = mygostyle.Transform{}
					if on {
						t = mygostyle.Transform{Y: -4, Scale: 1.03}
					}
				}
				return t
			}
			cov := ui.Box().Key(i).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left((styleFanWidth-size)/2), mygostyle.Top((styleFan-size)/2), mygostyle.Width(size), mygostyle.Height(size), mygostyle.Radius(14), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 10, Blur: 22, Spread: -6, Color: mygostyle.RGBA(0, 0, 0, 0.45)}),
				mygostyle.Pose(mygostyle.Transform{}), ui.Animate(&ui.Transition{Pose: true, Animation: spring}))
			cov.Style(mygostyle.Dynamic(func() mygostyle.Attr { return mygostyle.Pose(pose()) }))
			if i > 0 {
				cov.Style(mygostyle.Opacity(0.88))
			}
			if i == 0 {
				front = cov
			}
			cov.Children(func() {
				a.coverFill(songs[i].Album.PicURL, 240, 14)
				if i == 0 {
					ui.Show(func() bool { return fanned.Get() }, func() { a.coverPlayButton(true, play) })
				}
			})
		}
	})
	return front
}

// drawStyleBackdrop paints the style card in r, as the daily card is
// painted: a gradient of the cover's colors with the cover blurred faintly
// through it, deeper at the right, where its songs are, and a glow behind
// the cover, if glows, whose middle is at cx, cy, brighter and wider as lit
// goes to 1; and, as sweep goes from 0 to 1, a sheen crossing it.
func drawStyleBackdrop(p *ui.Painter, r ui.Rect, blurred *ui.Bitmap, deep, rich, glow mygostyle.Color, glows bool, cx, cy, lit, sweep float32) {
	const angle = 90
	p.Clip(r, dailyRadius, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: angle + 10, Oklab: true, Stops: []ui.GradientStop{
			{Color: rich, At: 0}, {Color: deep, At: 0.8},
		}}, 0)
		if blurred != nil {
			p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.24)})
		}
		p.FillGradient(r, ui.LinearGradient{Angle: angle, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0), At: 0.25}, {Color: deep.Alpha(0.8), At: 1},
		}}, 0)
		if glows {
			g := 50 + 20*lit
			p.Shadow(ui.Rect{X: cx - g, Y: cy - g, W: 2 * g, H: 2 * g}, g, 0, 0, 120+40*lit, 30, glow.Alpha(0.22+0.18*lit))
		}
		// Light from above, as the pointer comes.
		p.Shadow(ui.Rect{X: r.X + r.W*0.3, Y: r.Y - 80, W: r.W * 0.4, H: 40}, 20, 0, 0, 120, 0, white.Alpha(0.1*lit))
		if sweep > 0 && sweep < 1 {
			at := -0.25 + 1.5*sweep
			p.FillGradient(r, ui.LinearGradient{Angle: 110, Stops: []ui.GradientStop{
				{Color: white.Alpha(0), At: clamp01(at - 0.12)},
				{Color: white.Alpha(0.13 * (1 - sweep*0.5)), At: clamp01(at)},
				{Color: white.Alpha(0), At: clamp01(at + 0.12)},
			}}, 0)
		}
	})
	p.Border(r, white.Alpha(0.1+0.1*lit), 1, dailyRadius)
}

// stylePage is the day's songs in the styles picked, with a button that
// changes those.
func (a *app) stylePage() {
	s := &a.style
	if s.rev == nil {
		s.rev = ui.NewSignal(0)
	}
	ui.DynamicOn(func() i2key2 { return i2key2{s.rev.Get(), a.trackRev.Get()} }, func(i2key2) {
		a.stylePageNow(s)
	})
}

func (a *app) stylePageNow(s *styleState) {
	if a.profile == nil {
		a.centered("登录后才能使用风格推荐", nil)
		return
	}
	loading := !s.loaded
	if loading && !s.loading {
		err := s.err
		if err == "" {
			err = "暂时没有风格推荐"
		}
		a.centered(err, a.loadStyle)
		return
	}
	songs := s.songs.Songs
	sh := a.pageShimmer()
	header := func() {
		p := a.pal
		ui.Row().Style(mygostyle.Gap(28), mygostyle.Align(mygostyle.End), mygostyle.Padding(0, 0, 26, 0)).Children(func() {
			a.headCover(styleCover(songs))
			ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(8)).Children(func() {
				ui.Text("每日推荐").Style(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(p.accent))
				ui.Text("风格推荐").Style(mygostyle.FontSize(30), mygostyle.FontWeight(800), mygostyle.LetterSpacing(-0.6))
				if loading {
					sh.text(13, 1.3).Style(mygostyle.Width(240))
					return
				}
				a.loadedIn(ui.Textf("%d 首 · 按你选的风格挑选，每天更新", len(songs)).Style(mygostyle.FontSize(13), mygostyle.TextColor(p.muted)), 1)
				buttons := ui.Row().Style(mygostyle.Gap(10), mygostyle.Margin(8, 0, 0, 0))
				a.loadedIn(buttons, 2)
				buttons.Children(func() {
					pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
						a.playList(songs, false)
					})
					pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
						a.playList(songs, true)
					})
					label := styleNames(s.songs.Picked)
					if label == "" {
						label = "选择风格"
					}
					pillButton(iconWand, label, p.hover.Over(p.bg), p.text).Label("选择风格：" + label).OnClick(func() {
						a.openStylePicker()
					})
					a.batchEntry()
				})
			})
		})
	}
	if loading {
		a.trackSkeleton(sh, true, header)
		return
	}
	a.trackRows(songs, true, header)
}

// openStylePicker opens the dialog on the styles picked, loading what can
// be picked if it has not. The dialog's state is reseeded into its
// signals here, where the dialog follows them.
func (a *app) openStylePicker() {
	s := &a.style
	s.ensureSigs()
	s.open.Set(true)
	s.saveErr.Set("")
	s.cat = s.songs.Picked.ID
	var picked []int64
	for _, t := range s.songs.Picked.Tags {
		picked = append(picked, t.ID)
	}
	s.picked.Set(picked)
	s.tab.Set(s.cat)
	if len(s.cats) > 0 || s.catsLoading.Peek() {
		a.styleTabFallback()
		return
	}
	s.catsLoading.Set(true)
	s.catsErr.Set("")
	gen := a.accountGen
	go func() {
		cats, err := styleCategories()
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			s.catsLoading.Set(false)
			if err != nil || len(cats) == 0 {
				s.catsErr.Set("风格列表加载失败")
				return
			}
			s.cats = cats
			a.styleTabFallback()
		})
	}()
}

// ensureSigs makes the dialog's signals, as first asked for.
func (s *styleState) ensureSigs() {
	if s.tab == nil {
		s.tab = ui.NewSignal(int64(0))
	}
	if s.picked == nil {
		s.picked = ui.NewSignalFunc[[]int64](nil, slices.Equal)
	}
	if s.catsLoading == nil {
		s.catsLoading = ui.NewSignal(false)
	}
	if s.catsErr == nil {
		s.catsErr = ui.NewSignal("")
	}
	if s.saving == nil {
		s.saving = ui.NewSignal(false)
	}
	if s.saveErr == nil {
		s.saveErr = ui.NewSignal("")
	}
}

// styleTabFallback shows the first category if the one picked in isn't
// one there is.
func (a *app) styleTabFallback() {
	s := &a.style
	if len(s.cats) > 0 && !slices.ContainsFunc(s.cats, func(cat netease.StyleCategory) bool { return cat.ID == s.tab.Peek() }) {
		s.tab.Set(s.cats[0].ID)
	}
}

// pickStyle picks tag of category cat, or unpicks it. Tags are picked in
// one category: one of another starts the picking again.
func (a *app) pickStyle(cat, tag int64) {
	s := &a.style
	s.ensureSigs()
	if s.cat != cat {
		s.cat = cat
		s.picked.Set([]int64{tag})
		return
	}
	cur := s.picked.Peek()
	if i := slices.Index(cur, tag); i >= 0 {
		s.picked.Set(slices.Delete(slices.Clone(cur), i, i+1))
		return
	}
	s.picked.Set(append(slices.Clone(cur), tag))
}

// saveStyles keeps the styles picked with the account, and loads the songs
// in them.
func (a *app) saveStyles() {
	s := &a.style
	s.ensureSigs()
	if s.saving.Peek() || len(s.picked.Peek()) == 0 {
		return
	}
	s.saving.Set(true)
	s.saveErr.Set("")
	cat, tags := s.cat, slices.Clone(s.picked.Peek())
	gen := a.accountGen
	go func() {
		err := saveStyleTags(cat, tags)
		var songs netease.StyleSongs
		if err == nil {
			songs, err = dailyStyleSongs()
		}
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			defer s.bumpPage()
			s.saving.Set(false)
			if err != nil {
				s.saveErr.Set("保存失败，请稍后再试")
				return
			}
			s.songs, s.loaded = songs, true
			s.open.Set(false)
		})
	}()
}

// stylePickerDialog picks the styles of the style songs: a tab for each
// category, its tags under it.
func (a *app) stylePickerDialog() {
	st := &a.style
	p := a.pal
	// The dialog keeps what it shows in signals of the app's, kept
	// across builds and reseeded at open (openStylePicker): signals
	// made here and seeded from plain fields kept the first build's
	// tab and picks, and the loading face never lifted.
	st.ensureSigs()
	tab, picked := st.tab, st.picked
	pick := func(cat, tag int64) {
		if st.cat != cat {
			st.cat = cat
			picked.Set([]int64{tag})
			return
		}
		cur := picked.Peek()
		if i := slices.Index(cur, tag); i >= 0 {
			picked.Set(slices.Delete(slices.Clone(cur), i, i+1))
			return
		}
		picked.Set(append(slices.Clone(cur), tag))
	}
	if st.open == nil {
		st.open = ui.NewSignal(false)
	}
	a.dialog("style-picker", 0.35, st.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(mygostyle.Width(560), mygostyle.TextColor(ink.text))
		dialogHeader(ink, "选择风格", "同一类里可以多选，和网易云官方客户端同步", func() { st.open.Set(false) })
		ui.Column().Style(mygostyle.Padding(0, 28), mygostyle.Gap(16), mygostyle.MinHeight(250)).Children(func() {
			ui.Show(st.catsLoading, func() {
				ui.Text("正在加载…").Style(mygostyle.FontSize(13), mygostyle.TextColor(ink.muted))
			})
			ui.Show(func() bool { return !st.catsLoading.Get() && st.catsErr.Get() != "" }, func() {
				ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
					ui.Text(func() string { return st.catsErr.Get() }).Style(mygostyle.FontSize(13), mygostyle.TextColor(ink.muted))
					settingButton(ink, "重试", nil, false, false).OnClick(func() {
						a.openStylePicker()
					})
				})
			})
			ui.Show(func() bool { return !st.catsLoading.Get() && st.catsErr.Get() == "" }, func() {
				ui.Row().Key("tabs").Style(mygostyle.Gap(6)).Children(func() {
					for _, cat := range st.cats {
						cat := cat
						chosen := func() bool { return tab.Get() == cat.ID }
						b := ui.ButtonBase().Key(cat.ID).Style(mygostyle.Height(32), mygostyle.Padding(0, 14, 0, 14), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).
							FocusRing(false).Label("风格分类：" + cat.Name).Selected(chosen)
						b.Style(mygostyle.Dynamic(func() mygostyle.Attr {
							if chosen() {
								return mygostyle.Of(mygostyle.Background(ink.hover), mygostyle.TextColor(ink.text))
							}
							return mygostyle.Of(mygostyle.Background(mygostyle.Transparent), mygostyle.TextColor(ink.muted))
						}), mygostyle.Hover(mygostyle.TextColor(ink.text)), ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
						b.Children(func() {
							ui.Text(func() string {
								label := cat.Name
								if st.cat == cat.ID {
									if n := len(picked.Get()); n > 0 {
										label = fmt.Sprintf("%s %d", cat.Name, n)
									}
								}
								return label
							}).Style(mygostyle.FontSize(14), mygostyle.FontWeight(650), mygostyle.SingleLine(true))
						})
						b.OnClick(func() {
							tab.Set(cat.ID)
						})
					}
				})
				ui.Dynamic(func() {
					for _, cat := range st.cats {
						if cat.ID != tab.Get() {
							continue
						}
						ui.Box().Key(fmt.Sprint("tags-", cat.ID)).Style(mygostyle.Columns(mygostyle.Repeat(5, mygostyle.Fr(1))), mygostyle.Gap(10)).Children(func() {
							for _, t := range cat.Tags {
								t := t
								on := func() bool { return st.cat == cat.ID && slices.Contains(picked.Get(), t.ID) }
								b := ui.ButtonBase().Key(t.ID).Style(mygostyle.Height(34), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).FocusRing(false).
									Label("风格：" + t.Name).Selected(on)
								b.Style(mygostyle.Dynamic(func() mygostyle.Attr {
									if on() {
										return mygostyle.Of(mygostyle.Background(p.accent), mygostyle.TextColor(p.onAccent))
									}
									return mygostyle.Of(mygostyle.Background(ink.hover), mygostyle.TextColor(ink.text))
								}), mygostyle.Hover(mygostyle.Background(ink.hover.Mix(ink.text, 0.08))), ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
								b.Children(func() {
									ui.Text(t.Name).Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.SingleLine(true))
								})
								b.OnClick(func() {
									pick(cat.ID, t.ID)
								})
							}
						})
					}
				})
				ui.Show(func() bool { return st.saveErr.Get() != "" }, func() {
					ui.Text(func() string { return st.saveErr.Get() }).Style(mygostyle.FontSize(12.5), mygostyle.TextColor(dangerColor))
				})
			})
		})
		dialogFooter(func() {
			ui.Dynamic(func() {
				settingButton(ink, "取消", nil, false, false).OnClick(func() {
					st.open.Set(false)
				})
				label := "确认"
				if st.saving.Get() {
					label = "正在保存…"
				}
				primaryButton(label, nil, p, len(picked.Get()) == 0 || st.saving.Get() || len(st.cats) == 0).OnClick(func() {
					a.saveStyles()
				})
			})
		})
	})
}

// pickedIn says how many tags of category cat are picked.
func (a *app) pickedIn(cat int64) int {
	if a.style.cat != cat || a.style.picked == nil {
		return 0
	}
	return len(a.style.picked.Peek())
}
