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

// commentDraft is the comment being written, in the thread it is kept with.
type commentDraft struct {
	text    *ui.Signal[string]
	box     ui.Element
	sending *ui.Signal[bool]
	// armed is the comment of the listener's a first click on 删除 asked
	// about, until when a second deletes it.
	armed     int64
	armedTill time.Time
}

// draftSignals makes sure the draft's signals are there, as a thread's
// state is made anew.
func (d *commentDraft) draftSignals() {
	if d.text == nil {
		d.text = ui.NewSignal("")
	}
	if d.sending == nil {
		d.sending = ui.NewSignal(false)
	}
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
	d.draftSignals()
	n := ui.NewMemo(func() int { return utf8.RuneCountInString(d.text.Get()) })
	over := func() bool { return n.Get() > commentLimit }
	ui.Row().Key("compose").Style(s.Margin(4, 8, 6, 12), s.Padding(4, 4, 4, 16), s.Gap(8), s.Radius(999), s.Align(s.Center), s.Background(ink.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(ink.Alpha(0.1))).Children(func() {
		ui.Show(func() bool { return a.profile == nil }, func() {
			b := ui.ButtonBase().Key("compose-login").Style(s.Grow(1), s.Height(32), s.Align(s.Center)).FocusRing(false).Label("登录后发表评论")
			b.Children(func() {
				ui.Text("登录后发表评论，评论会同步到网易云音乐").Style(s.FontSize(13), s.TextColor(ink.Alpha(0.5)))
			})
			b.OnClick(func() {
				a.openLogin()
			})
		}, func() {
			in := ui.TextInputBase(d.text).Placeholder("说点什么，评论会同步到网易云音乐")
			in.Key("compose-input")
			in.Label("发表评论")
			in.Style(s.Grow(1), s.MinWidth(0), s.FontSize(13.5), s.TextColor(ink))
			in.Ref(&d.box)
			ui.Show(func() bool { return n.Get() > 0 }, func() {
				ui.Textf("%d/%d", n, commentLimit).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(func() s.Color {
					if over() {
						return a.pal.accent
					}
					return ink.Alpha(0.4)
				}))
			})
			ready := func() bool { return n.Peek() > 0 && !over() && !d.sending.Peek() }
			send := ui.ButtonBase().Key("compose-send").Style(s.Height(32), s.Padding(0, 16, 0, 16), s.Radius(999), s.Align(s.Center), s.Background(func() s.Color {
				if ready() {
					return a.pal.accent
				}
				return ink.Alpha(0.1)
			})).FocusRing(false).Label("发送")
			send.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
			send.Children(func() {
				ui.Text(func() string {
					if d.sending.Get() {
						return "发送中…"
					}
					return "发送"
				}).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(func() s.Color {
					if ready() {
						return white // on the accent
					}
					return ink.Alpha(0.55)
				}))
			})
			send.OnClick(func() {
				if ready() {
					a.sendComment(cs)
				}
			})
			in.OnSubmit(func() {
				if ready() {
					a.sendComment(cs)
				}
			})
		})
	})
}

// sendComment posts the draft, and puts it first among the latest once
// NetEase took it.
func (a *app) sendComment(cs *commentState) {
	d := &cs.draft
	d.draftSignals()
	thread, text := cs.thread, d.text.Peek()
	d.sending.Set(true)
	go func() {
		cm, err := addComment(thread, text)
		a.post(func() {
			if cs.thread == thread {
				d.sending.Set(false)
			}
			if err != nil {
				a.say("comment", commentFailure(err))
				return
			}
			if cs.thread == thread {
				d.text.Set("")
			}
			a.say("comment", "评论已发送，已同步到网易云音乐")
			if cs.thread != thread {
				return
			}
			if cm.ID == 0 || cm.Content == "" {
				// NetEase took it but said nothing of it: load them again.
				cs.hot, cs.latest, cs.total, cs.more, cs.loaded, cs.err = nil, nil, 0, false, false, ""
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
	armed := ui.NewSignal(d.armed == cm.ID && now.Before(d.armedTill))
	if armed.Peek() {
		c.After(d.armedTill.Sub(now), func() {
			armed.Set(false)
			d.armed = 0
		})
	}
	label := func() string {
		if armed.Get() {
			return "确认删除"
		}
		return "删除"
	}
	b := ui.ButtonBase().Key("delete").Style(s.Padding(3, 6), s.Margin(-3, 0), s.Radius(999), s.Hover(s.TextColor(ink.Alpha(0.8)))).FocusRing(false).Label(func() string { return label() + "评论" })
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(func() s.Color {
			if armed.Get() {
				return a.pal.accent
			}
			return ink.Alpha(0.42)
		}))
	})
	b.OnClick(func() {
		if armed.Peek() {
			armed.Set(false)
			d.armed = 0
			a.removeComment(cs, cm.ID)
			return
		}
		d.armed, d.armedTill = cm.ID, now.Add(4*time.Second)
		armed.Set(true)
		c.After(4*time.Second, func() {
			armed.Set(false)
			d.armed = 0
		})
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
	// The rows show it gone.
	cs.moved()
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
				cs.moved()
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
		on := ui.NewSignal(a.npCommentsOut())
		tint := func() s.Color {
			if on.Get() {
				return white
			}
			return color
		}
		icon := commentIcon(size, color, n > 0)
		icon.Style(s.TextColor(tint))
		icon.OnClick(func() {
			if on.Peek() {
				a.setNpComments(false)
				on.Set(false)
			} else {
				a.openNpComments()
				on.Set(true)
			}
		})
		if n > 0 {
			notchCount(commentBadge(n), size, tint())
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
	wrap := ui.Box().Style(s.Width(countSlot(size, counted)), s.Height(size+16), s.Align(s.Start)).Label("播放栏评论")
	wrap.Children(func() {
		// The count and the lit state follow the comments' revision:
		// built once, the badge kept its first total (often none)
		// and the drawer-out highlight never came or went.
		ui.DynamicOn(cs.at().Get, func(int) {
			n := 0
			if cs.loaded {
				n = cs.total
			}
			shown := n
			if !counted {
				shown = 0
			}
			col := color
			if !a.nowPlaying.Get() && a.songCommentsOut(tr.ID) {
				col = a.pal.text
			}
			button := commentIcon(size, col, shown > 0)
			if cs.loaded {
				button.Tooltip(fmt.Sprintf("%d 条评论", n))
			}
			button.OnClick(func() {
				if a.nowPlaying.Get() {
					a.openNpComments()
				} else {
					a.toggleSongComments(*tr)
				}
			})
			if shown > 0 {
				notchCount(commentBadge(n), size, col)
			}
		})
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
