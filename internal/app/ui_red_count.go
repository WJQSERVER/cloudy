package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

var fetchRedCount = netease.SongRedCount

type redCountState struct {
	value       netease.RedCount
	known, busy bool
	failed      bool
	at          time.Time
	// rev counts its answers, which the counted heart follows: a
	// count landing after the bar was built (the usual case) shows
	// in its notch then, not at the next rebuild.
	rev *ui.Signal[int]
}

// Refresh a count without removing its last successful value from the UI.
func (a *app) redCountChanged(id int64) {
	if s := a.redCounts[id]; s != nil {
		s.at = time.Time{}
	}
}

// askRedCount shares the current song's count between the bar and playback
// page. Ordinary list rows do not fetch counts.
func (a *app) askRedCount(id int64) *redCountState {
	if a.redCounts == nil {
		a.redCounts = map[int64]*redCountState{}
	}
	s := a.redCounts[id]
	if s == nil {
		if len(a.redCounts) >= 128 {
			clear(a.redCounts)
		}
		s = &redCountState{}
		a.redCounts[id] = s
	}
	gap := time.Minute
	if s.known && !s.failed {
		gap = 10 * time.Minute
	}
	if a.win == nil || s.busy || time.Since(s.at) < gap {
		return s
	}
	s.busy, s.at = true, time.Now()
	gen := a.accountGen
	go func() {
		value, err := fetchRedCount(id)
		a.post(func() {
			if gen != a.accountGen || a.redCounts[id] != s {
				return
			}
			a.redCountAnswered(id, s, value, err)
		})
	}()
	return s
}

func (a *app) redCountAnswered(id int64, s *redCountState, value netease.RedCount, err error) {
	if a.redCounts[id] != s {
		return
	}
	s.busy = false
	s.failed = err != nil
	if err == nil {
		s.value, s.known = value, true
	}
	if s.rev == nil {
		s.rev = ui.NewSignal(0)
	}
	s.rev.Set(s.rev.Peek() + 1)
}

func (a *app) likeCountButton(tr *netease.Track, size float32, color style.Color) ui.Element {
	return a.countedHeart(tr, size, color, true)
}

// countedHeart can put the count in its tooltip only, without reserving
// empty space for it in a narrow player bar.
func (a *app) countedHeart(tr *netease.Track, size float32, color style.Color, showCount bool) ui.Element {
	// A downloaded song, or a file found on NetEase, counts as NetEase's
	// song does: its count is the song's.
	if heartless(tr) || tr.ProgramID != 0 {
		return a.likeButton(tr, size, color)
	}
	s := a.askRedCount(tr.ID)
	red := a.heartRed()
	// TODO(mygo 1.0): .Width(countSlot(size, showCount)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	wrap := ui.Box().Style(style.Width(countSlot(size, showCount)), style.Height(size+16), style.Align(style.Start))
	wrap.Children(func() {
		if s.rev == nil {
			s.rev = ui.NewSignal(0)
		}
		// Counted, the count sits in a notch of the heart's upper right,
		// as NetEase's apps have it — made again as the count lands
		// (redCountAnswered), where built once it never showed.
		ui.DynamicOn(s.rev.Get, func(int) {
			shade := color
			if a.isLiked(tr) {
				shade = red
			}
			notched := s.known && showCount
			outline, filled := iconHeart, iconHeartFill
			if notched {
				outline, filled = iconHeartNotch, iconHeartNotchFill
			}
			heart := a.heartButton(tr, size, color, red, outline, filled)
			if s.known {
				heart.Tooltip(fmt.Sprintf("%d 人喜欢", s.value.Count))
			}
			if notched {
				label := s.value.Description
				if label == "" {
					label = count(s.value.Count)
				}
				notchCount(label, size, shade).Label(fmt.Sprintf("%d 人喜欢", s.value.Count))
			}
		})
	})
	return wrap
}

// countSlot is the width the heart, the comments and the buttons beside
// them each take, so that they stand at even steps: an icon button's, and
// with counts, room for one of four characters out of its notch.
func countSlot(size float32, counted bool) float32 {
	if !counted {
		return size + 16
	}
	return 8 + size*countNotchX + 2.5*countFont(size) + 2
}

// countNotchX is where a count starts in its icon's notch, of its size.
const countNotchX = 0.76

func countFont(size float32) float32 { return max(9, size*0.44) }

// notchCount is a count set in the notch of an icon button of size, at
// the left of the slot it is in.
func notchCount(label string, size float32, color style.Color) ui.Element {
	fs := countFont(size)
	// TODO(mygo 1.0): .FontSize(fs) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(8 - size*0.06 - fs/2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(label).Style(style.FontSize(fs), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(color), style.LineHeight(1), style.Position(style.Absolute), style.Top(8-size*0.06-fs/2), style.Left(8+size*countNotchX), style.SingleLine(true)).PassThrough(true)
}

// heartRed is the red of a liked song's heart, brighter on the dark.
func (a *app) heartRed() style.Color {
	if a.pal.dark || a.nowPlaying.Get() {
		return style.Hex("#ff3b43")
	}
	return style.Hex("#d92d43")
}
