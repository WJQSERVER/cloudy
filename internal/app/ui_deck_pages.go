package app

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The pages of the home page's calendar beyond the daily card and 风格推荐:
// the personal FM, playing there; 私人雷达, with the other radars beside
// it; and 听歌周报, the songs played most in the last seven days. Which of
// them the calendar holds, and in what order, the listener picks, in the
// settings or under the bookmarks at the calendar's side.

// deckAll is every page the calendar may hold, in the order it holds them
// unless the listener orders them otherwise.
var deckAll = []deckPage{deckDaily, deckStyle, deckRadar, deckFM, deckWeek}

// deckID names a page in the settings.
func deckID(pg deckPage) string {
	return [...]string{"daily", "style", "fm", "radar", "week"}[pg]
}

// deckName names a page, for the strip that flips to it and the settings.
func deckName(pg deckPage) string {
	return [...]string{"每日推荐", "风格推荐", "私人 FM", "私人雷达", "听歌周报"}[pg]
}

// deckShort is a page's name on its bookmark, two characters, one over
// the other.
func deckShort(pg deckPage) string {
	return [...]string{"日推", "风格", "FM", "雷达", "周报"}[pg]
}

// deckOrder is the pages in the order the listener put them in, those
// they never placed after, as deckAll has them.
func (s *settings) deckOrder() []deckPage {
	var order []deckPage
	for _, id := range s.DeckOrder {
		for _, pg := range deckAll {
			if deckID(pg) == id && !slices.Contains(order, pg) {
				order = append(order, pg)
			}
		}
	}
	for _, pg := range deckAll {
		if !slices.Contains(order, pg) {
			order = append(order, pg)
		}
	}
	return order
}

// deckOn reports whether the calendar holds pg.
func (s *settings) deckOn(pg deckPage) bool {
	return !slices.Contains(s.DeckOff, deckID(pg))
}

// deckRemove takes pg out of the calendar, keeping one page in it at
// least.
func (a *app) deckRemove(pg deckPage) {
	s := &a.settings
	if !s.deckOn(pg) || len(a.deckKept()) <= 1 {
		return
	}
	s.DeckOff = append(s.DeckOff, deckID(pg))
	a.changed()
}

// deckAdd puts pg back in the calendar, after the pages in it.
func (a *app) deckAdd(pg deckPage) {
	s := &a.settings
	if s.deckOn(pg) {
		return
	}
	s.DeckOff = slices.DeleteFunc(s.DeckOff, func(id string) bool { return id == deckID(pg) })
	kept := a.deckKept()
	order := slices.DeleteFunc(s.deckOrder(), func(p deckPage) bool { return p == pg })
	at := 0
	for i, p := range order {
		if slices.Contains(kept, p) {
			at = i + 1
		}
	}
	a.deckSetOrder(slices.Insert(order, at, pg))
}

// deckKept is the pages the calendar keeps, in their order.
func (a *app) deckKept() []deckPage {
	var kept []deckPage
	for _, pg := range a.settings.deckOrder() {
		if a.settings.deckOn(pg) {
			kept = append(kept, pg)
		}
	}
	return kept
}

// deckSetOrder keeps order as the calendar's.
func (a *app) deckSetOrder(order []deckPage) {
	ids := make([]string, len(order))
	for k, p := range order {
		ids[k] = deckID(p)
	}
	a.settings.DeckOrder = ids
	a.changed()
}

// deckHas reports whether pg has what it shows.
func (a *app) deckHas(pg deckPage) bool {
	switch pg {
	case deckDaily:
		return len(a.daily) > 0
	case deckStyle:
		return a.styleCardShown()
	case deckFM, deckRadar:
		return a.profile != nil
	case deckWeek:
		if a.profile == nil {
			return false
		}
		r, _ := a.deckWeekReport(time.Now())
		return len(r.songs) > 0
	}
	return false
}

// deckCover is the cover whose colors a page takes, if it has one yet.
func (a *app) deckCover(pg deckPage) string {
	switch pg {
	case deckDaily:
		if len(a.daily) > 0 {
			return a.daily[0].Album.PicURL
		}
	case deckStyle:
		return styleCover(a.style.songs.Songs)
	case deckFM:
		if tr := a.fmPlaying(); tr != nil {
			return tr.Album.PicURL
		}
	case deckRadar:
		pl := a.radar.lists[radars[0].id]
		return pl.Cover()
	case deckWeek:
		if r, _ := a.deckWeekReport(time.Now()); len(r.songs) > 0 {
			return r.songs[0].Track.Album.PicURL
		}
	}
	return ""
}

// deckTint is a page's color, for its bookmark: as its card's.
func (a *app) deckTint(pg deckPage) mygostyle.Color {
	var art *artwork
	if url := a.deckCover(pg); url != "" {
		art = a.art.get(netease.Sized(url, 600), true)
	}
	_, rich, _ := dailyColors(art)
	return rich
}

// deckInner is how wide the calendar's pages are.
func (a *app) deckInner() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, _ := sz.Width, sz.Height
	return w - a.sideWidth(w) - 2*pagePad - deckTabW
}

// deckSheet is a page of the calendar laid out as the daily card is: a
// card as tall, in the colors of cover, words at the left and side at the
// right; clicked, it opens what open opens, if anything. Lying under
// another page (back), it keeps still and takes no pointer.
func (a *app) deckSheet(pg deckPage, back bool, cover string, open func(), words func(), side func(hovered bool)) {
	// The glow is behind the cover at the right; 听歌周报's page, with bars
	// there and covers beside them, has none.
	c := ui.Current()
	glows := pg != deckWeek
	// Its middle, from the right: the large cover's, or the small one's on
	// narrow pages.
	glowAt := float32(dailyPadX + 12 + 75)
	if a.deckInner() < 620 {
		glowAt = dailyPadX + 12 + deckSmallCover/2
	}
	var art *artwork
	if cover != "" {
		art = a.art.get(netease.Sized(cover, 600), true)
	}
	still := c.Preferences().ReduceMotion
	card := ui.ButtonBase().Key(deckID(pg)).Style(mygostyle.Height(dailyHeight), mygostyle.Radius(dailyRadius), mygostyle.TextColor(white)).FocusRing(false).Label(deckName(pg))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered() && !back
	a.deckGrip(card, pg)
	deep, rich, glow := dailyColors(art)
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	deep, rich, glow = card.AnimateColor("deep", deep, fade), card.AnimateColor("rich", rich, fade), card.AnimateColor("glow", glow, fade)
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	card.Style(mygostyle.Background(deep))
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	lift := ui.NewAnimated(b2f(hovered), ui.Snappy)
	if a.deckFlat(pg) {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
		card.Style(mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 14 + 8*lift, Blur: 34 + 12*lift, Spread: -14, Color: a.pal.cardShade}))
	}
	sweep := float32(0)
	if hovered && !still {
		sweep = ui.NewAnimated(1, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	} else {
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		card.Jump("sweep", 0)
	}
	blurred := backdrop(art)
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		drawStyleBackdrop(p, r, blurred, deep, rich, glow, glows, r.X+r.W-glowAt, r.Y+r.H/2, lift.Get(), sweep)
	})
	card.Children(func() {
		ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Padding(0, dailyPadX), mygostyle.Gap(28), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(6)).Children(words)
			side(hovered && !still)
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	card.OnClick(func() {
		if open != nil && a.deckClicked() {
			open()
		}
	})
}

// deckLabel is the small line over a page's title: an icon and words.
func deckLabel(icon *ui.SVG, words string) {
	ui.Row().Style(mygostyle.Gap(6), mygostyle.Align(mygostyle.Center), mygostyle.TextColor(white.Alpha(0.66))).Children(func() {
		ui.Icon(icon).Style(mygostyle.Width(13), mygostyle.Height(13))
		ui.Text(words).Style(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.LetterSpacing(0.3), mygostyle.MaxLines(1))
	})
}

// deckTitle is a page's title, as large as the daily card's.
func deckTitle(words string) {
	ui.Text(words).Style(mygostyle.FontSize(32), mygostyle.FontWeight(800), mygostyle.LetterSpacing(-0.8), mygostyle.LineHeight(1.15), mygostyle.MaxLines(1))
}

// deckCoverArt is a cover at the right of a page, large, or an icon in its
// place while there is none.
func (a *app) deckCoverArt(key, url string, icon *ui.SVG, hovered bool, size float32) {
	box := ui.Box().Key(key).Style(mygostyle.Width(size), mygostyle.Height(size), mygostyle.NoShrink(true), mygostyle.Radius(14), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: -6, Color: mygostyle.RGBA(0, 0, 0, 0.45)}), mygostyle.Margin(0, 12, 0, 0))
	pose := mygostyle.Transform{}
	if hovered {
		pose = mygostyle.Transform{Y: -3, Scale: 1.03, Rotate: -1.5}
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	box.AnimatePose(pose, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}})
	box.Children(func() {
		if url == "" {
			ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Radius(14), mygostyle.Background(white.Alpha(0.12)), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
				ui.Icon(icon).Style(mygostyle.Width(56), mygostyle.Height(56), mygostyle.TextColor(white.Alpha(0.8)))
			})
			return
		}
		a.coverFill(url, 400, 14)
	})
}

// fmPlaying is the song the personal FM plays, if it plays.
func (a *app) fmPlaying() *netease.Track {
	radio := a.pl.Radio()
	if strings.HasPrefix(radio, "fm:") || isRoam(radio) {
		return a.pl.Current()
	}
	return nil
}

// fmSheet is the personal FM's page: what it plays, with its controls, or
// a button that starts it. The rest of it opens the FM's page.
func (a *app) fmSheet(back bool) {
	pl := a.pl
	tr := a.fmPlaying()
	cover := ""
	if tr != nil {
		cover = tr.Album.PicURL
	}
	wide := a.deckInner() >= 620
	a.deckSheet(deckFM, back, cover, func() { a.open(route{page: pageFM}) }, func() {
		a.fmModeRow()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tr == nil {
			deckTitle("听见更多好音乐")
			ui.Text("根据你的口味，一首接一首，不停推荐").Style(mygostyle.FontSize(13), mygostyle.TextColor(white.Alpha(0.8)), mygostyle.MaxLines(1))
			ui.Row().Style(mygostyle.Gap(10), mygostyle.Margin(12, 0, 0, 0)).Children(func() {
				label := "开始收听"
				if strings.HasPrefix(a.radioStarting, "fm:") {
					label = "正在调频…"
				}
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconPlay, label, white, mygostyle.Hex("#1d1d1f")).OnClick(func() {
					a.playFM()
				})
			})
			return
		}
		deckTitle(tr.Name)
		a.artistLinks(tr, white.Alpha(0.8), white).Style(mygostyle.FontSize(13), mygostyle.MaxLines(1))
		ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center), mygostyle.Margin(12, 0, 0, 0)).Children(func() {
			icon, label := iconPlay, "播放"
			if pl.Playing() {
				icon, label = iconPause, "暂停"
			}
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(icon, label, white, mygostyle.Hex("#1d1d1f")).OnClick(func() {
				pl.TogglePlay()
			})
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(iconNext, 20, white.Alpha(0.85), "下一首").OnClick(func() {
				pl.Next()
			})
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if a.profile != nil && iconButton(iconTrash, 19, white.Alpha(0.85), "不喜欢").Clicked() {
				a.trashFM()
			}
			// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
			a.likeButton(tr, 20, white.Alpha(0.85))
		})
	}, func(hovered bool) {
		if wide {
			a.deckCoverArt("fm-cover", cover, iconRadio, hovered, 150)
		} else if a.deckInner() >= deckSmallMin {
			a.deckCoverArt("fm-cover", cover, iconRadio, hovered, deckSmallCover)
		}
	})
}

// radarSheet is 私人雷达's page: the day's title NetEase gave it and a
// button that plays it, the other radars beside it on wide pages, each
// opening its playlist. The rest of it opens 私人雷达's playlist.
func (a *app) radarSheet(back bool) {
	r := radars[0]
	pl := a.radar.lists[r.id]
	inner := a.deckInner()
	a.deckSheet(deckRadar, back, pl.Cover(), func() { a.open(route{page: pagePlaylist, id: r.id}) }, func() {
		deckLabel(iconRadar, "私人雷达 · 每天更新")
		title, sub := radarTitle(r, pl), r.desc
		if title == sub {
			sub = "根据你的听歌口味，每天更新"
		}
		deckTitle(title)
		ui.Text(sub).Style(mygostyle.FontSize(13), mygostyle.TextColor(white.Alpha(0.8)), mygostyle.MaxLines(1))
		ui.Row().Style(mygostyle.Gap(10), mygostyle.Margin(12, 0, 0, 0)).Children(func() {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconPlay, "播放", white, mygostyle.Hex("#1d1d1f")).OnClick(func() {
				a.loadPlaylist(r.id, true)
			})
		})
	}, func(hovered bool) {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if inner >= 1040 {
			ui.Row().Key("more").Style(mygostyle.Gap(14), mygostyle.NoShrink(true)).Children(func() {
				for _, o := range radars[1:5] {
					opl := a.radar.lists[o.id]
					b := ui.ButtonBase().Key(o.id).Style(mygostyle.Direction(mygostyle.Vertical), mygostyle.Width(72), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center)).FocusRing(false).Label(o.name)
					// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					up := ui.NewAnimated(b2f(b.Hovered()), ui.Snappy)
					b.Children(func() {
						// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
						ui.Box().Style(mygostyle.Width(72), mygostyle.Height(72), mygostyle.Radius(14), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 18, Spread: -6, Color: mygostyle.RGBA(0, 0, 0, 0.4)})).Style(mygostyle.Translate(0, -3*up)).Children(func() {
							if url := opl.Cover(); url != "" {
								a.coverFill(url, 200, 14)
							} else {
								ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Radius(14), mygostyle.Background(white.Alpha(0.12)))
							}
						})
						// TODO(mygo 1.0): .TextColor(white.Alpha(0.7 + 0.3*up)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(strings.TrimSuffix(o.name, "雷达")+"雷达").Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(600), mygostyle.TextColor(white.Alpha(0.7+0.3*up)), mygostyle.SingleLine(true))
					})
					b.OnClick(func() {
						a.open(route{page: pagePlaylist, id: o.id})
					})
				}
			})
		}
		switch {
		case inner >= 620:
			a.deckCoverArt("radar-cover", pl.Cover(), iconRadar, hovered, 150)
		case inner >= deckSmallMin:
			a.deckCoverArt("radar-cover", pl.Cover(), iconRadar, hovered, deckSmallCover)
		}
	})
}

// deckTabs are the calendar's bookmarks, at its right: one a page, the
// front page's out the farthest and lit, each flipping to its page when
// clicked, the pages before it flipping by in turn; and one under them
// that opens what the calendar holds.
func (a *app) deckTabs(pages []deckPage) {
	d := &a.deck
	ui.Column().Key("tabs").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(deckTabTop), mygostyle.Right(0), mygostyle.Width(deckTabW+dailyRadius), mygostyle.Gap(deckTabGap)).Children(func() {
		for _, pg := range pages {
			front := pg == d.front && !d.flipping || d.targeting && pg == d.target
			tab := ui.ButtonBase().Key(pg).Style(mygostyle.Height(deckTabH), mygostyle.Width(deckTabW+dailyRadius)).FocusRing(false).Label("翻到" + deckName(pg))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			hovered := tab.Hovered()
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			out := ui.NewAnimated(b2f(front)*4+b2f(hovered)*3, ui.Snappy)
			lit := ui.NewAnimated(0.55+0.45*b2f(front || hovered), ui.Animation{Duration: 160 * time.Millisecond})
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			tint := ui.NewAnimatedColor(a.deckTint(pg), ui.Animation{Duration: 600 * time.Millisecond})
			tab.Children(func() {
				// TODO(mygo 1.0): .Right(4 - out) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tint.Mix(mygostyle.RGB(0, 0, 0), 0.35*(1-lit))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(white.Alpha(0.5 + 0.5*lit)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Right(4-out), mygostyle.Width(deckTabW+dailyRadius-4), mygostyle.Radius(8), mygostyle.Background(tint.Mix(mygostyle.RGB(0, 0, 0), 0.35*(1-lit))), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 4, Blur: 10, Spread: -4, Color: mygostyle.RGBA(0, 0, 0, 0.3)}), mygostyle.Padding(0, 0, 0, dailyRadius), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.TextColor(white.Alpha(0.5+0.5*lit))).Children(func() {
					// Characters one over the other; Latin letters stay side by side.
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if short := deckShort(pg); short == "FM" {
						ui.Text(short).Style(mygostyle.FontSize(10), mygostyle.FontWeight(800), mygostyle.SingleLine(true))
					} else {
						for _, ch := range short {
							ui.Text(string(ch)).Style(mygostyle.FontSize(10.5), mygostyle.FontWeight(700), mygostyle.LineHeight(1.1))
						}
					}
				})
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			tab.OnClick(func() {
				if !(pg == d.front && !d.flipping) {
					d.target, d.targeting = pg, true
					a.deckLearned()
				}
			})
		}
		edit := ui.ButtonBase().Key("deck-edit").Style(mygostyle.Height(26), mygostyle.Width(deckTabW+dailyRadius)).FocusRing(false).Label("编辑台历")
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		hovered := edit.Hovered()
		out := ui.NewAnimated(b2f(hovered || d.editing)*3, ui.Snappy)
		edit.Children(func() {
			// TODO(mygo 1.0): .Right(4 - out) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(a.pal.faint.Alpha(0.6 + 0.4*b2f(hovered || d.editing))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Right(4-out), mygostyle.Width(deckTabW+dailyRadius-4), mygostyle.Radius(8), mygostyle.Background(a.pal.faint.Alpha(0.6+0.4*b2f(hovered || d.editing))), mygostyle.Padding(0, 0, 0, dailyRadius), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(a.pal.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconSettings).Style(mygostyle.Width(12), mygostyle.Height(12), mygostyle.TextColor(a.pal.text))
			})
		})
		// TODO(mygo 1.0): this handler changes d.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		edit.OnClick(func() {
			switch {
			case d.editing:
				d.editing = false
			case !a.growJustShut("deck-edit"):
				d.editing = true
			}
		})
		a.deckEditPane(edit)
	})
}

// deckDesc says what a page shows.
func deckDesc(pg deckPage) string {
	return [...]string{"今天的 30 首推荐", "按你选的风格挑选", "无尽推荐，直接在首页收听", "每天更新的雷达歌单", "最近 7 天听得最多的歌"}[pg]
}

// drawer builds fn under what comes before it while open, growing into
// view as it opens and shrinking away as it closes, clipped.
func drawer(key string, open bool, fn func()) {
	box := ui.Column().Key(key).Style(mygostyle.NoShrink(true))
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	p := ui.NewAnimated(b2f(open), ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut})
	if p < 0.001 {
		return
	}
	var inner ui.Element
	box.Children(func() {
		inner = ui.Column().Style(mygostyle.NoShrink(true))
		inner.Style(ui.LiveOpacity(min(1, p.Get()*1.4))).Children(fn)
	})
	if p < 1 {
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .ClipY is an attribute now: put s.Overflow(s.ClipY) in the element's Style, given a signal or a function of the state
		box.Style(mygostyle.Overflow(mygostyle.ClipY)).Style(mygostyle.Height(p.Get() * inner.Bounds().H))
	}
}

// deckSort is a page of the calendar dragged to a new place in the
// drawer of what it holds: which, and how far it was dragged.
type deckSort struct {
	pg       deckPage
	dragging bool
	dy       float32
}

// The rows of the drawer of what the calendar holds.
const (
	deckRowH   = 50
	deckRowGap = 6
	// deckCaptionH is the room of 可添加 over the pages taken out.
	deckCaptionH = 30
	// deckSwapRide is how long a page taken out or added back rides over
	// the rows, lifted, on its way.
	deckSwapRide = 420 * time.Millisecond
)

// deckSwap is the page last taken out of the calendar or added back, and
// when, in the drawer of what it holds.
type deckSwap struct {
	pg deckPage
	at time.Time
}

// deckManager is what the calendar holds: the pages it keeps, in their
// order, each dragged by its row to a new place, the others making room,
// each with a button that takes it out, the last one staying; and the
// pages taken out, each with a button that adds it back after the rest.
func (a *app) deckManager(ink paneInk) {
	c := ui.Current()
	kept := a.deckKept()
	var out []deckPage
	for _, pg := range a.settings.deckOrder() {
		if !slices.Contains(kept, pg) {
			out = append(out, pg)
		}
	}
	caption := func(words string) {
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(words).Style(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(ink.muted), mygostyle.Margin(10, 0, 4, 4))
	}
	words := func(pg deckPage) {
		ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(deckName(pg)).Style(mygostyle.FontSize(13.5), mygostyle.FontWeight(600), mygostyle.TextColor(ink.text), mygostyle.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(deckDesc(pg)).Style(mygostyle.FontSize(12), mygostyle.TextColor(ink.muted), mygostyle.SingleLine(true))
		})
	}
	const step = deckRowH + deckRowGap
	s := &a.deckSort
	if s.dragging && !slices.Contains(kept, s.pg) {
		s.dragging = false
	}
	// Where the dragged row would go, and so where each other row is.
	from, to := -1, -1
	if s.dragging {
		from = slices.Index(kept, s.pg)
		to = max(0, min(len(kept)-1, from+int(math.Round(float64(s.dy/step)))))
	}
	slot := func(i int) int {
		switch {
		case from < 0 || i == from:
			return i
		case from < i && i <= to:
			return i - 1
		case to <= i && i < from:
			return i + 1
		}
		return i
	}
	glide := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.15}}
	if a.motion != motionFull {
		// Lite or off, the rows are where they go at once.
		glide = ui.Animation{Duration: time.Millisecond}
	}
	// Where the rows of the pages taken out begin: under the kept, and the
	// caption over them.
	keptH := float32(len(kept))*step - deckRowGap
	outTop := keptH + deckRowGap + deckCaptionH
	// A page is one row wherever it is: taken out, it glides down among
	// those that may be added, the rows under it closing up; added, it
	// glides back up after the last kept. What it offers fades in.
	swapIn := func(el ui.Element) {
		// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
		a.enterAfterPaint(el, mygostyle.Transform{}, motionFade)
	}
	lifted := mygostyle.Hex("#ffffff")
	if a.pal.dark {
		lifted = mygostyle.Hex("#323238")
	}
	// The page on its way from one list to the other rides over the rows it
	// passes, lifted as a dragged one is, until it lands.
	swap := &a.deckSwap
	moving := func(pg deckPage) bool {
		return swap.pg == pg && c.Now().Sub(swap.at) < deckSwapRide && a.motion == motionFull
	}
	ride := func(r ui.Element, pg deckPage) {
		// Lifted at once, so that what it passes never shows through it,
		// and set down slowly as it lands.
		var k float32
		if moving(pg) {
			k = r.Jump("lift", 1)
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(deckSwapRide - c.Now().Sub(swap.at))
		} else {
			k = ui.NewAnimated(0, motionFade)
		}
		r.Style(mygostyle.Background(ink.hover.Mix(lifted, k)))
		if k > 0.01 {
			r.Style(mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: -8, Color: mygostyle.RGBA(0, 0, 0, 0.3*k)}))
		}
	}
	outRow := func(j int, pg deckPage) {
		r := ui.Row().Key(pg).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Height(deckRowH), mygostyle.Gap(10), mygostyle.Padding(6, 8, 6, 8), mygostyle.Radius(14), mygostyle.Align(mygostyle.Center))
		ride(r, pg)
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		r.AnimatePose(mygostyle.Transform{Y: outTop + float32(j)*step}, glide)
		r.Children(func() {
			swapIn(ui.Box().Key("plus").Style(mygostyle.Width(14), mygostyle.Height(20), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconPlus).Style(mygostyle.Width(12), mygostyle.Height(12), mygostyle.TextColor(ink.faint))
			}))
			words(pg)
			// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
			add := settingButton(ink, "添加", iconPlus, false, false).Label("添加 " + deckName(pg))
			swapIn(add)
			// TODO(mygo 1.0): this handler changes *swap, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			add.OnClick(func() {
				*swap = deckSwap{pg: pg, at: c.Now()}
				a.deckAdd(pg)
			})
		})
	}
	row := func(i int, pg deckPage) {
		r := ui.Row().Key(pg).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Height(deckRowH), mygostyle.Gap(10), mygostyle.Padding(6, 8, 6, 8), mygostyle.Radius(14), mygostyle.Align(mygostyle.Center), mygostyle.Cursor(mygostyle.CursorGrab)).Label("拖动排序 " + deckName(pg))
		ride(r, pg)
		dragged := s.dragging && s.pg == pg
		// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
		if _, dy, ok := r.Dragged(); ok {
			if !s.dragging || s.pg != pg {
				*s = deckSort{pg: pg, dragging: true}
			}
			s.dy += dy
			dragged = true
		}
		// TODO(mygo 1.0): DragEnded() is gone: use .OnDragging(func(bool) { … })
		if _, _, ok := r.DragEnded(); ok && s.dragging && s.pg == pg {
			if from >= 0 && to != from {
				moved := slices.Delete(slices.Clone(kept), from, from+1)
				moved = slices.Insert(moved, to, pg)
				a.deckReorder(moved)
			}
			s.dragging, dragged = false, false
		}
		pose := mygostyle.Transform{Y: float32(slot(i)) * step}
		if dragged {
			lo, hi := -float32(i)*step-6, float32(len(kept)-1-i)*step+6
			pose = mygostyle.Transform{Y: float32(i)*step + max(lo, min(hi, s.dy)), Scale: 1.02}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			r.Cursor(mygostyle.CursorGrabbing).Shadow(0, 10, 24, -8, mygostyle.RGBA(0, 0, 0, 0.35)).Background(lifted)
			r.AnimatePose(pose, ui.Animation{Spring: ui.SpringOptions{Duration: 70 * time.Millisecond}})
		} else {
			r.AnimatePose(pose, glide)
		}
		r.Children(func() {
			// The grip: two columns of dots.
			grip := ui.Box().Key("grip").Style(mygostyle.Width(14), mygostyle.Height(20), mygostyle.NoShrink(true))
			swapIn(grip)
			grip.Draw(func(p *ui.Painter, b ui.Rect) {
				for x := range 2 {
					for y := range 3 {
						p.Fill(ui.Rect{X: b.X + 3 + float32(x)*6, Y: b.Y + 3 + float32(y)*6, W: 2.5, H: 2.5}, ink.faint, 1.25)
					}
				}
			})
			words(pg)
			if len(kept) > 1 {
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				remove := iconButton(iconTrash, 16, dangerColor, "删除 "+deckName(pg))
				swapIn(remove)
				remove.OnClick(func() {
					*swap = deckSwap{pg: pg, at: c.Now()}
					a.deckRemove(pg)
				})
			}
		})
	}
	total := keptH
	if len(out) > 0 {
		total = outTop + float32(len(out))*step - deckRowGap
	}
	ui.Column().Style(mygostyle.Gap(6)).Children(func() {
		caption("已添加 · 拖动调整顺序，从上到下就是台历的页序")
		// One box for both lists, its height easing as a page goes from
		// one to the other, and the pane's with it.
		box := ui.Box().Key("rows")
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		box.Style(mygostyle.Height(box.AnimateTo("height", total, glide))).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			more := ui.Text("可添加").Key("more").Style(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(ink.muted), mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(4)).PassThrough(true)
			// 可添加 comes once the page taken out has landed under it, and
			// goes at once as the last is added back.
			fade := motionFade
			if len(out) > 0 {
				fade.Delay = deckSwapRide / 2
			} else {
				fade = motionLeave
			}
			if a.motion == motionOff {
				fade = ui.Animation{Duration: time.Millisecond}
			}
			more.AnimatePose(mygostyle.Transform{Y: keptH + deckRowGap + 10}, glide)
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			more.Style(ui.LiveOpacity(more.AnimateTo("shown", b2f(len(out) > 0), fade)))
			// The page on its way over the others, and the dragged row
			// over all.
			var last func()
			for j, pg := range out {
				if moving(pg) {
					last = func() { outRow(j, pg) }
					continue
				}
				outRow(j, pg)
			}
			for i, pg := range kept {
				switch {
				case s.dragging && s.pg == pg:
				case moving(pg):
					last = func() { row(i, pg) }
				default:
					row(i, pg)
				}
			}
			if last != nil {
				last()
			}
			if from >= 0 {
				row(from, s.pg)
			}
		})
	})
}

// deckReorder keeps kept as the order of the pages the calendar keeps, those
// taken out where they were.
func (a *app) deckReorder(kept []deckPage) {
	order := a.settings.deckOrder()
	k := 0
	for i, pg := range order {
		if a.settings.deckOn(pg) {
			order[i] = kept[k]
			k++
		}
	}
	a.deckSetOrder(order)
}

// deckSummary names the pages the calendar keeps, in their order.
func (a *app) deckSummary() string {
	kept := a.deckKept()
	names := make([]string, len(kept))
	for i, pg := range kept {
		names[i] = deckShort(pg)
	}
	return fmt.Sprintf("%d 页：%s", len(kept), strings.Join(names, " · "))
}

// deckSettings is the calendar's group in the settings: a row naming what
// it holds, whose button opens a drawer under it to change that.
func (a *app) deckSettings(k *settingsKit) {
	c := k.c
	k.group("首页", func() {
		open := a.deckDrawer
		label := "管理"
		if open {
			label = "收起"
		}
		k.opens("deck-manage", label+"台历内容", "台历内容", a.deckSummary(), open, func() { a.deckDrawer = !open })
		if !k.probe {
			drawer(c, "deck-drawer", open, func() {
				ui.Box().Style(mygostyle.Padding(0, 20, 16, 20)).Children(func() { a.deckManager(k.ink) })
			})
		}
		// The sections under the calendar, in the same group: a group of
		// one row is not one (#228).
		a.homeSettings(k)
	})
}

// deckEditPane is what the calendar holds, in a pane that grows out of the
// bookmark under its bookmarks, up and to the left, over the calendar's
// right side: the bookmarks stay in view beside it, in the order its rows
// are dragged to. It floats, as the queue does, rather than open a drawer
// under the calendar that left the page empty to its left.
func (a *app) deckEditPane(from ui.Element) {
	d := &a.deck
	k := a.growK("deck-edit", d.editing, growOpen)
	if !d.editing && k <= growGone {
		return
	}
	r := from.Bounds()
	if r.W <= 0 || r.H <= 0 {
		return
	}
	ink := a.inkOn(false)
	const w = 400
	h := a.growKeep("deck-edit").h
	if h <= 0 {
		h = 400
	}
	top, _ := a.insets()
	// Its right edge a little inside the calendar's, left of the bookmarks
	// that stand out past it; its foot on the bookmark's, or lower where
	// the window is short.
	right := r.X + dailyRadius - 12
	full := ui.Rect{X: right - w, Y: max(top+8, r.Y+r.H-h), W: w}
	ui.Overlay(func() {
		spec := growSpec{key: "deck-edit", k: k, open: d.editing, from: r, fromRadius: 8, full: full, guess: h, radius: 20}
		shape, _ := a.growPane(spec, func(panel ui.Element) {
			panel.Style(mygostyle.Padding(10, 8, 12, 8)).Style(mygostyle.TextColor(ink.text)).Label("编辑台历")
			panel.Children(func() {
				ui.Row().Style(mygostyle.Padding(0, 10, 0, 10), mygostyle.Height(30), mygostyle.Align(mygostyle.Center)).Children(func() {
					ui.Text("编辑台历").Style(mygostyle.FontSize(15), mygostyle.FontWeight(700), mygostyle.Grow(1))
					// TODO(mygo 1.0): this handler changes d.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
					iconButton(iconX, 12, ink.muted, "关闭").Style(mygostyle.Width(26), mygostyle.Height(26)).OnClick(func() {
						d.editing = false
					})
				})
				ui.Box().Style(mygostyle.Padding(0, 8, 0, 8)).Children(func() { a.deckManager(ink) })
			})
		})
		if d.editing && (shape.PressedOutside() || shape.OverlayShortcut(0, ui.KeyEscape)) {
			d.editing = false
			a.growShut("deck-edit")
		}
	})
}

// fmModeRow is the FM's label with its modes beside it, 推荐, 熟悉 and
// 探索, the one chosen lit, as the FM's page has them: choosing one while
// the FM plays tunes it anew; else the next start plays it. While a style
// roams in its place, none is lit.
func (a *app) fmModeRow() {
	chosen := a.radioStarting
	if chosen == "" {
		chosen = a.pl.Radio()
	}
	for i, m := range fmModes {
		if chosen == fmRadio(m.mode) {
			a.fmMode = i
		}
	}
	roaming := isRoam(chosen)
	ui.Row().Key("fm-modes").Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center)).Children(func() {
		ui.Row().Style(mygostyle.Gap(6), mygostyle.Align(mygostyle.Center), mygostyle.TextColor(white.Alpha(0.66))).Children(func() {
			ui.Icon(iconRadio).Style(mygostyle.Width(13), mygostyle.Height(13))
			ui.Text("私人 FM").Style(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.LetterSpacing(0.3), mygostyle.SingleLine(true))
		})
		ui.Row().Style(mygostyle.Height(24), mygostyle.Padding(2, 2, 2, 2), mygostyle.Gap(2), mygostyle.Radius(999), mygostyle.Background(white.Alpha(0.14)), mygostyle.Align(mygostyle.Center)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, m := range fmModes {
				on := i == a.fmMode && !roaming
				b := ui.ButtonBase().Key(m.mode).Style(mygostyle.Height(20), mygostyle.Padding(0, 10, 0, 10), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).FocusRing(false).
					Role(ui.RoleRadio).Label("私人 FM " + m.label).Checked(on)
				fill := white.Alpha(0)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				switch {
				case on:
					fill = white
				case b.Hovered():
					fill = white.Alpha(0.14)
				}
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
				b.Style(mygostyle.Background(b.AnimateColor("bg", fill, motionHover)))
				ink := white.Alpha(0.85)
				if on {
					ink = mygostyle.Hex("#1d1d1f")
				}
				b.Children(func() {
					ui.Text(m.label).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(650), mygostyle.TextColor(ink), mygostyle.SingleLine(true))
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				b.OnClick(func() {
					if !on {
						a.chooseFMMode(i)
					}
				})
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if roaming {
			ui.Text(radioLabel(chosen)).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(white.Alpha(0.6)), mygostyle.SingleLine(true), mygostyle.Shrink(1), mygostyle.MinWidth(0))
		}
	})
}
