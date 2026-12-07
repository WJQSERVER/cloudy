package app

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The windows over the download queue and the upload list are one window,
// with each queue's own words: what runs, what waits, what failed, and which
// of those the listener chose.

// queueWindow is the state of one queue's window.
type queueWindow struct {
	open     bool
	selected map[string]bool // by the queue's key
	list     *ui.ListElement[int, any]
}

// queueEntry is one row of a queue's window.
type queueEntry struct {
	key    string
	title  string
	sub    string // the artist, or what stands for one
	cover  string // the cover's address, none for a note
	active bool
	done   int64
	size   int64
	pos    int    // 1 for the first waiting song
	failed string // why it failed, for a song that did
}

// queueSpec is what tells the two windows apart.
type queueSpec struct {
	id           string // the dialog's key
	keys         string // the prefix of its buttons' keys
	title        string // 下载队列, 上传列表
	verb         string // 下载, 上传
	noun         string // 队列, 列表
	icon         *ui.SVG
	cancelChosen string
	preparing    bool // a job that sent nothing yet is shown as being prepared

	add      func() // the button to queue more, if the window has one
	retry    func(key string)
	retryAll func()
	remove   func(key string)
	cancel   func() // the chosen ones
	clear    func()
}

func (w *queueWindow) reset() {
	*w = queueWindow{open: true, selected: map[string]bool{}}
}

func (w *queueWindow) chosen(entries []queueEntry) int {
	n := 0
	for _, e := range entries {
		if w.selected[e.key] {
			n++
		}
	}
	return n
}

func (w *queueWindow) all(entries []queueEntry) bool {
	return len(entries) > 0 && w.chosen(entries) == len(entries)
}

func (w *queueWindow) toggle(key string) {
	if w.selected[key] {
		delete(w.selected, key)
	} else {
		w.selected[key] = true
	}
}

func (w *queueWindow) selectAll(entries []queueEntry) {
	all := w.all(entries)
	w.selected = make(map[string]bool, len(entries))
	if !all {
		for _, e := range entries {
			w.selected[e.key] = true
		}
	}
}

// queueEntries lists q as its window shows it: the job running, those
// waiting, then those that failed.
func queueEntries[T any, K jobKey[T]](q *jobQueue[T, K], show func(T) queueEntry) []queueEntry {
	var out []queueEntry
	entry := func(it T) queueEntry {
		e := show(it)
		e.key = q.key(it)
		return e
	}
	if it, ok := q.current(); ok {
		e := entry(it)
		e.active, e.done, e.size = true, q.done, q.size
		out = append(out, e)
	}
	for i, it := range q.waiting {
		e := entry(it)
		e.pos = i + 1
		out = append(out, e)
	}
	for _, f := range q.failed {
		e := entry(f.item)
		e.failed = f.reason
		out = append(out, e)
	}
	return out
}

// dropChosen takes the songs chosen in w out of q, stops the running one if
// it was chosen, and says how many went.
func dropChosen[T any, K jobKey[T]](q *jobQueue[T, K], w *queueWindow, stop func()) int {
	n, running := q.drop(w.selected)
	if running {
		n++
		stop()
	}
	w.selected = map[string]bool{}
	return n
}

// The download queue.

func (a *app) downloadQueueCount() int { return a.dl.queue.count() }

func (a *app) openDownloadQueue() {
	a.dl.view.reset()
	a.redraw()
}

func (a *app) downloadQueueEntries() []queueEntry {
	return queueEntries(&a.dl.queue, func(tr netease.Track) queueEntry {
		return queueEntry{title: tr.Name, sub: tr.ArtistNames(), cover: tr.Album.PicURL}
	})
}

// cancelSelectedDownloads takes the chosen songs out of the queue, cancels
// the one downloading if it was chosen, and forgets the chosen ones that
// failed.
func (a *app) cancelSelectedDownloads() {
	if len(a.dl.view.selected) == 0 {
		return
	}
	if n := dropChosen(&a.dl.queue, &a.dl.view, a.cancelDownload); n > 0 {
		a.toast = fmt.Sprintf("已取消 %d 项下载", n)
	}
	a.saveDownloadQueue()
	a.redraw()
}

func (a *app) clearDownloadQueue() {
	a.dl.view.selected = map[string]bool{}
	if a.dl.queue.clear() {
		a.cancelDownload()
	}
	a.toast = "已清空下载队列"
	a.saveDownloadQueue()
	a.redraw()
}

// removeDownload takes one song out of the queue, cancels it while it is
// the one downloading, or forgets it once it failed.
func (a *app) removeDownload(id int64) {
	key := strconv.FormatInt(id, 10)
	delete(a.dl.view.selected, key)
	tr, how := a.dl.queue.remove(key)
	switch how {
	case wasRunning:
		a.cancelDownload()
		return
	case wasWaiting:
		a.toast = "已从下载队列移除：" + tr.Name
	}
	a.saveDownloadQueue()
	a.redraw()
}

func songID(key string) int64 {
	id, _ := strconv.ParseInt(key, 10, 64)
	return id
}

// downloadQueueDialog is the queue's own window.
func (a *app) downloadQueueDialog() {
	a.queueDialog(&a.dl.view, a.downloadQueueEntries(), len(a.dl.queue.waiting), len(a.dl.queue.failed), queueSpec{
		id: "download-queue", keys: "dq", title: "下载队列", verb: "下载", noun: "队列",
		icon: iconDownload, cancelChosen: "取消所选下载",
		retry:    func(key string) { a.retryDownloads(songID(key)) },
		retryAll: func() { a.retryDownloads() },
		remove:   func(key string) { a.removeDownload(songID(key)) },
		cancel:   a.cancelSelectedDownloads,
		clear:    a.clearDownloadQueue,
	})
}

// The upload list.

// uploadQueueCount is the songs going up, waiting, and failed.
func (a *app) uploadQueueCount() int {
	return a.up.queue.count() + len(a.up.queue.failed)
}

func (a *app) openUploadQueue() {
	a.up.view.reset()
	a.redraw()
}

func (a *app) uploadQueueEntries() []queueEntry {
	return queueEntries(&a.up.queue, func(u cloudUpload) queueEntry {
		sub := u.Artist
		if sub == "" {
			sub = sizeText(u.Size)
		}
		return queueEntry{title: u.name(), sub: sub}
	})
}

// cancelSelectedUploads takes the chosen songs out of the queue, cancels the
// one going up if it was chosen, and forgets the chosen ones that failed.
func (a *app) cancelSelectedUploads() {
	if len(a.up.view.selected) == 0 {
		return
	}
	if n := dropChosen(&a.up.queue, &a.up.view, a.cancelUpload); n > 0 {
		a.toast = fmt.Sprintf("已取消 %d 项上传", n)
	}
	a.saveUploadQueue()
	a.redraw()
}

func (a *app) clearUploadQueue() {
	a.up.view.selected = map[string]bool{}
	if a.up.queue.clear() {
		a.cancelUpload()
	}
	a.toast = "已清空上传列表"
	a.saveUploadQueue()
	a.redraw()
}

// removeUpload takes the song of key, its uploadKey, out of the queue,
// cancels it while it goes up, or forgets it once it failed.
func (a *app) removeUpload(key string) {
	delete(a.up.view.selected, key)
	u, how := a.up.queue.remove(key)
	switch how {
	case wasRunning:
		a.cancelUpload()
		return
	case wasWaiting:
		a.toast = "已从上传列表移除：" + u.name()
	}
	a.saveUploadQueue()
	a.redraw()
}

// uploadQueueDialog is the upload list's own window.
func (a *app) uploadQueueDialog() {
	a.queueDialog(&a.up.view, a.uploadQueueEntries(), len(a.up.queue.waiting), len(a.up.queue.failed), queueSpec{
		id: "upload-queue", keys: "uq", title: "上传列表", verb: "上传", noun: "列表",
		icon: iconUpload, cancelChosen: "取消所选", preparing: true,
		add:      a.pickUploads,
		retry:    func(key string) { a.retryUploads(key) },
		retryAll: func() { a.retryUploads() },
		remove:   a.removeUpload,
		cancel:   a.cancelSelectedUploads,
		clear:    a.clearUploadQueue,
	})
}

// queueDialog is a queue's window.
func (a *app) queueDialog(q *queueWindow, entries []queueEntry, waiting, failed int, spec queueSpec) {
	c := ui.Current()
	if !q.open {
		return
	}
	ink := a.inkOn(false)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	active := 0
	if len(entries) > 0 && entries[0].active {
		active = 1
	}
	sub := fmt.Sprintf("正在%s %d 首 · 等待 %d 首", spec.verb, active, waiting)
	if active == 0 {
		sub = fmt.Sprintf("等待%s %d 首", spec.verb, waiting)
	}
	if failed > 0 {
		sub += fmt.Sprintf(" · 失败 %d 首", failed)
	}
	if len(entries) == 0 {
		sub = "当前没有" + spec.verb + "任务"
	}
	a.dialog(spec.id, 0.35, &q.open, func(panel ui.Element) {
		// As tall as what it lists, up to what the window has room for:
		// three songs are not lost in a tall empty pane.
		tall := min(560, h-80)
		panel.Style(s.Width(min(680, w-80))).Style(s.Height(min(tall, max(300, 170+float32(len(entries))*66)))).Style(s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(ink, spec.title, sub, func() { q.open = false })
			fill, edge := a.cardColors()
			// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(edge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
			list := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Margin(0, 28), s.Radius(20), s.Background(fill), s.BorderWidth(0.5), s.BorderColor(edge), s.Overflow(s.Clip))
			list.Children(func() {
				if len(entries) == 0 {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
						// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(spec.icon).Style(s.Width(26), s.Height(26), s.TextColor(ink.faint))
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(spec.title+"是空的").Style(s.FontSize(13), s.TextColor(ink.muted))
					})
					return
				}
				// A song taken off the list, or done, leaves where it was,
				// those after it closing up (list_leave.go).
				list := "jobs:" + spec.id
				keys := make([]any, len(entries))
				for i, e := range entries {
					keys[i] = e.key
				}
				leaving := a.keyedRowsLeaving(list, spec.id, keys, func(i int) any { return entries[i] }, 10)
				for _, l := range leaving {
					e := l.item.(queueEntry)
					l.draw = func() { a.queueRow(q, &spec, e, -1) }
				}
				now := c.Now()
				rows := make([]int, len(entries)+len(leaving))
				for i := range rows {
					rows[i] = i
				}
				built := ui.List(rows, func(n int) any {
					return leaveKeyOf(leaving, n, func(i int) any { return entries[i].key })
				}, func(n int, _ ui.ListRow) {
					i, gone := leaveRow(leaving, n)
					if gone != nil {
						a.leaveGhost(leaving, gone, 0)
						return
					}
					row := ui.Column().Key(entries[i].key)
					if y := a.leaveShift(leaving, i, 0, now); y > 0 {
						row.Style(s.Translate(0, y))
					}
					row.Children(func() { a.queueRow(q, &spec, entries[i], i) })
					a.keyedRowLaid(list, entries[i].key, row.LayoutBounds().H)
				})
				q.list = built
				built.Key(spec.id+"-list").Style(s.Grow(1), s.Padding(6))
			})
			chosen := q.chosen(entries)
			dialogFooter(func() {
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("共 %d 项，已选 %d 项", len(entries), chosen).Style(s.FontSize(12), s.TextColor(ink.muted), s.Grow(1))
				if spec.add != nil {
					settingButton(ink, "添加音乐", spec.icon, false, false).OnClick(func() { spec.add() })
				}
				if failed > 0 {
					settingButton(ink, "全部重试", iconReload, false, false).OnClick(func() { spec.retryAll() })
				}
				label := "全选"
				if q.all(entries) {
					label = "取消全选"
				}
				settingButton(ink, label, nil, len(entries) == 0, false).OnClick(func() {
					q.selectAll(entries)
					a.redraw()
				})
				settingButton(ink, spec.cancelChosen, nil, chosen == 0, true).OnClick(func() {
					spec.cancel()
				})
				settingButton(ink, "全部取消", nil, len(entries) == 0, true).OnClick(func() {
					spec.clear()
				})
			})
		})
	})
}

func (a *app) queueRow(q *queueWindow, spec *queueSpec, e queueEntry, i int) {
	pal, ink := a.pal, a.inkOn(false)
	chosen := ui.NewSignal(q.selected[e.key])
	row := ui.CheckboxBase(chosen).Key(i).Style(s.Height(62), s.Padding(0, 12, 0, 12), s.Gap(12), s.Radius(14), s.Align(s.Center),
		s.Hover(s.Background(pal.hover)), ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).FocusRing(false).Label(e.title)
	row.Style(s.When(chosen.Get, s.Background(pal.accent.Alpha(0.12))))
	row.OnChange(func() {
		q.selected[e.key] = chosen.Get()
		a.redraw()
	})
	row.Children(func() {
		ui.Show(chosen.Get, func() { a.batchCheck(true) }, func() { a.batchCheck(false) })
		if e.cover != "" {
			a.cover(e.cover, 96, 36, 8).Style(s.NoShrink(true))
		} else {
			// TODO(mygo 1.0): .Background(pal.press) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(8), s.Background(pal.press), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconNote).Style(s.Width(16), s.Height(16), s.TextColor(ink.faint))
			})
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(e.title).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(e.sub).Style(s.FontSize(11.5), s.TextColor(ink.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
				status, color := fmt.Sprintf("等待中 · 第 %d 位", e.pos), ink.faint
				switch {
				case e.failed != "":
					status, color = spec.verb+"失败 · "+e.failed, pal.accent
				case e.active && spec.preparing && e.done == 0:
					status = "正在准备…"
				case e.active:
					status = "正在" + spec.verb + " · " + sizeText(e.done)
					if e.size > 0 {
						status += " / " + sizeText(e.size)
					}
				}
				// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(status).Style(s.FontSize(10.5), s.TextColor(color), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.MaxWidth(260))
			})
			if e.active {
				share := float32(0)
				if e.size > 0 {
					share = min(float32(e.done)/float32(e.size), 1)
				}
				// TODO(mygo 1.0): .Background(pal.press) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				bar := ui.Box().Style(s.Grow(1), s.MinWidth(40), s.Height(4), s.Radius(4), s.Background(pal.press))
				bar.Draw(func(p *ui.Painter, r ui.Rect) {
					if share > 0 {
						p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * share, H: r.H}, pal.accent, 4)
					}
				})
			}
		})
		if e.failed != "" {
			iconButton(iconReload, 13, ink.muted, "重新"+spec.verb).OnClick(func() {
				spec.retry(e.key)
			})
		}
		label := "移出" + spec.noun
		switch {
		case e.active:
			label = "取消" + spec.verb
		case e.failed != "":
			label = "不再" + spec.verb
		}
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(iconX, 13, ink.muted, label).OnClick(func() {
			spec.remove(e.key)
		})
	})
}
