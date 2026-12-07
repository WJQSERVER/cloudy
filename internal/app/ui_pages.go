package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

const pagePad = 40

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(min float32) int {
	inner := a.pageWidth() - 2*pagePad
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) heading(title, sub string) {
	ui.Column().Style(style.Gap(4), style.Margin(0, 0, 18, 0)).Children(func() {
		if sub != "" {
			// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(a.pal.muted), style.LetterSpacing(0.4))
		}
		ui.Text(title).Style(style.FontSize(30), style.FontWeight(700), style.LetterSpacing(-0.6))
	})
}

func (a *app) section(title string) ui.Element {
	return ui.Text(title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(34, 0, 14, 0))
}

// sectionLarge is a section's title where the page turns on it, as the FM
// page does on heart mode and on roaming a style: set larger than the
// sections that only list things.
func (a *app) sectionLarge(title string) ui.Element {
	return ui.Text(title).Style(style.FontSize(24), style.FontWeight(700), style.LetterSpacing(-0.4), style.Margin(38, 0, 16, 0))
}

func (a *app) homePage() {
	c := ui.Current()
	loading := len(a.featured) == 0 && len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(a.homeErr, a.loadHome)
		return
	}
	now := c.Now()
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key("home").TrackScroll(&a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		hello := greeting(now)
		if a.profile != nil {
			hello += "，" + a.profile.Nickname
		}
		a.heading(hello, fmt.Sprintf("%d月%d日 %s", now.Month(), now.Day(), weekday(now)))
		if loading {
			a.homeSkeleton(a.pageShimmer())
			return
		}
		a.homeDeck(now)
		// The sections, in the order the listener chose, those hidden
		// left out (#228).
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, id := range a.settings.homeOrder() {
			if !a.settings.homeOn(id) {
				continue
			}
			switch id {
			case "daily":
				if len(a.recPlaylists) > 0 {
					a.recommendedGrid()
				}
			case "radar":
				a.radarSection()
			case "charts":
				a.section("官方榜单")
				official := a.charts[:min(4, len(a.charts))]
				cols := min(4, max(2, a.columns(260)))
				// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("home-charts").Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(20)).Children(func() {
					for i := range official {
						// TODO(mygo 1.0): chartCard no longer takes a context: give the key to the element it makes with .Key
						a.chartCard(&official[i])
					}
				})
			case "playlists":
				a.recommendedPlaylists()
			}
		}
	})
}

func weekday(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

func (a *app) chartsPage() {
	loading := len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key("charts").TrackScroll(&a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		a.heading("排行榜", "每日更新")
		if loading {
			s := a.pageShimmer()
			a.chartCardsSkeleton(s)
			a.section("全部榜单")
			a.playlistCardsSkeleton(s, a.columns(150)*2, 150, true)
			return
		}
		official := a.charts[:min(4, len(a.charts))]
		cols := min(4, max(2, a.columns(260)))
		// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(20)).Children(func() {
			for i := range official {
				// TODO(mygo 1.0): chartCard no longer takes a context: give the key to the element it makes with .Key
				a.chartCard(&official[i])
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.charts) > 4 {
			a.section("全部榜单")
			rest := a.charts[4:]
			// TODO(mygo 1.0): .Columns(a.columns(150)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(150), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range rest {
					// TODO(mygo 1.0): playlistCard no longer takes a context: give the key to the element it makes with .Key
					a.playlistCard(&rest[i])
				}
			})
		}
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(pl *netease.Playlist) {
	if a.coverCard(pl.Name, pl.Cover(), pl.PlayCount, pl.UpdateFreq, func() { a.loadPlaylist(pl.ID, true) }) {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; it reports whether the rest was clicked.
func (a *app) coverCard(name, cover string, playCount float64, sub string, play func()) bool {
	_, clicked := a.coverCardOf(name, cover, playCount, sub, play)
	return clicked
}

// coverCardOf is coverCard, with the card itself, for a menu of its own.
func (a *app) coverCardOf(name, cover string, playCount float64, sub string, play func()) (ui.Element, bool) {
	p := a.pal
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch), style.Justify(style.Start)).FocusRing(false).Label(name)
	a.cardIn(card, 0)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered() || a.menuHeld(card)
	var artAt ui.Rect
	card.Children(func() {
		art := ui.Box().Style(style.AspectRatio(1), style.Radius(14))
		artAt = art.Bounds()
		a.landBack(art, cover)
		lift := style.Transform{}
		if hovered {
			lift = style.Transform{Y: -5, Scale: 1.015}
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			art.Style(style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}))
		} else {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			art.Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}))
		}
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		art.AnimatePose(a.pressedLift(card, lift), motionPress)
		art.Children(func() {
			a.coverFill(cover, 400, 14)
			if playCount > 0 {
				ui.Row().Style(style.Position(style.Absolute), style.Top(8), style.Right(8), style.Padding(2, 7), style.Radius(999), style.Gap(3), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35)), style.TextColor(style.RGB(255, 255, 255))).Children(func() {
					ui.Icon(iconHeadset).Style(style.Width(10), style.Height(10))
					ui.Text(plays(playCount)).Style(style.FontSize(10.5), style.FontWeight(600))
				})
			}
			a.coverPlayButton(hovered, play)
		})
		ui.Text(name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		if sub != "" {
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := card.Clicked()
	if clicked {
		a.flyFrom(cover, artAt, 14)
	}
	return card, clicked
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(url string, px int, radius float32) {
	a.coverFillBox(nil, url, px, 0, radius)
}

func (a *app) coverFillBox(key any, url string, px, fallbackPx int, radius float32) {
	box := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius))
	if key != nil {
		box.Key(key)
	}
	bmp := a.coverBitmap(key, url, px, fallbackPx)
	in := artIn(box, bmp)
	if in < 1 {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Style(style.Background(a.pal.hover))
	}
	box.Children(func() { artImage(bmp, radius, in) })
}

// coverPlayButton plays a playlist or a podcast from its card, without
// opening it.
func (a *app) coverPlayButton(shown bool, play func()) {
	// TODO(mygo 1.0): coverPlay no longer takes a context: give the key to the element it makes with .Key
	b := a.coverPlay(shown, 38, "播放", false).Style(style.Position(style.Absolute), style.Bottom(10), style.Right(10))
	b.OnClick(func() {
		play()
	})
}

// coverPlayControl reveals the private message play button on keyboard focus.
func (a *app) coverPlayControl(shown bool, size float32, label string) ui.Element {
	return a.coverPlay(shown, size, label, true)
}

func (a *app) coverPlay(shown bool, size float32, label string, revealOnFocus bool) ui.Element {
	scale := size / 38
	b := ui.ButtonBase().Style(style.Width(size), style.Height(size), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.TextColor(style.RGB(255, 255, 255)), style.Shadow(style.BoxShadow{X: 0, Y: 4 * scale, Blur: 12 * scale, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)})).Label(label).FocusRing(false)

	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Style(style.Background(a.pal.accent))
	// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
	pose := style.Transform{Scale: 0.8, Y: 6 * scale}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if shown || b.Hovered() || (revealOnFocus && b.FocusVisible()) {
		pose = style.Transform{Scale: 1}
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			pose.Scale = 1.08
		}
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		ui.Icon(iconPlay).Style(style.Width(15*scale), style.Height(15*scale), style.Margin(0, 0, 0, 2*scale))
	})
	return b
}

// chartCard shows a chart with its top three songs beside its cover.
func (a *app) chartCard(pl *netease.Playlist) {
	p := a.pal
	card := ui.ButtonBase().Style(style.Gap(14), style.Padding(12), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(pl.Name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered()
	bg := p.hover
	if hovered {
		bg = p.press
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	card.Style(style.Background(card.AnimateColor("bg", bg, motionHover)))
	a.cardIn(card, 0.98)
	var artAt ui.Rect
	card.Children(func() {
		// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		art := ui.Box().Style(style.Width(84), style.Height(84), style.Radius(8), style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 10, Spread: -2, Color: p.cardShade}))
		artAt = art.Bounds()
		a.landBack(art, pl.Cover())
		art.Children(func() { a.coverFill(pl.Cover(), 200, 8) })
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(5)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Baseline)).Children(func() {
				ui.Text(pl.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(pl.UpdateFreq).Style(style.FontSize(11), style.TextColor(p.faint), style.SingleLine(true))
			})
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, line := range pl.Preview {
				ui.Row().Style(style.Gap(7)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%d", i+1).Style(style.FontSize(12), style.FontWeight(700), style.Width(10), style.FontFeatures("tnum"), style.TextColor(p.muted))
					ui.RichText(func() {
						ui.Text(line.First).Style(style.FontWeight(500))
						ui.Text("  " + line.Second).Style(style.TextColor(p.muted))
					}).Style(style.FontSize(12), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
			}
		})
	})
	card.OnClick(func() {
		a.flyFrom(pl.Cover(), artAt, 8)
		a.open(route{page: pagePlaylist, id: pl.ID})
	})
}

func (a *app) playlistPage() {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(a.plErr[id], func() { a.loadPlaylist(id, false) })
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, true, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	a.toolRows(pl.Tracks, true, func() { a.playlistHeader(pl) })
}

func (a *app) playlistHeader(pl *netease.Playlist) {
	p := a.pal
	head := ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0))
	head.Children(func() {
		a.headCover(pl.Cover())
		info := ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8))
		a.loadedIn(info, 0)
		info.Children(func() {
			kind := "歌单"
			if pl.UpdateFreq != "" {
				kind = "榜单 · " + pl.UpdateFreq
			}
			// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(kind).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
			ui.Text(pl.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			var meta []string
			if pl.Creator.Nickname != "" {
				meta = append(meta, pl.Creator.Nickname)
			}
			if pl.PlayCount > 0 {
				meta = append(meta, plays(pl.PlayCount)+" 次播放")
			}
			if !a.savable(pl) && pl.SubscribedCount > 0 {
				meta = append(meta, savedBy(pl.SubscribedCount))
			}
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(13), style.TextColor(p.muted))
			a.introLine("歌单简介", pl.Description, 0)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.batchActive(pl.ID) {
				hint := "选择歌曲，完成后在下方选择下载、喜欢、下一首播放或加入队列"
				if pl.SpecialType == 5 {
					hint = "选择歌曲，完成后在下方选择下载、取消喜欢或加入队列"
				}
				if a.batch.order {
					hint = "按住歌曲拖到想要的位置；先点选几首，可以一起拖"
				}
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(hint).Style(style.FontSize(12.5), style.TextColor(p.muted), style.Margin(10, 0, 0, 0))
			} else {
				// Beside the drawer, or in a narrow window, the buttons
				// that do without their words do.
				tight := playlistTight(a.pageWidth())
				buttons, fit := a.headRow(a.pageWidth(), tight)
				a.loadedIn(buttons, 2)
				buttons.Children(func() {
					// Left midway, it goes on from there (#145).
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if i, at, ok := a.resumeAt(pl); ok {
						// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
						b := pillButton(iconPlay, "继续播放", p.accent, p.onAccent).
							Tooltip("从「" + pl.Tracks[i].Name + "」继续")
						b.OnClick(func() {
							a.resumeList(pl, i, at)
						})
					} else if pillButton(iconPlay, "播放", p.accent, p.onAccent).Clicked() {
						a.playList(pl.Tracks, false)
					}
					// TODO(mygo 1.0): wordPill no longer takes a context: give the key to the element it makes with .Key
					a.wordPill(iconShuffle, "随机播放", !tight).OnClick(func() {
						a.playList(pl.Tracks, true)
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					a.savePill(a.isSaved(pl), pl.SubscribedCount, fit).OnClick(func() {
						if a.savable(pl) {
							a.toggleSaved(*pl)
						}
					})
					switch {
					case pl.SpecialType != 5:
					case a.pl.Radio() == heartRadio:
						// TODO(mygo 1.0): wordPill no longer takes a context: give the key to the element it makes with .Key
						a.wordPill(iconX, "退出心动模式", !tight).OnClick(func() {
							a.exitRadio()
						})
					default:
						label := "心动模式"
						if a.radioStarting == heartRadio {
							label = "正在开启…"
						}
						// TODO(mygo 1.0): wordPill no longer takes a context: give the key to the element it makes with .Key
						a.wordPill(iconHeartFill, label, !tight).OnClick(func() {
							a.startHeartMode()
						})
					}
					a.commentPill(pl.CommentCount, fit)
					if pl.Privacy != privatePlaylist {
						// Nobody else can open a private one's link.
						a.sharePill("歌单", pl.Name, pl.URL(), pl.ShareCount, fit)
					}
					// One ⋯, with what the listener can do to the playlist and
					// what there is to know of it, rather than two side by side.
					// The listener's own playlists have them too: they were
					// left with renaming and deleting alone.
					mine := a.editable(pl.ID)
					details := a.savable(pl) || pl.SpecialType == 5 || mine != nil
					if details {
						label := "歌单详情"
						if mine != nil {
							label = "更多"
						}
						// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
						more := iconButton(iconMore, 18, p.muted, label)
						more.OnClick(func() {
							a.menuBelow(more, false, a.playlistDetailsMenu(pl), a.playlistDetailsHead(pl))
						})
					}
				})
			}
		})
		a.coverStack(pl)
	})
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(tracks []netease.Track, covers bool, header func(), footer ...func()) {
	a.trackRowsGrouped(tracks, nil, covers, header, footer...)
}

// trackRowsGrouped lists tracks as trackRows does, each of groups, the
// albums of a list sorted by album, under a title of its own.
func (a *app) trackRowsGrouped(tracks []netease.Track, groups []albumGroup, covers bool, header func(), footer ...func()) {
	c := ui.Current(
	// What each row of the list is, after the header: a song, by where it
	// is in tracks, or the title of an album, as -1 - which.
	)
	p := a.pal

	items := make([]int, 0, len(tracks)+len(groups))
	a.trackRow = a.trackRow[:0]
	a.groupRow = a.groupRow[:0]
	for g, i := 0, 0; i < len(tracks); i++ {
		if g < len(groups) && groups[g].start == i {
			a.groupRow = append(a.groupRow, len(items)+1)
			items = append(items, -1-g)
			g++
		}
		a.trackRow = append(a.trackRow, len(items)+1)
		items = append(items, i)
	}
	a.shownTracks = tracks
	batch := a.rowsBatchActive()
	cur := a.pl.Current()
	// A song's menu can take it out of the playlist it is listed in.
	var pid int64
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	// An album's page has no column of the album its songs are on.
	wide := a.pageWidth() > 820 && a.route.page != pageAlbum
	top, bottom := a.insets()
	listBottom := bottom
	if batch {
		listBottom += 64
	}
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.underTop, a.underBottom = true, true
	rows := len(items) + 1 + len(footer)
	// Sorted by album, the albums may show as a grid of covers in place of
	// the songs, under the same header (ui_album_grid.go).
	grid := a.albumGridShown() && len(groups) > 1
	a.listOpened(items, grid)
	// Songs gone since the frame before leave where they were (track_leave.go).
	leaving := a.trackRowsLeaving(tracks, items, grid)
	a.tracksLeaving = len(leaving) > 0
	cols, lines := 1, 0
	if grid {
		cols = a.columns(156)
		a.more.gridCols = cols
		lines = (len(groups) + cols - 1) / cols
		rows = 1 + lines + len(footer)
	}
	// Stable song identities let a row carry its animation to a new slot.
	// Keep the viewport offset while neighboring rows close a removed gap.
	likedRows := !grid && a.route.page == pagePlaylist && a.isLikedPlaylist(a.route.id)
	// Songs of their own playlist are dragged to where they should be.
	own := a.orderable(tracks)
	if grid || len(groups) > 0 {
		own = nil
	}
	a.trackList.Reorder, a.trackList.Fixed, a.trackList.Lift = nil, nil, false
	if own != nil {
		a.trackList.Reorder = func([]int, int) { a.dropSongs(own) }
		a.trackList.Lift = true
		a.trackList.Fixed = func(row int) bool { return row == 0 || row > len(items) }
	}
	d := &a.songDrag
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	_, h := sz.Width, sz.Height
	a.followSongDrag(own, h-listBottom)
	moveRows := likedRows || own != nil
	var positions []float32
	if moveRows {
		positions = a.movingTrackRows(tracks, items, groups, rows)
		// A song dragged away must not take what shows along.
		a.trackList.KeepOffset = likedRows && !d.on && time.Since(d.settleAt) > time.Second
	} else {
		a.trackList.Key = nil
		a.trackList.KeepOffset = false
		a.trackLayout = trackRowLayout{}
	}
	// The columns of a song's row, the at-th, which its card shows too as it
	// is dragged.
	ordering := own != nil && a.ordering(own.ID)
	// What can be done with a song, in its row as it is looked at (#245).
	actsFit := !batch && !ordering && rowActsFit(a.pageWidth())
	cells := func(row ui.Element, tr *netease.Track, at int, hovered bool) {
		playing := cur != nil && cur.ID == tr.ID
		selected := batch && a.batch.selected[tr.ID]
		length, faint := clock(tr.Length()), p.faint
		if d.moving() && tr.ID == d.id && len(d.ids) > 1 {
			// How many its card stands for.
			length, faint = fmt.Sprintf("%d 首", len(d.ids)), p.accent
		}
		ui.Box().Style(style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ordering && !selected && !hovered {
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d", at+1).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(p.faint))
				return
			}
			if batch {
				a.batchCheck(selected)
				return
			}
			if playing {
				a.nowPlayingBars()
				return
			}
			a.indexOrPlay(row, at+1, hovered && tr.Playable(), p.text, p.faint)
		})
		if covers {
			grown := float32(1)
			if hovered {
				grown = 1.08
			}
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			a.trackCover(tr, 96, 38, 8).AnimatePose(style.Transform{Scale: grown}, ui.Snappy)
		}
		ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(3)).Children(func() {
			name := p.text
			if playing {
				name = p.accent
			}
			spans := []ui.Span{{Text: tr.Name, Style: style.Of(style.FontWeight(600), style.TextColor(name))}}
			if len(tr.Alias) > 0 {
				spans = append(spans, ui.Span{Text: "（" + tr.Alias[0] + "）", Style: style.TextColor(p.faint)})
			}
			ui.Spans(spans).Style(style.FontSize(14), style.SingleLine(true))
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				if tr.Explicit() {
					explicitBadge(p.muted, p.bg, 13)
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !tr.Playable() {
					// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(p.accent.Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("VIP").Style(style.FontSize(9), style.FontWeight(800), style.TextColor(p.accent), style.Padding(0, 4), style.Radius(3), style.BorderWidth(1), style.BorderColor(p.accent.Alpha(0.6)))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if batch {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(tr.ArtistNames()).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				} else {
					a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(12.5), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if tr.Reason != "" {
					// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(tr.Reason).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.accent), style.Padding(1, 6), style.Radius(999), style.Background(p.accent.Alpha(0.1)), style.SingleLine(true))
				}
			})
		})
		if actsFit {
			a.rowActs(row, tr, pid, hovered || a.rowActsHeld(tr))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if wide {
			// As quiet as the artists under the title, a column of the
			// list rather than a word floating in it; brighter as the row
			// is looked at.
			shade := p.muted.Alpha(0.85)
			if hovered {
				shade = p.text.Alpha(0.85)
			}
			// TODO(mygo 1.0): .TextColor(shade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			album := ui.RichText(func() {}).Key("album-column").Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.FontSize(12.5), style.TextColor(shade), style.SingleLine(true))
			if a.motion != motionOff {
				// Coming and going as the drawer takes its room.
				// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
				// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
				// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
				album.Style(appear(motionFade, true, &motion{}, &motion{})...)
			}
			album.Children(func() {
				if batch || tr.Album.ID == 0 {
					ui.Text(tr.Album.Name)
				} else {
					// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
					a.link(tr.Album.Name, shade, p.text, route{page: pageAlbum, id: tr.Album.ID})
				}
			})
		}
		// A liked song's heart shows; the others' as the pointer is on them.
		// A downloaded song, NetEase's still, has one too (1.3.10); a
		// file NetEase knows nothing of keeps the room, its row in line.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !batch {
			ui.Box().Style(style.Width(32), style.Height(32), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				if !heartless(tr) && (a.liked[tr.ID] || hovered) {
					// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
					a.likeButton(tr, 15, p.muted)
				}
			})
		}
		// TODO(mygo 1.0): .TextColor(faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(length).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(faint), style.Width(44), style.TextAlign(style.End))
		if ordering {
			songGrip(p, hovered || d.moving() && tr.ID == d.id)
		}
	}
	rowAt := func(i int) {
		if i == 0 {
			// An album opening or closing: the head comes in with the rows.
			head := ui.Column().Key(listView{album: a.plView.album})
			a.albumHeadIn(head)
			head.Children(func() {
				a.startMark()
				header()
			})
			return
		}
		if i == rows-1 {
			defer a.endMark()
		}
		if i > len(items) {
			footer[i-len(items)-1]()
			return
		}
		slot := i - 1
		i = items[slot]
		if i < 0 {
			a.albumTitle(groups[-1-i], -1-i == 0)
			return
		}
		tr := &tracks[i]
		playing := cur != nil && cur.ID == tr.ID
		selected := batch && a.batch.selected[tr.ID]
		row := ui.ButtonBase().Key(tr.ID).Style(style.Height(54), style.Padding(0, 12, 0, 12), style.Gap(14), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(tr.Name)
		shift := float32(0)
		if moveRows {
			shift = a.trackRowShift(row, positions[slot], float32(d.part(i)*songRowH))
		}
		if own != nil {
			d.noteRow(row, i)
		}
		if !batch {
			a.songContext(row, tr, pid)
		}
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		hovered := row.Hovered() && !d.on
		switch {
		case d.moving():
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			row.Cursor(style.CursorGrabbing)
		case ordering:
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			row.Cursor(style.CursorGrab)
		}
		// Its menu open, the row keeps its hover, as on macOS.
		held := hovered || a.menuHeld(row) || a.rowActsHeld(tr)
		a.trackRowBuilt(tr, held)
		bg := style.Transparent
		switch {
		case selected:
			bg = p.accent.Alpha(0.14)
		case playing:
			bg = p.accent.Alpha(0.09)
		case held:
			bg = p.hover
			if tint, ok := a.rowTint(tr.Album.PicURL); ok {
				bg = tint.Alpha(0.16)
			}
		}
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		row.Style(style.Background(row.AnimateColor("bg", bg, motionHover)))
		if playing && !batch {
			a.rowGlow(row)
		}
		shown := a.rowIn(i)
		if shown < 1 {
			shift += 10 * (1 - shown)
		}
		row.Style(style.Translate(0, shift))
		if !tr.Playable() {
			shown *= 0.42
		}
		if own != nil {
			along := b2f(d.goesAlong(tr.ID))
			if a.motion != motionOff {
				// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
				along = ui.NewAnimated(along, motionHover)
			}
			shown *= 1 - 0.65*along
		}
		if d.on && own != nil && tr.ID == d.id {
			// Its card shows it.
			shown = 0
		}
		if shown < 1 {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			row.Style(ui.LiveOpacity(shown))
		}
		a.pressPose(row, 0.99)
		row.Children(func() { cells(row, tr, i+d.part(i), hovered) })
		row.OnClick(func() {
			switch {
			case batch:
				// TODO(mygo 1.0): ClickModifiers is gone: in the element's .OnClick, ui.Current().Modifiers() returns the keys its click was made with
				a.clickBatch(tracks, i, row.ClickModifiers())
			case tr.Playable() && a.route.page == pageSearch:
				// A song searched for joins what plays, after the one
				// playing, rather than the results replacing the queue.
				a.pl.PlayNow(*tr)
			case tr.Playable():
				a.playPicked(a.queueShown(tracks, i))
			default:
				// Grey, as it came: it may play now, a membership renewed.
				search := a.route.page == pageSearch
				queue, at := a.queueShown(tracks, i)
				a.playGrey(tracks, i, func() {
					if search {
						a.pl.PlayNow(tracks[i])
					} else {
						queue[at] = tracks[i] // as it is now
						a.playPicked(queue, at)
					}
				})
			}
		})
	}
	// Come back to, the list shows where it was left, once its rows are
	// there again (nav_keep.go).
	if r := a.keepRow; r > 0 && r < rows {
		a.trackList.ScrollTo(r, style.Start)
		a.keepRow = 0
	}
	// The header stays as the rows under it switch between the songs and
	// the grid, those coming sliding in from the side of their button.
	// A song leaving shows as it was, among the rows (list_leave.go).
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, l := range leaving {
		g := l.item.(trackGhost)
		l.draw = func() {
			bg := style.Transparent
			if g.held {
				bg = p.hover
			}
			row := ui.Row().Style(style.Height(songRowH), style.Padding(0, 12, 0, 12), style.Gap(14), style.Radius(14), style.Align(style.Center), style.Background(bg))
			row.Children(func() { cells(row, &g.track, g.at, g.held) })
		}
	}
	if k := a.trackList.Key; k != nil && len(leaving) > 0 {
		a.trackList.Key = func(n int) any { return leaveKeyOf(leaving, n, k) }
	}
	now := c.Now()
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	list := ui.List(&a.trackList, rows+len(leaving), func(n int) {
		i, gone := leaveRow(leaving, n)
		if gone != nil {
			a.leaveGhost(leaving, gone, 0)
			return
		}
		if i == 0 {
			rowAt(0)
			return
		}
		view := ui.Column().Key(listView{grid, a.plView.album})
		if y := a.leaveShift(leaving, i, 0, now); y > 0 {
			view.Style(style.Translate(0, y))
		}
		a.slideIn(view, grid)
		view.Children(func() {
			if !grid {
				rowAt(i)
				return
			}
			if i == rows-1 {
				defer a.endMark()
			}
			if i > lines {
				footer[i-lines-1]()
				return
			}
			a.albumGridLine(i-1, cols, groups, tracks)
		})
	}).Key(a.route).
		Style(style.Grow(1), style.Padding(top+pageGap, pagePad-12, listBottom+32, pagePad-12)).ScrollbarInsets(style.Pad(top, 0, listBottom, 0))
	// Only while it glides (listFloats): kept always, the offset it wrote
	// put the list a pixel off its rows where it was built again, as Now
	// Playing closed over it. A glide starts from where the list shows.
	if a.listScroll.Scrolling() {
		list.TrackScroll(&a.listScroll)
	}
	a.listBox = list.LayoutBounds()
	a.listFloats(listBottom, grid)
	a.orderGlides(top)
	a.songCard(own, top, h-listBottom, func(card ui.Element, tr *netease.Track, at int, lift float32) {
		// The row it comes to be, chosen or playing, shows as its pane goes.
		rest := float32(0)
		switch {
		case batch && a.batch.selected[tr.ID]:
			rest = 0.14
		case cur != nil && cur.ID == tr.ID:
			rest = 0.09
		}
		// TODO(mygo 1.0): .Background(p.accent.Alpha(rest * (1 - lift))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("cells").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, 12, 0, 12), style.Gap(14), style.Align(style.Center), style.Radius(14), style.Background(p.accent.Alpha(rest*(1-lift)))).Children(func() { cells(card, tr, at, false) })
	})
}

// listView keys the rows of a list apart as songs or as a grid of albums,
// and as the songs of an album opened.
type listView struct {
	grid  bool
	album string // the album opened (ui_album_open.go), or ""
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars() {
	color := a.pal.accent
	ui.Box().Style(style.Width(16), style.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}
