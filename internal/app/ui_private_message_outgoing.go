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

// failureVisual is how the failure mark shows, read again as it moves: the
// entrance's frames follow the window's clock, which the returned function
// reads.
func (out *privateOutgoing) failureVisual(mode int) func() privateFailureVisual {
	c := ui.Current()
	now := c.Now()
	if out.failedAt.IsZero() {
		if !out.failed {
			return func() privateFailureVisual { return privateFailureVisual{scale: 1} }
		}
		out.failedAt = now // once per failure transition, never per reconstruction
	}
	if mode == motionOff {
		if out.failed {
			return func() privateFailureVisual { return privateFailureVisual{icon: 1, text: 1, scale: 1, space: 1} }
		}
		out.clearedAt, out.clearIcon, out.clearText = now, 0, 0
		return func() privateFailureVisual { return privateFailureVisual{scale: 1} }
	}
	clock := ui.NewSignal(now)
	if out.failed {
		ui.OnFrame(func(f ui.Frame) bool {
			clock.Set(f.Now)
			return f.Now.Sub(out.failedAt) < 220*time.Millisecond
		})
		return func() privateFailureVisual { return privateFailureEntering(clock.Get().Sub(out.failedAt), mode) }
	}
	if out.clearedAt.IsZero() {
		out.clearedAt = now
		v := privateFailureEntering(now.Sub(out.failedAt), mode)
		out.clearIcon, out.clearText = v.icon, v.text
	}
	ui.OnFrame(func(f ui.Frame) bool {
		clock.Set(f.Now)
		return f.Now.Sub(out.clearedAt) < 140*time.Millisecond
	})
	return func() privateFailureVisual {
		fade := 1 - privateRowProgress(clock.Get().Sub(out.clearedAt), 140*time.Millisecond)
		return privateFailureVisual{icon: out.clearIcon * fade, text: out.clearText * fade, scale: 1, space: max(out.clearIcon, out.clearText) * fade}
	}
}

func (a *app) privateOutgoingRow(out *privateOutgoing, history *ui.ListElement[privateHistoryEntry, privateHistoryKey]) {
	v := out.failureVisual(a.motionLevel())
	row := ui.Row().Key("local-outgoing").Style(s.Align(s.Start))
	if out.entrance.done {
		a.privateEntranceStyle(row, a.dm.messagesIn.progress(privateMessageIdentity{local: out.key}, a.motion), 8)
	} else {
		a.privateBubbleMotion(row, &out.entrance, history, nil)
	}
	row.Children(func() {
		ui.Box().Style(s.Grow(1))
		ui.Column().Key("outgoing-bubble").Style(s.Shrink(1), s.MinWidth(0), s.MaxWidth(448), s.Align(s.End)).Children(func() {
			ui.Row().Style(s.MinWidth(0), s.Align(s.Center)).Children(func() {
				a.privateMessageBubble(out.message, true)
				ui.Show(func() bool { return v().space > 0 }, func() {
					ui.Box().Key("failure-gutter").Style(
						s.Width(func() float32 { return 28 * v().space }),
						s.NoShrink(true), s.Height(24),
						s.Padding(0, 0, 0, 0), s.PaddingLeft(func() float32 { return 6 * v().space }),
					).Children(func() {
						icon := ui.ButtonBase().Key("failure").Style(
							s.Position(s.Absolute), s.Right(2), s.Top(1), s.Width(22), s.Height(22), s.Radius(999),
							s.BorderWidth(1.5), s.BorderColor(dangerColor),
							s.Opacity(func() float32 { return v().icon }),
							s.ScaleX(func() float32 { return v().scale }), s.ScaleY(func() float32 { return v().scale }),
							s.Y(func() float32 { return v().rise }),
							s.Align(s.Center), s.Justify(s.Center),
						).Label("发送失败说明").Tooltip(out.detail)
						icon.Children(func() { ui.Text("!").Style(s.FontSize(15), s.FontWeight(700), s.TextColor(dangerColor)) })
						icon.OnClick(func() { a.toast.Set(out.detail) })
					})
				})
			})
			ui.Show(func() bool { return v().space > 0 }, func() {
				ui.Box().Key("failure-caption").Style(
					s.Height(func() float32 { return 20 * v().space }),
					s.Padding(3, 0, 0, 0), s.PaddingRight(func() float32 { return 28 * v().space }),
					s.AlignSelf(s.Stretch),
				).Children(func() {
					ui.Text("尚未送达").Style(s.FontSize(11), s.TextColor(dangerColor), s.TextAlign(s.End), s.Opacity(func() float32 { return v().text }), s.Y(func() float32 { return v().textRise }))
				})
			})
		})
	})
}
