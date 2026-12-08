package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The introduction of an artist, an album, a playlist or a podcast shows
// two lines in its page's header; a click on them shows all of it in a
// dialog, its paragraphs as they were written. An artist's has more than
// its page says, which the dialog asks NetEase for.

var fetchArtistIntro = netease.ArtistIntro

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// introView is the dialog of an introduction.
type introView struct {
	open     *ui.Signal[bool]
	title    string
	text     string
	artist   int64 // whose whole introduction to ask for, if an artist's
	loading  bool
	sections []netease.IntroSection
	err      string
	scroll   *ui.ScrollState
}

// introLine is the two lines of an introduction in a page's header, which
// open the whole of it. artist is the artist's id, for theirs.
func (a *app) introLine(title, text string, artist int64) {
	p := a.pal
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	b := ui.ButtonBase().Key("intro-line").Style(style.Gap(8), style.Align(style.End), style.Justify(style.Start), style.Margin(2, 0, 0, 0)).FocusRing(false).
		Label(title).Tooltip("查看全部")
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(strings.Join(strings.Fields(text), " ")).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		ink := p.muted
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })

		b.Style(style.Hover(style.TextColor(p.text)))
		ui.Row().Style(style.Gap(2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("全部").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(ink))
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconForward).Style(style.Width(12), style.Height(12), style.TextColor(ink))
		})
	})
	b.OnClick(func() {
		a.openIntro(title, text, artist)
	})
}

func (a *app) openIntro(title, text string, artist int64) {
	v := &a.more.intro
	*v = introView{open: ui.NewSignal(true), title: title, text: text, artist: artist}
	if artist == 0 {
		return
	}
	if got, ok := a.more.introCache[artist]; ok {
		v.useArtistIntro(got)
		return
	}
	v.loading = true
	go func() {
		var got artistIntro
		var err error
		got.brief, got.sections, err = fetchArtistIntro(artist)
		a.post(func() {
			if v.artist != artist {
				return
			}
			v.loading = false
			if err != nil {
				v.err = "完整介绍加载失败"
				return
			}
			if a.more.introCache == nil {
				a.more.introCache = map[int64]artistIntro{}
			}
			a.more.introCache[artist] = got
			v.useArtistIntro(got)
		})
	}()
}

// artistIntro is an artist's whole introduction, as NetEase gave it.
type artistIntro struct {
	brief    string
	sections []netease.IntroSection
}

func (v *introView) useArtistIntro(got artistIntro) {
	if len([]rune(got.brief)) > len([]rune(v.text)) {
		v.text = got.brief
	}
	v.sections = got.sections
}

// introDialog shows a whole introduction.
func (a *app) introDialog() {
	c := ui.Current()
	v := &a.more.intro
	if v.open == nil {
		v.open = ui.NewSignal(false)
	}
	a.dialog("intro", 0.35, v.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		sz := c.Size().Get()
		_, h := sz.Width, sz.Height
		panel.Style(style.Width(560)).Style(style.MaxHeight(max(240, h-120))).Style(style.TextColor(ink.text))
		dialogHeader(ink, v.title, "", func() { v.open.Set(false) })
		if v.scroll == nil {
			v.scroll = ui.NewScrollState()
		}
		ui.ScrollView().Key("intro-scroll").TrackScroll(v.scroll).Style(style.Shrink(1), style.MinHeight(0), style.Padding(0, 28, 26, 28)).Children(func() {
			ui.Column().Style(style.Gap(18)).Children(func() {
				introText(v.text, ink)
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, s := range v.sections {
					ui.Column().Key(i).Style(style.Gap(8)).Children(func() {
						if s.Title != "" {
							ui.Text(s.Title).Style(style.FontSize(15), style.FontWeight(700))
						}
						introText(s.Text, ink)
					})
				}
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case v.loading:
					// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("正在加载完整介绍…").Style(style.FontSize(13), style.TextColor(ink.muted))
				case v.err != "":
					// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(v.err).Style(style.FontSize(13), style.TextColor(ink.muted))
				}
			})
		})
	})
}

// introText is paragraphs, as they were written.
func introText(text string, ink paneInk) {
	ui.Column().Style(style.Gap(8)).Children(func() {
		for i, para := range strings.Split(text, "\n") {
			if para = strings.TrimSpace(para); para != "" {
				// TODO(mygo 1.0): .TextColor(ink.text.Alpha(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(para).Key(i).Style(style.FontSize(14), style.LineHeight(1.65), style.TextColor(ink.text.Alpha(0.86))).Selectable()
			}
		}
	})
}
