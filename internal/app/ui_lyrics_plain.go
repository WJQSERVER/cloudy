package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
)

// plainLyrics shows lyrics without times, as a file's tags may carry them
// (lyrics.IsPlain): all of them alike, to scroll through, none lit and
// none followed, at size, centered when center.
func (a *app) plainLyrics(key string, lines []lyrics.Line, size float32, center bool) {
	scroll := ui.ScrollView().Key(key).Style(s.Grow(1), s.Padding(24, 12, 48, 0))
	col := ui.Column().Style(s.Gap(size * 0.55))
	if center {
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
		col.AlignItems(s.Center)
	} else {
		// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
		col.AlignItems(s.Start)
	}
	scroll.Children(func() {
		col.Children(func() {
			ui.Text("歌词无时间轴，不随播放滚动").Key("note").Style(s.FontSize(13), s.TextColor(white.Alpha(0.4)))
			for i, l := range lines {
				if l.Text == "" {
					ui.Box().Key(i).Style(s.Height(size * 0.6))
					continue
				}
				t := ui.Text(l.Text).Key(i).Style(s.FontSize(size), s.FontWeight(700), s.LineHeight(1.3), s.LetterSpacing(-0.3), s.TextColor(white.Alpha(0.78)))
				a.lyricFace(t)
				if center {
					// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
					t.Style(s.TextAlign(s.Center))
				}
			}
		})
	})
}
