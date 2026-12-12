package app

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// queueLook is how the rows of the queue are colored: white over Now
// Playing, the pane's ink in the bar's popover.
type queueLook struct {
	text, head, artist, time s.Color
	on, hover, pill          s.Color
	dark                     bool // its menus go over dark
}

// queueRows lists the songs to play, in the order they will, the one
// playing lit: a click plays one, a drag moves it, and the ✕ takes it out.
// list scrolls them; at is the row it last brought into view, -1 while
// they were not shown, for them to open at the song playing.
func (a *app) queueRows(list *ui.ListElement[int, any], at *int, look queueLook, rowH, coverSize float32) {
	c := ui.Current()
	pl := a.pl
	a.queueRowsBuilt = true
	a.takeOutOfQueue(c.Now(), rowH, look, coverSize)
	order, cur := pl.PlayOrder()
	queue := pl.Queue()
	// Keyed by the song: removing one shifts the indices of those after it.
	// Taken out, a song's row leaves where it was as those after it close
	// up (list_leave.go): the rows of the list are the songs and those.
	leaving := a.leavingRows("queue")
	key := func(row int) any { return queue[order[row]].ID }
	if len(leaving) > 0 {
		key = func(row int) any { return leaveKeyOf(leaving, row, func(r int) any { return queue[order[r]].ID }) }
	}
	now := c.Now()
	// Taken out now, found by the song: the rows after it shift.
	remove := func(r int) {
		if r < 0 || r >= len(order) {
			return
		}
		gone := queue[order[r]]
		at := slices.IndexFunc(order, func(i int) bool {
			q := pl.Queue()
			return q[i].ID == gone.ID && q[i].ProgramID == gone.ProgramID
		})
		if at < 0 || !pl.RemoveAt(at) {
			return
		}
		// Its row leaves where it was, the rows after it closing up.
		a.rowsLeave("queue", now, rowGone{index: at, h: rowH, key: gone.ID, draw: func() {
			a.queueGhost(&gone, look, rowH, coverSize)
		}})
		a.queueRev.Set(a.queueRev.Get() + 1)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(order) > 0 {
		ui.Row().Key("queue-head").Style(s.Height(36), s.Padding(0, 10, 0, 10), s.Gap(6), s.Align(s.Center)).Children(func() {
			left := len(order) - max(cur, 0) - 1
			// TODO(mygo 1.0): .TextColor(look.head) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("共 %d 首 · 接下来 %d 首", len(order), left).Style(s.FontSize(12), s.TextColor(look.head), s.Grow(1), s.MinWidth(0), s.SingleLine(true)).
				Tooltip("拖动歌曲可调整顺序")
			// A playlist of theirs onto the end of the queue. The playlists
			// open in a drawer under the head, not a menu: over the queue's
			// pane a menu's press closed the pane, and the menu with it,
			// before it chose.
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			add := iconButton(iconPlus, 14, look.text, "添加歌单到播放列表").Style(s.Width(28), s.Height(28))
			// Lit while its drawer stands, in a binding: built with
			// the value, the highlight lagged the drawer it opens.
			add.Style(s.Background(func() s.Color {
				if a.queueAdding.Get() {
					return look.hover
				}
				return s.Transparent
			}))
			// TODO(mygo 1.0): this handler changes a.more.queue.open.Get(), a.toast, a.queueAdding, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			add.OnClick(func() {
				if a.profile == nil {
					a.more.queue.open.Set(false)
					a.toast.Set("登录后才能添加歌单")
					a.openLogin()
				} else {
					a.queueAdding.Set(!a.queueAdding.Get())
				}
			})
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(nil, "清空待播", look.pill, look.text).Tooltip("清空整个播放列表，正在播放的歌曲也会停止").OnClick(func() {
				a.queueAdding.Set(false)
				pl.Clear()
				a.toast.Set("已清空播放列表")
			})
		})
		a.queueAddDrawer(look)
	}
	rows := make([]int, len(order)+len(leaving))
	for i := range rows {
		rows[i] = i
	}
	built := ui.List(rows, key, func(n int, _ ui.ListRow) {
		r, gone := leaveRow(leaving, n)
		if gone != nil {
			a.leaveGhost(leaving, gone, 2)
			return
		}
		i := order[r]
		tr := &queue[i]
		playing := r == cur
		row := ui.ButtonBase().Key(tr.ID).Style(s.Height(rowH), s.Padding(0, 10, 0, 10), s.Gap(14), s.Radius(14), s.Align(s.Center)).FocusRing(false).Label(tr.Name).Group()
		a.contextMenu(row, look.dark, func() [][]menuAction {
			acts := a.songActions(tr, 0)
			if !playing {
				acts = append([][]menuAction{{{label: "从待播清单移除", icon: iconX, do: func() { remove(r) }}}}, acts...)
			}
			return acts
		}, a.songHead(tr))
		bg := look.hover.Alpha(0)
		if playing {
			bg = look.on
		}
		row.Style(
			s.Background(bg),
			s.When(!playing, s.Hover(s.Background(look.hover))),
			ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}),
		)
		// In a room, what cannot be shared is skipped there (#185).
		apart := a.inTogether() && !shareable(tr)
		if !tr.Playable() || apart {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			row.Style(ui.LiveOpacity(0.4))
		}
		row.Children(func() {
			a.cover(tr.Album.PicURL, 96, coverSize, 8)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				name := ui.Text(tr.Name).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true))
				if playing && !look.dark {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					name.Style(s.TextColor(a.pal.accent))
				}
				a.artistLinks(tr, look.artist, look.text).Style(s.FontSize(12.5), s.SingleLine(true))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if apart {
				// TODO(mygo 1.0): .Background(look.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(look.time) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("不能共享").Key("apart").Style(s.FontSize(10.5), s.Padding(2, 8), s.Radius(999), s.Background(look.hover), s.TextColor(look.time), s.NoShrink(true))
			}
			// TODO(mygo 1.0): .TextColor(look.time) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(clock(tr.Length())).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(look.time))
			// 播放中的歌曲不可移除，但仍保留操作区，让各行时长对齐。
			ui.Box().Key("remove-reveal").Style(
				s.Width(26), s.Height(26), s.NoShrink(true),
				s.Opacity(0), s.GroupHover(s.Opacity(1)),
				ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}}),
			).Children(func() {
				if !playing {
					iconButton(iconX, 12, look.artist, "从待播清单移除").Style(s.Width(26), s.Height(26)).OnClick(func() {
						remove(r)
					})
				}
			})
		})
		row.OnClick(func() {
			if !playing {
				if tr.Playable() {
					pl.Jump(i)
				} else {
					// It may play now, a membership renewed: the player takes
					// the answer by ID.
					a.playGrey([]netease.Track{*tr}, 0, func() { pl.Jump(i) })
				}
			}
		})
	})
	// Opened, it shows the track playing at its top; after, it follows it
	// as little as keeps it in view.
	if cur >= 0 && cur != *at {
		if *at < 0 {
			built.ScrollTo(cur, s.Start)
		} else {
			built.ScrollTo(cur, 0)
		}
		*at = cur
	}
	// Dragged, the rows move in the play order; the song playing plays on.
	built.Reorder(func(rows []int, to int) {
		if len(leaving) == 0 {
			pl.Reorder(rows, to)
			return
		}
		var songs []int
		for _, row := range rows {
			if r, l := leaveRow(leaving, row); l == nil {
				songs = append(songs, r)
			}
		}
		at, _ := leaveRow(leaving, to)
		if at < 0 {
			at, _ = leaveRow(leaving, to+1)
		}
		pl.Reorder(songs, max(at, 0))
	})
	*list = *built
	list.Key("queue").Style(s.Grow(1), s.Padding(8, 0, 40, 0), s.Gap(2))
}

// queueButton opens the queue from the player bar, in a pane over the
// page: the songs to play, the one playing in view.
// queueState is the queue's popover: whether it shows, and the row it
// was scrolled to as it opened.
type queueState struct {
	open *ui.Signal[bool] // made as the popover first shows
	at   int
}

func (a *app) queueButton(color s.Color, size float32) {
	q := &a.more.queue
	if q.open == nil {
		q.open = ui.NewSignal(false)
	}
	b := iconButton(crisp(iconQueue), size, color, "播放列表").Style(s.Width(size+18), s.Height(size+18))
	b.Style(s.TextColor(func() s.Color {
		if q.open.Get() {
			return a.pal.accent
		}
		return color
	}))
	b.OnClick(func() {
		switch {
		case q.open.Get():
			q.open.Set(false)
		case !a.growJustShut("queue"):
			q.open.Set(true)
		}
	})
	// It grows out of its button, up and to the left, and goes back into
	// it, made again as it opens or closes.
	ui.DynamicOn(q.open.Get, func(open bool) {
		if !open {
			q.at = -1
		}
		// Its button is laid out, the dynamic running from a press.
		k := a.growK("queue", open, growOpen)
		if !open && k <= growGone {
			return
		}
		r := b.Bounds()
		if r.W <= 0 || r.H <= 0 {
			return
		}
		ink := a.inkOn(false)
		h := max(240, min(600, a.winHeight()-160))
		full := ui.Rect{X: r.X + r.W - 400, Y: r.Y - 12 - h, W: 400, H: h}
		ui.Overlay(func() {
			spec := growSpec{key: "queue", changed: func() { a.queueRev.Set(a.queueRev.Get() + 1) }, k: k, open: open, from: r, fromRadius: min(r.H/2, 14), full: full, radius: 20}
			shape, _ := a.growPane(spec, func(panel ui.Element) {
				panel.Style(s.Padding(10, 8, 0, 8)).Style(s.TextColor(ink.text)).Label("播放列表")
				panel.Children(func() {
					ui.Row().Style(s.Padding(0, 10, 0, 10), s.Height(30), s.Align(s.Center)).Children(func() {
						ui.Text("播放列表").Style(s.FontSize(15), s.FontWeight(700), s.Grow(1))
						iconButton(iconX, 12, ink.muted, "关闭").Style(s.Width(26), s.Height(26)).OnClick(func() {
							q.open.Set(false)
						})
					})
					if len(a.pl.Queue()) == 0 {
						a.queueEmpty(ink)
						return
					}
					var list ui.ListElement[int, any]
					// Made again as the queue changes.
					ui.DynamicOn(a.queueRev.Get, func(int) {
						a.queueRows(&list, &q.at, queueLook{
							text: ink.text, head: ink.muted, artist: ink.muted, time: ink.faint,
							on: a.pal.accent.Alpha(0.12), hover: ink.hover, pill: ink.hover,
						}, 52, 38)
					})
				})
			})
			// A press on a row's menu, over the pane, is not one outside it:
			// the menu closes first, and the pane stays for what it chose.
			shape.OnPressOutside(func() {
				if q.open.Get() && !a.menu.open {
					q.open.Set(false)
					a.growShut("queue")
				}
			})
			shape.OverlayShortcut(0, ui.KeyEscape, func() {
				if q.open.Get() {
					q.open.Set(false)
					a.growShut("queue")
				}
			})
		})
	})
}

// queueEmpty is the queue's pane with nothing queued: says so, and, signed
// in, lists the listener's own playlists, the liked songs first, each
// playing all its songs from the start when clicked.
func (a *app) queueEmpty(ink paneInk) {
	lists, names := a.ownLists()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(lists) == 0 {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("还没有要播放的歌曲").Style(s.FontSize(13), s.TextColor(ink.muted))
		})
		return
	}
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Padding(28, 10, 14, 10), s.Gap(4), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("还没有要播放的歌曲").Style(s.FontSize(13), s.TextColor(ink.muted))
			// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("从你的歌单开始播放").Style(s.FontSize(12), s.TextColor(ink.faint))
		})
		ui.ScrollView().Key("queue-lists").Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 0, 12, 0)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, pl := range lists {
				id, name := pl.ID, names[i]
				b := ui.ButtonBase().Key(id).Style(s.Height(52), s.Padding(0, 10, 0, 10), s.Gap(12), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
					s.Hover(s.Background(ink.hover)),
					ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}})).
					FocusRing(false).Label("播放歌单 " + name)
				hot := ui.NewSignal(false)
				b.OnHover(func(in bool) { hot.Set(in) })
				play := ui.AnimateTo(func() float32 {
					if hot.Get() {
						return 1
					}
					return 0
				}, ui.Snappy)
				loading := a.loadingPl[id]
				b.Children(func() {
					ui.Box().Style(s.Width(38), s.Height(38), s.Radius(8), s.NoShrink(true)).Children(func() { a.coverFill(pl.Cover(), 120, 8) })
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						// TODO(mygo 1.0): .TextColor(ink.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(ink.text), s.SingleLine(true))
						sub := fmt.Sprintf("%d 首", pl.TrackCount)
						if loading {
							sub = "正在载入…"
						}
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(sub).Style(s.FontSize(12), s.TextColor(ink.muted), s.SingleLine(true))
					})
					ui.Icon(iconPlay).Style(s.Width(14), s.Height(14), s.NoShrink(true),
						s.TextColor(func() s.Color { return ink.muted.Alpha(play.Get()) }))
				})
				b.OnClick(func() {
					a.loadPlaylist(id, true)
				})
			}
		})
	})
}

// ownLists is the listener's own playlists, the liked songs first, each
// with the name the queue shows it by.
func (a *app) ownLists() (lists []*netease.Playlist, names []string) {
	if a.profile == nil {
		return nil, nil
	}
	for i := range a.mine {
		pl := &a.mine[i]
		if pl.SpecialType == 5 {
			lists = append([]*netease.Playlist{pl}, lists...)
			names = append([]string{"我喜欢的音乐"}, names...)
		} else {
			lists = append(lists, pl)
			names = append(names, pl.Name)
		}
	}
	return lists, names
}

// queueAddDrawer is the listener's playlists, under the queue's head while
// they add one to the queue: the liked songs first, then the others; the
// one chosen goes onto the end of the queue, and the drawer closes.
func (a *app) queueAddDrawer(look queueLook) {
	ui.DynamicOn(a.queueAdding.Get, func(adding bool) {
		drawer("queue-add", adding && a.profile != nil, func() {
			lists, names := a.ownLists()
			ui.Column().Style(s.Padding(2, 6, 8, 6), s.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(look.head) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("添加歌单到播放列表").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(look.head), s.Margin(2, 0, 4, 6))
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, pl := range lists {
					id, name := pl.ID, names[i]
					b := ui.ButtonBase().Key(id).Style(s.Height(40), s.Padding(0, 10, 0, 10), s.Gap(10), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
						s.Hover(s.Background(look.hover)),
						ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}),
						s.TextColor(look.text)).
						FocusRing(false).Label("加入播放列表 " + name)
					b.Children(func() {
						ui.Box().Style(s.Width(28), s.Height(28), s.Radius(8), s.NoShrink(true)).Children(func() { a.coverFill(pl.Cover(), 80, 8) })
						ui.Text(name).Style(s.FontSize(13.5), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
						ui.Box().Style(s.Grow(1))
						// TODO(mygo 1.0): .TextColor(look.time) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d 首", pl.TrackCount).Style(s.FontSize(12), s.TextColor(look.time), s.SingleLine(true), s.NoShrink(true))
					})
					// TODO(mygo 1.0): this handler changes a.queueAdding, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					b.OnClick(func() {
						a.queueAdding.Set(false)
						a.queuePlaylist(id)
					})
				}
			})
		})
	})
}

// queuePlaylist puts the playlist id's songs onto the end of the queue,
// loading the playlist first if it has not been.
func (a *app) queuePlaylist(id int64) {
	if pl := a.playlists[id]; pl != nil && len(pl.Tracks) > 0 {
		a.addAllToQueue(pl.Tracks)
		return
	}
	a.toast.Set("正在载入歌单…")
	gen := a.accountGen
	go func() {
		pl, err := fetchPlaylist(id)
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			if err != nil || pl == nil {
				a.toast.Set("歌单载入失败，请稍后再试")
				return
			}
			a.addAllToQueue(pl.Tracks)
		})
	}()
}

// queueGhost draws the row of tr, a song just taken out of the queue, as
// it was as it was taken out: under the pointer, its ✕ showing.
func (a *app) queueGhost(tr *netease.Track, look queueLook, rowH, coverSize float32) {
	// TODO(mygo 1.0): .Background(look.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Height(rowH), s.Padding(0, 10, 0, 10), s.Gap(14), s.Radius(14), s.Align(s.Center), s.Background(look.hover)).Children(func() {
		a.cover(tr.Album.PicURL, 96, coverSize, 8)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(tr.Name).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true))
			a.artistLinks(tr, look.artist, look.text).Style(s.FontSize(12.5), s.SingleLine(true))
		})
		// TODO(mygo 1.0): .TextColor(look.time) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clock(tr.Length())).Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(look.time))
		ui.Box().Style(s.Width(26), s.Height(26), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(look.artist) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconX).Style(s.Width(12), s.Height(12), s.TextColor(look.artist))
		})
	})
}

// takeOutOfQueue takes the songs asked to be out of the queue, as its rows
// are built, each row leaving where it was (list_leave.go).
func (a *app) takeOutOfQueue(now time.Time, rowH float32, look queueLook, coverSize float32) {
	pl := a.pl
	for _, gone := range a.queueTakeOut {
		order, _ := pl.PlayOrder()
		q := pl.Queue()
		at := slices.IndexFunc(order, func(i int) bool { return q[i].ID == gone.ID && q[i].ProgramID == gone.ProgramID })
		if at < 0 || !pl.RemoveAt(at) {
			continue
		}
		a.rowsLeave("queue", now, rowGone{index: at, h: rowH, key: gone.ID, draw: func() {
			a.queueGhost(&gone, look, rowH, coverSize)
		}})
	}
	a.queueTakeOut = a.queueTakeOut[:0]
}

// settleQueueTakeOut takes out, at the end of a frame that built no queue
// rows, the songs still asked to go: the pane that asked closed, or went
// at once with motion off, and no row is left to leave from.
func (a *app) settleQueueTakeOut() {
	built := a.queueRowsBuilt
	a.queueRowsBuilt = false
	if built || len(a.queueTakeOut) == 0 {
		return
	}
	pl := a.pl
	for _, gone := range a.queueTakeOut {
		order, _ := pl.PlayOrder()
		q := pl.Queue()
		if at := slices.IndexFunc(order, func(i int) bool { return q[i].ID == gone.ID && q[i].ProgramID == gone.ProgramID }); at >= 0 {
			pl.RemoveAt(at)
		}
	}
	a.queueTakeOut = a.queueTakeOut[:0]
}
