package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// These load a page of a thread's comments, and like a comment or unlike
// it, with NetEase; tests replace them.
var (
	threadComments = netease.ThreadComments
	likeComment    = netease.LikeComment
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// commentState is the comments of a thread, the song's or episode's Now
// Playing shows, or those of what a page is about (ui_social.go): the hot
// ones, and the latest, loaded a page at a time as they scroll.
type commentState struct {
	track   int64  // the song, for Now Playing's
	thread  string // whose comments they are, as NetEase names it
	hot     []netease.Comment
	latest  []netease.Comment
	total   int
	more    bool
	loaded  bool
	loading bool
	err     string
	scroll  ui.ScrollState
	draft   commentDraft // the comment being written
	// newest shows the latest comments in place of the best: the
	// drawer's 精彩 / 最新. A thread with no best ones shows the latest.
	newest    bool
	swapped   bool           // the listener chose one or the other, which comes in
	scrollNew ui.ScrollState // where the latest are scrolled to
}

// commentViews are the drawer's two lists of comments.
var commentViews = []string{"精彩", "最新"}

// showsNewest reports whether the latest comments show, rather than the best.
func (cs *commentState) showsNewest() bool { return cs.newest || cs.loaded && len(cs.hot) == 0 }

// choosable reports whether there is a choice of best or latest to make.
func (cs *commentState) choosable() bool { return len(cs.hot) > 0 }

// showNewest shows the latest comments, or the best.
func (cs *commentState) showNewest(on bool) {
	if cs.newest != on {
		cs.newest, cs.swapped = on, true
	}
}

// commentPage is how many comments a page loads.
const commentPage = 30

// commentsFor makes the comments those of tr, loading their first page
// once it changed: Now Playing does it as it shows, for the count on the
// pane's tab.
func (a *app) commentsFor(tr *netease.Track) *commentState {
	cs := &a.comments
	if cs.track != tr.ID {
		*cs = commentState{track: tr.ID, thread: tr.Thread()}
		a.loadComments(cs)
	}
	return cs
}

// loadComments loads the next page of comments of cs.
func (a *app) loadComments(cs *commentState) {
	if cs.loading {
		return
	}
	thread, offset := cs.thread, len(cs.latest)
	cs.loading, cs.err = true, ""
	go func() {
		page, err := threadComments(thread, offset, commentPage)
		a.post(func() {
			if cs.thread != thread {
				return
			}
			cs.loading = false
			if err != nil {
				cs.err = "评论加载失败"
				return
			}
			cs.loaded = true
			if offset == 0 {
				cs.hot = page.Hot
			}
			// New comments shift the pages: those already shown come again.
			seen := make(map[int64]bool, len(cs.latest))
			for _, cm := range cs.latest {
				seen[cm.ID] = true
			}
			for _, cm := range page.Latest {
				if !seen[cm.ID] {
					cs.latest = append(cs.latest, cm)
				}
			}
			cs.total, cs.more = page.Total, page.More && len(page.Latest) > 0
		})
	}()
}

// commentsTab names the comments' pane, with how many there are.
func (a *app) commentsTab() string {
	if n := a.commentCount(); n > 0 {
		return "评论 " + count(n)
	}
	return "评论"
}

// commentCount is the count the comments' tab shows: the last song's
// while the next one's loads, so that it rolls from one to the other.
func (a *app) commentCount() int {
	switch cs := &a.comments; {
	case cs.loaded:
		return cs.total
	case cs.err != "":
		return 0
	}
	return a.tabCount.n
}

// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
// rollState is a count as it rolls from one value to another.
type rollState struct {
	n    int
	up   bool    // whether it went up, last it changed
	exit *motion // where the characters shown go as it changes
}

// rollLine is how far a character rolls, about a line of the tab's text.
const rollLine = 16

// rollCount is rollText in the size of the comments' count.
func rollCount(st *rollState, n int, text string, fg style.Color) {
	rollText(st, n, text, fg, 13)
}

// rollText shows n as text, each character in a slot of its own, as
// the wheels of a counter: one that changes rolls out as the next rolls
// in, upward as n grows and downward as it shrinks, the others staying.
func rollText(st *rollState, n int, text string, fg style.Color, size float32) {
	if n != st.n {
		st.up = n > st.n
		dir := float32(1)
		if !st.up {
			dir = -1
		}
		if st.exit != nil {
			// The characters shown leave from this frame on, which first
			// knows the way.
			st.exit.Y = -dir * rollLine
		}
		// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		st.n, st.exit = n, &motion{}
	}
	dir := float32(1)
	if !st.up {
		dir = -1
	}
	chars := []rune(text)
	// Clipped to its line, a character leaves out of sight.
	ui.Row().Style(style.Overflow(style.ClipY)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, ch := range chars {
			// Slots go by their place from the right, as the wheels of a
			// counter do: the units are always the last.
			k := len(chars) - 1 - i
			roll := ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.15}, Delay: time.Duration(k) * 30 * time.Millisecond}
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
			slot := ui.Box().Key(k).Style(appear(roll, false, &motion{Y: dir * rollLine, Collapse: true}, &motion{Collapse: true})...)
			slot.Children(func() {
				ui.Text(string(ch)).Key(ch).Style(style.FontSize(size), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(fg)).
					Style(appear(roll, true, &motion{Y: dir * rollLine}, st.exit)...)
			})
		}
	})
}

// count formats a count as people in China read it, to a tenth of a 万.
func count(n int) string {
	if n >= 1e4 && n < 1e6 {
		return fmt.Sprintf("%.1f万", float64(n)/1e4)
	}
	return plays(float64(n))
}

type commentKey struct {
	hot bool
	id  int64
}

// commentsPane lists the comments of cs: the hot ones, then the latest,
// which load on as they scroll into view.
// It is on the drawer, a pane that takes the theme (the user, 1.3.7-test.6),
// in the drawer's ink.
func (a *app) commentsPane(cs *commentState) {
	c := ui.Current()
	ink := a.cmInk()
	a.commentComposer(cs)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(cs.hot) == 0 && len(cs.latest) == 0 {
		if cs.loading || !cs.loaded && cs.err == "" {
			a.mk.comments = time.Now() // what comes in place of the skeleton fades in
			ui.Column().Style(style.Grow(1), style.Padding(4, 8, 0, 0), style.Gap(2)).Children(func() {
				s := a.cmShimmer()
				s.text(13, 1.3).Style(style.Width(56), style.Margin(18, 12, 6, 12))
				commentSkeleton(s, 6)
			})
			return
		}
		ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(14)).Children(func() {
			switch {
			case cs.err != "":
				// TODO(mygo 1.0): .TextColor(ink.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(cs.err).Style(style.FontSize(15), style.TextColor(ink.Alpha(0.5)))
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconComment, "重试", ink.Alpha(0.14), ink).OnClick(func() {
					a.loadComments(cs)
				})
			default:
				// TODO(mygo 1.0): .TextColor(ink.Alpha(0.3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconComment).Style(style.Width(40), style.Height(40), style.TextColor(ink.Alpha(0.3)))
				// TODO(mygo 1.0): .TextColor(ink.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("还没有评论，快来抢沙发").Style(style.FontSize(17), style.FontWeight(600), style.TextColor(ink.Alpha(0.45)))
			}
		})
		return
	}
	now := c.Now()
	// The best and the latest are lists of their own, each scrolled where
	// it was left: the one chosen fades in, what it holds rising a little,
	// as a settings category does.
	newest := cs.showsNewest()
	key, at := "comments", &cs.scroll
	if newest && cs.choosable() {
		key, at = "comments-new", &cs.scrollNew
	}
	scroll := ui.ScrollView().Key(key).Style(style.Grow(1), style.Padding(4, 8, 48, 0)).TrackScroll(at)
	if cs.swapped {
		// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
		a.enterAfterPaint(scroll, style.Transform{}, motionSwap)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !newest {
		scroll.Children(func() {
			col := ui.Column().Style(style.Gap(2))
			if cs.swapped {
				a.enterAfterPaint(col, style.Transform{Y: 8}, motionSwap)
			}
			col.Children(func() {
				// Over a copy: a row's delete takes its comment out of the
				// lists as the rows are built (removeComment), which read
				// past their new ends crashed the app.
				hot := cs.hot
				for i := range hot {
					// TODO(mygo 1.0): commentRow no longer takes a context: give the key to the element it makes with .Key
					a.commentRow(cs, &hot[i], now)
				}
				ui.Row().Key("foot").Style(style.Height(56), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					more := ui.ButtonBase().Key("to-newest").Style(style.Padding(6, 14), style.Radius(999)).FocusRing(false).Label("查看最新评论")
					a.pressPose(more, 0.96)
					veil := a.inkOn(false).hover
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if !more.Hovered() {
						veil = veil.Alpha(0)
					}
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
					more.Style(style.Background(more.AnimateColor("bg", veil, motionHover)))
					more.Children(func() {
						// TODO(mygo 1.0): .TextColor(ink.Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("查看最新评论").Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(ink.Alpha(0.6)))
					})
					more.OnClick(func() {
						cs.showNewest(true)
					})
				})
			})
		})
		return
	}
	var end ui.Rect
	scroll.Children(func() {
		col := ui.Column().Style(style.Gap(2))
		if cs.swapped {
			a.enterAfterPaint(col, style.Transform{Y: 8}, motionSwap)
		}
		col.Children(func() {
			latest := cs.latest
			// A comment deleted leaves where it was, those after it
			// closing up (list_leave.go).
			list := "comments:" + cs.thread
			keys := make([]any, len(latest))
			for i := range latest {
				keys[i] = latest[i].ID
			}
			leaving := a.keyedRowsLeaving(list, cs.thread, keys, func(i int) any { return latest[i] }, 10)
			for _, l := range leaving {
				cm := l.item.(netease.Comment)
				l.draw = func() {
					// TODO(mygo 1.0): commentRow no longer takes a context: give the key to the element it makes with .Key
					a.commentRow(cs, &cm, now)
				}
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for r := range len(latest) + len(leaving) {
				i, gone := leaveRow(leaving, r)
				if gone != nil {
					a.leaveGhost(leaving, gone, 2)
					continue
				}
				id := latest[i].ID
				row := ui.Column().Key(commentKey{false, id})
				if y := a.leaveShift(leaving, i, 2, now); y > 0 {
					// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
					row.Style(style.Translate(0, y))
				}
				row.Children(func() {
					// TODO(mygo 1.0): commentRow no longer takes a context: give the key to the element it makes with .Key
					a.commentRow(cs, &latest[i], now)
				})
				a.keyedRowLaid(list, id, row.LayoutBounds().H)
			}
			if cs.loading {
				a.mk.comments = time.Now()
				// TODO(mygo 1.0): commentSkeleton no longer takes a context: give the key to the element it makes with .Key
				commentSkeleton(a.cmShimmer(), 2)
			}
			ui.Row().Key("foot").Style(style.Height(56), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case cs.loading:
				case cs.err != "":
					// TODO(mygo 1.0): .Background(ink.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					retry := ui.ButtonBase().Key("retry").Style(style.Padding(6, 14), style.Radius(999), style.Background(ink.Alpha(0.1))).Label("重试")
					retry.Children(func() {
						// TODO(mygo 1.0): .TextColor(ink.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("加载失败，点按重试").Style(style.FontSize(12.5), style.TextColor(ink.Alpha(0.7)))
					})
					retry.OnClick(func() {
						a.loadComments(cs)
					})
				case !cs.more:
					// TODO(mygo 1.0): .TextColor(ink.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("没有更多评论了").Style(style.FontSize(12), style.TextColor(ink.Alpha(0.35)))
				}
			})
			end = ui.Box().Key("end").Style(style.Height(0)).Bounds()
		})
	})
	// The next page, once the foot is within a screen of coming into view.
	if box := scroll.Bounds(); cs.more && !cs.loading && cs.err == "" && end.W > 0 && end.Y < box.Y+box.H*2 {
		a.loadComments(cs)
	}
}

func commentHeading(title string) { commentHeadingIn(title, white) }

// commentHeadingIn is commentHeading in ink.
func commentHeadingIn(title string, ink style.Color) {
	// TODO(mygo 1.0): .TextColor(ink.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(title).Style(style.FontSize(13), style.FontWeight(700), style.TextColor(ink.Alpha(0.55)), style.LetterSpacing(0.2), style.Padding(18, 12, 6, 12))
}

// commentRow is a comment: who wrote it, what, and what it replies to,
// when, from where, and how many liked it, with a thumb to like it too.
func (a *app) commentRow(cs *commentState, cm *netease.Comment, now time.Time) {
	ink := a.cmInk()
	row := ui.Row().Style(style.Padding(12), style.Gap(12), style.Radius(14), style.Align(style.Start))
	a.commentIn(row)
	row.Children(func() {
		a.avatar(cm.User.AvatarURL, 34, ink.Alpha(0.1))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink.Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(cm.User.Nickname).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(ink.Alpha(0.6)), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				ui.Spacer()
				a.commentDelete(cs, cm)
				// TODO(mygo 1.0): commentLike no longer takes a context: give the key to the element it makes with .Key
				a.commentLike(cs, cm)
			})
			// TODO(mygo 1.0): .TextColor(ink.Alpha(0.92)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(cm.Content).Style(style.FontSize(15), style.LineHeight(1.55), style.TextColor(ink.Alpha(0.92)))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(cm.BeReplied) > 0 {
				r := cm.BeReplied[0]
				if r.Content == "" {
					r.Content = "该评论已删除"
				}
				// TODO(mygo 1.0): .Background(ink.Alpha(0.07)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Padding(8, 12), style.Radius(14), style.Background(ink.Alpha(0.07))).Children(func() {
					ui.RichText(func() {
						ui.Text("@"+r.User.Nickname+"：").Style(style.TextColor(ink.Alpha(0.75)), style.FontWeight(600))
						ui.Text(r.Content).Style(style.TextColor(ink.Alpha(0.6)))
					}).Style(style.FontSize(13), style.LineHeight(1.5), style.MaxLines(3))
				})
			}
			meta := commentTime(time.UnixMilli(cm.Time), now)
			if loc := cm.IPLocation.Location; loc != "" {
				meta += " · " + loc
			}
			// TODO(mygo 1.0): .TextColor(ink.Alpha(0.38)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(meta).Style(style.FontSize(11.5), style.TextColor(ink.Alpha(0.38)))
		})
	})
}

// commentLike is a comment's thumb, with how many liked it, which likes it
// or unlikes it: in red once liked.
func (a *app) commentLike(cs *commentState, cm *netease.Comment) {
	ink := a.cmInk()
	label, fg := "赞", ink.Alpha(0.42)
	if cm.Liked {
		label, fg = "取消赞", a.pal.accent
	}
	b := ui.ButtonBase().Style(style.Gap(4), style.Padding(3, 6), style.Margin(-3, -6), style.Radius(999), style.Align(style.Center)).FocusRing(false).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && !cm.Liked {
		fg = ink.Alpha(0.75)
	}
	// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(style.TextColor(b.AnimateColor("fg", fg, motionHover)))
	b.Children(func() {
		icon := iconThumb
		if cm.Liked {
			icon = iconThumbFill
		}
		ui.Icon(icon).Style(style.Width(13), style.Height(13))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cm.LikedCount > 0 {
			ui.Text(count(cm.LikedCount)).Style(style.FontSize(12), style.FontFeatures("tnum"))
		}
	})
	b.OnClick(func() {
		a.toggleCommentLike(cs, cm.ID)
	})
}

// toggleCommentLike likes a comment, or unlikes it, at once in the app and
// then with NetEase, which may refuse: it goes back then. Signed out, it
// asks the listener to sign in.
func (a *app) toggleCommentLike(cs *commentState, id int64) {
	if a.profile == nil {
		a.openLogin()
		return
	}
	thread, like := cs.thread, true
	if cm := cs.find(id); cm != nil {
		like = !cm.Liked
	}
	cs.setLiked(id, like)
	go func() {
		err := likeComment(thread, id, like)
		a.post(func() {
			if err != nil && cs.thread == thread {
				cs.setLiked(id, !like)
				a.toast = "操作失败，请稍后再试"
			}
		})
	}()
}

// find returns the comment id, hot or latest, or nil.
func (cs *commentState) find(id int64) *netease.Comment {
	for _, list := range [][]netease.Comment{cs.hot, cs.latest} {
		for i := range list {
			if list[i].ID == id {
				return &list[i]
			}
		}
	}
	return nil
}

// setLiked marks the comment id liked, or not, counting the listener in or
// out, both where it is hot and where it is latest.
func (cs *commentState) setLiked(id int64, like bool) {
	for _, list := range [][]netease.Comment{cs.hot, cs.latest} {
		for i := range list {
			if cm := &list[i]; cm.ID == id && cm.Liked != like {
				cm.Liked = like
				if like {
					cm.LikedCount++
				} else {
					cm.LikedCount = max(cm.LikedCount-1, 0)
				}
			}
		}
	}
}

// avatar shows a listener's picture, round, over empty while it loads.
func (a *app) avatar(url string, size float32, empty style.Color) {
	bmp := bitmap(a.art.get(netease.Sized(url, int(size*3)), false))
	box := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.NoShrink(true))
	in := artIn(box, bmp)
	if in < 1 {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Style(style.Background(empty))
	}
	box.Children(func() { artImage(bmp, size/2, in) })
}

// commentTime says when a comment was written, as NetEase does: in
// minutes or hours while recent, then by the day.
func commentTime(t, now time.Time) string {
	d := now.Sub(t)
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d分钟前", int(d/time.Minute))
	case y1 == y2 && m1 == m2 && d1 == d2:
		return t.Format("15:04")
	case now.AddDate(0, 0, -1).Format("20060102") == t.Format("20060102"):
		return "昨天 " + t.Format("15:04")
	case y1 == y2:
		return fmt.Sprintf("%d月%d日", m1, d1)
	default:
		return fmt.Sprintf("%d年%d月%d日", y1, m1, d1)
	}
}
