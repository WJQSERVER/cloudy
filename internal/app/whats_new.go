package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// updateNotes are the release notes of an update the app installed, kept
// for the first launch of it.
type updateNotes struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	// Back is set when it is older than the version that installed it.
	Back bool `json:"back,omitempty"`
}

// whatsNewState is the pane that says, at the first launch after an
// update and only then, what the version brought.
type whatsNewState struct {
	open    bool
	held    bool // opens once the listener chose a channel (channelSettled)
	back    bool // the version is the release, from a preview
	version string
	notes   string
	loading bool // the notes are on their way from GitHub
	// cover also says that the cover backgrounds are on, which came on by
	// themselves with the update that brought them.
	cover bool
	// try also says, once, what there is to try that the update left off:
	// the liquid glass of the menus and the dialogs, and the analysis pane.
	try bool
}

// releaseRepo is where the releases, and their notes, are.
const releaseRepo = "WJQSERVER/cloudy"

// fetchReleaseNotes asks GitHub for the notes of version's release, for an
// update the app did not install itself; tests swap it.
var fetchReleaseNotes = func(ctx context.Context, version string) (string, error) {
	url := "https://api.github.com/repos/" + releaseRepo + "/releases/tags/" + releaseTag(version)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("release notes: %s", res.Status)
	}
	var release struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(res.Body).Decode(&release); err != nil {
		return "", err
	}
	return release.Body, nil
}

// sameVersion reports whether a and b name one version, with or without
// the v of a tag.
func sameVersion(a, b string) bool {
	a, b = strings.TrimPrefix(strings.TrimSpace(a), "v"), strings.TrimPrefix(strings.TrimSpace(b), "v")
	return a != "" && a == b
}

// noteVersion notes the version running. The first launch after an update
// opens the pane of what it brought, once: a first install has nothing to
// say, and a development build no version.
func (a *app) noteVersion(current string) {
	s := &a.settings
	if current == "" || sameVersion(s.LastVersion, current) {
		return
	}
	// Settings from before LastVersion was kept are an update too.
	updated := s.LastVersion != "" || s.loaded
	notes, back := "", false
	if n := s.UpdateNotes; n != nil && sameVersion(n.Version, current) {
		notes, back = n.Notes, n.Back
	}
	cover := updated && !s.CoverNoticed && !s.GlobalGlass && (s.sidebarGlass() || s.mainGlass())
	try := updated && !s.TryNoticed
	s.LastVersion, s.UpdateNotes, s.CoverNoticed, s.TryNoticed = current, nil, true, true
	s.save()
	a.askChannel(current, updated)
	if !updated {
		return
	}
	w := &a.whatsNew
	held := a.channel.asking
	*w = whatsNewState{open: !held, held: held, back: back, version: current, notes: notes, cover: cover, try: try}
	if notes != "" {
		return
	}
	w.loading = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		notes, err := fetchReleaseNotes(ctx, current)
		a.post(func() {
			w := &a.whatsNew
			w.loading = false
			if err == nil {
				w.notes = notes
			}
			a.redraw()
		})
	}()
}

// whatsNewDialog is that pane: the version updated to, what it brought,
// and once, that the cover backgrounds are on and where they are turned off.
func (a *app) whatsNewDialog() {
	w := &a.whatsNew
	p, ink := a.pal, a.inkOn(false)
	a.dialog("whats-new", 0.35, &w.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Style(style.Width(560)).Style(style.TextColor(ink.text)).Label("更新内容")
		title := "已更新到 "
		if w.back {
			title = "已回到稳定版 "
		}
		dialogHeader(ink, title+strings.TrimPrefix(w.version, "v"), "本次更新内容", func() { w.open = false })
		ui.Column().Style(style.Padding(0, 28), style.Gap(12)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if w.cover {
				// TODO(mygo 1.0): .Background(p.accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Gap(8), style.Align(style.Start), style.Padding(10, 12), style.Radius(14), style.Background(p.accent.Alpha(0.1))).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(iconSparkles).Style(style.Width(16), style.Height(16), style.NoShrink(true), style.TextColor(p.accent))
					// TODO(mygo 1.0): .TextColor(ink.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("侧栏和主界面的封面色背景已默认开启，开启时不再使用所选的主题色。不需要的话，可以在「设置 → 外观 → 材质」里关闭。").
						Style(style.FontSize(13), style.LineHeight(1.5), style.TextColor(ink.text), style.Shrink(1), style.MinWidth(0))
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if w.try {
				// TODO(mygo 1.0): .Background(p.accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Gap(10), style.Padding(14, 16), style.Radius(14), style.Background(p.accent.Alpha(0.1))).Children(func() {
					tip := func(text string) {
						ui.Row().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
							// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(iconSparkles).Style(style.Width(16), style.Height(16), style.NoShrink(true), style.TextColor(p.accent))
							// TODO(mygo 1.0): .TextColor(ink.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(text).Style(style.FontSize(13.5), style.LineHeight(1.6), style.TextColor(ink.text), style.Shrink(1), style.MinWidth(0))
						})
					}
					tip("液态玻璃更新了：会随背景调整浓淡、边缘折射。菜单、对话框和设置默认还是毛玻璃，想试试可以在「设置 → 外观 → 自定义材质」里改成液态玻璃。")
					tip("播放页新增「分析」：打开播放页，点上方的「分析」，可以看立体声频谱、频谱瀑布、响度、速度（BPM）等。")
				})
			}
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case w.loading:
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("正在获取更新内容…").Style(style.FontSize(13), style.TextColor(ink.muted))
			case len(updateNotesLines(w.notes)) > 0:
				a.notesBoxSized(w.version, w.notes, ink, 340, 13)
			default:
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("没能获取更新内容，可以到 GitHub 查看。").Style(style.FontSize(13), style.TextColor(ink.muted))
			}
		})
		// The foot: the buttons on the right.
		ui.Row().Style(style.Padding(16, 28, 22, 28), style.Gap(10), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if (w.cover || w.try) && settingButton(ink, "去设置", nil, false, false).Clicked() {
				w.open = false
				a.openSettingsAt(settingsAppearance)
			}
			// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if w.try && a.pl.Current() != nil && settingButton(ink, "打开分析页", nil, false, false).Clicked() {
				w.open = false
				a.nowPlaying, a.npPane = true, paneAnalysis
			}
			// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if !w.loading && w.notes == "" && settingButton(ink, "在 GitHub 查看", nil, false, false).Clicked() {
				mygo.Shell.OpenExternal("https://github.com/" + releaseRepo + "/releases/tag/" + releaseTag(w.version))
			}
			// TODO(mygo 1.0): this handler changes w.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
			primaryButton("知道了", nil, p, false).OnClick(func() {
				w.open = false
			})
		})
	})
}
