package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// updateDialog shows the update in the app's own glass: the check under way,
// the release notes of an update, the download of it and the restart into it.
// Its head says where it is at, once, under the dialogs' one title.
func (a *app) updateDialog() {
	u := &a.update
	p, ink := a.pal, a.inkOn(false)
	a.dialog("update", 0.35, u.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Style(s.Width(440)).Style(s.TextColor(ink.text))
		// The state the pane shows — checking, found, downloading,
		// ready, failed — follows rev: read once at build, every
		// later state kept the look it opened with.
		ui.DynamicOn(u.revSig().Get, func(int) {
			a.updatePaneBody(panel, ink, p)
		})
	})
}

func (a *app) updatePaneBody(panel ui.Element, ink paneInk, p palette) {
	u := &a.update
	{
		current := ""
		if v := mygo.App.Version(); v != "" {
			current = "当前版本 " + v
		}
		title, sub := "已是最新版本", current
		switch {
		case u.checking:
			title, sub = "正在检查更新", current
		case u.ready:
			title, sub = "新版本已经装好", "重启后生效"
			if u.up != nil && u.up.Older {
				title = "稳定版已经装好"
			}
		case u.err != "":
			title, sub = "没能检查更新", u.err
		case u.up != nil:
			title, sub = "新版本 "+u.up.Version, current
			if u.up.Older {
				title = "回到稳定版 " + u.up.Version
			}
			if !u.up.Date.IsZero() {
				sub = strings.TrimSuffix(u.up.Date.Format("2006年1月2日")+" 发布 · "+sub, " · ")
			}
		}
		dialogHeader(ink, title, sub, func() { u.open.Set(false) })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if (u.downloading || u.up != nil) && !u.ready && u.err == "" {
			ui.Column().Style(s.Padding(0, 28), s.Gap(12)).Children(func() {
				if u.up.Older {
					// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("预览版里新增的设置会恢复默认，现在的设置会先备份").Style(s.FontSize(13), s.TextColor(ink.muted), s.LineHeight(1.5))
				}
				a.updateNotes(u.up, ink)
				if u.downloading {
					a.updateProgress(ink)
				}
			})
		}
		dialogFooter(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if u.downloading {
				label := "正在下载…"
				if u.total > 0 {
					label = fmt.Sprintf("正在下载 %d%%", int(float64(u.got)*100/float64(u.total)))
				}
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(s.FontSize(12), s.TextColor(ink.muted), s.FontFeatures("tnum"))
				return
			}
			later := func(key, label string) {
				// TODO(mygo 1.0): this handler changes u.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
				settingButton(ink, label, nil, false, false).OnClick(func() {
					u.open.Set(false)
				})
			}
			switch {
			case u.ready:
				later("later", "稍后")
				// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
				primaryButton("立即重启", nil, p, false).OnClick(func() {
					relaunchApp()
				})
			case u.up != nil && u.err == "":
				later("later", "稍后")
				// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
				primaryButton(installLabel(u.up), iconDownload, p, false).OnClick(func() {
					a.installUpdate()
				})
			case u.err != "":
				// Neither GitHub nor its mirrors: the installers wait on a
				// cloud drive reachable from anywhere.
				if manualDownloadURL != "" {
					settingButton(ink, "从夸克网盘下载", iconDownload, false, false).OnClick(func() {
						mygo.Shell.OpenExternal(manualDownloadURL)
					})
				}
				later("close", "关闭")
				// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
				primaryButton("重试", iconReload, p, false).OnClick(func() {
					a.checkForUpdates()
				})
			default:
				later("close", "关闭")
			}
		})
	}
}

// installLabel is what the button that installs up says.
func installLabel(up *mygo.Update) string {
	if up.Older {
		return "回到稳定版"
	}
	return "下载并安装"
}

// updateNotes shows the release notes of up, the Markdown they come in
// tamed to the lines the pane shows.
func (a *app) updateNotes(up *mygo.Update, ink paneInk) {
	if up == nil {
		return
	}
	a.notesBox(up.Version, up.Notes, ink)
}

// notesBox shows release notes of version in a box of their own, which
// scrolls when they run long.
func (a *app) notesBox(version, notes string, ink paneInk) {
	a.notesBoxSized(version, notes, ink, 210, 12.5)
}

// notesBoxSized is notesBox at most most tall, its lines at size.
func (a *app) notesBoxSized(version, notes string, ink paneInk, most, size float32) {
	lines := updateNotesLines(notes)
	// The notes repeat the version in a heading, which the pane says.
	if len(lines) > 0 && sameVersion(lines[0], version) {
		lines = lines[1:]
	}
	if len(lines) == 0 {
		return
	}
	height := min(float32(len(lines))*(size*1.5+2.25)+28, most)
	// TODO(mygo 1.0): .Height(height) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(ink.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Style(s.Height(height), s.Padding(12, 16), s.Radius(14), s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line)).Children(func() {
		ui.Column().Style(s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, line := range lines {
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(s.FontSize(size), s.TextColor(ink.muted), s.LineHeight(1.5))
			}
		})
	})
}

// updateProgress draws how far the download of the update is.
func (a *app) updateProgress(ink paneInk) {
	frac := float32(0)
	if a.update.total > 0 {
		frac = min(float32(a.update.got)/float32(a.update.total), 1)
	}
	// TODO(mygo 1.0): .Background(ink.press) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Box().Style(s.Height(6), s.Radius(3), s.Background(ink.press))
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		if frac <= 0 {
			return
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * frac, H: r.H}, a.pal.accent, 3)
	})
}

// updateNotesLines turns the Markdown of release notes into the lines the
// pane shows: headings without their hashes, bullets with a dot.
func updateNotesLines(notes string) []string {
	var out []string
	for _, line := range strings.Split(notes, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "```") || strings.HasPrefix(line, "![") {
			continue
		}
		line = strings.TrimSpace(strings.TrimLeft(line, "#"))
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			line = "· " + strings.TrimSpace(line[2:])
		}
		out = append(out, line)
		if len(out) == 60 {
			break
		}
	}
	return out
}
