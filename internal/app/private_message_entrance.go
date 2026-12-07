package app

import (
	"github.com/egoist/mygo/ui"
	"time"
)

// TODO(mygo 1.0): ui.Element is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// A new row can be constructed in overscan, outside the viewport.
// Start only after its committed geometry actually reaches the viewport.
type privateBubbleEntrance struct {
	handle ui.Element
	at     time.Time
	done   bool
}

var privateHistoryFollow = ui.Animation{Duration: 240 * time.Millisecond, Ease: motionEase}

const privateBubbleDuration = 380 * time.Millisecond

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
func (a *app) privateBubbleMotion(row ui.Element, in *privateBubbleEntrance, history *ui.ListState) {
	c := ui.Current()
	row.Ref(&in.handle)
	if in.done {
		return
	}
	if a.motion == motionOff {
		in.done = true
		return
	}
	if in.at.IsZero() {
		r, v := in.handle.Bounds(), history.Handle.Bounds()
		visible := r.H > 0 && v.H > 0 && r.Y < v.Y+v.H && r.Y+r.H > v.Y
		if !visible {
			row.Style(ui.LiveOpacity(float32(0)))
			history.Visible() // Rebuild when scrolling changes the visible rows.
			if r.H == 0 || v.H == 0 {
				// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
				c.AnimationFrame()
			}
			return
		}
		in.at = c.Now()
	}
	elapsed := c.Now().Sub(in.at)
	if elapsed >= privateBubbleDuration {
		in.done = true
		return
	}
	c.AnimationFrame()
	shown := privateRowProgress(elapsed, privateBubbleDuration)
	a.privateEntranceStyle(row, shown, 16)
	if a.motion == motionFull {
		scale := float32(0.985) + 0.015*shown
		row.TransformOrigin(1, 1).Scale(scale, scale)
	}
}
