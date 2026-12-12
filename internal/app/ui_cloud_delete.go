package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// deleteCloud deletes files from the cloud drive; tests replace it.
var deleteCloud = netease.CloudDelete

// cloudDelete is the dialog that asks before songs leave the cloud drive
// for good (#75): from a song's menu on the drive's page, or its batch.
type cloudDelete struct {
	open   *ui.Signal[bool]
	tracks []netease.Track
	size   int64            // the bytes of their files
	busy   *ui.Signal[bool] // NetEase is deleting them, which the footer follows
}

// confirmCloudDelete asks before the files of tracks, those of them in the
// drive, are deleted from it.
func (a *app) confirmCloudDelete(tracks []netease.Track) {
	// As in confirmDownload: the dialog's signal is kept.
	open := a.cloud.deletion.open
	if open == nil {
		open = ui.NewSignal(true)
	} else {
		open.Set(true)
	}
	d := cloudDelete{open: open, busy: ui.NewSignal(false)}
	for _, tr := range tracks {
		if id, size := a.cloud.drive.File(tr); id != 0 {
			d.tracks = append(d.tracks, tr)
			d.size += size
		}
	}
	if len(d.tracks) == 0 {
		a.toast.Set("选中的歌曲不在音乐云盘里")
		a.redraw()
		return
	}
	a.cloud.deletion = d
	a.redraw()
}

// cloudDeleteConfirmed deletes the songs the dialog names. The dialog
// stays, its button busy, until NetEase answers.
func (a *app) cloudDeleteConfirmed() {
	d := &a.cloud.deletion
	if d.busy.Peek() || len(d.tracks) == 0 {
		return
	}
	drive := a.cloud.drive
	ids := make([]int64, 0, len(d.tracks))
	for _, tr := range d.tracks {
		if id, _ := drive.File(tr); id != 0 {
			ids = append(ids, id)
		}
	}
	d.busy.Set(true)
	gen := a.accountGen
	go func() {
		done, err := deleteCloud(ids)
		a.post(func() {
			if a.accountGen != gen {
				return
			}
			d.busy.Set(false)
			if err != nil {
				a.toast.Set("删除失败，请稍后再试")
				a.redraw()
				return
			}
			d.open.Set(false)
			if a.cloud.drive == drive {
				drive.Remove(done)
			}
			a.batch = batchSelection{}
			a.batchMoved()
			switch n := len(done); {
			case n == 0:
				a.toast.Set("云盘没有删除这些歌曲，请稍后再试")
			case n < len(ids):
				a.toast.Set(fmt.Sprintf("已从云盘删除 %d 首，%d 首未删除", n, len(ids)-n))
			default:
				a.toast.Set(fmt.Sprintf("已从云盘删除 %d 首", n))
			}
			// What the drive holds now, its space too, as NetEase counts it.
			a.loadCloud(true)
			a.redraw()
		})
	}()
	a.redraw()
}

func (a *app) cloudDeleteDialog() {
	d := &a.cloud.deletion
	if d.open == nil {
		d.open = ui.NewSignal(false)
	}
	a.dialog("cloud-delete", 0.35, d.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Style(s.Width(420)).Style(s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		if d.busy == nil {
			d.busy = ui.NewSignal(false)
		}
		// The footer made again as the delete goes, busy and all.
		ui.DynamicOn(d.busy.Get, func(bool) { a.cloudDeleteBody(panel, ink) })
	})
}

func (a *app) cloudDeleteBody(panel ui.Element, ink paneInk) {
	d := &a.cloud.deletion
	panel.Children(func() {
		body := fmt.Sprintf("确定从音乐云盘删除选中的 %d 首吗？", len(d.tracks))
		if len(d.tracks) == 1 {
			body = fmt.Sprintf("确定从音乐云盘删除“%s”吗？", d.tracks[0].Name)
		}
		body += "云盘里的文件会被永久删除，无法恢复"
		if d.size > 0 {
			body += "，共 " + cloudBytes(d.size)
		}
		body += "。"
		dialogHeader(ink, "从云盘删除", body, func() {
			if !d.busy.Peek() {
				d.open.Set(false)
			}
		})
		dialogFooter(func() {
			settingButton(ink, "取消", nil, d.busy.Peek(), false).OnClick(func() {
				if !d.busy.Peek() {
					d.open.Set(false)
				}
			})
			label := "删除"
			if d.busy.Peek() {
				label = "正在删除…"
			}
			dangerButton(label, iconTrash, d.busy.Peek()).OnClick(func() {
				a.cloudDeleteConfirmed()
			})
		})
	})
}

// cloudBytes says a size as the drive's usage does.
func cloudBytes(n int64) string {
	if n < 1<<30 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}
