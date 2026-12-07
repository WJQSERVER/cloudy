package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The pages of the listener's own songs (本地音乐, 下载歌曲, 我的音乐云盘)
// head their lists as a playlist or an album heads its: a cover, what kind
// of list it is, its name, a line of what it holds, and a row of buttons
// that starts with 播放 and 随机播放, has what the page does most, and ends
// in a ⋯ with the rest. A narrow window, or the drawer open beside it,
// leaves the buttons their icons alone, as on a playlist's page.

// listHead is what a page of the listener's own songs says at its head.
type listHead struct {
	kind, title string
	meta        string
	warn        string // what went wrong, under meta, in the accent
	cover       string
	covers      []string // stacked on the right, as a playlist's are
	tracks      []netease.Track
	// hint takes the buttons' place while songs are being chosen.
	hint string
	// buttons are the page's own, after 播放 and 随机播放; words says
	// whether they keep theirs.
	buttons func(words bool)
	// more is what the ⋯ at the row's end opens; none, no ⋯.
	more func() [][]menuAction
	// below is under the buttons: a download on its way.
	below func()
}

// listHeader draws h as the head of a page of songs.
func (a *app) listHeader(h listHead) {
	p := a.pal
	ui.Row().Style(s.Gap(28), s.Align(s.End), s.Padding(0, 0, 26, 0)).Children(func() {
		a.headCover(h.cover)
		info := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8))
		a.loadedIn(info, 0)
		info.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(h.kind).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.accent))
			ui.Text(h.title).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(h.meta).Style(s.FontSize(13), s.TextColor(p.muted))
			if h.warn != "" {
				// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(h.warn).Style(s.FontSize(12.5), s.TextColor(p.accent))
			}
			if h.hint != "" {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(h.hint).Style(s.FontSize(12.5), s.TextColor(p.muted), s.Margin(10, 0, 0, 0))
			} else {
				tight := playlistTight(a.pageWidth())
				buttons, _ := a.headRow(a.pageWidth(), tight)
				a.loadedIn(buttons, 2)
				buttons.Children(func() {
					if len(h.tracks) > 0 {
						// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
						pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
							a.playList(h.tracks, false)
						})
						// TODO(mygo 1.0): wordPill no longer takes a context: give the key to the element it makes with .Key
						a.wordPill(iconShuffle, "随机播放", !tight).OnClick(func() {
							a.playList(h.tracks, true)
						})
					}
					if h.buttons != nil {
						h.buttons(!tight)
					}
					if h.more != nil {
						// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
						more := iconButton(iconMore, 18, p.muted, "更多")
						more.OnClick(func() {
							a.menuBelow(more, false, h.more(), nil)
						})
					}
				})
			}
			if h.below != nil {
				h.below()
			}
		})
		a.coverStackURLs(h.covers)
	})
}

// listCovers are the first three different covers of tracks, to stack
// beside a head.
func listCovers(tracks []netease.Track) []string {
	urls := make([]string, 0, 3)
	seen := map[string]bool{}
	for i := range tracks {
		url := tracks[i].Album.PicURL
		if url != "" && !seen[url] {
			seen[url] = true
			urls = append(urls, url)
			if len(urls) == 3 {
				break
			}
		}
	}
	return urls
}
