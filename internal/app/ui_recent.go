package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// recentState is the songs played in Cloudy on this computer, as the
// 最近播放 page lists them: kept in history.json, as history.go does.
type recentState struct {
	played []playedSong
	loaded bool // whether history.json was read
	// sureSig is the 清空 button asked again, its next click clearing,
	// kept of the state: a signal made per build here was reseeded
	// from a plain field nothing ever set, so a rebuild between the
	// two clicks silently disarmed it.
	sureSig *ui.Signal[bool]
}

func (r *recentState) sureSignal() *ui.Signal[bool] {
	if r.sureSig == nil {
		r.sureSig = ui.NewSignal(false)
	}
	return r.sureSig
}

// recentRevision counts what changes the songs 最近播放 shows: one cleared.
// The page follows it, as it was made again each frame before 1.0.
var recentRevision = ui.NewSignal(0)

// recentPage lists the songs played on this computer, the one playing and
// then the latest first. It needs no account: the songs are this
// computer's own.
func (a *app) recentPage() {
	ui.DynamicOn(recentRevision.Get, func(int) { a.recentPageNow() })
}

// recentPageNow is the page as the songs played are now.
func (a *app) recentPageNow() {
	r := &a.recent
	tracks := a.recentSongs()
	header := func() {
		p := a.pal
		sub := "在这台电脑上用 Cloudy 听过的歌曲"
		if len(tracks) > 0 {
			sub = fmt.Sprintf("在这台电脑上用 Cloudy 听过的 %d 首", len(tracks))
		}
		a.heading("最近播放", sub)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(tracks) > 0 {
			ui.Row().Style(s.Gap(10), s.Margin(0, 0, 18, 0)).Children(func() {
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
					a.playList(tracks, false)
				})
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
					a.playList(tracks, true)
				})
				if len(r.played) == 0 {
					return
				}
				// The 清空 button asks again once, its second click
				// clearing: a signal says which, and the button follows
				// it, its words and color made again as it changes.
				sure := r.sureSignal()
				ui.Dynamic(func() {
					label, color := "清空记录", p.text
					if sure.Get() {
						label, color = "再点一次清空", p.accent
					}
					clear := pillButton(iconTrash, label, p.hover.Over(p.bg), color)
					clear.OnClick(func() {
						if sure.Get() {
							a.clearHistory()
							// The page is made again, empty.
							recentRevision.Set(recentRevision.Get() + 1)
							return
						}
						sure.Set(!sure.Get())
					})
					clear.OnHover(func(in bool) {
						if !in && sure.Get() {
							// Moved away from, it asks again from the start.
							sure.Set(false)
						}
					})
				})
			})
		}
	}
	if len(tracks) == 0 {
		a.centered("还没有播放记录：在 Cloudy 里听过的歌会出现在这里", nil)
		return
	}
	a.toolRows(&tracks, true, header)
}
