package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The account menu grows out of the account row at the foot of the sidebar,
// as a sheet of glass: the row's hover turns into the pane, which keeps its
// foot on the row and rises, a little wider, the rows of the menu showing
// as it uncovers them, clearing from a blur. The row stays where it was, the
// menu's last row. Put away, the rows fade first and the pane sinks back
// into the row.

const (
	accountPad   = 6     // the pane's padding round its rows, as a menu's
	accountWider = 16    // how far past the row the pane reaches, to the right
	accountGone  = 0.002 // a menu shown less than this is gone
	accountGuess = 166   // the menu's height before it has been laid out
)

var (
	// accountOpening rises with a little give at the top, as a sheet.
	accountOpening = growOpen
	accountClosing = growClose
	accountLite    = motionFade
)

// accountMenuK is how far the account menu has grown out of row: 0 put
// away, 1 open, a little over on the way.
func (a *app) accountMenuK(row ui.Element) *ui.Animated {
	to := float32(0)
	if a.accountOpen.Peek() {
		to = 1
	}
	anim := accountClosing
	if to > 0 {
		anim = accountOpening
	}
	if a.motion == motionLite {
		anim = accountLite
	}
	k := ui.NewAnimated(to, anim)
	if a.motion == motionOff {
		k.Jump(to)
		return k
	}
	ui.Watch(a.accountOpen.Get, func(open, _ bool) {
		target, anim := float32(0), accountClosing
		if open {
			target, anim = 1, accountOpening
		}
		if a.motion == motionLite {
			anim = accountLite
		}
		k.Animate(target, anim)
	})
	return k
}

// accountFull is where the open account menu is, h tall, over row: its foot
// on the row's, the row inside it as its last row.
func accountFull(row ui.Rect, h float32) ui.Rect {
	return ui.Rect{X: row.X - accountPad, Y: row.Y + row.H + accountPad - h, W: row.W + 2*accountPad + accountWider, H: h}
}

// accountShape is the pane of the account menu k of the way from row to
// full, and its corner radius: the row's, then a menu's.
func accountShape(row, full ui.Rect, k float32) (ui.Rect, float32) {
	return lerpRect(row, full, k), lerp(8, 20, clamp01(k))
}

// accountShown is how much the menu's rows show at k: once the pane has
// grown some, opening; they go before it shrinks much, put away.
func accountShown(k float32, open bool) float32 {
	if open {
		return smoothstep(0.3, 0.85, k)
	}
	return smoothstep(0.5, 0.9, k)
}

// accountMenu builds the account menu over row while it shows, k of the
// way out of it.
func (a *app) accountMenu(row ui.Element, k *ui.Animated) {
	p := a.pal
	prof := a.profile
	if prof == nil {
		return
	}
	// The row opens and closes the menu: a press outside the pane, or the
	// row again, puts it away, and the click that follows on the row must
	// not open it again.
	row.OnClick(func() {
		switch {
		case a.accountOpen.Get():
			a.accountOpen.Set(false)
		case time.Since(a.accountShut) > 300*time.Millisecond:
			a.accountOpen.Set(true) // again, as it goes
		}
	})
	row.Expanded(a.accountOpen)
	ui.Show(func() bool { return a.accountOpen.Get() || k.Get() > accountGone }, func() {
		ui.AttachTo(row, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: accountPad}, func(panel ui.Element) {
			a.pane(panel, lerp(14, 20, clamp01(k.Get())), false)
			// Going away, its rows still show but take no clicks.
			panel.IgnoreInput(func() bool { return !a.accountOpen.Get() })
			panel.Style(
				s.Padding(accountPad), s.Gap(1), s.MinWidth(180),
				s.TextColor(p.text),
				s.Opacity(func() float32 { return smoothstep(0, 0.18, k.Get()) }),
				s.Y(func() float32 { return (1 - k.Get()) * 10 }),
			).Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户")
			shown := func() float32 { return accountShown(k.Get(), a.accountOpen.Get()) }
			panel.Blur(func() float64 {
				if a.motion != motionFull {
					return 0
				}
				return float64((1 - shown()) * 6)
			})
			panel.Children(func() {
				menu := ui.Column().Style(s.Opacity(shown), s.Gap(1))
				menu.Children(func() {
					a.accountItems(a.accountOpen.Peek())
				})
				// Room for the row, which shows under it.
				ui.Box().Key("account-room").Style(s.Height(func() float32 {
					if b := row.Bounds(); b.H > 0 {
						return b.H
					}
					return 40
				}))
			})
			// A press outside the pane puts it away, the row's too.
			panel.OnPressOutside(func() {
				a.accountShut = ui.Current().Now()
				a.accountOpen.Set(false)
			})
			panel.OverlayShortcut(0, ui.KeyEscape, func() {
				a.accountShut = ui.Current().Now()
				a.accountOpen.Set(false)
			})
			// The menu's height, for motion, read once it is laid out.
			menuSize := panel.Size()
			ui.Effect(func() {
				if sz := menuSize.Get(); sz.Height > 0 {
					a.accountMenuH = sz.Height
				}
			})
		})
	})
}
