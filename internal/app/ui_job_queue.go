package app

import (
	"fmt"
	"slices"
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
	open     *ui.Signal[bool]
	selected map[string]bool // by the queue's key
	// The view is made once: what the window shows follows these. shown is
	// open, listed what it lists, and sel counts the changes to selected;
	// the fields beside them are what the rest of the app reads as values.
	shown  *ui.Signal[bool]
	listed *ui.Signal[[]queueEntry]
	sel    *ui.Signal[int]
	list   *ui.ListElement[queueRowItem, string]
}

// openSignal is whether the window shows, as the view follows it: the
// open state itself.
func (w *queueWindow) openSignal() *ui.Signal[bool] { return w.open }

// entries is what the window lists, as the view follows it.
func (w *queueWindow) entries() *ui.Signal[[]queueEntry] {
	if w.listed == nil {
		w.listed = ui.NewSignalFunc([]queueEntry(nil), slices.Equal)
	}
	return w.listed
}

// selection counts the changes to what is chosen, for the view to follow.
func (w *queueWindow) selection() *ui.Signal[int] {
	if w.sel == nil {
		w.sel = ui.NewSignal(0)
	}
	return w.sel
}

// changed says that what is chosen changed.
func (w *queueWindow) changed() {
	w.selection().Update(func(n int) int { return n + 1 })
}

// reset opens the window on entries, with nothing chosen.
func (w *queueWindow) reset(entries []queueEntry) {
	w.open.Set(true)
	w.selected = map[string]bool{}
	w.openSignal().Set(true)
	w.entries().Set(entries)
	w.changed()
}

// setOpen opens or closes the window.
func (w *queueWindow) setOpen(open bool) {
	w.open.Set(open)
	w.openSignal().Set(open)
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

func (w *queueWindow) selectAll(entries []queueEntry) {
	all := w.all(entries)
	w.selected = make(map[string]bool, len(entries))
	if !all {
		for _, e := range entries {
			w.selected[e.key] = true
		}
	}
	w.changed()
}

// clearSelected forgets what is chosen.
func (w *queueWindow) clearSelected() {
	w.selected = map[string]bool{}
	w.changed()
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

// queueRowItem is one row of the window's list: its entry, and whether it is
// chosen.
type queueRowItem struct {
	entry  queueEntry
	chosen bool
}

// queueHead is what a window says of its queue: how many run, wait, failed.
type queueHead struct{ active, waiting, failed int }

// headOf counts the entries of a window.
func headOf(entries []queueEntry) queueHead {
	var h queueHead
	for _, e := range entries {
		switch {
		case e.failed != "":
			h.failed++
		case e.active:
			h.active++
		case e.pos > 0:
			h.waiting++
		}
	}
	return h
}

// sub is the line under the window's title.
func (h queueHead) sub(spec queueSpec) string {
	sub := fmt.Sprintf("正在%s %d 首 · 等待 %d 首", spec.verb, h.active, h.waiting)
	if h.active == 0 {
		sub = fmt.Sprintf("等待%s %d 首", spec.verb, h.waiting)
	}
	if h.failed > 0 {
		sub += fmt.Sprintf(" · 失败 %d 首", h.failed)
	}
	if h.active+h.waiting+h.failed == 0 {
		sub = "当前没有" + spec.verb + "任务"
	}
	return sub
}

// queueFoot is what a window's foot says and offers: its rows, how many are
// chosen, and how many failed.
type queueFoot struct {
	n      int
	chosen int
	failed int
	all    bool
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
	w.clearSelected()
	return n
}

// The download queue.

func (a *app) downloadQueueCount() int { return a.dl.queue.count() }

func (a *app) openDownloadQueue() {
	a.dl.view.reset(a.downloadQueueEntries())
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
		a.toast.Set(fmt.Sprintf("已取消 %d 项下载", n))
	}
	a.saveDownloadQueue()
	a.redraw()
}

func (a *app) clearDownloadQueue() {
	a.dl.view.clearSelected()
	if a.dl.queue.clear() {
		a.cancelDownload()
	}
	a.toast.Set("已清空下载队列")
	a.saveDownloadQueue()
	a.redraw()
}

// removeDownload takes one song out of the queue, cancels it while it is
// the one downloading, or forgets it once it failed.
func (a *app) removeDownload(id int64) {
	key := strconv.FormatInt(id, 10)
	delete(a.dl.view.selected, key)
	a.dl.view.changed()
	tr, how := a.dl.queue.remove(key)
	switch how {
	case wasRunning:
		a.cancelDownload()
		return
	case wasWaiting:
		a.toast.Set("已从下载队列移除：" + tr.Name)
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
	a.queueDialog(&a.dl.view, a.downloadQueueEntries, queueSpec{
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
	a.up.view.reset(a.uploadQueueEntries())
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
		a.toast.Set(fmt.Sprintf("已取消 %d 项上传", n))
	}
	a.saveUploadQueue()
	a.redraw()
}

func (a *app) clearUploadQueue() {
	a.up.view.clearSelected()
	if a.up.queue.clear() {
		a.cancelUpload()
	}
	a.toast.Set("已清空上传列表")
	a.saveUploadQueue()
	a.redraw()
}

// removeUpload takes the song of key, its uploadKey, out of the queue,
// cancels it while it goes up, or forgets it once it failed.
func (a *app) removeUpload(key string) {
	delete(a.up.view.selected, key)
	a.up.view.changed()
	u, how := a.up.queue.remove(key)
	switch how {
	case wasRunning:
		a.cancelUpload()
		return
	case wasWaiting:
		a.toast.Set("已从上传列表移除：" + u.name())
	}
	a.saveUploadQueue()
	a.redraw()
}

// uploadQueueDialog is the upload list's own window.
func (a *app) uploadQueueDialog() {
	a.queueDialog(&a.up.view, a.uploadQueueEntries, queueSpec{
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

// queueDialog is a queue's window, following the queue while it shows.
func (a *app) queueDialog(q *queueWindow, entries func() []queueEntry, spec queueSpec) {
	c := ui.Current()
	if q.open == nil {
		// Made with the window, which may not have opened yet.
		q.open = ui.NewSignal(false)
	}
	open, listed, sel := q.openSignal(), q.entries(), q.selection()
	ui.Show(open.Get, func() {
		// The queue is read frame by frame while the window shows: its rows,
		// the song arriving and how far, follow it.
		ui.OnFrame(func(ui.Frame) bool {
			if !q.open.Get() {
				open.Set(false)
				return false
			}
			listed.Set(entries())
			return true
		})
		ink := a.inkOn(false)
		size := c.Size()
		if q.open == nil {
			q.open = ui.NewSignal(false)
		}
		a.dialog(spec.id, 0.35, q.open, func(panel ui.Element) {
			// As tall as what it lists, up to what the window has room for:
			// three songs are not lost in a tall empty pane.
			panel.Style(
				s.Width(func() float32 { return min(680, size.Get().Width-80) }),
				s.Height(func() float32 {
					tall := min(560, size.Get().Height-80)
					return min(tall, max(300, 170+float32(len(listed.Get()))*66))
				}),
				s.TextColor(ink.text),
			)
			a.dialogPane(panel, 26, false)
			panel.Children(func() {
				ui.DynamicOn(func() queueHead { return headOf(listed.Get()) }, func(h queueHead) {
					dialogHeader(ink, spec.title, h.sub(spec), func() { q.setOpen(false) })
				})
				fill, edge := a.cardColors()
				box := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Margin(0, 28), s.Radius(20), s.Background(fill), s.BorderWidth(0.5), s.BorderColor(edge), s.Overflow(s.Clip))
				box.Children(func() {
					ui.Show(func() bool { return len(listed.Get()) == 0 }, func() {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
							ui.Icon(spec.icon).Style(s.Width(26), s.Height(26), s.TextColor(ink.faint))
							ui.Text(spec.title+"是空的").Style(s.FontSize(13), s.TextColor(ink.muted))
						})
					}, func() {
						rows := ui.NewMemoFunc(func() []queueRowItem {
							es := listed.Get()
							sel.Get()
							out := make([]queueRowItem, len(es))
							for i, e := range es {
								out[i] = queueRowItem{entry: e, chosen: q.selected[e.key]}
							}
							return out
						}, slices.Equal)
						list := ui.List(rows, func(it queueRowItem) string { return it.entry.key }, func(it queueRowItem, _ ui.ListRow) {
							a.queueRow(q, &spec, it)
						})
						q.list = list
						list.MoveAnimation(ui.Snappy).Style(s.Grow(1), s.Padding(6)).Key(spec.id + "-list")
					})
				})
				ui.DynamicOn(func() queueFoot {
					es := listed.Get()
					sel.Get()
					return queueFoot{n: len(es), chosen: q.chosen(es), failed: headOf(es).failed, all: q.all(es)}
				}, func(f queueFoot) {
					dialogFooter(func() {
						ui.Textf("共 %d 项，已选 %d 项", f.n, f.chosen).Style(s.FontSize(12), s.TextColor(ink.muted), s.Grow(1))
						if spec.add != nil {
							settingButton(ink, "添加音乐", spec.icon, false, false).Key(spec.keys + "-add").OnClick(func() { spec.add() })
						}
						if f.failed > 0 {
							settingButton(ink, "全部重试", iconReload, false, false).Key(spec.keys + "-retry").OnClick(func() { spec.retryAll() })
						}
						label := "全选"
						if f.all {
							label = "取消全选"
						}
						settingButton(ink, label, nil, f.n == 0, false).Key(spec.keys + "-all").OnClick(func() {
							q.selectAll(listed.Peek())
						})
						settingButton(ink, spec.cancelChosen, nil, f.chosen == 0, true).Key(spec.keys + "-cancel").OnClick(func() {
							spec.cancel()
						})
						settingButton(ink, "全部取消", nil, f.n == 0, true).Key(spec.keys + "-clear").OnClick(func() {
							spec.clear()
						})
					})
				})
			})
		})
	})
}

func (a *app) queueRow(q *queueWindow, spec *queueSpec, it queueRowItem) {
	e := it.entry
	pal, ink := a.pal, a.inkOn(false)
	chosen := ui.NewSignal(it.chosen)
	row := ui.CheckboxBase(chosen).Style(s.Height(62), s.Padding(0, 12, 0, 12), s.Gap(12), s.Radius(14), s.Align(s.Center),
		s.Hover(s.Background(pal.hover)), ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).FocusRing(false).Label(e.title)
	row.Style(s.When(chosen.Get, s.Background(pal.accent.Alpha(0.12))))
	row.OnChange(func() {
		q.selected[e.key] = chosen.Get()
		q.changed()
		a.redraw()
	})
	row.Children(func() {
		ui.Show(chosen.Get, func() { a.batchCheck(true) }, func() { a.batchCheck(false) })
		if e.cover != "" {
			a.cover(e.cover, 96, 36, 8).Style(s.NoShrink(true))
		} else {
			ui.Row().Style(s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(8), s.Background(pal.press), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconNote).Style(s.Width(16), s.Height(16), s.TextColor(ink.faint))
			})
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(e.title).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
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
				ui.Text(status).Style(s.FontSize(10.5), s.TextColor(color), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.MaxWidth(260))
			})
			if e.active {
				share := float32(0)
				if e.size > 0 {
					share = min(float32(e.done)/float32(e.size), 1)
				}
				bar := ui.Box().Style(s.Grow(1), s.MinWidth(40), s.Height(4), s.Radius(4), s.Background(pal.press))
				bar.Draw(func(p *ui.Painter, r ui.Rect) {
					if share > 0 {
						p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * share, H: r.H}, pal.accent, 4)
					}
				})
			}
		})
		if e.failed != "" {
			iconButton(iconReload, 13, ink.muted, "重新"+spec.verb).Key("retry").OnClick(func() {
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
		iconButton(iconX, 13, ink.muted, label).Key("remove").OnClick(func() {
			spec.remove(e.key)
		})
	})
}
