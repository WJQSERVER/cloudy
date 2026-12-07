package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A title too long for its room slides, as players show one: it waits a
// moment at its start, slides left until its end shows, waits, and slides
// back. It does so a few times after it first shows, and again whenever the
// pointer comes over it, rather than for ever, which would keep the window
// drawing frames for nothing.

const (
	marqueeHold   = 2500 * time.Millisecond // at either end
	marqueeSpeed  = 32                      // DIPs a second
	marqueeRounds = 3                       // there and back, each time it starts
)

type marqueeState struct {
	text  string
	start time.Time
	hover bool
	slide time.Duration // how long it takes to cross, last it was laid out
}

// marqueeLine is text on one line in the room it is given, sliding when it
// does not fit. The box is what to place and size; the label is the text,
// for what flies from it.
func (a *app) marqueeLine(key, text string, size float32, weight int, spacing float32) (box, label ui.Element) {
	if a.more.marquees == nil {
		a.more.marquees = map[string]*marqueeState{}
	}
	s := a.more.marquees[key]
	if s == nil || s.text != text {
		s = &marqueeState{text: text, start: time.Now()}
		a.more.marquees[key] = s
	}
	look := style.Of(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.LetterSpacing(spacing))
	off := ui.NewSignal(float32(0))
	box = ui.Box().Key(key).Style(style.Shrink(1), style.MinWidth(0), style.Overflow(style.ClipX))
	room := box.Size()
	// The slide runs a frame at a time: where in its round it is comes
	// from the clock, so frames that came late lose nothing. It stops
	// once its rounds are done, and the pointer starts it again.
	var loop *ui.FrameLoop
	loop = ui.OnFrame(func(f ui.Frame) bool {
		run := ui.ShapeText(text, look, 0).Width - room.Get().Width
		if run <= 1 || a.marqueeDone(s, f.Now) {
			off.Set(0)
			return false
		}
		s.slide = time.Duration(float64(run) / marqueeSpeed * float64(time.Second))
		round := 2*marqueeHold + 2*s.slide
		t := f.Now.Sub(s.start) % round
		switch {
		case t < marqueeHold:
			off.Set(0)
		case t < marqueeHold+s.slide:
			off.Set(run * float32(easeInOut(float64(t-marqueeHold)/float64(s.slide))))
		case t < 2*marqueeHold+s.slide:
			off.Set(run)
		default:
			off.Set(run * float32(1-easeInOut(float64(t-2*marqueeHold-s.slide)/float64(s.slide))))
		}
		return true
	})
	box.OnHover(func(in bool) {
		if in && !s.hover && a.marqueeDone(s, time.Now()) {
			s.start = time.Now()
			loop.Start()
		}
		s.hover = in
	})
	box.Children(func() {
		label = ui.Text(text).Style(look, style.SingleLine(true), style.X(func() float32 { return -off.Get() }))
	})
	return box, label
}

// marqueeDone reports whether a title has slid its rounds.
func (a *app) marqueeDone(s *marqueeState, now time.Time) bool {
	return now.Sub(s.start) >= marqueeRounds*(2*marqueeHold+2*s.slide)
}

func easeInOut(t float64) float64 {
	t = max(0, min(1, t))
	return t * t * (3 - 2*t)
}
