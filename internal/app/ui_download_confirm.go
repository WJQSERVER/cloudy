package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// downloadConfirm is the dialog a batch's 下载 opens (#86), and an album's: how many of the
// chosen songs are on the disk already and how many are not, and the ones
// that will be queued, those already downloaded left out.
type downloadConfirm struct {
	open *ui.Signal[bool]
	// album is the name of the album it downloads, "" for a batch.
	album string
	// fresh is what 下载 queues: the chosen songs not downloaded, not
	// waiting in the queue and allowed to download.
	fresh []netease.Track
	// chosen counts the songs chosen; have those downloaded; pending those
	// in the queue already; locked those NetEase lets no one download.
	chosen, have, pending, locked int
}

// confirmBatchDownload sorts the chosen songs and asks before queueing the
// ones not downloaded. The choice stays until the listener confirms, so a
// cancel leaves the batch as it was.
func (a *app) confirmBatchDownload(chosen []netease.Track) {
	a.confirmDownload(chosen, "")
}

// confirmDownload asks before queueing chosen, the songs of a batch, or
// those of album.
func (a *app) confirmDownload(chosen []netease.Track, album string) {
	if len(chosen) == 0 {
		return
	}
	a.loadDownloads(false)
	// The dialog's open signal is kept: the view subscribed to it
	// when it was made, and a fresh one would never be seen to open.
	open := a.dl.confirm.open
	if open == nil {
		open = ui.NewSignal(true)
	} else {
		open.Set(true)
	}
	d := downloadConfirm{open: open, chosen: len(chosen), album: album}
	for _, tr := range chosen {
		switch {
		case tr.LocalPath != "" || a.downloaded(tr.ID):
			d.have++
		case a.downloadPending(tr.ID):
			d.pending++
		case tr.ProgramID != 0 || !tr.Playable():
			d.locked++
		default:
			d.fresh = append(d.fresh, tr)
		}
	}
	a.dl.confirm = d
	a.redraw()
}

// downloadConfirmed queues the songs the dialog named and ends the batch.
func (a *app) downloadConfirmed() {
	d := &a.dl.confirm
	// What it says stays as it fades out: the next open sorts anew.
	d.open.Set(false)
	if d.album == "" {
		a.batch = batchSelection{}
		a.batchMoved()
	}
	a.downloadAll(d.fresh)
}

// downloadConfirmNote says what of the songs not downloaded is skipped
// all the same: those queued already, and those without the right.
func downloadConfirmNote(d *downloadConfirm) string {
	switch {
	case d.pending > 0 && d.locked > 0:
		return fmt.Sprintf("未下载的歌里有 %d 首已在下载队列，%d 首暂时没有下载权限，也会跳过。", d.pending, d.locked)
	case d.pending > 0:
		return fmt.Sprintf("未下载的歌里有 %d 首已在下载队列，不会重复加入。", d.pending)
	case d.locked > 0:
		return fmt.Sprintf("未下载的歌里有 %d 首暂时没有下载权限，会跳过。", d.locked)
	}
	return ""
}

func (a *app) downloadConfirmDialog() {
	d := &a.dl.confirm
	if d.open == nil {
		d.open = ui.NewSignal(false)
	}
	a.dialog("download-confirm", 0.35, d.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Style(s.Width(420)).Style(s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			n := len(d.fresh)
			title, sub := "下载选中的歌曲", fmt.Sprintf("选中了 %d 首歌", d.chosen)
			if d.album != "" {
				title, sub = "下载整张专辑", fmt.Sprintf("《%s》共 %d 首歌", d.album, d.chosen)
			}
			switch {
			case n == 0 && d.have == d.chosen:
				sub += "，都已经下载过了。"
			case n == 0:
				sub += "，没有需要下载的歌曲。"
			case d.have > 0:
				sub += "，已下载的会自动剔除，只下载未下载的。"
			default:
				sub += "，都还没有下载。"
			}
			dialogHeader(ink, title, sub, func() { d.open.Set(false) })
			ui.Row().Style(s.Gap(10), s.Padding(0, 28, 0, 28)).Children(func() {
				// TODO(mygo 1.0): downloadConfirmStat no longer takes a context: give the key to the element it makes with .Key
				downloadConfirmStat(ink, "已下载", d.have, ink.muted)
				// TODO(mygo 1.0): downloadConfirmStat no longer takes a context: give the key to the element it makes with .Key
				downloadConfirmStat(ink, "未下载", d.chosen-d.have, a.pal.accent)
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if note := downloadConfirmNote(d); note != "" {
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(note).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.LineHeight(1.4), s.Padding(12, 28, 0, 28))
			}
			dialogFooter(func() {
				if n == 0 {
					// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
					primaryButton("知道了", nil, a.pal, false).OnClick(func() {
						d.open.Set(false)
					})
					return
				}
				// TODO(mygo 1.0): this handler changes d.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
				settingButton(ink, "取消", nil, false, false).OnClick(func() {
					d.open.Set(false)
				})
				// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
				primaryButton(fmt.Sprintf("下载 %d 首", n), iconDownload, a.pal, false).OnClick(func() {
					a.downloadConfirmed()
				})
			})
		})
	})
}

// downloadConfirmStat is one count of the dialog: the number large, what
// it counts under it.
func downloadConfirmStat(ink paneInk, label string, n int, tone s.Color) {
	// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Grow(1), s.Basis(0), s.Gap(2), s.Padding(12, 16, 12, 16), s.Radius(14), s.Background(ink.hover)).Children(func() {
		ui.Textf("%d", n).Style(s.FontSize(24), s.FontWeight(700), s.TextColor(tone))
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(ink.muted))
	})
}
