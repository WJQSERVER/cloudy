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

// homeRevision counts what loadHome brings in, and the home section
// choices: the home, daily and charts pages follow it, as they were
// made again each frame before 1.0 — their data arrives after they
// are made, and a redraw alone repainted the skeleton forever.
var homeRevision = ui.NewSignal(0)

func (a *app) homePage() {
	ui.DynamicOn(homeRevision.Get, func(int) { a.homePageNow() })
}

func (a *app) homePageNow() {
	c := ui.Current()
	loading := len(a.featured) == 0 && len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(a.homeErr, a.loadHome)
		return
	}
	now := c.Now()
	top, bottom := a.insets()
	ui.ScrollView().Key("home").TrackScroll(a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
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
				ui.Box().Key("home-charts").Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(20)).Children(func() {
					for i := range official {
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
	ui.DynamicOn(homeRevision.Get, func(int) { a.chartsPageNow() })
}

func (a *app) chartsPageNow() {
	loading := len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets()
	ui.ScrollView().Key("charts").TrackScroll(a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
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
		ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(20)).Children(func() {
			for i := range official {
				a.chartCard(&official[i])
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.charts) > 4 {
			a.section("全部榜单")
			rest := a.charts[4:]
			ui.Box().Style(style.Columns(style.Repeat(a.columns(150), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range rest {
					a.playlistCard(&rest[i])
				}
			})
		}
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(pl *netease.Playlist) {
	a.coverCard(pl.Name, pl.Cover(), pl.PlayCount, pl.UpdateFreq,
		func() { a.loadPlaylist(pl.ID, true) }, func() { a.open(route{page: pagePlaylist, id: pl.ID}) })
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; a press of the card opens what it shows,
// if onOpen is given. It reports whether the rest was clicked: in 1.0 a
// click is a handler, so it is false; pass onOpen.
func (a *app) coverCard(name, cover string, playCount float64, sub string, play func(), onOpen ...func()) bool {
	a.coverCardOf(name, cover, playCount, sub, play, onOpen...)
	return false
}

// coverCardOf is coverCard, with the card itself, for a menu of its own.
func (a *app) coverCardOf(name, cover string, playCount float64, sub string, play func(), onOpen ...func()) (ui.Element, bool) {
	p := a.pal
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch), style.Justify(style.Start)).FocusRing(false).Label(name)
	a.cardIn(card, 0)
	hover, press := ui.NewSignal(false), ui.NewSignal(false)
	card.OnHover(hover.Set)
	card.OnPress(press.Set)
	var art ui.Element
	card.Children(func() {
		art = ui.Box().Style(style.AspectRatio(1), style.Radius(14),
			ui.Animate(&ui.Transition{Pose: true, Shadow: true, Animation: motionHover}),
			style.Dynamic(func() style.Attr {
				y, scale := float32(0), float32(1)
				shadow := style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}
				if hover.Get() {
					y, scale = -5, 1.015
					shadow = style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}
				}
				if press.Get() && a.motion == motionFull {
					y, scale = -1, 0.97
				}
				return style.Of(style.Shadow(shadow), style.Pose(style.Transform{Y: y, Scale: scale}))
			}))
		a.landBack(art, cover)
		art.Children(func() {
			a.coverFill(cover, 400, 14)
			if playCount > 0 {
				ui.Row().Style(style.Position(style.Absolute), style.Top(8), style.Right(8), style.Padding(2, 7), style.Radius(999), style.Gap(3), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35)), style.TextColor(style.RGB(255, 255, 255))).Children(func() {
					ui.Icon(iconHeadset).Style(style.Width(10), style.Height(10))
					ui.Text(plays(playCount)).Style(style.FontSize(10.5), style.FontWeight(600))
				})
			}
			ui.Show(hover.Get, func() { a.coverPlayButton(true, play) })
		})
		ui.Text(name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		if sub != "" {
			ui.Text(sub).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
		}
	})
	card.OnClick(func() {
		a.flyFrom(cover, art.Bounds(), 14)
		for _, fn := range onOpen {
			fn()
		}
	})
	return card, false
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
	// Its own picture's arrival only (artwork.go): a fallback copy
	// arriving counts too, it is what shows meanwhile. The group is
	// the box's child, as coverBox: the picture is absolute, placed
	// from its parent's edges, so made beside the box it filled the
	// row instead (TestTrackRowCoverStaysInItsBox).
	coverKey, fbKey := netease.Sized(url, px), ""
	if fallbackPx > 0 {
		fbKey = netease.Sized(url, fallbackPx)
	}
	box.Children(func() {
		ui.DynamicOn(func() i2key2 {
			n := 0
			if coverKey != "" {
				n += a.art.keyAt(coverKey).Get()
			}
			if fbKey != "" {
				n += a.art.keyAt(fbKey).Get()
			}
			return i2key2{n, 0}
		}, func(i2key2) {
			bmp := a.coverBitmap(key, url, px, fallbackPx)
			if !artIn(bmp) {
				box.Style(style.Background(a.pal.hover))
			} else {
				box.Style(style.Background(style.Transparent))
			}
			// In a box made by the run, inside the group:
			// Children-ing into box would keep every run's picture
			// in it. The picture fills the box, and the box fills
			// this one.
			inner := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.ZIndex(-1)).PassThrough(true)
			inner.Children(func() { artImageFade(bmp, radius, a.artFadeFirst(key, bmp) && a.motionLevel() != motionOff) })
		})
	})
}

// coverPlayButton plays a playlist or a podcast from its card, without
// opening it.
func (a *app) coverPlayButton(shown bool, play func()) {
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

	b.Style(style.Background(a.pal.accent), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}))
	pose := style.Transform{Scale: 0.8, Y: 6 * scale}
	if shown {
		pose = style.Transform{Scale: 1}
		b.Style(style.Hover(style.Pose(style.Transform{Scale: 1.08})))
	}
	if revealOnFocus {
		b.Style(style.FocusVisible(style.Pose(style.Transform{Scale: 1})))
	}
	b.Style(style.Pose(pose))
	b.Children(func() {
		ui.Icon(iconPlay).Style(style.Width(15*scale), style.Height(15*scale), style.Margin(0, 0, 0, 2*scale))
	})
	return b
}

// chartCard shows a chart with its top three songs beside its cover.
func (a *app) chartCard(pl *netease.Playlist) {
	p := a.pal
	card := ui.ButtonBase().Style(style.Gap(14), style.Padding(12), style.Radius(14), style.Align(style.Center),
		style.Background(p.hover), style.Hover(style.Background(p.press)),
		ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).FocusRing(false).Label(pl.Name)
	a.cardIn(card, 0.98)
	var art ui.Element
	card.Children(func() {
		art = ui.Box().Style(style.Width(84), style.Height(84), style.Radius(8), style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 10, Spread: -2, Color: p.cardShade}))
		a.landBack(art, pl.Cover())
		art.Children(func() { a.coverFill(pl.Cover(), 200, 8) })
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(5)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Baseline)).Children(func() {
				ui.Text(pl.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))
				ui.Text(pl.UpdateFreq).Style(style.FontSize(11), style.TextColor(p.faint), style.SingleLine(true))
			})
			for i, line := range pl.Preview {
				ui.Row().Style(style.Gap(7)).Children(func() {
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
		a.flyFrom(pl.Cover(), art.Bounds(), 8)
		a.open(route{page: pagePlaylist, id: pl.ID})
	})
}

func (a *app) playlistPage() {
	id := a.route.Get().id
	// Made again as its data changes, as it was each frame before 1.0.
	ui.DynamicOn(a.playlistRev().Get, func(int) { a.playlistPageNow(id) })
}

func (a *app) playlistPageNow(id int64) {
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
	a.toolRows(&pl.Tracks, true, func() { a.playlistHeader(pl) })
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
				ui.Text(hint).Style(style.FontSize(12.5), style.TextColor(p.muted), style.Margin(10, 0, 0, 0))
			} else {
				// Beside the drawer, or in a narrow window, the buttons
				// that do without their words do.
				tight := playlistTight(a.pageWidth())
				buttons, fit := a.headRow(a.pageWidth(), tight)
				a.loadedIn(buttons, 2)
				buttons.Children(func() {
					// Left midway, it goes on from there (#145).
					if i, at, ok := a.resumeAt(pl); ok {
						b := pillButton(iconPlay, "继续播放", p.accent, p.onAccent).
							Tooltip("从「" + pl.Tracks[i].Name + "」继续")
						b.OnClick(func() {
							a.resumeList(pl, i, at)
						})
					} else {
						pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
							a.playList(pl.Tracks, false)
						})
					}
					a.wordPill(iconShuffle, "随机播放", !tight).OnClick(func() {
						a.playList(pl.Tracks, true)
					})
					if a.savable(pl) {
						a.savePill(a.isSaved(pl), pl.SubscribedCount, fit).OnClick(func() {
							a.toggleSaved(*pl)
						})
					}
					switch {
					case pl.SpecialType != 5:
					case a.pl.Radio() == heartRadio:
						a.wordPill(iconX, "退出心动模式", !tight).OnClick(func() {
							a.exitRadio()
						})
					default:
						label := "心动模式"
						if a.radioStarting == heartRadio {
							label = "正在开启…"
						}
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
	if a.route.Get().page == pagePlaylist {
		pid = a.route.Get().id
	}
	// An album's page has no column of the album its songs are on.
	wide := a.pageWidth() > 820 && a.route.Get().page != pageAlbum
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
	likedRows := !grid && a.route.Get().page == pagePlaylist && a.isLikedPlaylist(a.route.Get().id)
	// Songs of their own playlist are dragged to where they should be.
	own := a.orderable(tracks)
	if grid || len(groups) > 0 {
		own = nil
	}
	d := &a.songDrag
	sz := c.Size().Get()
	_, h := sz.Width, sz.Height
	a.followSongDrag(own, h-listBottom)
	moveRows := likedRows || own != nil
	var keys []any
	if moveRows {
		keys = a.trackRowKeys(tracks, items, groups, rows)
	} else {
		a.trackLayout = trackRowLayout{}
	}
	// The columns of a song's row, the at-th, which its card shows too as it
	// is dragged.
	ordering := own != nil && a.ordering(own.ID)
	// What can be done with a song, in its row as it is looked at (#245).
	actsFit := !batch && !ordering && rowActsFit(a.pageWidth())
	cells := func(row ui.Element, tr *netease.Track, at int, hover *ui.Signal[bool]) {
		playing := cur != nil && cur.ID == tr.ID
		selected := batch && a.batch.selected[tr.ID]
		length, faint := clock(tr.Length()), p.faint
		if d.moving() && tr.ID == d.id && len(d.ids) > 1 {
			// How many its card stands for.
			length, faint = fmt.Sprintf("%d 首", len(d.ids)), p.accent
		}
		ui.Box().Style(style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			lead := func() {
				if batch {
					a.batchCheck(selected)
					return
				}
				if playing {
					a.nowPlayingBars()
					return
				}
				a.indexOrPlay(row, at+1, false, p.text, p.faint)
			}
			if ordering && !selected {
				ui.Show(func() bool { return !hover.Get() }, func() {
					ui.Textf("%d", at+1).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(p.faint))
				}, lead)
				return
			}
			lead()
		})
		if covers {
			a.trackCover(tr, 96, 38, 8).Style(style.Dynamic(func() style.Attr {
				if hover.Get() {
					return style.Scale(1.08)
				}
				return style.Scale(1)
			}), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}))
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
					ui.Text("VIP").Style(style.FontSize(9), style.FontWeight(800), style.TextColor(p.accent), style.Padding(0, 4), style.Radius(3), style.BorderWidth(1), style.BorderColor(p.accent.Alpha(0.6)))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if batch {
					ui.Text(tr.ArtistNames()).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				} else {
					a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(12.5), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if tr.Reason != "" {
					ui.Text(tr.Reason).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.accent), style.Padding(1, 6), style.Radius(999), style.Background(p.accent.Alpha(0.1)), style.SingleLine(true))
				}
			})
		})
		if actsFit {
			a.rowActs(row, tr, pid, hover)
		}
		if wide {
			// As quiet as the artists under the title, a column of the
			// list rather than a word floating in it; brighter as the row
			// is looked at.
			album := ui.RichText(func() {}).Key("album-column").Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.FontSize(12.5), style.SingleLine(true),
				style.TextColor(func() style.Color {
					if hover.Get() {
						return p.text.Alpha(0.85)
					}
					return p.muted.Alpha(0.85)
				}))
			if a.motion != motionOff {
				// Coming and going as the drawer takes its room.
				album.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionFade}))
			}
			album.Children(func() {
				if batch || tr.Album.ID == 0 {
					ui.Text(tr.Album.Name)
				} else {
					a.link(tr.Album.Name, p.muted.Alpha(0.85), p.text, route{page: pageAlbum, id: tr.Album.ID})
				}
			})
		}
		// A liked song's heart shows; the others' as the pointer is on them.
		// A downloaded song, NetEase's still, has one too (1.3.10); a
		// file NetEase knows nothing of keeps the room, its row in line.
		if !batch {
			ui.Box().Style(style.Width(32), style.Height(32), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				if !heartless(tr) {
					ui.Show(func() bool { return a.liked[tr.ID] || hover.Get() }, func() {
						a.likeButton(tr, 15, p.muted)
					})
				}
			})
		}
		ui.Text(length).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(faint), style.Width(44), style.TextAlign(style.End))
		if ordering {
			songGrip(p, d.moving() && tr.ID == d.id)
		}
	}
	rowAt := func(i int) {
		if i == 0 {
			// An album opening or closing: the head comes in with the rows.
			head := ui.Column().Key(listView{album: a.plView.album.Get()})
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
			// A row that moves to a new slot glides there itself in 1.0 (the
			// list's MoveAnimation); this is the room a dragged song takes.
			shift = float32(d.part(i)) * songRowH
		}
		if own != nil {
			d.noteRow(row, i)
		}
		if !batch {
			a.songContext(row, tr, pid)
		}
		hover := ui.NewSignal(false)
		row.OnHover(func(in bool) { hover.Set(in && !a.songDrag.on) })
		switch {
		case d.moving():
			row.Style(style.Cursor(style.CursorGrabbing))
		case ordering:
			row.Style(style.Cursor(style.CursorGrab))
		}
		// Its menu open, the row keeps its hover, as on macOS.
		held := a.menuHeld(row) || a.rowActsHeld(tr)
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
		row.Style(style.Background(bg), style.Hover(style.Background(p.hover)), ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
		if playing && !batch {
			a.rowGlow(row)
		}
		// The entrance is followed as it moves (rows are made
		// once): the rise and the fade read rowIn as a binding.
		baseShift := shift
		dim := float32(1)
		if !tr.Playable() {
			dim = 0.42
		}
		row.Style(style.Y(func() float32 {
			s := baseShift
			if shown := a.rowIn(i); shown < 1 {
				s += 10 * (1 - shown)
			}
			return s
		}))
		row.Style(ui.LiveOpacity(func() float32 {
			shown := a.rowIn(i) * dim
			if own != nil {
				if d.goesAlong(tr.ID) {
					shown *= 0.35
				}
			}
			if d.on && own != nil && tr.ID == d.id {
				// Its card shows it.
				shown = 0
			}
			return shown
		}))
		a.pressPose(row, 0.99)
		row.Children(func() { cells(row, tr, i+d.part(i), hover) })
		row.OnClick(func() {
			switch {
			case batch:
				a.clickBatch(tracks, i, ui.Current().Modifiers())
			case tr.Playable() && a.route.Get().page == pageSearch:
				// A song searched for joins what plays, after the one
				// playing, rather than the results replacing the queue.
				a.pl.PlayNow(*tr)
			case tr.Playable():
				a.playPicked(a.queueShown(tracks, i))
			default:
				// Grey, as it came: it may play now, a membership renewed.
				search := a.route.Get().page == pageSearch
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
	// The header stays as the rows under it switch between the songs and
	// the grid, those coming sliding in from the side of their button.
	// A song leaving shows as it was, among the rows (list_leave.go).
	for _, l := range leaving {
		g := l.item.(trackGhost)
		l.draw = func() {
			bg := style.Transparent
			if g.held {
				bg = p.hover
			}
			row := ui.Row().Style(style.Height(songRowH), style.Padding(0, 12, 0, 12), style.Gap(14), style.Radius(14), style.Align(style.Center), style.Background(bg))
			row.Children(func() { cells(row, &g.track, g.at, ui.NewSignal(g.held)) })
		}
	}
	now := c.Now()
	keyOf := func(n int) any { return n }
	if keys != nil {
		keyOf = func(n int) any { return keys[n] }
	}
	if len(leaving) > 0 {
		itemKey := keyOf
		keyOf = func(n int) any { return leaveKeyOf(leaving, n, itemKey) }
	}
	count := rows + len(leaving)
	nums := make([]int, count)
	for n := range nums {
		nums[n] = n
	}
	a.trackList = ui.List(nums, keyOf, func(n int, _ ui.ListRow) {
		i, gone := leaveRow(leaving, n)
		if gone != nil {
			a.leaveGhost(leaving, gone, 0)
			return
		}
		if i == 0 {
			rowAt(0)
			return
		}
		view := ui.Column().Key(listView{grid, a.plView.album.Get()})
		view.Style(style.Y(func() float32 { return a.leaveShift(leaving, i, 0, now) }))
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
	}).Style(style.Grow(1), style.Padding(top+pageGap, pagePad-12, listBottom+32, pagePad-12))
	if a.listMade != nil {
		a.listMade.Set(a.listMade.Get() + 1)
	}
	a.trackList.ScrollbarInsets(style.Pad(top, 0, listBottom, 0))
	if own != nil {
		a.trackList.Reorder(func([]int, int) { a.dropSongs(own) })
	}
	// The list's scroll state is kept bound: what reads it follows the
	// user's scrolling, and a glide starts from where the list shows.
	a.trackList.TrackScroll(a.listScroll)
	// Come back to, the list shows where it was left, once its rows are
	// there again (nav_keep.go), after the state it tracks is bound, which
	// starts at the top. Applied on frames, not only here: this page is
	// made again as its load answers, and a list made again before the
	// first layouts would take the restore with it.
	if r := a.keepRow; r > 0 && r < rows {
		a.trackList.ScrollTo(r, style.Start)
		list := a.trackList
		ui.OnFrame(func(ui.Frame) bool {
			if !list.Valid() {
				return true
			}
			list.ScrollTo(r, style.Start)
			a.keepRow = 0
			return false
		})
	}
	size := a.trackList.Size()
	ui.Effect(func() {
		sz := size.Get()
		if sz.Width > 0 && sz.Height > 0 {
			a.listBox = ui.Rect{W: sz.Width, H: sz.Height}
		}
	})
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
		ui.Row().Key("cells").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, 12, 0, 12), style.Gap(14), style.Align(style.Center), style.Radius(14), style.Background(p.accent.Alpha(rest*(1-lift)))).Children(func() { cells(card, tr, at, ui.NewSignal(false)) })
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
