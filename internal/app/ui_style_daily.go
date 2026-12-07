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
// styles.
type styleState struct {
	songs   netease.StyleSongs
	loaded  bool
	loading bool
	err     string

	// The dialog: the categories of styles, the one shown, and the tags
	// picked, all of one category.
	open        bool
	cats        []netease.StyleCategory
	catsLoading bool
	catsErr     string
	tab         int64
	cat         int64
	picked      []int64
	saving      bool
	saveErr     string
}

var (
	dailyStyleSongs = netease.DailyStyleSongs
	styleCategories = netease.StyleCategories
	saveStyleTags   = netease.SaveStyleTags
)

// loadStyle loads the day's style songs for whoever is signed in.
func (a *app) loadStyle() {
	if a.profile == nil {
		a.style = styleState{}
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
	open := a.recOpen
	ui.Row().Key("daily-head").Style(mygostyle.Align(mygostyle.Center), mygostyle.Gap(10), mygostyle.Margin(34, 0, 14, 0)).Children(func() {
		ui.Text("今日为你推荐").Style(mygostyle.FontSize(19), mygostyle.FontWeight(700), mygostyle.LetterSpacing(-0.3))
		ui.Box().Style(mygostyle.Grow(1))
		if len(recs) > cols*2 && a.foldButton(open, len(recs)) {
			a.recOpen = !open
		}
	})
	grid := func() ui.Element {
		// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		return ui.Box().Style(mygostyle.Columns(mygostyle.Repeat(cols, mygostyle.Fr(1))), mygostyle.GapX(20), mygostyle.GapY(28))
	}
	a.foldGrid("daily", open, len(recs), cols*2, 28, grid, func(i int) {
		// TODO(mygo 1.0): playlistCard no longer takes a context: give the key to the element it makes with .Key
		a.playlistCard(&recs[i])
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
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, _ := sz.Width, sz.Height
	inner := w - a.sideWidth(w) - 2*pagePad
	still := c.Preferences().ReduceMotion
	art := a.art.get(netease.Sized(cover, 600), true)
	card := ui.ButtonBase().Key("style").Style(mygostyle.Height(dailyHeight), mygostyle.Radius(dailyRadius), mygostyle.TextColor(white)).FocusRing(false).Label("风格推荐")
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered() && !back
	a.deckGrip(card, deckStyle)
	deep, rich, glow := dailyColors(art)
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	deep, rich, glow = card.AnimateColor("deep", deep, fade), card.AnimateColor("rich", rich, fade), card.AnimateColor("glow", glow, fade)
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	card.Style(s.Background(deep))
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	lift := ui.NewAnimated(b2f(hovered), ui.Snappy)
	if a.deckFlat(deckStyle) {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
		card.Style(s.Shadow(s.BoxShadow{X: 0, Y: 14 + 8*lift, Blur: 34 + 12*lift, Spread: -14, Color: a.pal.cardShade}))
	}
	sweep := float32(0)
	if hovered && !still {
		sweep = ui.NewAnimated(1, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	} else {
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		card.Jump("sweep", 0)
	}
	blurred := backdrop(art)
	ours := a.queueIs(songs)
	playing := ours && a.pl.Playing()
	showFan, showSongs := inner >= 620, inner >= 1040

	var artAt ui.Rect
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		// The glow is behind the covers.
		cx := r.X + r.W - dailyPadX - 12 - deckSmallCover/2
		if showFan {
			cx = r.X + r.W - dailyPadX - styleFanWidth/2
		}
		drawStyleBackdrop(p, r, blurred, deep, rich, glow, true, cx, r.Y+r.H/2, lift.Get(), sweep)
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
					// TODO(mygo 1.0): dailyPlayButton no longer takes a context: give the key to the element it makes with .Key
					a.dailyPlayButton(songs, ours, playing)
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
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
				artAt = a.styleFanned(songs, hovered && !still, func() { a.playList(songs, false) })
			case inner >= deckSmallMin:
				a.deckCoverArt("small", cover, iconWand, hovered && !still, deckSmallCover)
			}
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	card.OnClick(func() {
		if a.deckClicked() {
			a.flyFrom(cover, artAt, 14)
			a.open(route{page: pageStyle})
		}
	})
}

// styleFanned is the style songs' first three covers, the first in front,
// the next two behind it at either side; fanned, they spread and the first
// shows a button that plays. It returns where the first is.
func (a *app) styleFanned(songs []netease.Track, fanned bool, play func()) ui.Rect {
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}}
	var front ui.Rect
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
			pose := mygostyle.Transform{X: 44 * side, Rotate: 7 * side, Y: 4}
			if fanned {
				pose = mygostyle.Transform{X: 64 * side, Rotate: 12 * side, Y: 8}
			}
			if i == 0 {
				pose = mygostyle.Transform{}
				if fanned {
					pose = mygostyle.Transform{Y: -4, Scale: 1.03}
				}
			}
			// TODO(mygo 1.0): .Left((styleFanWidth - size) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top((styleFan - size) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			cov := ui.Box().Key(i).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left((styleFanWidth-size)/2), mygostyle.Top((styleFan-size)/2), mygostyle.Width(size), mygostyle.Height(size), mygostyle.Radius(14), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 10, Blur: 22, Spread: -6, Color: mygostyle.RGBA(0, 0, 0, 0.45)}))
			if i > 0 {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				cov.Style(ui.LiveOpacity(0.88))
			}
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			cov.AnimatePose(pose, spring)
			if i == 0 {
				front = cov.Bounds()
			}
			cov.Children(func() {
				a.coverFill(songs[i].Album.PicURL, 240, 14)
				if i == 0 {
					a.coverPlayButton(fanned, play)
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
				// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("每日推荐").Style(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(p.accent))
				ui.Text("风格推荐").Style(mygostyle.FontSize(30), mygostyle.FontWeight(800), mygostyle.LetterSpacing(-0.6))
				if loading {
					sh.text(13, 1.3).Style(mygostyle.Width(240))
					return
				}
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				a.loadedIn(ui.Textf("%d 首 · 按你选的风格挑选，每天更新", len(songs)).Style(mygostyle.FontSize(13), mygostyle.TextColor(p.muted)), 1)
				buttons := ui.Row().Style(mygostyle.Gap(10), mygostyle.Margin(8, 0, 0, 0))
				a.loadedIn(buttons, 2)
				buttons.Children(func() {
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
						a.playList(songs, false)
					})
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
						a.playList(songs, true)
					})
					label := styleNames(s.songs.Picked)
					if label == "" {
						label = "选择风格"
					}
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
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
// be picked if it has not.
func (a *app) openStylePicker() {
	s := &a.style
	s.open, s.saveErr = true, ""
	s.cat = s.songs.Picked.ID
	s.picked = s.picked[:0]
	for _, t := range s.songs.Picked.Tags {
		s.picked = append(s.picked, t.ID)
	}
	s.tab = s.cat
	if len(s.cats) > 0 || s.catsLoading {
		a.styleTabFallback()
		return
	}
	s.catsLoading, s.catsErr = true, ""
	gen := a.accountGen
	go func() {
		cats, err := styleCategories()
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			s.catsLoading = false
			if err != nil || len(cats) == 0 {
				s.catsErr = "风格列表加载失败"
				return
			}
			s.cats = cats
			a.styleTabFallback()
		})
	}()
}

// styleTabFallback shows the first category if the one picked in isn't
// one there is.
func (a *app) styleTabFallback() {
	s := &a.style
	if len(s.cats) > 0 && !slices.ContainsFunc(s.cats, func(cat netease.StyleCategory) bool { return cat.ID == s.tab }) {
		s.tab = s.cats[0].ID
	}
}

// pickStyle picks tag of category cat, or unpicks it. Tags are picked in
// one category: one of another starts the picking again.
func (a *app) pickStyle(cat, tag int64) {
	s := &a.style
	if s.cat != cat {
		s.cat, s.picked = cat, []int64{tag}
		return
	}
	if i := slices.Index(s.picked, tag); i >= 0 {
		s.picked = slices.Delete(s.picked, i, i+1)
		return
	}
	s.picked = append(s.picked, tag)
}

// saveStyles keeps the styles picked with the account, and loads the songs
// in them.
func (a *app) saveStyles() {
	s := &a.style
	if s.saving || len(s.picked) == 0 {
		return
	}
	s.saving, s.saveErr = true, ""
	cat, tags := s.cat, slices.Clone(s.picked)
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
			s.saving = false
			if err != nil {
				s.saveErr = "保存失败，请稍后再试"
				return
			}
			s.songs, s.loaded, s.open = songs, true, false
		})
	}()
}

// stylePickerDialog picks the styles of the style songs: a tab for each
// category, its tags under it.
func (a *app) stylePickerDialog() {
	s := &a.style
	p := a.pal
	a.dialog("style-picker", 0.35, &s.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(s.Width(560)).Style(s.TextColor(ink.text))
		dialogHeader(ink, "选择风格", "同一类里可以多选，和网易云官方客户端同步", func() { s.open = false })
		ui.Column().Style(mygostyle.Padding(0, 28), mygostyle.Gap(16), mygostyle.MinHeight(250)).Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case s.catsLoading:
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("正在加载…").Style(mygostyle.FontSize(13), mygostyle.TextColor(ink.muted))
				return
			case s.catsErr != "":
				ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(s.catsErr).Style(mygostyle.FontSize(13), mygostyle.TextColor(ink.muted))
					// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
					settingButton(ink, "重试", nil, false, false).OnClick(func() {
						a.openStylePicker()
					})
				})
				return
			}
			ui.Row().Key("tabs").Style(mygostyle.Gap(6)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, cat := range s.cats {
					on := cat.ID == s.tab
					b := ui.ButtonBase().Key(cat.ID).Style(mygostyle.Height(32), mygostyle.Padding(0, 14, 0, 14), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).
						FocusRing(false).Label("风格分类：" + cat.Name).Selected(on)
					bg, fg := mygostyle.Transparent, ink.muted
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					switch {
					case on:
						bg, fg = ink.hover, ink.text
					case b.Hovered():
						fg = ink.text
					}
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
					b.Style(s.Background(b.AnimateColor("bg", bg, motionHover)))
					b.Children(func() {
						label := cat.Name
						if n := a.pickedIn(cat.ID); n > 0 {
							label = fmt.Sprintf("%s %d", cat.Name, n)
						}
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(label).Style(mygostyle.FontSize(14), mygostyle.FontWeight(650), mygostyle.TextColor(fg), mygostyle.SingleLine(true))
					})
					// TODO(mygo 1.0): this handler changes s.tab, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					b.OnClick(func() {
						s.tab = cat.ID
					})
				}
			})
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, cat := range s.cats {
				if cat.ID != s.tab {
					continue
				}
				ui.Box().Key(fmt.Sprint("tags-", cat.ID)).Style(mygostyle.Columns(mygostyle.Repeat(5, mygostyle.Fr(1))), mygostyle.Gap(10)).Children(func() {
					for _, t := range cat.Tags {
						on := s.cat == cat.ID && slices.Contains(s.picked, t.ID)
						b := ui.ButtonBase().Key(t.ID).Style(mygostyle.Height(34), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).FocusRing(false).
							Label("风格：" + t.Name).Selected(on)
						bg, fg := ink.hover, ink.text
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						switch {
						case on:
							bg, fg = p.accent, p.onAccent
						case b.Hovered():
							bg = ink.hover.Mix(ink.text, 0.08)
						}
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						b.Style(s.Background(b.AnimateColor("bg", bg, motionHover)))
						b.Children(func() {
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(t.Name).Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.TextColor(fg), mygostyle.SingleLine(true))
						})
						b.OnClick(func() {
							a.pickStyle(cat.ID, t.ID)
						})
					}
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if s.saveErr != "" {
				ui.Text(s.saveErr).Style(mygostyle.FontSize(12.5), mygostyle.TextColor(dangerColor))
			}
		})
		dialogFooter(func() {
			// TODO(mygo 1.0): this handler changes s.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
			settingButton(ink, "取消", nil, false, false).OnClick(func() {
				s.open = false
			})
			label := "确认"
			if s.saving {
				label = "正在保存…"
			}
			// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
			primaryButton(label, nil, p, len(s.picked) == 0 || s.saving || len(s.cats) == 0).OnClick(func() {
				a.saveStyles()
			})
		})
	})
}

// pickedIn says how many tags of category cat are picked.
func (a *app) pickedIn(cat int64) int {
	if a.style.cat != cat {
		return 0
	}
	return len(a.style.picked)
}
