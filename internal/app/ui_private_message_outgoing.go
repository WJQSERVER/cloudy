package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type privateFailureVisual struct {
	icon, text, scale, rise, textRise, space float32
}

func privateFailureEntering(elapsed time.Duration, mode int) privateFailureVisual {
	icon := privateRowProgress(elapsed, 200*time.Millisecond)
	text := privateRowProgress(elapsed-40*time.Millisecond, 180*time.Millisecond)
	v := privateFailureVisual{icon: icon, text: text, scale: 1, space: max(icon, text)}
	if mode == motionFull {
		v.rise, v.textRise = 4*(1-icon), 3*(1-text)
		if elapsed < 140*time.Millisecond {
			v.scale = 0.75 + 0.33*privateRowProgress(elapsed, 140*time.Millisecond)
		} else {
			v.scale = 1.08 - 0.08*privateRowProgress(elapsed-140*time.Millisecond, 60*time.Millisecond)
		}
	}
	return v
}

func (out *privateOutgoing) failureVisual(mode int) privateFailureVisual {
	c := ui.Current()
	if out.failedAt.IsZero() {
		if !out.failed {
			return privateFailureVisual{scale: 1}
		}
		out.failedAt = c.Now() // once per failure transition, never per reconstruction
	}
	elapsed := c.Now().Sub(out.failedAt)
	if mode == motionOff {
		if out.failed {
			return privateFailureVisual{icon: 1, text: 1, scale: 1, space: 1}
		}
		out.clearedAt, out.clearIcon, out.clearText = c.Now(), 0, 0
		return privateFailureVisual{scale: 1}
	}
	if out.failed {
		if elapsed < 220*time.Millisecond {
			// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
			c.AnimationFrame()
		}
		return privateFailureEntering(elapsed, mode)
	}
	if out.clearedAt.IsZero() {
		out.clearedAt = c.Now()
		v := privateFailureEntering(elapsed, mode)
		out.clearIcon, out.clearText = v.icon, v.text
	}
	elapsed = c.Now().Sub(out.clearedAt)
	if elapsed < 140*time.Millisecond {
		c.AnimationFrame()
	}
	fade := 1 - privateRowProgress(elapsed, 140*time.Millisecond)
	return privateFailureVisual{icon: out.clearIcon * fade, text: out.clearText * fade, scale: 1, space: max(out.clearIcon, out.clearText) * fade}
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
func (a *app) privateOutgoingRow(out *privateOutgoing, history *ui.ListState) {
	v := out.failureVisual(a.motion)
	row := ui.Row().Key("local-outgoing").Style(s.Align(s.Start))
	if out.entrance.done {
		a.privateEntranceStyle(row, a.dm.messagesIn.progress(privateMessageIdentity{local: out.key}, a.motion), 8)
	} else {
		a.privateBubbleMotion(row, &out.entrance, history)
	}
	row.Children(func() {
		ui.Box().Style(s.Grow(1))
		ui.Column().Key("outgoing-bubble").Style(s.Shrink(1), s.MinWidth(0), s.MaxWidth(448), s.Align(s.End)).Children(func() {
			ui.Row().Style(s.MinWidth(0), s.Align(s.Center)).Children(func() {
				a.privateMessageBubble(out.message, true)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if v.space > 0 {
					// TODO(mygo 1.0): .Width(28 * v.space) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(6 * v.space) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key("failure-gutter").Style(s.Width(28*v.space), s.NoShrink(true), s.Height(24), s.Padding(0, 0, 0, 6*v.space)).Children(func() {
						// TODO(mygo 1.0): .Opacity(v.icon) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
						icon := ui.ButtonBase().Key("failure").Style(s.Position(s.Absolute), s.Right(2), s.Top(1), s.Width(22), s.Height(22), s.Radius(999), s.BorderWidth(1.5), s.BorderColor(dangerColor), s.Opacity(v.icon)).Label("发送失败说明").Tooltip(out.detail).Scale(v.scale, v.scale).Translate(0, v.rise)
						icon.Children(func() { ui.Text("!").Style(s.FontSize(15), s.FontWeight(700), s.TextColor(dangerColor)) })
						// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
						icon.Center().OnClick(func() { a.toast = out.detail })
					})
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if v.space > 0 {
				// TODO(mygo 1.0): .Height(20 * v.space) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(28 * v.space) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("failure-caption").Style(s.Height(20*v.space), s.Padding(3, 28*v.space, 0, 0), s.AlignSelf(s.Stretch)).Children(func() {
					// TODO(mygo 1.0): .Opacity(v.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("尚未送达").Style(s.FontSize(11), s.TextColor(dangerColor), s.TextAlign(s.End), s.Opacity(v.text)).Translate(0, v.textRise)
				})
			}
		})
	})
}
