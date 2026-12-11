package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
)

type downloadDelete struct {
	open  *ui.Signal[bool]
	track netease.Track
	path  string
	items []download.Item
}

// confirmDeleteDownload asks before a file the listener downloaded leaves
// the disk. A file playing is left until another song is chosen.
func (a *app) confirmDeleteDownload(tr netease.Track) {
	path := tr.LocalPath
	if path == "" {
		a.loadDownloads(false)
		for _, it := range a.dl.items {
			if it.Track.ID == tr.ID {
				path = it.Path
				break
			}
		}
	}
	if path == "" {
		a.toast.Set("没有找到这首歌的本地文件")
		a.redraw()
		return
	}
	if cur := a.pl.Current(); cur != nil && cur.LocalPath != "" && downloadPathKey(cur.LocalPath) == downloadPathKey(path) {
		a.toast.Set("这首歌正在播放，请先切歌再删除")
		a.redraw()
		return
	}
	a.openDeletion()
	a.dl.deletion.track, a.dl.deletion.path = tr, path
	a.redraw()
}

func (a *app) confirmDeleteSelectedDownloads() {
	items := a.downloadBatchItems()
	if len(items) == 0 {
		return
	}
	a.openDeletion()
	a.dl.deletion.items = items
	a.redraw()
}

// openDeletion shows the dialog that asks to delete downloads, keeping its
// open signal: the view follows the one it first made.
func (a *app) openDeletion() {
	if a.dl.deletion.open == nil {
		a.dl.deletion.open = ui.NewSignal(false)
	}
	a.dl.deletion.open.Set(true)
}

func (a *app) deleteDownload() {
	d := &a.dl.deletion
	if len(d.items) > 0 {
		a.deleteDownloadItems(d.items)
		return
	}
	if d.path == "" {
		d.open.Set(false)
		return
	}
	if err := removeDownload(d.path); err != nil {
		a.toast.Set("无法删除本地文件，请先切歌后再试")
		a.redraw()
		return
	}
	a.dropEmptyDownloadDirs(d.path)
	keep := a.dl.items[:0]
	for _, it := range a.dl.items {
		if it.Track.ID != d.track.ID && downloadPathKey(it.Path) != downloadPathKey(d.path) {
			keep = append(keep, it)
		}
	}
	a.dl.items = keep
	a.noteDownloads()
	if err := a.saveDownloads(); err != nil {
		a.toast.Set("已删除文件，但下载记录没有保存")
	} else {
		a.toast.Set("已从本地删除：" + d.track.Name)
	}
	d.open.Set(false)
	a.redraw()
}

// deleteDownloadItems deletes the chosen files, keeping one that is playing
// and any one the file system refuses. Its index entries go with the files.
func (a *app) deleteDownloadItems(items []download.Item) {
	d := &a.dl.deletion
	removed := map[string]bool{}
	failed := 0
	playing := a.pl.Current()
	for _, it := range items {
		if playing != nil && playing.LocalPath != "" && downloadPathKey(playing.LocalPath) == downloadPathKey(it.Path) {
			failed++
			continue
		}
		if err := removeDownload(it.Path); err != nil {
			failed++
			continue
		}
		a.dropEmptyDownloadDirs(it.Path)
		removed[downloadPathKey(it.Path)] = true
	}
	keep := a.dl.items[:0]
	for _, it := range a.dl.items {
		if !removed[downloadPathKey(it.Path)] {
			keep = append(keep, it)
		}
	}
	a.dl.items = keep
	a.noteDownloads()
	n := len(removed)
	if err := a.saveDownloads(); err != nil {
		a.toast.Set(fmt.Sprintf("已删除 %d 首，但下载记录没有保存", n))
	} else if failed > 0 {
		a.toast.Set(fmt.Sprintf("已删除 %d 首，%d 首未删除", n, failed))
	} else {
		a.toast.Set(fmt.Sprintf("已从本地删除 %d 首", n))
	}
	a.batch = batchSelection{}
	a.batchMoved()
	d.open.Set(false)
	a.redraw()
}

func (a *app) downloadDeleteDialog() {
	d := &a.dl.deletion
	if d.open == nil {
		d.open = ui.NewSignal(false)
	}
	a.dialog("download-delete", 0.35, d.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Style(s.Width(400)).Style(s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			body := fmt.Sprintf("确定删除“%s”的本地文件吗？删除后需要重新下载。", d.track.Name)
			if len(d.items) > 0 {
				body = fmt.Sprintf("确定删除选中的 %d 首本地文件吗？删除后需要重新下载。", len(d.items))
			}
			dialogHeader(ink, "从本地删除", body, func() { d.open.Set(false) })
			dialogFooter(func() {
				// TODO(mygo 1.0): this handler changes d.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
				settingButton(ink, "取消", nil, false, false).OnClick(func() {
					d.open.Set(false)
				})
				// TODO(mygo 1.0): dangerButton no longer takes a context: give the key to the element it makes with .Key
				dangerButton("删除", iconTrash, false).OnClick(func() {
					a.deleteDownload()
				})
			})
		})
	})
}
