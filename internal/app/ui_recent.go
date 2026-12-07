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
	// sure is the 清空 button asked again, its next click clearing.
	sure bool
}

// recentPage lists the songs played on this computer, the one playing and
// then the latest first. It needs no account: the songs are this
// computer's own.
func (a *app) recentPage() {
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
				label, color := "清空记录", p.text
				if r.sure {
					label, color = "再点一次清空", p.accent
				}
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				clear := pillButton(iconTrash, label, p.hover.Over(p.bg), color)
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if clear.Clicked() {
					if r.sure {
						a.clearHistory()
					}
					r.sure = !r.sure
				} else if r.sure && !clear.Hovered() {
					// Moved away from, it asks again from the start.
					r.sure = false
				}
			})
		}
	}
	if len(tracks) == 0 {
		a.centered("还没有播放记录：在 Cloudy 里听过的歌会出现在这里", nil)
		return
	}
	a.toolRows(tracks, true, header)
}
