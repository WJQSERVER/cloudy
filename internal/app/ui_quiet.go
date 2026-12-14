package app

import (
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Through the quiet parts of a song, its intro, an interlude or its outro,
// the lyrics dim, and one of its hot comments (热评) rises in where they
// were, down the lyrics pane or in the middle of the stage, with who wrote
// it and how many liked it, giving way as the singing comes back. A long quiet shows a few, one after another; a song without
// lyrics shows them all along, and so does every song in 热评模式 all
// along (settings.HotAll), as NetEase’s 心动乐评 does. A click on one opens
// the comments. The listener turns them on (settings.HotComments).

const (
	quietLeast = 8 * time.Second         // the shortest quiet a comment shows in
	quietLead  = 1200 * time.Millisecond // into the quiet before it shows
	quietTail  = 1000 * time.Millisecond // before the singing, it is gone
	quietSlot  = 10 * time.Second        // about how long each shows in a long quiet
	quietRunes = 140                     // the longest comment shown
)

// quietState is the quiet parts of the song Now Playing shows, and the
// comment shown in one, kept as it fades away.
type quietState struct {
	track  int64
	lines  int  // how many lines they were found among
	all    bool // the whole song is one quiet (settings.HotAll)
	quiets []lyrics.Quiet
	cm     *netease.Comment
}

// quietComment returns the hot comment to show at pos, nil for none, and
// how long until that changes, 0 for never.
func (a *app) quietComment(tr *netease.Track, lines []lyrics.Line, loaded bool, pos time.Duration) (*netease.Comment, time.Duration) {
	if !a.settings.HotComments {
		return nil, 0
	}
	qs := &a.quiet
	all := a.settings.HotAll
	if qs.track != tr.ID || qs.lines != len(lines) || qs.all != all || qs.quiets == nil {
		qs.track, qs.lines, qs.all = tr.ID, len(lines), all
		qs.quiets = lyrics.Quiets(lines, tr.Length(), quietLeast)
		if (all || len(lines) == 0 && loaded) && tr.Length() >= quietLeast {
			qs.quiets = []lyrics.Quiet{{From: 0, To: tr.Length()}}
		}
		if qs.quiets == nil {
			qs.quiets = []lyrics.Quiet{}
		}
	}
	var hot []*netease.Comment
	if cs := &a.comments; cs.track == tr.ID {
		for i := range cs.hot {
			if n := utf8.RuneCountInString(cs.hot[i].Content); n > 0 && n <= quietRunes {
				hot = append(hot, &cs.hot[i])
			}
		}
	}
	if len(hot) == 0 {
		return nil, 0
	}
	shown := 0 // the comments the quiets before showed
	for _, q := range qs.quiets {
		from, to := q.From+quietLead, q.To-quietTail
		if pos < from {
			return nil, from - pos
		}
		// As many as fit about a slot each, sharing the quiet evenly.
		slots := max(1, int((to-from+quietSlot/2)/quietSlot))
		each := (to - from) / time.Duration(slots)
		if pos < to {
			slot := min(int((pos-from)/each), slots-1)
			next := to
			if slot+1 < slots {
				next = from + time.Duration(slot+1)*each
			}
			return hot[(shown+slot)%len(hot)], next - pos
		}
		shown += slots
	}
	return nil, 0
}

// quietCm is the hot comment the lyrics show under, kept as it fades out:
// the card follows it, and is made anew as another takes its place.
var quietCm = ui.NewSignal[*netease.Comment](nil)

// quietShown returns how far a hot comment has come in on el, the
// lyrics, from 0 to 1, keeping it to show as it goes, and whether one
// shows now.
func (a *app) quietShown(el ui.Element, tr *netease.Track, lines []lyrics.Line, loaded bool) (float32, bool) {
	c := ui.Current()
	// The song's position is the player's, not a signal: read it on the
	// window's clock while this shows, so the comment follows the song.
	pos := ui.NewSignal(a.pl.Position())
	ui.Effect(func() {
		pos.Get()
		// Paused, nothing moves the comment: the poll waits for a
		// frame that changes something, as a play or a seek does,
		// rather than waking five times a second for nothing.
		if !a.pl.Playing() {
			return
		}
		c.After(200*time.Millisecond, func() { pos.Set(a.pl.Position()) })
	})
	cm := ui.NewMemo(func() *netease.Comment {
		cm, _ := a.quietComment(tr, lines, loaded, pos.Get())
		return cm
	})
	dim := ui.AnimateTo(func() float32 {
		if cm.Get() != nil {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 600 * time.Millisecond})
	ui.Watch(cm.Get, func(c, _ *netease.Comment) {
		if c != nil {
			quietCm.Set(c)
		}
	})
	return dim.Get(), cm.Peek() != nil
}

// quietFaded is how much of the lyrics shows under a hot comment.
const quietFaded = 0.06

// quietUnder fades e, the lyrics, under a hot comment as far in as dim,
// and hides it once the comment is all in.
func quietUnder(e ui.Element, dim float32) ui.Element {
	if dim > 0.98 {
		e.Hidden(true)
	} else if dim > 0.01 {
		e.Style(ui.LiveOpacity(1 - (1-quietFaded)*dim))
	}
	return e
}

// quietCard shows the hot comment kept, top down the pane, as far in as
// dim.
func (a *app) quietCard(dim, top float32) {
	a.hotCard(dim, 22, func(card ui.Element) {
		card.Style(s.Position(s.Absolute)).Style(s.Top(top)).Style(s.Left(0)).Style(s.Right(24))
	})
}

// stageQuiet shows the hot comment kept in the middle of the stage, w
// wide, its lines sung at f, as far in as dim.
func (a *app) stageQuiet(dim, f, w float32) {
	ui.Show(func() bool { return dim > 0.01 && quietCm.Get() != nil }, func() {
		ui.Column().Key("quiet-stage").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
			a.hotCard(dim, min(34, max(24, f*0.55)), func(card ui.Element) { card.Style(s.Width(min(760, w*0.6))) })
		})
	})
}

// hotCard shows the hot comment kept, its words at size, as far in as dim;
// place puts it where it goes.
func (a *app) hotCard(dim, size float32, place func(ui.Element)) {
	ui.Show(func() bool { return dim > 0.01 && quietCm.Get() != nil }, func() {
		// A new comment takes the last one's place, rising in on its own.
		ui.Dynamic(func() {
			cm := quietCm.Get()
			card := ui.ButtonBase().Key("quiet").Style(s.Direction(s.Vertical), s.Align(s.Start), s.Padding(16, 12), s.Gap(14), s.Radius(14), s.Hover(s.Background(white.Alpha(0.06)))).FocusRing(false).Label("查看评论")
			place(card)
			card.Style(
				s.Opacity(dim),
				s.Enter(s.Opacity(0), s.Y(16)),
				ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}}}),
			)
			card.Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(white.Alpha(0.5))).Children(func() {
					ui.Icon(iconComment).Style(s.Width(14), s.Height(14))
					ui.Text("热评").Style(s.FontSize(12.5), s.FontWeight(700), s.LetterSpacing(0.6))
				})
				ui.Text(cm.Content).Style(s.FontSize(size), s.FontWeight(600), s.LineHeight(1.5), s.TextColor(white.Alpha(0.92)), s.MaxLines(6))
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					a.avatar(cm.User.AvatarURL, 22, white.Alpha(0.1))
					ui.Text(cm.User.Nickname).Style(s.FontSize(13), s.TextColor(white.Alpha(0.6)), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
					ui.Show(func() bool { return cm.LikedCount > 0 }, func() {
						ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Margin(0, 0, 0, 6), s.TextColor(white.Alpha(0.45))).Children(func() {
							ui.Icon(iconThumb).Style(s.Width(13), s.Height(13))
							ui.Text(count(cm.LikedCount)).Style(s.FontSize(12), s.FontFeatures("tnum"))
						})
					})
				})
			})
			card.OnClick(func() {
				a.openNpComments()
			})
		})
	})
}
