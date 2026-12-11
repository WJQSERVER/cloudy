package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A new row can be constructed in overscan, outside the viewport: it comes
// in as it first shows, over privateBubbleDuration from when its row was
// made. The clock is a signal the frame loop advances (ui.OnFrame), so the
// row's look follows it while frames are asked for; done is set only as
// the entrance settles, and settle (if any) runs then, as what no longer
// needs the entrance is forgotten.
type privateBubbleEntrance struct {
	at    time.Time
	done  bool
	clock *ui.Signal[time.Time]
}

var privateHistoryFollow = ui.Animation{Duration: 240 * time.Millisecond, Ease: motionEase}

const privateBubbleDuration = 380 * time.Millisecond

// privateBubbleMotion brings a new row in: it fades in and rises, over the
// motion the app asks for. Made once, as the row is, it starts the entrance
// the engine runs as the row shows.
func (a *app) privateBubbleMotion(row ui.Element, in *privateBubbleEntrance, history *ui.ListElement[privateHistoryEntry, privateHistoryKey], settle func()) {
	if in.done {
		return
	}
	if a.motion == motionOff {
		in.done = true
		if settle != nil {
			settle()
		}
		return
	}
	c := ui.Current()
	if in.at.IsZero() {
		in.at = c.Now()
		in.clock = ui.NewSignal(in.at)
	}
	// The entrance runs on frames the loop asks for while it moves: each
	// frame advances the clock the row's look reads, and the last one
	// settles it. Asked again as the row is made again, as a failure's
	// clock is (failureVisual): the times are the entrance's own, so a
	// remade row carries on where it was.
	ui.OnFrame(func(f ui.Frame) bool {
		in.clock.Set(f.Now)
		if f.Now.Sub(in.at) >= privateBubbleDuration {
			in.done = true
			if settle != nil {
				settle()
			}
			return false
		}
		return true
	})
	clock := in.clock
	shown := func() float32 {
		return privateRowProgress(clock.Get().Sub(in.at), privateBubbleDuration)
	}
	if a.motion == motionFull {
		row.Style(style.Opacity(shown), style.Y(func() float32 { return 16 * (1 - shown()) }), style.Origin(1, 1))
		row.Style(style.Scale(func() float32 { return 0.985 + 0.015*shown() }))
		return
	}
	row.Style(style.Opacity(shown))
}
