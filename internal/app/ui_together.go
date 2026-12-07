package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// togetherDialog is the panel of 一起听, flown out of the row of the song
// menu, or the avatars of the bar and Now Playing, that opened it: to
// start, waiting for the other member, or listening together.
func (a *app) togetherDialog() {
	t := &a.together
	a.dialog("together", 0.2, &t.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(s.Width(340)).Style(s.TextColor(ink.text))
		switch {
		case !t.in:
			a.togetherStartView(ink)
		case !t.room.Connected:
			a.togetherWaitView(ink)
		default:
			a.togetherRoomView(ink)
		}
	})
	a.togetherEndDialog()
}

// togetherStartView offers the ways in: an invitation found on the
// clipboard, the friends to invite, a link to send or one to paste.
func (a *app) togetherStartView(ink paneInk) {
	t := &a.together
	name := ""
	if t.song != nil {
		name = t.song.Name
	} else if tr := a.pl.Current(); tr != nil {
		name = tr.Name
	}
	sub := "和一位好友同时听，谁都能切歌"
	if name != "" {
		sub = "从《" + name + "》开始，" + sub
	}
	dialogHeader(ink, "一起听", sub, func() { t.open = false })
	ui.Column().Key("start").Style(s.Padding(0, 14, 16, 14), s.Gap(2)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.clip != "" {
			// TODO(mygo 1.0): .Background(a.pal.accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			card := ui.Row().Key("clip").Style(s.Padding(10, 10, 10, 12), s.Gap(10), s.Radius(14), s.Align(s.Center), s.Background(a.pal.accent.Alpha(0.1)), s.Margin(0, 0, 6, 0))
			card.Children(func() {
				// TODO(mygo 1.0): .TextColor(a.pal.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconTogether).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(a.pal.accent))
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text("剪贴板里有一起听邀请").Style(s.FontSize(13), s.FontWeight(600))
					// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("加入后，列表换成房间里的").Style(s.FontSize(11.5), s.TextColor(ink.muted))
				})
				// TODO(mygo 1.0): settingAction no longer takes a context: give the key to the element it makes with .Key
				settingAction(ink, a.pal.accent, "加入", nil, t.busy != "", false).OnClick(func() {
					a.togetherJoin(t.clip)
				})
			})
		}
		a.togetherFriends(ink)
		// TODO(mygo 1.0): menuLine no longer takes a context: give the key to the element it makes with .Key
		menuLine(ink)
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if row := a.menuRow(menuAction{label: "复制邀请链接", icon: iconLink}, false, true, ink); row.Clicked() && t.busy == "" {
			a.togetherCreate(t.song, 0)
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.pasting {
			// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			field := ui.Row().Key("link-row").Style(s.Height(36), s.Margin(4, 0, 0, 0), s.Padding(0, 4, 0, 14), s.Gap(6), s.Radius(999), s.Align(s.Center), s.Background(ink.hover))
			field.Children(func() {
				// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep t.link in a *ui.Signal and pass it
				in := ui.TextInputBase(&t.link).
					Placeholder("粘贴一起听链接").Key("link").AutoFocus().Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5)).Label("一起听链接")
				ready := strings.Contains(t.link, "http") && t.busy == ""
				// TODO(mygo 1.0): settingAction no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				if settingAction(ink, a.pal.accent, "加入", nil, !ready, false).Clicked() || in.Submitted() && ready {
					a.togetherJoin(t.link)
				}
			})
		} else if row := a.menuRow(menuAction{label: "粘贴链接加入…", icon: iconClipboard}, false, true, ink); row.Clicked() {
			t.pasting = true
		}
		switch t.busy {
		case "create":
			togetherBusy(ink, "正在建房间…")
		case "join":
			togetherBusy(ink, "正在加入…")
		}
	})
}

// togetherBusy says what is on its way.
func togetherBusy(ink paneInk, msg string) {
	// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(msg).Key("busy").Style(s.FontSize(12), s.TextColor(ink.muted), s.Padding(8, 10, 0, 10))
}

// togetherFriends lists those the listener talks to in private messages,
// to invite: NetEase sends them the invitation.
func (a *app) togetherFriends(ink paneInk) {
	t := &a.together
	if len(t.friends) == 0 {
		return
	}
	// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("邀请好友").Key("friends").Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(ink.muted), s.Padding(6, 10, 4, 10))
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, u := range t.friends {
		row := ui.Row().Key(u.UserID).Style(s.Height(44), s.Padding(0, 10, 0, 10), s.Gap(10), s.Radius(14), s.Align(s.Center))
		row.Children(func() {
			a.avatar(u.AvatarURL, 28, ink.hover)
			ui.Text(u.Nickname).Style(s.FontSize(13), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
			label, done := "邀请", t.invited[u.UserID]
			if done {
				label = "已邀请"
			}
			// TODO(mygo 1.0): settingAction no longer takes a context: give the key to the element it makes with .Key
			settingAction(ink, a.pal.accent, label, nil, done || t.busy != "", false).OnClick(func() {
				a.togetherInvite(u.UserID)
			})
		})
	}
}

// togetherSeats is the two of a room, side by side, or one by the other's
// empty seat; met draws them together.
func (a *app) togetherSeats(ink paneInk, other *netease.TogetherUser) {
	me := ""
	if a.profile != nil {
		me = a.profile.AvatarURL
	}
	gap := float32(16)
	if other != nil {
		gap = 0
	}
	ui.Row().Key("seats").Style(s.Padding(26, 0, 12, 0), s.Gap(gap), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		a.avatar(me, 46, ink.hover)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if other == nil {
			// TODO(mygo 1.0): .Border(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
			seat := ui.Box().Key("empty").Style(s.Width(46), s.Height(46), s.Radius(999), s.BorderWidth(1.5), s.BorderColor(ink.faint), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
			seat.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconPlus).Style(s.Width(18), s.Height(18), s.TextColor(ink.faint))
			})
			return
		}
		ui.Box().Key("other").Style(s.Margin(0, 0, 0, -12), s.NoShrink(true)).Children(func() {
			a.avatar(other.Avatar, 46, ink.hover)
		})
	})
}

// togetherWaitView waits for the other member: the link again, to send,
// the friends to invite, and a way out.
func (a *app) togetherWaitView(ink paneInk) {
	a.togetherSeats(ink, nil)
	ui.Column().Key("wait").Style(s.Padding(0, 14, 16, 14), s.Gap(2)).Children(func() {
		ui.Text("等对方加入").Style(s.FontSize(15), s.FontWeight(700), s.TextAlign(s.Center))
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("对方打开链接就能进来，手机和电脑都行").Style(s.FontSize(12.5), s.TextColor(ink.muted), s.TextAlign(s.Center), s.Margin(0, 0, 12, 0))
		// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		link := ui.Row().Key("link").Style(s.Height(36), s.Padding(0, 4, 0, 14), s.Gap(8), s.Radius(999), s.Align(s.Center), s.Background(ink.hover))
		link.Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strings.TrimPrefix(a.togetherLink(), "https://")).Style(s.FontSize(12), s.TextColor(ink.muted), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
			// TODO(mygo 1.0): settingAction no longer takes a context: give the key to the element it makes with .Key
			settingAction(ink, a.pal.accent, "复制", nil, false, false).OnClick(func() {
				a.togetherCopyLink()
			})
		})
		ui.Box().Style(s.Height(8))
		a.togetherFriends(ink)
		// TODO(mygo 1.0): menuLine no longer takes a context: give the key to the element it makes with .Key
		menuLine(ink)
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		if row := a.menuRow(menuAction{label: "取消", icon: iconX, danger: true}, false, true, ink); row.Clicked() {
			a.togetherLeave()
		}
	})
}

// togetherRoomView is the two listening: whether the two are in step, how
// long they have listened, their list, and the way out.
func (a *app) togetherRoomView(ink paneInk) {
	t := &a.together
	other, _ := a.togetherPartner()
	a.togetherSeats(ink, &other)
	ui.Column().Key("room").Style(s.Padding(0, 14, 16, 14), s.Gap(2)).Children(func() {
		ui.Text("和 "+a.togetherPartnerName()+" 一起听").Style(s.FontSize(15), s.FontWeight(700), s.TextAlign(s.Center), s.SingleLine(true))
		status := "已同步"
		if t.unstable {
			status = "连接不稳，正在重连"
		}
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(status).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.TextAlign(s.Center))
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(togetherSoFar(time.Since(t.since), t.songs)).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.TextAlign(s.Center), s.Margin(0, 0, 12, 0))
		list := menuAction{label: "共享列表", icon: iconQueue, note: fmt.Sprintf("%d 首", len(a.pl.Queue()))}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		row := a.menuRow(list, false, true, ink)
		row.OnClick(func() {
			t.open = false
			if a.pl.Current() != nil {
				a.settingsView.open = false
				a.nowPlaying = true
				a.npPane = paneQueue
			}
		})
		// TODO(mygo 1.0): menuLine no longer takes a context: give the key to the element it makes with .Key
		menuLine(ink)
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		if row := a.menuRow(menuAction{label: "退出一起听", icon: iconSignOut, danger: true}, false, true, ink); row.Clicked() {
			a.togetherLeave()
		}
	})
}

// togetherSoFar says how long the two have listened, and to how many songs.
func togetherSoFar(d time.Duration, songs int) string {
	if d < time.Minute {
		return "刚刚开始"
	}
	return fmt.Sprintf("一起听了 %s，%d 首", togetherLength(d), max(songs, 1))
}

// togetherLength says d in hours and minutes: 1 小时 12 分钟.
func togetherLength(d time.Duration) string {
	m := int(d / time.Minute)
	switch {
	case m < 1:
		return "不到 1 分钟"
	case m < 60:
		return fmt.Sprintf("%d 分钟", m)
	case m%60 == 0:
		return fmt.Sprintf("%d 小时", m/60)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", m/60, m%60)
}

// togetherEndDialog says the room ended, and how long the two listened.
func (a *app) togetherEndDialog() {
	t := &a.together
	a.dialog("together-end", 0.35, &t.endOpen, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		e := t.end
		panel.Style(s.Width(340)).Style(s.TextColor(ink.text))
		title := "一起听结束了"
		if e.left {
			title = e.partner + " 离开了"
		}
		ui.Column().Key("end").Style(s.Padding(26, 24, 0, 24), s.Gap(4), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconTogether).Style(s.Width(30), s.Height(30), s.TextColor(ink.muted), s.Margin(0, 0, 10, 0))
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(700), s.TextAlign(s.Center))
			ui.Text(togetherHeard(e.songs, e.length)).Style(s.FontSize(13.5), s.LineHeight(1.6), s.TextAlign(s.Center), s.Margin(6, 0, 0, 0))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if e.total > e.length {
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("算上以前，一共一起听了 "+togetherLength(e.total)).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.TextAlign(s.Center))
			}
		})
		dialogFooter(func() {
			// TODO(mygo 1.0): this handler changes t.endOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
			primaryButton("好", nil, a.pal, false).AutoFocus().OnClick(func() {
				t.endOpen = false
			})
		})
	})
}

// togetherHeard says what the two heard together this time.
func togetherHeard(songs int64, d time.Duration) string {
	if songs > 0 {
		return fmt.Sprintf("这次你们一起听了 %d 首，%s", songs, togetherLength(d))
	}
	return "这次你们一起听了 " + togetherLength(d)
}

// togetherAvatarsWidth is how wide togetherAvatars of size is.
func togetherAvatarsWidth(size float32) float32 {
	return 10 + size + (size + 3) - size/3
}

// togetherAvatars is the two of a room, one over the other, for the bar and
// Now Playing while the listener is in one: pressed, it opens the panel.
// The other's seat is empty until they come in, and greyed while the room
// does not answer.
func (a *app) togetherAvatars(size float32, color s.Color, ring s.Color) ui.Element {
	t := &a.together
	label := "一起听：等对方加入"
	if t.room.Connected {
		label = "和 " + a.togetherPartnerName() + " 一起听"
	}
	b := ui.ButtonBase().Style(s.Height(size+10), s.Padding(0, 5, 0, 5), s.Radius(999), s.Align(s.Center)).Label(label).Tooltip(label).FocusRing(false)
	bg := s.Transparent
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })


	b.Style(s.Hover(s.Background(color.Alpha(0.1))))
	b.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(s.Background(s.Transparent))
	pose := s.Transform{}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		pose.Scale = 0.96
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	b.AnimatePose(pose, ui.Snappy)
	me := ""
	if a.profile != nil {
		me = a.profile.AvatarURL
	}
	b.Children(func() {
		a.avatar(me, size, color.Alpha(0.2))
		other, ok := a.togetherPartner()
		seat := ui.Box().Key("other").Style(s.Width(size+3), s.Height(size+3), s.Radius(999), s.Margin(0, 0, 0, -size/3), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.BorderWidth(1.5), s.BorderColor(ring))
		if !ok {
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			seat.Style(s.BorderWidth(1.2), s.BorderColor(color.Alpha(0.45))).Size(size, size).Margin(0, 0, 0, -size/4)
			return
		}
		if t.unstable {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			seat.Style(ui.LiveOpacity(0.45))
		}
		seat.Children(func() { a.avatar(other.Avatar, size, color.Alpha(0.2)) })
	})
	b.OnClick(func() {
		a.growFrom("together", b, 999)
		a.openTogether(nil)
	})
	return b
}
