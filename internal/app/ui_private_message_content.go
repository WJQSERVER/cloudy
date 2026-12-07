package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

func (a *app) privateMessageBubble(msg netease.PrivateMessage, own bool) {
	content := msg.Content()
	if content.Media != nil {
		media := a.privateMedia(*content.Media)
		content.Media = &media
	}
	ink := a.inkOn(false)
	bg := ink.hover
	if own {
		bg = a.pal.accent.Alpha(0.16)
	}
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bubble := ui.Column().Style(s.MaxWidth(420), s.Shrink(1), s.MinWidth(0), s.Padding(10, 14), s.Radius(14), s.Gap(10), s.Background(bg))
	if content.Media != nil {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		bubble.Style(s.Width(320))
	}
	bubble.Children(func() {
		if media := content.Media; media != nil {
			title := media.Title
			if title == "" {
				title = media.Label()
			}
			ui.Row().Key("media").Style(s.Gap(12), s.Align(s.Center)).Role(ui.RoleGroup).Label(media.Label() + "：" + title).Children(func() {
				a.privateMediaCover(*media)
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(media.Label()).Style(s.FontSize(10.5), s.TextColor(ink.faint))
					ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.MaxLines(2), s.LineHeight(1.3))
					if media.Subtitle != "" {
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(media.Subtitle).Style(s.FontSize(11.5), s.TextColor(ink.muted), s.MaxLines(2), s.LineHeight(1.3))
					}
				})
			})
		}
		if content.Text != "" {
			a.privateMessageText(content.Text)
		} else if !content.Supported() {
			ui.Text(content.Summary()).Style(s.FontSize(13), s.LineHeight(1.5))
		}
	})
}

func (a *app) privateMediaCover(media netease.PrivateMessageMedia) {
	cover := a.cover(media.CoverURL, 120, 56, 8).Style(s.NoShrink(true)).Label("分享封面")
	if !privateMediaPlayable(media) {
		cover.Tooltip("此分享缺少可播放的资源编号")
		return
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := cover.Hovered()
	label := "播放" + media.Label()
	cover.Children(func() {
		// TODO(mygo 1.0): coverPlayControl no longer takes a context: give the key to the element it makes with .Key
		a.coverPlayControl(hovered, 30, label).
			Style(s.Position(s.Absolute), s.Top(13), s.Left(13)).Tooltip(label).
			OnClick(func() { a.playPrivateMedia(media) })
	})
}
