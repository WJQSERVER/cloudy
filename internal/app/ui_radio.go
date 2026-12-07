package app

import (
	"math/rand/v2"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Radios play on without end: the personal FM, in one of its modes, as
// "fm:<mode>", and the heart mode of the liked songs, as "heart".

const heartRadio = "heart"

// Tests replace the personal feed and heart mode without signing in to a
// real account.
var (
	personalFM = netease.PersonalFM
	heartMode  = netease.HeartMode
)

var fmModes = []struct{ mode, label string }{
	{netease.FMDefault, "推荐"},
	{netease.FMFamiliar, "熟悉"},
	{netease.FMExplore, "探索"},
}

func fmRadio(mode string) string { return "fm:" + mode }

// radioLabel names a radio as the listener knows it.
func radioLabel(name string) string {
	if name == heartRadio {
		return "心动模式"
	}
	if isRoam(name) {
		return "风格漫游 · " + strings.ReplaceAll(strings.TrimPrefix(name, stylePrefix), "|", " · ")
	}
	for _, m := range fmModes {
		if name == fmRadio(m.mode) {
			return "私人 FM · " + m.label
		}
	}
	return "私人 FM"
}

func playable(tracks []netease.Track) []netease.Track {
	var out []netease.Track
	for _, t := range tracks {
		if t.Playable() {
			out = append(out, t)
		}
	}
	return out
}

// likedPlaylist returns the ID of the listener's liked songs, or 0.
func (a *app) likedPlaylist() int64 {
	for _, pl := range a.mine {
		if pl.SpecialType == 5 {
			return pl.ID
		}
	}
	return 0
}

// radioFeed returns what gives the radio name more tracks: it loads them
// on a goroutine, and gives them to got on the main thread, none if it
// cannot.
func (a *app) radioFeed(name string) func(got func([]netease.Track)) {
	return func(got func([]netease.Track)) {
		var fetch func() ([]netease.Track, error)
		switch {
		case strings.HasPrefix(name, "fm:"):
			mode := strings.TrimPrefix(name, "fm:")
			fetch = func() ([]netease.Track, error) { return personalFM(mode) }
		case isRoam(name):
			label := strings.TrimPrefix(name, stylePrefix)
			if a.roam == nil {
				a.roam = &roamer{}
			}
			roam := a.roam
			fetch = func() ([]netease.Track, error) { return roam.next(label) }
		case name == heartRadio:
			// More like the last song queued, from the song it began with.
			q, pid := a.pl.Queue(), a.likedPlaylist()
			if len(q) == 0 || pid == 0 {
				got(nil)
				return
			}
			start, last := q[0].ID, q[len(q)-1].ID
			fetch = func() ([]netease.Track, error) { return heartMode(last, start, pid) }
		default:
			got(nil)
			return
		}
		go func() {
			// The FM gives a song or three at a time, some of them VIP
			// songs the listener may not play: ask again for those.
			var tracks []netease.Track
			for tries := 0; tries < 3 && len(tracks) == 0; tries++ {
				more, err := fetch()
				if err != nil {
					break
				}
				tracks = playable(more)
			}
			a.post(func() { got(tracks) })
		}()
	}
}

// playFM plays the personal FM in the mode chosen, or goes on playing it.
func (a *app) playFM() {
	name := fmRadio(fmModes[a.fmMode].mode)
	if a.pl.Radio() == name {
		if !a.pl.Playing() {
			a.pl.TogglePlay()
		}
		return
	}
	a.startRadio(name, "私人 FM 暂时无法播放，请稍后再试")
}

// startRadio plays the radio name, or says it can't, as failed.
func (a *app) startRadio(name, failed string) {
	req := a.requestRadio(name)
	feed := a.radioFeed(name)
	feed(func(tracks []netease.Track) {
		if !a.acceptRadio(req) {
			return
		}
		if len(tracks) == 0 {
			a.toast = failed
			return
		}
		a.pl.PlayRadio(name, tracks, feed)
	})
}

// requestRadio asks for the first songs of the radio name.
func (a *app) requestRadio(name string) playRequest {
	req := a.requestPlay()
	a.radioStarting = name
	return req
}

// cancelRadioStart forgets the radio asked for, if one is.
func (a *app) cancelRadioStart() {
	if a.radioStarting != "" {
		a.requestPlay()
	}
}

func (a *app) acceptRadio(req playRequest) bool {
	if req.gen != a.playGen {
		return false
	}
	a.radioStarting = ""
	return a.acceptPlay(req)
}

// chooseFMMode leaves style roaming, including a pending first response.
func (a *app) chooseFMMode(mode int) {
	a.fmMode = mode
	if a.radioStarting == fmRadio(fmModes[mode].mode) {
		return
	}
	on := a.pl.Radio()
	pending := a.radioStarting != ""
	a.cancelRadioStart()
	if strings.HasPrefix(on, "fm:") || isRoam(on) || pending {
		a.playFM()
	}
}

// exitRadio stops the radio playing, but not the song it plays.
func (a *app) exitRadio() {
	a.cancelRadioStart()
	name := a.pl.Radio()
	if name == "" {
		return
	}
	a.pl.EndRadio()
	label := radioLabel(name)
	switch {
	case isRoam(name):
		label = "风格漫游"
	case name != heartRadio:
		label = "私人 FM"
	}
	a.toast = "已退出" + label
}

// trashFM skips the song playing on the FM, which plays it no more.
func (a *app) trashFM() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	id, roaming := tr.ID, isRoam(a.pl.Radio())
	a.pl.Next()
	if !roaming {
		go netease.FMTrash(id)
	}
}

// startHeartMode plays songs like one the listener likes: the one playing,
// if they like it, or else one of their liked songs at random.
func (a *app) startHeartMode() {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	pid := a.likedPlaylist()
	if pid == 0 {
		a.toast = "喜欢一些歌曲后，即可开启心动模式"
		return
	}
	if a.pl.Radio() == heartRadio {
		a.nowPlaying = true
		return
	}
	var seed *netease.Track
	fromPlaying := false
	if cur := a.pl.Current(); cur != nil && a.liked[cur.ID] {
		s := *cur
		seed, fromPlaying = &s, true
	}
	liked := a.playlists[pid]
	req := a.requestRadio(heartRadio)
	go func() {
		if seed == nil {
			if liked == nil {
				liked, _ = netease.PlaylistDetail(pid)
			}
			if liked != nil {
				if ok := playable(liked.Tracks); len(ok) > 0 {
					seed = &ok[rand.IntN(len(ok))]
				}
			}
		}
		var more []netease.Track
		var err error
		if seed != nil {
			more, err = heartMode(seed.ID, seed.ID, pid)
		}
		a.post(func() {
			if !a.acceptRadio(req) {
				return
			}
			if seed == nil || err != nil {
				a.toast = "心动模式暂时无法开启，请稍后再试"
				return
			}
			more = playable(more)
			if fromPlaying && a.pl.Current() != nil && a.pl.Current().ID == seed.ID {
				a.pl.RadioFrom(heartRadio, more, a.radioFeed(heartRadio))
				return
			}
			a.pl.PlayRadio(heartRadio, append([]netease.Track{*seed}, more...), a.radioFeed(heartRadio))
		})
	}()
}

// heartPick reports whether tr, picked in the list the page shows, goes on
// in heart mode rather than ending it: heart mode plays, and the list is
// the liked songs, which heart mode is made of (#235).
func (a *app) heartPick(tr *netease.Track) bool {
	return a.pl.Radio() == heartRadio && a.route.page == pagePlaylist &&
		a.isLikedPlaylist(a.route.id) && tr.ID > 0 && tr.ProgramID == 0 && tr.LocalPath == ""
}

// heartFrom plays tr in heart mode, which goes on with songs like it.
func (a *app) heartFrom(tr netease.Track) {
	a.cancelRadioStart()
	a.pl.PlayRadio(heartRadio, []netease.Track{tr}, a.radioFeed(heartRadio))
}

// fmPage is the personal FM: what it plays, large, over its cover's
// colors, with the FM's own controls, and heart mode below.
func (a *app) fmPage() {
	p := a.pal
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key("fm").TrackScroll(&a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		// Keep a pending choice visible while the previous station plays on.
		chosen := a.radioStarting
		if chosen == "" {
			chosen = a.pl.Radio()
		}
		for i, m := range fmModes {
			if chosen == fmRadio(m.mode) {
				a.fmMode = i
			}
		}
		ui.Row().Style(style.Align(style.End)).Children(func() {
			ui.Box().Style(style.Grow(1)).Children(func() { a.heading("私人 FM", "无尽推荐") })
			mode := a.fmMode
			ui.Box().Style(style.Margin(0, 0, 22, 0)).Children(func() {
				labels := make([]string, len(fmModes))
				for i, m := range fmModes {
					labels[i] = m.label
				}
				active := !isRoam(chosen)
				// TODO(mygo 1.0): segmentedControl no longer takes a context: give the key to the element it makes with .Key
				a.segmentedControl(&mode, labels, active, a.chooseFMMode)
			})
		})
		a.fmCard()
		a.sectionLarge("心动模式")
		a.heartCard(p)
		a.roamSection()
	})
}

// fmCard shows the song the FM plays, or how to start it.
func (a *app) fmCard() {
	pl := a.pl
	onFM := strings.HasPrefix(pl.Radio(), "fm:") || isRoam(pl.Radio())
	var tr *netease.Track
	if onFM {
		tr = pl.Current()
	}
	var art *artwork
	if tr != nil {
		art = a.art.get(netease.Sized(tr.Album.PicURL, 600), true)
	}
	// TODO(mygo 1.0): .Shadow(a.pal.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Box().Key("fm-card").Style(style.Height(320), style.Radius(26), style.Background(style.Hex("#232328")), style.TextColor(white), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: -16, Color: a.pal.cardShade}))
	in := artIn(card, backdrop(art))
	card.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if in < 1 {
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(26), ui.GradientFill(ui.LinearGradient{Angle: 135, Oklab: true, From: style.Oklch(0.42, 0.14, 20), To: style.Oklch(0.3, 0.1, 300)}))
		}
		artImage(backdrop(art), 26, in)
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(26), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: style.RGBA(0, 0, 0, 0.35), At: 0},
			{Color: style.RGBA(0, 0, 0, 0.1), At: 1},
		}}))
		// Artwork layers appear and disappear as they load; the player must keep its identity.
		ui.Row().Key("fm-content").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(36, 40), style.Gap(40), style.Align(style.Center)).Children(func() {
			a.fmCovers(tr)
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				label := "私人 FM · " + fmModes[a.fmMode].label
				if onFM {
					label = radioLabel(pl.Radio())
				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Icon(iconRadio).Style(style.Width(14), style.Height(14), style.TextColor(white.Alpha(0.75)))
					ui.Text(label).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(white.Alpha(0.75)))
				})
				if tr == nil {
					ui.Text("听见更多好音乐").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6))
					ui.Text("根据你的口味，一首接一首，不停推荐").Style(style.FontSize(13.5), style.TextColor(white.Alpha(0.75)))
					ui.Row().Style(style.Margin(18, 0, 0, 0)).Children(func() {
						label := "开始收听"
						if a.radioStarting != "" && strings.HasPrefix(a.radioStarting, "fm:") {
							label = "正在调频…"
						}
						// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
						pillButton(iconPlay, label, white, style.Hex("#1d1d1f")).OnClick(func() {
							a.playFM()
						})
					})
					return
				}
				ui.Text(tr.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case pl.Loading():
					ui.Text("正在缓冲…").Style(style.FontSize(14), style.TextColor(white.Alpha(0.7)), style.SingleLine(true))
				case pl.Err() != "":
					ui.Text(pl.Err()).Style(style.FontSize(14), style.TextColor(white), style.SingleLine(true))
				default:
					a.artistLinks(tr, white.Alpha(0.7), white, true).Style(style.FontSize(14), style.SingleLine(true))
				}
				ui.Row().Style(style.Gap(14), style.Align(style.Center), style.Margin(20, 0, 0, -8)).Children(func() {
					if a.profile != nil {
						// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
						iconButton(iconTrash, 20, white.Alpha(0.8), "不喜欢").OnClick(func() {
							a.trashFM()
						})
					}
					// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
					a.likeButton(tr, 20, white.Alpha(0.8))
					play := ui.ButtonBase().Key("play").Style(style.Width(56), style.Height(56), style.Align(style.Center), style.Justify(style.Center), style.Radius(999), style.Background(white), style.TextColor(style.Hex("#1d1d1f"))).Label("播放/暂停")
					pose := style.Transform{}
					// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if play.Pressed() {
						pose.Scale = 0.92
					} else if play.Hovered() {
						pose.Scale = 1.05
					}
					// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
					play.AnimatePose(pose, ui.Snappy)
					play.Children(func() { playPause(play, pl.Playing(), 22) })
					play.OnClick(func() {
						pl.TogglePlay()
					})
					// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
					iconButton(iconNext, 20, white.Alpha(0.8), "下一首").OnClick(func() {
						pl.Next()
					})
				})
			})
		})
	})
}

// fmCoverKey keeps each queued cover's identity as it moves through the stack.
type fmCoverKey struct {
	id    int64
	index int
}

type fmCoverItem struct {
	key   fmCoverKey
	track netease.Track
	until time.Time
}

// Keep the departing cover above its successor until it has faded away.
type fmCoverStack struct {
	current fmCoverItem
	leaving []fmCoverItem
}

const fmCoverExit = 340 * time.Millisecond

var fmCoverMove = ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond}}
var fmCoverLeave = ui.Animation{Duration: fmCoverExit, Ease: ui.CubicBezier(0.3, 0, 0.7, 1)}
var fmCoverEnter = ui.Animation{Duration: 420 * time.Millisecond, Delay: 80 * time.Millisecond, Ease: ui.CubicBezier(0.22, 1, 0.36, 1)}

// fmCovers lets the next queued cover come forward as the current one leaves.
func (a *app) fmCovers(tr *netease.Track) {
	c := ui.Current()
	const size = 232
	ui.Box().Key("fm-cover-stack").Style(style.Width(size+36), style.Height(size), style.NoShrink(true)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tr == nil {
			a.fmCoversState = fmCoverStack{}
			ui.Box().Key("empty").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.Radius(14), style.Background(white.Alpha(0.12)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconRadio).Style(style.Width(64), style.Height(64), style.TextColor(white.Alpha(0.85)))
			})
			return
		}
		queue := a.pl.Queue()
		order, at := a.pl.PlayOrder()
		if at < 0 || at >= len(order) {
			return
		}
		current, next := order[at], a.pl.NextIndex()
		key := fmCoverKey{tr.ID, current}
		state, now := &a.fmCoversState, c.Now()
		if state.current.key != key {
			if state.current.track.ID != 0 {
				old := state.current
				old.until = now.Add(fmCoverExit)
				state.leaving = append(state.leaving, old)
			}
			state.current = fmCoverItem{key: key, track: *tr}
		}
		// A quick reversal can put a departing cover back into the queue.
		kept := state.leaving[:0]
		for _, item := range state.leaving {
			if !now.Before(item.until) || item.key == key || next >= 0 && item.key == (fmCoverKey{queue[next].ID, next}) {
				continue
			}
			kept = append(kept, item)
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(item.until.Sub(now))
		}
		clear(state.leaving[len(kept):])
		state.leaving = kept
		draw := func(item fmCoverItem, pose style.Transform, animation ui.Animation, label string) {
			// Fixed geometry keeps the cover on the compositor throughout the move.
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
			// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
			cover := ui.Box().Key(item.key).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.Radius(14), style.Background(white.Alpha(0.12)), style.Shadow(style.BoxShadow{X: 0, Y: 20, Blur: 44, Spread: -10, Color: style.RGBA(0, 0, 0, 0.55)})).Label(label).
				Transition(ui.ElementTransition{Colors: true, Animation: &fmCoverEnter, Enter: &motion{}})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			cover.AnimatePose(pose, animation)
			cover.Children(func() { a.coverFill(item.track.Album.PicURL, 600, 14) })
		}
		if next >= 0 && next != current {
			draw(fmCoverItem{key: fmCoverKey{queue[next].ID, next}, track: queue[next]},
				style.Transform{X: 34, Scale: float32(size-32) / size, Rotate: 4}, fmCoverMove, "下一首封面："+queue[next].Name)
		}
		pose := style.Transform{}
		if !a.pl.Playing() {
			pose.Scale = 0.94
		}
		draw(state.current, pose, fmCoverMove, "当前封面："+tr.Name)
		for i := len(state.leaving) - 1; i >= 0; i-- {
			// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
			draw(state.leaving[i], style.Transform{X: -42, Y: 3, Scale: 0.96, Rotate: -2}, fmCoverLeave, "")
		}
	})
}

// heartCard starts heart mode: songs like those the listener likes. A card
// as the settings' are, quiet under the FM card, the one banner of the page:
// a heart on a square of the accent, what it does, and its button.
func (a *app) heartCard(p palette) {
	on := a.pl.Radio() == heartRadio
	fill, edge := p.hover, p.hairline
	// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(edge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(style.Padding(18, 22), style.Gap(18), style.Radius(20), style.Align(style.Center), style.Background(fill), style.BorderWidth(0.5), style.BorderColor(edge))
	row.Children(func() {
		// TODO(mygo 1.0): .Background(p.accent.Alpha(0.16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(48), style.Height(48), style.Radius(14), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Background(p.accent.Alpha(0.16)), style.TextColor(p.accent)).Children(func() { ui.Icon(iconHeartFill).Style(style.Width(22), style.Height(22)) })
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text("从你喜欢的音乐出发").Style(style.FontSize(16), style.FontWeight(700))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("根据你红心过的歌曲，智能推荐风格相似的音乐，与你的喜欢穿插播放").Style(style.FontSize(13), style.TextColor(p.muted), style.LineHeight(1.4))
		})
		if on {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconX, "退出心动模式", p.press, p.text).OnClick(func() {
				a.exitRadio()
			})
		}
		label := "开启心动模式"
		switch {
		case a.profile == nil:
			label = "登录后开启"
		case on:
			label = "正在播放"
		case a.radioStarting == heartRadio:
			label = "正在开启…"
		}
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(iconHeartFill, label, p.accent, p.onAccent).OnClick(func() {
			a.startHeartMode()
		})
	})
}
