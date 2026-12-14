package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/speech"
)

// captionsPane shows the episode playing's captions as lyrics show, in
// Now Playing: written down on the device as it plays. Without the model,
// it offers to download it. Made again as the transcript grows and as
// the line sung changes: what it shows is read fresh then.
func (a *app) captionsPane(tr *netease.Track, h float32) {
	cs := &a.captions
	if cs.rev == nil {
		cs.rev = ui.NewSignal(0)
	}
	if a.captionTick == nil {
		a.captionTick = ui.NewSignal(0)
	}
	ui.DynamicOn(func() captionKey {
		k := captionKey{rev: cs.rev.Get(), tick: a.captionTick.Get()}
		// Paused, a seek moves the highlight no timer would follow:
		// every player sync counts then. Playing, the tick to the
		// next line does, so the pane is not remade each second.
		if !a.pl.Playing() {
			k.pause = a.playRevSig().Get()
		}
		return k
	}, func(captionKey) { a.captionsPaneNow(tr, h) })
}

// captionKey is what the captions pane is made of: the transcript as
// written down, the line changes it follows, and, paused, the player
// syncs a seek comes with.
type captionKey struct {
	rev, tick, pause int
}

func (a *app) captionsPaneNow(tr *netease.Track, h float32) {
	c := ui.Current()
	pl := a.pl
	cs := &a.captions
	if !a.modelReady() {
		a.modelCard()
		return
	}
	if !a.settings.Captions {
		a.captionsNote("字幕已关闭", "开启字幕", func() {
			a.settings.Captions = true
			a.settings.save()
			a.syncCaptions()
		})
		return
	}
	// Until the player says the episode changed, what the app has is the
	// last one's: none of it shows.
	var lines []lyrics.Line
	if cs.program == tr.ProgramID {
		lines = cs.lines
	}
	pos := pl.Position()
	if len(lines) == 0 {
		switch {
		case cs.program != tr.ProgramID:
			a.captionsNote("正在识别…", "", nil)
		case cs.failed == cs.program:
			a.captionsNote("字幕生成失败", "", nil)
		case a.captionsWritten():
			a.captionsNote("这期节目没有识别到语音", "", nil)
		default:
			a.captionsNote("正在识别…", "", nil)
		}
		return
	}
	cur := lyrics.Index(lines, pos)
	// A line stays lit through a pause, but not where nothing is written
	// down yet: after a seek ahead, until the words there are.
	if cur >= 0 && pos >= lines[cur].End && a.captionsWriting(pos) {
		cur = -1
	}
	if pl.Playing() {
		if i := lyrics.Index(lines, pos); i+1 < len(lines) {
			// The next line is due then: remake the pane at that
			// time, which lights it (a redraw alone repainted in
			// place, and the highlight never moved).
			if a.captionTickCancel != nil {
				a.captionTickCancel()
			}
			a.captionTickCancel = c.After(lines[i+1].At-pos+20*time.Millisecond, func() {
				a.captionTick.Set(a.captionTick.Peek() + 1)
			})
		}
	}
	if a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		a.lyricScroll, a.lyricGlide = ui.NewScrollState(), lyricGlide{}
	}
	lag := a.lyricGlide.step(a.lyricScroll)
	scroll := ui.ScrollView().Key("captions").Style(style.Grow(1), style.Padding(0, 8, h*0.5, 0)).TrackScroll(a.lyricScroll)
	scroll.Children(func() {
		a.timedLines(scroll, lines, pos, cur, lag, linesStyle{size: 24, weight: 700, lineHeight: 1.4}, func() {
			// The transcription's state is not a signal yet (captions.go):
			// this reads it as the view is made.
			if cs.work != nil {
				ui.Text("正在识别…").Style(style.FontSize(14), style.FontWeight(600), style.TextColor(white.Alpha(0.35)), style.Padding(16, 12))
			}
		})
	})
}

// captionsNote says how the captions are, in the middle of the pane, with
// a button if there is something to do.
func (a *app) captionsNote(text, button string, act func()) {
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(18)).Children(func() {
		ui.Text(text).Style(style.FontSize(22), style.FontWeight(700), style.TextColor(white.Alpha(0.4)))
		if button != "" {
			pillButton(nil, button, white.Alpha(0.14), white).OnClick(act)
		}
	})
}

// modelCard offers to download the model that writes captions, and shows
// how far its download is.
func (a *app) modelCard() {
	m := &a.captions.model
	ui.Column().Style(style.Grow(1), style.Justify(style.Center), style.Gap(14), style.Padding(0, 12, 48, 12), style.MaxWidth(440)).Children(func() {
		ui.Text("为播客生成字幕").Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.3))
		ui.Textf("下载语音识别模型（约 %s）后，节目会在本机边播边转写成字幕，像歌词一样随播放滚动，点一句即可跳到那里。音频不会上传。", megabytes(speech.ModelSize())).
			Style(style.FontSize(14), style.LineHeight(1.6), style.TextColor(white.Alpha(0.6)))
		// The model's state is not a signal yet (captions.go): the card
		// reads it as the view is made.
		if m.downloading {
			share := float32(0)
			if m.total > 0 {
				share = float32(m.done) / float32(m.total)
			}
			ui.Box().Style(style.Height(6), style.Radius(3), style.Background(white.Alpha(0.14)), style.Margin(6, 0, 0, 0)).Children(func() {
				ui.Box().Style(style.Height(6), style.Radius(3), style.Width(style.Percent(share*100)), style.Background(white.Alpha(0.85)))
			})
			ui.Row().Style(style.Align(style.Center)).Children(func() {
				ui.Textf("正在下载 %s / %s", megabytes(m.done), megabytes(m.total)).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
				ui.Spacer()
				pillButton(nil, "取消", white.Alpha(0.14), white).OnClick(func() {
					a.cancelModelDownload()
				})
			})
			return
		}
		if m.err != "" {
			ui.Text(m.err).Style(style.FontSize(13), style.TextColor(style.Hex("#ff8a80")))
		}
		label := "下载模型"
		if m.err != "" {
			label = "重试"
		}
		ui.Row().Style(style.Margin(6, 0, 0, 0)).Children(func() {
			pillButton(nil, label, white, style.Hex("#141416")).OnClick(func() {
				a.startModelDownload()
			})
		})
	})
}

// megabytes says n bytes in megabytes, or gigabytes once there are many.
func megabytes(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", n>>20)
}

// captionSettings are the settings' rows for captions.
func (a *app) captionSettings(k *settingsKit) {
	row := k.row
	m := &a.captions.model
	s := &a.settings
	row("播客字幕", "播放节目时在本机转写语音，生成可滚动的字幕；转写时会多用一些电量", func() {
		k.toggle("captions", "播客字幕", &s.Captions, !a.modelReady(), a.syncCaptions)
	})
	var desc string
	switch {
	case m.downloading:
		desc = fmt.Sprintf("正在下载 %s / %s", megabytes(m.done), megabytes(m.total))
	case a.modelReady():
		desc = "已下载，占用 " + megabytes(speech.ModelSize())
	default:
		desc = "未下载，约 " + megabytes(speech.ModelSize())
	}
	// What the model is and where its download stands: the row's value.
	k.rowOf(settingRow{label: "语音识别模型", desc: desc, keep: true, tip: "Qwen3-ASR，下载后才能生成字幕"}, func() {
		switch {
		case m.downloading:
			k.button("model", "取消", nil, false, false).OnClick(func() {
				a.cancelModelDownload()
			})
		case a.modelReady():
			k.confirm("model", "删除", false, a.deleteModel)
		default:
			k.button("model", "下载", nil, false, false).OnClick(func() {
				a.startModelDownload()
			})
		}
	})
}
