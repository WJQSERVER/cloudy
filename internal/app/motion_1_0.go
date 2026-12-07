package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// motion is a pose an element enters or leaves in, as the ui of before
// 1.0 wrote it (motion), turned into the style attributes 1.0 animates.
// Zero keeps the old meaning: Opacity 0 is transparent, Scale 0 the size
// it is, and a Flip mirrors the pose across what the element is attached
// to.
type motion struct {
	X, Y               float32
	XPercent, YPercent float32
	Opacity            float32
	Collapse           bool
	Scale, Rotate      float32
	Blur               float32
	Flip               bool
}

// attrs are the attributes of the pose.
func (m motion) attrs() []s.Attr {
	as := []s.Attr{s.Opacity(m.Opacity)}
	if m.X != 0 || m.Y != 0 {
		as = append(as, s.Translate(m.X, m.Y))
	}
	if m.XPercent != 0 || m.YPercent != 0 {
		as = append(as, s.TranslatePercent(m.XPercent, m.YPercent))
	}
	if m.Scale != 0 {
		as = append(as, s.Scale(m.Scale))
	}
	if m.Rotate != 0 {
		as = append(as, s.Rotate(m.Rotate))
	}
	if m.Blur != 0 {
		as = append(as, s.Blur(m.Blur))
	}
	if m.Collapse {
		as = append(as, s.Collapse(true))
	}
	return as
}

// appear is the attributes of an element entering and leaving with
// poses, animated by anim: what ui.ElementTransition was before 1.0.
// colors animates colors too, as its Colors did.
func appear(anim ui.Animation, colors bool, in, out *motion) []s.Attr {
	tr := &ui.Transition{Animation: anim, Pose: true, Colors: colors}
	var as []s.Attr
	if in != nil {
		tr.Opacity = true
		tr.Size = tr.Size || in.Collapse
		tr.Flip = tr.Flip || in.Flip
		as = append(as, s.Enter(in.attrs()...))
	}
	if out != nil {
		tr.Opacity = true
		tr.Size = tr.Size || out.Collapse
		tr.Flip = tr.Flip || out.Flip
		as = append(as, s.Exit(out.attrs()...))
	}
	return append([]s.Attr{ui.Animate(tr)}, as...)
}
