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
	c := ui.Current()
	box = ui.Box().Key(key).Style(style.Shrink(1), style.MinWidth(0), style.Overflow(style.ClipX))
	if a.more.marquees == nil {
		a.more.marquees = map[string]*marqueeState{}
	}
	s := a.more.marquees[key]
	now := time.Now()
	if s == nil || s.text != text {
		s = &marqueeState{text: text, start: now}
		a.more.marquees[key] = s
	}
	over := box.Hovered()
	if over && !s.hover && a.marqueeDone(s, now) {
		s.start = now
	}
	s.hover = over

	room := box.LayoutBounds().W
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	w, _ := c.MeasureText(0, ui.Span{Text: text, Style: style.Of(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.LetterSpacing(spacing))})
	run := w - room
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if room <= 0 || run <= 1 {
		box.Children(func() {
			label = ui.Text(text).Style(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.LetterSpacing(spacing), style.SingleLine(true))
		})
		return box, label
	}
	slide := time.Duration(float64(run) / marqueeSpeed * float64(time.Second))
	s.slide = slide
	off := float32(0)
	if !a.marqueeDone(s, now) {
		round := 2*marqueeHold + 2*slide
		t := now.Sub(s.start) % round
		switch {
		case t < marqueeHold:
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(marqueeHold - t)
		case t < marqueeHold+slide:
			off = run * float32(easeInOut(float64(t-marqueeHold)/float64(slide)))
			// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
			c.AnimationFrame()
		case t < 2*marqueeHold+slide:
			off = run
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(2*marqueeHold + slide - t)
		default:
			off = run * float32(1-easeInOut(float64(t-2*marqueeHold-slide)/float64(slide)))
			c.AnimationFrame()
		}
	}
	box.Children(func() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		label = ui.Text(text).Style(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.LetterSpacing(spacing), style.NoWrap(true)).Style(s.Translate(-off, 0))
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
