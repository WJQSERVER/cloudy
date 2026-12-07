package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// downloadsPage lists the songs saved to disk, and what is on its way.
func (a *app) downloadsPage() {
	if !a.dl.loaded {
		a.loadDownloads(false)
	}
	tracks := a.downloadTracks()
	if a.dl.err != "" && len(tracks) == 0 && a.dl.queue.running == nil {
		a.centered(a.dl.err, func() { a.loadDownloads(true) })
		return
	}
	if scanning, _, _ := a.scanningDownloads(); scanning && len(tracks) == 0 {
		a.centered(a.scanText(), nil)
		return
	}
	if len(tracks) == 0 && a.dl.queue.running == nil && len(a.dl.queue.waiting) == 0 {
		a.downloadsEmpty()
		return
	}
	a.toolRows(tracks, true, a.downloadsHeader)
}

// scanText says how far the folder's reading has come, and asks for the
// frame that says the next.
func (a *app) scanText() string {
	c := ui.Current()
	_, done, all := a.scanningDownloads()
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(300 * time.Millisecond)
	if all == 0 {
		return "正在读取文件夹…"
	}
	return fmt.Sprintf("正在读取文件夹 %d/%d", done, all)
}

// downloadArtURL is the cover of the newest song saved, or of the one
// arriving while there is no other.
func (a *app) downloadArtURL() string {
	if len(a.dl.items) > 0 {
		return a.dl.items[0].Track.Album.PicURL
	}
	if tr, ok := a.dl.queue.current(); ok {
		return tr.Album.PicURL
	}
	return ""
}

// downloadCovers are the covers the page can stack beside its title.
func (a *app) downloadCovers() []string {
	urls := make([]string, 0, 3)
	seen := map[string]bool{}
	for _, it := range a.dl.items {
		url := it.Track.Album.PicURL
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

// downloadsHeader is the page as a playlist is (listHeader): its newest
// cover, what it says, and what plays, shows or reads it.
func (a *app) downloadsHeader() {
	tracks := a.downloadTracks()
	var total time.Duration
	for i := range tracks {
		total += tracks[i].Length()
	}
	meta := "保存在本机"
	if len(a.dl.items) > 0 {
		meta = fmt.Sprintf("保存在本机 · %d 首 · %s · %s", len(a.dl.items), longTime(total), sizeText(a.downloadBytes()))
	}
	if scanning, _, _ := a.scanningDownloads(); scanning {
		meta += " · " + a.scanText()
	}
	h := listHead{
		kind: "下载", title: "下载歌曲", meta: meta,
		cover: a.downloadArtURL(), covers: a.downloadCovers(), tracks: tracks,
		buttons: func(words bool) {
			count := a.downloadQueueCount() + len(a.dl.queue.failed)
			// TODO(mygo 1.0): countPill no longer takes a context: give the key to the element it makes with .Key
			a.countPill(iconQueue, "下载队列", count, words).OnClick(func() {
				a.openDownloadQueue()
			})
		},
		more: func() [][]menuAction {
			var groups [][]menuAction
			if len(a.dl.items) > 0 {
				groups = append(groups, []menuAction{{label: "批量删除", icon: iconTrash, do: a.startDownloadBatch}})
			}
			return append(groups, []menuAction{
				{label: "打开文件夹", icon: iconFolder, do: a.openDownloadFolder},
				{label: "更换文件夹…", icon: iconFolderSwap, do: a.pickDownloadFolder},
				{label: "重新扫描", icon: iconReload, do: func() {
					a.loadDownloads(true)
					a.toast = "已重新读取下载歌曲"
				}},
			})
		},
		below: a.downloadProgress,
	}
	if len(a.dl.items) == 0 {
		h.tracks = nil
	}
	if a.downloadBatchActive() {
		h.hint = "选择歌曲，完成后在下方删除"
	}
	a.listHeader(h)
}

// downloadProgress shows the song arriving, how far it has come, and what
// waits behind it.
func (a *app) downloadProgress() {
	p := a.pal
	q := &a.dl.queue
	tr, ok := q.current()
	if !ok {
		return
	}
	share := float32(0)
	if q.size > 0 {
		share = min(float32(q.done)/float32(q.size), 1)
	}
	ui.Column().Style(s.Gap(5), s.Margin(6, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconDownload).Style(s.Width(13), s.Height(13), s.TextColor(p.accent))
			// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("正在下载 · "+tr.Name).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(nil, "取消", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.cancelDownload()
			})
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .Background(p.press) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			bar := ui.Box().Style(s.Grow(1), s.MinWidth(40), s.Height(5), s.Radius(3), s.Background(p.press))
			bar.Draw(func(pt *ui.Painter, r ui.Rect) {
				if share > 0 {
					pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * share, H: r.H}, p.accent, 3)
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if q.size > 0 {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%s / %s", sizeText(q.done), sizeText(q.size)).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(p.muted))
			} else {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sizeText(q.done)).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(p.muted))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(a.dl.queue.waiting) > 0 {
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("还有 %d 首", len(a.dl.queue.waiting)).Style(s.FontSize(10.5), s.TextColor(p.faint))
			}
		})
	})
}

// downloadsEmpty is the page with nothing saved: where downloads go, and
// how to start one.
func (a *app) downloadsEmpty() {
	p := a.pal
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Grow(1), s.Padding(top, 0, bottom, 0), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconDownload).Style(s.Width(56), s.Height(56), s.TextColor(p.faint))
		ui.Text("还没有下载歌曲").Style(s.FontSize(15), s.FontWeight(600))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("在任意歌曲的右键菜单里选择「下载到本机」，也可以点歌曲旁的「更多」。下载会按设置里的音质保存到本机。").Style(s.FontSize(12.5), s.TextColor(p.muted), s.MaxWidth(560), s.TextAlign(s.Center))
		ui.Row().Style(s.Wrap(true), s.GapX(10), s.GapY(8)).Children(func() {
			pillButton(iconFolder, "打开文件夹", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.openDownloadFolder()
			})
			pillButton(iconFolder, "更换文件夹", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.pickDownloadFolder()
			})
			pillButton(iconReload, "重新扫描", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.loadDownloads(true)
			})
			pillButton(iconHome, "去为你推荐", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.open(route{page: pageHome})
			})
		})
	})
}

// sizeText says bytes in the unit that keeps them short.
func sizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
