package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The comments of Now Playing have no tab of their own: the comments
// button by the heart brings them out from the right in a drawer of
// glass, over whatever pane shows, and the lyrics beside the cover make
// room for it where the window is wide enough; the button again, or the
// cross on the drawer, puts them away.

// npDrawerW is how wide the drawer is, at most.
const npDrawerW = 404

// npDrawerMove is how the drawer comes out and goes back.
var npDrawerMove = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.06}}

// npDrawerWidth is how wide the drawer is in a view w wide.
func npDrawerWidth(w float32) float32 {
	return min(npDrawerW, max(300, w*0.36))
}

// npDrawerRoom is how much more room the pane beside the cover leaves at
// its right in a view w wide, the drawer out, to stay clear of it: none in
// a window too narrow to spare it, where the drawer goes over the pane.
func npDrawerRoom(w float32) float32 {
	if w < 1100 {
		return 0
	}
	return max(0, npDrawerWidth(w)+48-npSideX(w))
}

// commentDrawer is the drawer of tr's comments, as far out as a.npDrawer
// says, in a view w wide.
func (a *app) commentDrawer(tr *netease.Track, w float32) {
	if a.npDrawer <= 0.001 {
		return
	}
	a.drawComments(commentDrawerLook{
		key: "comment-drawer", k: a.npDrawer, opacity: 1, out: a.npCommentsOut(),
		w: npDrawerWidth(w), top: topBar() + 4, bottom: 16,
		// The count rolls as it changes, from one song's to the next, and
		// holds the last song's while the next one's loads.
		cs: a.commentsFor(tr), count: a.commentCount(), roll: &a.tabCount, close: func() { a.setNpComments(false) },
	})
}

// commentDrawerLook is where a drawer of comments is, and whose they are.
type commentDrawerLook struct {
	key         string
	k, opacity  float32 // how far out it is, and how opaque the view is it is over
	out         bool
	still       bool // it fades where it is rather than come from the side
	w           float32
	top, bottom float32
	cs          *commentState
	count       int
	about       string // whose comments they are, under the title: a song's
	roll        *rollState
	close       func()
}

// drawComments is a drawer of comments at the right of a view.
func (a *app) drawComments(l commentDrawerLook) {
	slide := (1 - l.k) * (l.w + 40)
	if l.still {
		slide = 0
	}
	// TODO(mygo 1.0): .Top(l.top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Bottom(l.bottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(l.w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Right(16 - slide) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Opacity(clamp01(l.k*1.6) * l.opacity) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(a.cmInk()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	drawer := ui.Column().Key(l.key).Style(s.Position(s.Absolute), s.Top(l.top), s.Bottom(l.bottom), s.Width(l.w), s.Right(16-slide), s.Padding(20, 14, 0, 20), s.Opacity(clamp01(l.k*1.6)*l.opacity), s.TextColor(a.cmInk())).Label("评论")
	a.paneSurfaceAt(drawer, 26, false, l.w, sceneMenu)
	if !l.out {
		// Going back, it takes no clicks.
		drawer.PassThrough(true)
	}
	drawer.Children(func() {
		text, label := "", "评论"
		if l.count > 0 {
			text = " " + count(l.count)
			label += text
		}
		ui.Row().Key("comment-drawer-head").Label(label).Style(s.Gap(4), s.Align(s.Center), s.Padding(0, 6, 6, 0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(a.cmInk()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("评论").Style(s.FontSize(18), s.FontWeight(800), s.TextColor(a.cmInk()))
			rollCount(l.roll, l.count, text, a.cmInk().Alpha(0.55))
			ui.Spacer()
			// The best, or the latest: once there are best ones to
			// choose, the switch fades in.
			if cs := l.cs; cs.choosable() {
				at := 0
				if cs.showsNewest() {
					at = 1
				}
				views := ui.Box().Key("comment-views").Style(s.Margin(0, 6, 0, 0))
				// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
				a.enterAfterPaint(views, s.Transform{}, motionFade)
				views.Children(func() {
					// TODO(mygo 1.0): segmentedControl no longer takes a context: give the key to the element it makes with .Key
					a.segmentedControl(&at, commentViews, true, func(i int) { cs.showNewest(i == 1) })
				})
			}
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(iconX, 16, a.cmInk().Alpha(0.75), "收起评论").OnClick(func() {
				l.close()
			})
		})
		if l.about != "" {
			// Whose they are: a song's, from its row. Another song's
			// comes in where the last one's was.
			// TODO(mygo 1.0): .TextColor(a.cmInk().Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			about := ui.Text(l.about).Key(commentAbout{l.about}).Style(s.FontSize(12.5), s.TextColor(a.cmInk().Alpha(0.55)), s.SingleLine(true), s.Margin(-4, 6, 6, 0))
			// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
			a.enterAfterPaint(about, s.Transform{Y: 4}, motionSwap)
		}
		ui.Column().Key("comment-drawer-body").Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.ClipY)).Children(func() {
			a.commentsPane(l.cs)
		})
	})
}

// cmInk is the ink of the comments, on the drawer: a pane that takes the
// theme, dark ink in a light one (the user, 1.3.7-test.6: it stayed dark).
func (a *app) cmInk() s.Color { return a.inkOn(false).text }

// cmShimmer is the skeleton of comments loading, in the drawer's ink.
func (a *app) cmShimmer() shimmer {
	ink := a.cmInk()
	return shimmer{base: ink.Alpha(0.1), sheen: ink.Alpha(0.2)}.in()
}

// npCommentsHere reports whether the pane Now Playing shows is where the
// comments' drawer comes out: the lyrics, or an episode's words in their
// place. Over the other panes it stays away, and comes back with the
// lyrics (the owner, 2026-12-01: it stayed out over them).
func (a *app) npCommentsHere() bool {
	switch a.npPane {
	case paneLyrics, paneProgram, paneCaptions:
		return true
	}
	return false
}

// npCommentsOut reports whether the drawer is out.
func (a *app) npCommentsOut() bool { return a.npComments && a.npCommentsHere() }

// setNpComments brings the drawer out or puts it away, and bumps the
// pane revision the layer follows: the made-once layer read
// npComments at build, so a click while it was already showing
// changed nothing on screen (the button lit, the drawer stayed).
func (a *app) setNpComments(out bool) {
	a.npComments = out
	a.npPaneRevision().Set(a.npPaneRevision().Peek() + 1)
}

// openNpComments brings the drawer out, over the lyrics: from another
// pane, the lyrics come first (an episode's words, for an episode), the
// pane the listener keeps choosing left as it is.
func (a *app) openNpComments() {
	a.npComments = true
	a.npPaneRevision().Set(a.npPaneRevision().Peek() + 1)
	if !a.npCommentsHere() {
		a.setNpPane(paneLyrics)
	}
}
