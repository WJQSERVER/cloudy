package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A new row can be constructed in overscan, outside the viewport: it comes
// in as it first shows, the engine running the entrance of what enters.
type privateBubbleEntrance struct {
	at   time.Time
	done bool
}

var privateHistoryFollow = ui.Animation{Duration: 240 * time.Millisecond, Ease: motionEase}

const privateBubbleDuration = 380 * time.Millisecond

// privateBubbleMotion brings a new row in: it fades in and rises, over the
// motion the app asks for. Made once, as the row is, it starts the entrance
// the engine runs as the row shows.
func (a *app) privateBubbleMotion(row ui.Element, in *privateBubbleEntrance, history *ui.ListElement[privateHistoryEntry, privateHistoryKey]) {
	if in.done {
		return
	}
	in.done = true
	in.at = ui.Current().Now()
	if a.motion == motionOff {
		return
	}
	if a.motion == motionFull {
		row.Style(style.Enter(style.Opacity(0), style.Y(16), style.Origin(1, 1)),
			ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: motionHover}))
		return
	}
	row.Style(style.Enter(style.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: motionHover}))
}
