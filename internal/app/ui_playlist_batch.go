package app

import (
	"cmp"
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
)

// batchLikePause spaces the likes of a playlist so that NetEase does not
// take a whole batch for one burst. Tests set it to zero.
var batchLikePause = 100 * time.Millisecond

// playlistDetailsMenu is what a playlist's three dots opens: what to do with
// its songs, then, for the listener's own, how it looks, the ways to share
// it, and last what deletes it.
func (a *app) playlistDetailsMenu(pl *netease.Playlist) [][]menuAction {
	mine := a.editable(pl.ID)
	var songs []menuAction
	if (mine != nil || a.profile != nil && a.isLikedPlaylist(pl.ID) && a.orderedHere(pl.ID)) && len(pl.Tracks) > 1 {
		songs = append(songs, menuAction{label: "调整顺序", icon: iconReorder, do: func() { a.startOrder(pl) }})
	}
	songs = append(songs, menuAction{label: "批量操作", icon: iconCheck, do: func() { a.startBatch(pl) }})
	if mine != nil {
		return append([][]menuAction{songs}, a.playlistMenu(mine)...)
	}
	return [][]menuAction{songs, {a.shareAction(pl)}}
}

// shareAction is the ways to share pl.
func (a *app) shareAction(pl *netease.Playlist) menuAction {
	return menuAction{label: "分享", icon: iconLink, sub: [][]menuAction{a.linkActions("歌单", pl.Name, pl.URL())}}
}

// playlistDetailsHead is the playlist the details menu acts on.
func (a *app) playlistDetailsHead(pl *netease.Playlist) func(ink paneInk) {
	return func(ink paneInk) {
		ui.Row().Style(s.Height(58), s.Padding(0, 8, 0, 8), s.Gap(11), s.Align(s.Center)).Children(func() {
			a.cover(pl.Cover(), 96, 40, 8).Style(s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(pl.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.SingleLine(true))
				meta := "歌单"
				if pl.Creator.Nickname != "" {
					meta += " · " + pl.Creator.Nickname
				}
				if n := max(pl.TrackCount, len(pl.Tracks)); n > 0 {
					meta += fmt.Sprintf(" · %d 首", n)
				}
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(meta).Style(s.FontSize(12), s.TextColor(ink.muted), s.SingleLine(true))
			})
		})
	}
}

// downloadAll queues every song of tracks the listener may play and does
// not have yet, in their order.
func (a *app) downloadAll(tracks []netease.Track) {
	a.loadDownloads(false)
	queued, skipped, have := 0, 0, 0
	for _, tr := range tracks {
		if tr.LocalPath != "" || a.downloaded(tr.ID) {
			skipped++
			have++
			continue
		}
		if tr.ProgramID != 0 || !tr.Playable() || a.downloadPending(tr.ID) {
			skipped++
			continue
		}
		a.dl.queue.add(tr)
		queued++
	}
	switch {
	case queued == 0 && have > 0 && have == len(tracks):
		a.toast.Set("这些歌都已经下载过了")
	case queued == 0:
		a.toast.Set("没有可下载的歌曲")
	case skipped > 0:
		a.toast.Set(fmt.Sprintf("已加入 %d 首下载，跳过 %d 首", queued, skipped))
	default:
		a.toast.Set(fmt.Sprintf("已加入 %d 首下载", queued))
	}
	a.pumpDownload()
	a.saveDownloadQueue()
	a.redraw()
}

// downloadPending reports whether the song is being saved or waits in the
// download queue.
func (a *app) downloadPending(id int64) bool {
	return a.dl.queue.pending(songKey{}.key(netease.Track{ID: id}))
}

// likeAll likes every song of tracks not liked yet. The hearts fill at
// once; the requests go one by one, and one NetEase refuses goes back.
func (a *app) likeAll(tracks []netease.Track) {
	a.setLikedAll(tracks, true)
}

func (a *app) unlikeAll(tracks []netease.Track) {
	a.setLikedAll(tracks, false)
}

// setLikedAll likes or unlikes the songs of tracks that are not already in
// that state. The hearts change at once; the requests go one by one, and
// one NetEase refuses goes back.
func (a *app) setLikedAll(tracks []netease.Track, like bool) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	seen := map[int64]bool{}
	edits := map[int64]*likeEdit{}
	var ids []int64
	for _, tr := range tracks {
		if tr.ProgramID != 0 || tr.ID <= 0 || seen[tr.ID] || a.liked[tr.ID] == like {
			continue
		}
		seen[tr.ID] = true
		edits[tr.ID] = a.newLikeEdit(&tr)
		ids = append(ids, tr.ID)
	}
	if len(ids) == 0 {
		if like {
			a.toast.Set("这些歌曲都已经在我喜欢的音乐里")
		} else {
			a.toast.Set("这些歌曲都不在我喜欢的音乐里")
		}
		a.redraw()
		return
	}
	for _, id := range ids {
		a.applyLike(edits[id], like)
	}
	a.likeBatches++
	doing, done := "正在喜欢 %d 首…", "已喜欢 %d 首"
	if !like {
		doing, done = "正在取消喜欢 %d 首…", "已取消喜欢 %d 首"
	}
	a.toast.Set(fmt.Sprintf(doing, len(ids)))
	gen, ends := a.accountGen, a.loginEnds()
	go func() {
		failed, reason := 0, ""
		for i, id := range ids {
			// Another account's hearts are not to change.
			select {
			case <-ends:
				return
			default:
			}
			if err := likeSong(id, like); err != nil {
				failed++
				reason = cmp.Or(netease.Reason(err), reason)
				a.post(func() {
					if gen == a.accountGen {
						if a.likeEdits[id] == nil && a.liked[id] == like {
							a.applyLike(edits[id], !like)
						}
					}
				})
			} else {
				a.post(func() {
					if gen == a.accountGen {
						a.heartMade(id, like, time.Now())
					}
				})
			}
			if i+1 < len(ids) && batchLikePause > 0 {
				select {
				case <-ends:
					return
				case <-time.After(batchLikePause):
				}
			}
		}
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			a.likeBatches--
			if failed == 0 {
				a.toast.Set(fmt.Sprintf(done, len(ids)))
			} else if reason != "" {
				a.toast.Set(fmt.Sprintf("操作完成，%d 首失败：%s", failed, reason))
			} else {
				a.toast.Set(fmt.Sprintf("操作完成，%d 首失败", failed))
			}
		})
	}()
	a.redraw()
}

// addAllToQueue puts every playable song of tracks at the end of the play
// queue, skipping the songs already there.
func (a *app) addAllToQueue(tracks []netease.Track) {
	var add []netease.Track
	skipped := 0
	for _, tr := range tracks {
		if tr.Playable() && tr.LocalPath == "" && tr.ProgramID == 0 {
			add = append(add, tr)
		} else {
			skipped++
		}
	}
	added := a.pl.AddToQueue(add)
	switch {
	case added == 0:
		a.toast.Set("这些歌曲已经在播放队列里")
	case skipped > 0:
		a.toast.Set(fmt.Sprintf("已加入 %d 首到播放队列，跳过 %d 首", added, skipped))
	default:
		a.toast.Set(fmt.Sprintf("已加入 %d 首到播放队列", added))
	}
	a.redraw()
}

type batchSelection struct {
	on        bool
	playlist  int64
	songs     bool  // the songs a page other than a playlist lists
	at        route // that page
	downloads bool
	order     bool // to change the playlist's order (ui_order_mode.go)
	selected  map[int64]bool
	// anchor is the song last clicked without Shift: a Shift-click chooses
	// the songs from it to the one clicked, as in Explorer.
	anchor int64
}

// batchRevSig counts batch selection changes, which the bars and
// the rows follow.
func (a *app) batchRevSig() *ui.Signal[int] {
	if a.batchRev == nil {
		a.batchRev = ui.NewSignal(0)
	}
	return a.batchRev
}

func (a *app) batchMoved() { a.batchRevSig().Set(a.batchRevSig().Get() + 1) }

// startBatch enters selection in the playlist itself: no dialog, just the
// songs, a check box each, and the actions that wait until songs are chosen.
func (a *app) startBatch(pl *netease.Playlist) {
	a.batch = batchSelection{on: true, playlist: pl.ID, selected: map[int64]bool{}}
	a.batchMoved()
	a.redraw()
}

func (a *app) startDownloadBatch() {
	a.batch = batchSelection{on: true, downloads: true, selected: map[int64]bool{}}
	a.batchMoved()
	a.redraw()
}

func (a *app) cancelBatch() {
	if !a.batch.on {
		return
	}
	a.batch = batchSelection{}
	a.batchMoved()
	a.redraw()
}

func (a *app) batchActive(plID int64) bool {
	return a.batch.on && !a.batch.downloads && a.route.Get().page == pagePlaylist && a.route.Get().id == plID && a.batch.playlist == plID
}

func (a *app) downloadBatchActive() bool {
	return a.batch.on && a.batch.downloads && a.route.Get().page == pageDownloads
}

func (a *app) rowsBatchActive() bool {
	if !a.batch.on {
		return false
	}
	if a.batch.songs {
		return a.route.Get() == a.batch.at
	}
	if a.batch.downloads {
		return a.route.Get().page == pageDownloads
	}
	return a.batchActive(a.route.Get().id)
}

// startSongsBatch chooses among the songs the page lists, as a playlist's
// batch does: an album's, an artist's, the daily songs, those found, those
// played lately.
func (a *app) startSongsBatch() {
	a.batch = batchSelection{on: true, songs: true, at: a.route.Get(), selected: map[int64]bool{}}
	a.batchMoved()
	a.redraw()
}

// songsBatchActive reports whether the page's songs are being chosen.
func (a *app) songsBatchActive() bool {
	return a.batch.on && a.batch.songs && a.route.Get() == a.batch.at
}

// batchEntry is the button that starts choosing among the page's songs.
func (a *app) batchEntry() {
	if a.songsBatchActive() {
		return
	}
	p := a.pal
	// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
	pillButton(iconCheck, "批量操作", p.hover.Over(p.bg), p.text).OnClick(func() {
		a.startSongsBatch()
	})
}

// chosenOf returns those of tracks chosen.
func (a *app) chosenOf(tracks []netease.Track) []netease.Track {
	var out []netease.Track
	for _, tr := range tracks {
		if a.batch.selected[tr.ID] {
			out = append(out, tr)
		}
	}
	return out
}

func (a *app) toggleBatch(id int64) {
	if !a.batch.on {
		return
	}
	if a.batch.selected[id] {
		delete(a.batch.selected, id)
	} else {
		a.batch.selected[id] = true
	}
	a.batch.anchor = id
	a.batchMoved()
	a.redraw()
}

// clickBatch is a click on the at-th of tracks while they are chosen: with
// Shift, every song from the anchor to it takes the anchor's state, chosen
// or not; otherwise the song alone turns, and becomes the anchor.
func (a *app) clickBatch(tracks []netease.Track, at int, mods ui.Modifiers) {
	if !a.batch.on || at < 0 || at >= len(tracks) {
		return
	}
	from := -1
	if mods&ui.Shift != 0 && a.batch.anchor != 0 {
		for i := range tracks {
			if tracks[i].ID == a.batch.anchor {
				from = i
				break
			}
		}
	}
	if from < 0 {
		a.toggleBatch(tracks[at].ID)
		return
	}
	lo, hi := min(from, at), max(from, at)
	choose := a.batch.selected[a.batch.anchor]
	for i := lo; i <= hi; i++ {
		if choose {
			a.batch.selected[tracks[i].ID] = true
		} else {
			delete(a.batch.selected, tracks[i].ID)
		}
	}
	a.batchMoved()
	a.redraw()
}

func (a *app) batchCount(pl *netease.Playlist) int {
	n := 0
	for _, tr := range pl.Tracks {
		if a.batch.selected[tr.ID] {
			n++
		}
	}
	return n
}

func (a *app) batchAll(pl *netease.Playlist) bool {
	return len(pl.Tracks) > 0 && a.batchCount(pl) == len(pl.Tracks)
}

func (a *app) downloadBatchCount() int {
	n := 0
	for _, it := range a.dl.items {
		if a.batch.selected[it.Track.ID] {
			n++
		}
	}
	return n
}

func (a *app) downloadBatchAll() bool {
	return len(a.dl.items) > 0 && a.downloadBatchCount() == len(a.dl.items)
}

func (a *app) downloadBatchSelectAll() {
	if a.downloadBatchAll() {
		a.batch.selected = map[int64]bool{}
	} else {
		a.batch.selected = make(map[int64]bool, len(a.dl.items))
		for _, it := range a.dl.items {
			a.batch.selected[it.Track.ID] = true
		}
	}
	a.batchMoved()
	a.redraw()
}

func (a *app) downloadBatchItems() []download.Item {
	var out []download.Item
	for _, it := range a.dl.items {
		if a.batch.selected[it.Track.ID] {
			out = append(out, it)
		}
	}
	return out
}

// batchCheck is the mark of a song chosen in the playlist.
func (a *app) batchCheck(selected bool) {
	pal := a.pal
	// Round, as every check of the app is.
	// TODO(mygo 1.0): .Border(pal.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Style(s.Width(18), s.Height(18), s.Radius(999), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1.5), s.BorderColor(pal.faint))
	if selected {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Style(s.Background(pal.accent)).Style(s.BorderWidth(1.5), s.BorderColor(pal.accent)).Children(func() {
			// TODO(mygo 1.0): .TextColor(pal.onAccent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconCheck).Style(s.Width(12), s.Height(12), s.TextColor(pal.onAccent))
		})
	}
}

// batchBar is the row over the player bar while a playlist is being chosen:
// how many are chosen, Select All, the three actions, and Cancel.
func (a *app) batchBar(foreground func() float32) {
	if !a.batch.on {
		return
	}
	if a.batch.downloads {
		if a.route.Get().page == pageDownloads {
			a.downloadBatchBar(foreground)
		}
		return
	}
	if a.songsBatchActive() {
		a.songsBar(a.shownTracks, false, foreground)
		return
	}
	if a.route.Get().page != pagePlaylist {
		return
	}
	pl := a.playlists[a.route.Get().id]
	if pl == nil {
		return
	}
	if a.batch.order {
		a.orderBar(pl, foreground)
		return
	}
	a.songsBar(pl.Tracks, pl.SpecialType == 5, foreground)
}

// songsBar is the row over the player bar while songs of tracks are being
// chosen: how many are chosen, Select All, what to do with them, and
// Cancel. Those of the liked songs are unliked, the others liked.
func (a *app) songsBar(tracks []netease.Track, liked bool, foreground func() float32) {
	pal := a.pal
	chosenN := len(a.chosenOf(tracks))
	all := len(tracks) > 0 && chosenN == len(tracks)
	// TODO(mygo 1.0): floatBar no longer takes a context: give the key to the element it makes with .Key
	bar := a.floatBar().Style(s.Opacity(foreground))
	bar.Children(func() {
		// TODO(mygo 1.0): .TextColor(pal.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconCheck).Style(s.Width(15), s.Height(15), s.TextColor(pal.accent))
		// TODO(mygo 1.0): .TextColor(pal.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("已选 %d 首", chosenN).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text))
		label := "全选"
		if all {
			label = "取消全选"
		}
		// TODO(mygo 1.0): this handler changes a.batch.selected, a.batch.selected[tr.ID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(nil, label, pal.hover.Over(pal.bg), pal.text).OnClick(func() {
			if all {
				a.batch.selected = map[int64]bool{}
			} else {
				a.batch.selected = make(map[int64]bool, len(tracks))
				for _, tr := range tracks {
					a.batch.selected[tr.ID] = true
				}
			}
			a.batchMoved()
		})
		ui.Spacer()
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		download := pillButton(iconDownload, "下载", pal.accent, pal.onAccent)
		// 喜欢, as the heart says everywhere else: 收藏 is for playlists
		// and albums.
		likeLabel, likeIcon := "喜欢", iconHeart
		if liked {
			likeLabel, likeIcon = "取消喜欢", iconHeartFill
		}
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		like := pillButton(likeIcon, likeLabel, pal.hover.Over(pal.bg), pal.text)
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		next := pillButton(iconNext, "下一首播放", pal.hover.Over(pal.bg), pal.text)
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		queue := pillButton(iconQueue, "加入队列", pal.hover.Over(pal.bg), pal.text)
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		toList := pillButton(iconPlus, "加入歌单", pal.hover.Over(pal.bg), pal.text)
		buttons := []ui.Element{download, like, next, queue, toList}
		// The drive's songs can leave it (#75), after a dialog that asks.
		var cloudDel ui.Element
		onCloud := a.route.Get().page == pageCloud
		if onCloud {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			cloudDel = pillButton(iconTrash, "删除", pal.hover.Over(pal.bg), dangerColor)
			buttons = append(buttons, cloudDel)
		}
		if chosenN == 0 {
			for _, b := range buttons {
				b.Disabled(true).Style(ui.LiveOpacity(0.5))
			}
		}
		take := func() []netease.Track {
			chosen := a.chosenOf(tracks)
			a.batch = batchSelection{}
			// The bar and the rows' checks follow the batch
			// revision: cleared here, they stood until the next
			// rebuild, as if the action had not finished.
			a.batchMoved()
			return chosen
		}
		download.OnClick(func() {
			// The choice stays until the dialog says which of the songs
			// are downloaded already and the listener confirms (#86).
			a.confirmBatchDownload(a.chosenOf(tracks))
		})
		like.OnClick(func() {
			if liked {
				a.unlikeAll(take())
			} else {
				a.likeAll(take())
			}
		})
		next.OnClick(func() { a.playNext(take()) })
		queue.OnClick(func() { a.addAllToQueue(take()) })
		toList.OnClick(func() {
			// The choice stays until a playlist is picked: the menu may
			// be closed without one.
			a.addAllMenu(toList, false, a.chosenOf(tracks))
		})
		if onCloud {
			cloudDel.OnClick(func() {
				// The choice stays until the songs are deleted.
				a.confirmCloudDelete(a.chosenOf(tracks))
			})
		}
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(nil, "取消", pal.hover.Over(pal.bg), pal.text).OnClick(func() {
			a.cancelBatch()
		})
	})
}

// floatBar is a bar floating over the player bar, as wide as it and of its
// glass, its corners as round: the batch actions' while songs are chosen.
func (a *app) floatBar() ui.Element {
	const h = 52
	bar := ui.Row().Style(s.Position(s.Absolute), s.Left(glassBarSide), s.Right(glassBarSide), s.Bottom(playerBarHeight+10), s.Height(h), s.Gap(8), s.Align(s.Center))
	if !a.settings.playerGlass() {
		a.pane(bar, h/2, false)
		return bar.Style(s.PaddingX(14))
	}
	// The player bar's own glass, shadow and insets: its edges, its first
	// and its last control line up with the bar's under it.
	p := a.pal
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	return bar.Style(s.Padding(0, 20, 0, glassBarInset+6)).Style(s.Radius(h / 2)).Style(s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 24, Spread: -6, Color: s.RGBA(0, 0, 0, 0.3)})).
		MaterialFunc(a.barMaterialFunc(p.dark))
}

// downloadBatchBar is the row over the player bar while downloaded songs
// are chosen for deletion.
func (a *app) downloadBatchBar(foreground func() float32) {
	pal := a.pal
	count := a.downloadBatchCount()
	// TODO(mygo 1.0): floatBar no longer takes a context: give the key to the element it makes with .Key
	bar := a.floatBar().Style(s.Opacity(foreground))
	bar.Children(func() {
		// TODO(mygo 1.0): .TextColor(pal.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconCheck).Style(s.Width(15), s.Height(15), s.TextColor(pal.accent))
		// TODO(mygo 1.0): .TextColor(pal.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("已选 %d 首", count).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text))
		label := "全选"
		if a.downloadBatchAll() {
			label = "取消全选"
		}
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(nil, label, pal.hover.Over(pal.bg), pal.text).OnClick(func() {
			a.downloadBatchSelectAll()
		})
		ui.Spacer()
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		remove := pillButton(iconTrash, "删除选中", pal.accent, pal.onAccent)
		if count == 0 {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			remove.Disabled(true).Style(ui.LiveOpacity(0.5))
		}
		remove.OnClick(func() {
			a.confirmDeleteSelectedDownloads()
		})
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(nil, "取消", pal.hover.Over(pal.bg), pal.text).OnClick(func() {
			a.cancelBatch()
		})
	})
}
