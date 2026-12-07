package app

import (
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The listener comments on the song playing from Now Playing, or on an
// album, a playlist or a podcast from its page, as on
// NetEase's own apps, where the comment shows too; and deletes their own.

// These post a comment and delete one with NetEase; tests replace them.
var (
	addComment    = netease.AddComment
	deleteComment = netease.DeleteComment
)

// commentLimit is how long a comment NetEase takes, in characters.
const commentLimit = 140

// TODO(mygo 1.0): ui.Element is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// commentDraft is the comment being written, in the thread it is kept with.
type commentDraft struct {
	text    string
	box     ui.Element
	sending bool
	// armed is the comment of the listener's a first click on 删除 asked
	// about, until when a second deletes it.
	armed     int64
	armedTill time.Time
}

// commentable reports whether tr is a song with comments at NetEase.
func commentable(tr *netease.Track) bool {
	return tr.ID > 0
}

// commentComposer is the field to write a comment in, over the comments,
// with its button to send it. Signed out, it asks the listener to sign in.
func (a *app) commentComposer(cs *commentState) {
	ink := a.cmInk()
	d := &cs.draft
	n := utf8.RuneCountInString(d.text)
	over := n > commentLimit
	// TODO(mygo 1.0): .Background(ink.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(ink.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("compose").Style(s.Margin(4, 8, 6, 12), s.Padding(4, 4, 4, 16), s.Gap(8), s.Radius(999), s.Align(s.Center), s.Background(ink.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(ink.Alpha(0.1))).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.profile == nil {
			b := ui.ButtonBase().Key("compose-login").Style(s.Grow(1), s.Height(32), s.Align(s.Center)).FocusRing(false).Label("登录后发表评论")
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(ink.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("登录后发表评论，评论会同步到网易云音乐").Style(s.FontSize(13), s.TextColor(ink.Alpha(0.5)))
			})
			b.OnClick(func() {
				a.openLogin()
			})
			return
		}
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep d.text in a *ui.Signal and pass it
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		in := ui.TextInputBase(&d.text).
			Placeholder("说点什么，评论会同步到网易云音乐").Key("compose-input").Ref(&d.box).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13.5), s.TextColor(ink)).Label("发表评论")
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if n > 0 {
			fg := ink.Alpha(0.4)
			if over {
				fg = a.pal.accent
			}
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d/%d", n, commentLimit).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(fg))
		}
		ready := n > 0 && !over && !d.sending
		bg := ink.Alpha(0.1)
		if ready {
			bg = a.pal.accent
		}
		send := ui.ButtonBase().Key("compose-send").Style(s.Height(32), s.Padding(0, 16, 0, 16), s.Radius(999), s.Align(s.Center)).FocusRing(false).Label("发送")
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		send.Style(s.Background(send.AnimateColor("bg", bg, motionHover)))
		send.Children(func() {
			label := "发送"
			if d.sending {
				label = "发送中…"
			}
			fg := ink.Alpha(0.55)
			if ready {
				fg = white // on the accent
			}
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(fg))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		if (send.Clicked() || in.Submitted()) && ready {
			a.sendComment(cs)
		}
	})
}

// sendComment posts the draft, and puts it first among the latest once
// NetEase took it.
func (a *app) sendComment(cs *commentState) {
	d := &cs.draft
	thread, text := cs.thread, d.text
	d.sending = true
	go func() {
		cm, err := addComment(thread, text)
		a.post(func() {
			if cs.thread == thread {
				d.sending = false
			}
			if err != nil {
				a.say("comment", commentFailure(err))
				return
			}
			if cs.thread == thread {
				d.text = ""
			}
			a.say("comment", "评论已发送，已同步到网易云音乐")
			if cs.thread != thread {
				return
			}
			if cm.ID == 0 || cm.Content == "" {
				// NetEase took it but said nothing of it: load them again.
				*cs = commentState{track: cs.track, thread: thread}
				a.loadComments(cs)
				return
			}
			if cm.User.ID == 0 && a.profile != nil {
				cm.User.ID, cm.User.Nickname, cm.User.AvatarURL = a.profile.UserID, a.profile.Nickname, a.profile.AvatarURL
			}
			if cm.Time == 0 {
				cm.Time = time.Now().UnixMilli()
			}
			cs.latest = append([]netease.Comment{*cm}, cs.latest...)
			cs.total++
			// It shows first of the latest, which come to it.
			cs.showNewest(true)
			cs.scrollNew.ScrollTo(0, 0, motionPage)
		})
	}()
}

// commentFailure says why a comment did not go, as far as NetEase said.
func commentFailure(err error) string {
	var ce *netease.CommentError
	if errors.As(err, &ce) && ce.Message != "" {
		return "评论未发送：" + ce.Message
	}
	return "评论发送失败，请稍后再试"
}

// commentDelete is the button on a comment of the listener's own that
// deletes it: a first click asks, a second within a few seconds deletes.
func (a *app) commentDelete(cs *commentState, cm *netease.Comment) {
	c := ui.Current()
	ink := a.cmInk()
	if a.profile == nil || cm.User.ID != a.profile.UserID || cm.ID == 0 {
		return
	}
	d := &cs.draft
	now := c.Now()
	armed := d.armed == cm.ID && now.Before(d.armedTill)
	if armed {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(d.armedTill.Sub(now))
	}
	label, fg := "删除", ink.Alpha(0.42)
	if armed {
		label, fg = "确认删除", a.pal.accent
	}
	b := ui.ButtonBase().Key("delete").Style(s.Padding(3, 6), s.Margin(-3, 0), s.Radius(999)).FocusRing(false).Label(label + "评论")
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && !armed {
		fg = ink.Alpha(0.8)
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(12), s.TextColor(fg))
	})
	// TODO(mygo 1.0): this handler changes d.armed, d.armedTill, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		if armed {
			d.armed = 0
			a.removeComment(cs, cm.ID)
		} else {
			d.armed, d.armedTill = cm.ID, now.Add(4*time.Second)
		}
	})
}

// removeComment deletes the listener's comment id, from the list at once,
// back if NetEase refuses.
func (a *app) removeComment(cs *commentState, id int64) {
	thread := cs.thread
	var kept *netease.Comment
	for i := range cs.latest {
		if cs.latest[i].ID == id {
			cm := cs.latest[i]
			kept = &cm
			cs.latest = append(cs.latest[:i:i], cs.latest[i+1:]...)
			cs.total = max(0, cs.total-1)
			break
		}
	}
	// One of the listener's own among the popular ones goes from there too,
	// for good: they come back with the next load if NetEase keeps it.
	for i := range cs.hot {
		if cs.hot[i].ID == id {
			cs.hot = append(cs.hot[:i:i], cs.hot[i+1:]...)
			break
		}
	}
	go func() {
		err := deleteComment(thread, id)
		a.post(func() {
			if err == nil {
				a.say("comment", "评论已删除")
				return
			}
			a.say("comment", "删除失败，请稍后再试")
			if kept != nil && cs.thread == thread {
				cs.latest = append([]netease.Comment{*kept}, cs.latest...)
				cs.total++
			}
		})
	}()
}

// commentCountButton is a speech bubble with how many comments the song
// has, by its heart in Now Playing: a click brings the comments out in
// their drawer, at the right, and another puts them away.
func (a *app) commentCountButton(tr *netease.Track, size float32, color s.Color) ui.Element {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !commentable(tr) {
		return ui.Box()
	}
	n := 0
	if cs := a.commentsFor(tr); cs.loaded {
		n = cs.total
	}
	wrap := ui.Box().Style(s.Width(countSlot(size, true)), s.Height(size+16), s.Align(s.Start))
	wrap.Children(func() {
		on := a.npCommentsOut()
		tint := color
		if on {
			tint = white
		}
		// TODO(mygo 1.0): this handler changes a.npComments, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		commentIcon(size, tint, n > 0).OnClick(func() {
			if on {
				a.npComments = false
			} else {
				a.openNpComments()
			}
		})
		if n > 0 {
			// TODO(mygo 1.0): notchCount no longer takes a context: give the key to the element it makes with .Key
			notchCount(commentBadge(n), size, tint)
		}
	})
	return wrap
}

// commentBadge is a count as NetEase's apps show one by a button: up to
// 999+, then in 万 (w), up to 100w+.
func commentBadge(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 10000:
		return "999+"
	case n < 100000:
		return fmt.Sprintf("%dw+", n/10000)
	case n < 1000000:
		return "10w+"
	}
	return "100w+"
}

// barCommentButton is commentCountButton in the player bar, by the heart:
// a click brings the song's comments out over the page shown, as a row's
// button does, and again puts them away; on Now Playing, they come out in
// its own drawer.
// Without counted, the count is only in its tooltip.
func (a *app) barCommentButton(tr *netease.Track, size float32, color s.Color, counted bool) ui.Element {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !commentable(tr) {
		return ui.Box()
	}
	cs := a.commentsFor(tr)
	n := 0
	if cs.loaded {
		n = cs.total
	}
	shown := n
	if !counted {
		shown = 0
	}
	wrap := ui.Box().Style(s.Width(countSlot(size, counted)), s.Height(size+16), s.Align(s.Start)).Label("播放栏评论")
	wrap.Children(func() {
		if !a.nowPlaying && a.songCommentsOut(tr.ID) {
			color = a.pal.text
		}
		button := commentIcon(size, color, shown > 0)
		if cs.loaded {
			button.Tooltip(fmt.Sprintf("%d 条评论", n))
		}
		button.OnClick(func() {
			if a.nowPlaying {
				a.openNpComments()
			} else {
				a.toggleSongComments(*tr)
			}
		})
		if shown > 0 {
			// TODO(mygo 1.0): notchCount no longer takes a context: give the key to the element it makes with .Key
			notchCount(commentBadge(n), size, color)
		}
	})
	return wrap
}

// commentIcon is the speech bubble of the comments, a little smaller than
// the heart beside it, in a button as big as the heart's; notched, its
// upper right is open for the count.
func commentIcon(size float32, color s.Color, notched bool) ui.Element {
	icon := iconComment
	if notched {
		icon = iconCommentNotch
	}
	// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
	return iconButton(icon, size*0.9, color, "评论").Style(s.Width(size+16), s.Height(size+16))
}
