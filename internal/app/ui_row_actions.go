package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A song's row, under the pointer, shows what can be done with it without
// playing it, after its title, as NetEase's own app does (#245): download
// it, add it to a playlist, read its comments, and its menu. They keep
// their room in the row, which they come into as it is looked at, and stay
// while a menu one of them opened is open.

// The icons of a row's buttons, drawn round as NetEase draws them.
var (
	iconRowDownload   = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 7.5v8"/><path d="m8.5 12.5 3.5 3.5 3.5-3.5"/>`)
	iconRowDownloaded = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="m8 12.4 2.8 2.8 5.2-5.6"/>`)
	iconRowAdd        = strokeIcon(`<rect x="3.5" y="3.5" width="17" height="17" rx="4.5"/><path d="M12 8.5v7"/><path d="M8.5 12h7"/>`)
	// iconBarAdd is iconRowAdd for the player bar, its lines on whole units
	// so that crisp draws them on whole pixels at 150 % (TestBarToolsCrisp).
	iconBarAdd = strokeIcon(`<rect x="4" y="4" width="16" height="16" rx="4.5"/><path d="M12 8v8"/><path d="M8 12h8"/>`)
)

// rowActsSize is how large a row's icons are, and rowActsW how wide its
// four buttons are together: each the icon and 12 round it, 2 apart.
const (
	rowActsSize = 16
	rowActsW    = 4*(rowActsSize+12) + 3*2
)

// rowActsFit reports whether a page w wide has room for a row's buttons.
func rowActsFit(w float32) bool { return w >= 640 }

// rowActsHeld reports whether a menu one of tr's row's buttons opened is
// open: the row keeps them, and its hover.
func (a *app) rowActsHeld(tr *netease.Track) bool {
	return a.menu.open && a.more.rowActs == tr.ID && tr.ID != 0
}

// rowActs are tr's buttons in its row, listed in pid if set, shown as the
// row is looked at (hover). A file NetEase knows nothing of has its menu only.
func (a *app) rowActs(row ui.Element, tr *netease.Track, pid int64, hover *ui.Signal[bool]) {
	p := a.pal
	held := a.rowActsHeld(tr)
	acts := ui.Row().Key("acts").Style(s.Width(rowActsW), s.NoShrink(true), s.Margin(0, 10, 0, 0), s.Gap(2), s.Align(s.Center), s.Justify(s.End),
		ui.Animate(&ui.Transition{Opacity: true, Animation: motionHover}),
		s.Dynamic(func() s.Attr {
			if hover.Get() || held {
				return s.Opacity(1)
			}
			return s.Opacity(0)
		}))
	ink := p.muted
	song := *tr
	// A right click on one of them is on the row: its menu.
	menu := func(b ui.Element) ui.Element {
		a.songContext(b, &song, pid)
		return b
	}
	acts.Children(func() {
		ui.Show(func() bool { return hover.Get() || held }, func() {
			netEase := tr.ID > 0 && tr.ProgramID == 0
			if netEase {
				if a.downloadedSong(tr) {
					done := menu(iconButton(iconRowDownloaded, rowActsSize, p.accent.Alpha(0.85), "已下载"))
					done.Tooltip("已下载")
				} else {
					b := menu(iconButton(iconRowDownload, rowActsSize, ink, "下载")).Tooltip("下载")
					b.OnClick(func() { a.startDownload(song) })
				}
				add := menu(iconButton(iconRowAdd, rowActsSize, ink, "添加到歌单")).Tooltip("添加到歌单")
				add.OnClick(func() {
					a.rowAddTo(add, song, pid)
				})
			} else {
				// Their room kept, the rows' columns stay in line.
				ui.Box().Style(s.Width(2*(rowActsSize+12)+2), s.Height(rowActsSize+12))
			}
			if commentable(tr) {
				cm := menu(iconButton(iconComment, rowActsSize-1, ink, "查看评论")).Tooltip("评论")
				if a.songCommentsOut(tr.ID) {
					cm.Style(s.TextColor(p.text))
				}
				cm.OnClick(func() {
					a.toggleSongComments(song)
				})
			} else {
				ui.Box().Style(s.Width(rowActsSize+12), s.Height(rowActsSize+12))
			}
			more := menu(iconButton(iconMore, rowActsSize, ink, "更多")).Tooltip("更多")
			more.OnClick(func() {
				a.more.rowActs = song.ID
				a.menuBelow(more, false, a.songActions(&song, pid), a.songHead(&song))
			})
		})
	})
}

// downloadedSong reports whether tr is downloaded, its file in the
// downloads.
func (a *app) downloadedSong(tr *netease.Track) bool {
	if tr.LocalPath != "" {
		return a.inDownloads(tr.LocalPath)
	}
	return a.downloaded(tr.ID)
}

// rowAddTo opens, under b, the playlists to add tr to, as 添加到歌单 of its
// menu lists them; signed out, it asks to sign in.
func (a *app) rowAddTo(b ui.Element, tr netease.Track, pid int64) {
	if a.profile == nil {
		a.toast.Set("登录后才能添加到歌单")
		a.openLogin()
		return
	}
	for _, act := range a.playlistActions(&tr, pid) {
		if act.sub != nil {
			a.more.rowActs = tr.ID
			a.menuBelow(b, false, act.sub, a.songHead(&tr))
			return
		}
	}
}

// withComments adds 查看评论 to group, a group of tr's menu: its comments
// come out over the page. The song playing has none: the bar and Now
// Playing have its comments' button, and the bar's menu, a row longer, no
// longer fit a short window. On Now Playing, another song's drawer would
// come out behind it.
func (a *app) withComments(group []menuAction, tr netease.Track) []menuAction {
	if !commentable(&tr) || a.nowPlaying.Get() {
		return group
	}
	if cur := a.pl.Current(); cur != nil && cur.ID == tr.ID {
		return group
	}
	return append(group, menuAction{label: "查看评论", icon: iconComment, do: func() { a.openSongComments(tr) }})
}

// openSongComments brings the comments of tr out over the page.
func (a *app) openSongComments(tr netease.Track) {
	if !a.songCommentsOut(tr.ID) {
		a.toggleSongComments(tr)
	}
}

// commentAbout keys the line of the comments' drawer saying whose they
// are (drawComments).
type commentAbout struct{ text string }
