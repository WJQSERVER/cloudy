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
func (a *app) accountMenuK(row ui.Element) float32 {
	target, anim := float32(0), accountClosing
	if a.accountOpen {
		target, anim = 1, accountOpening
	}
	if a.motion == motionLite {
		anim = accountLite
	}
	k := row.AnimateTo("account-menu", target, anim)
	if a.motion == motionOff {
		return target
	}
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
func (a *app) accountMenu(row ui.Element, k float32) {
	c := ui.Current()
	if !a.accountOpen && k <= accountGone {
		return
	}
	r := row.Bounds()
	if r.W <= 0 || r.H <= 0 {
		return
	}
	p := a.pal
	prof := a.profile
	open := a.accountOpen
	h := a.accountMenuH
	if h <= 0 {
		h = accountGuess
	}
	full := accountFull(r, h)
	shape, radius := accountShape(r, full, k)
	ui.Overlay(func() {
		// The pane: the hover of the row, as small, which it fades in from
		// and back into, rather than show the lighter glass of a control.
		// TODO(mygo 1.0): .Left(shape.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(shape.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Size(shape.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(…), s.Height(…), or the style s.Dynamic(func() s.Attr {…})
		pane := ui.Box().Key("account-pane").Style(s.Position(s.Absolute), s.Left(shape.X), s.Top(shape.Y), s.Width(shape.W), s.Height(shape.H), s.Overflow(s.Clip))
		a.pane(pane, radius, false)
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		pane.Style(ui.LiveOpacity(smoothstep(0, 0.18, k)))
		pane.Children(func() {
			// The rows stay where they go, uncovered by the pane growing.
			shown := accountShown(k, open)
			// TODO(mygo 1.0): .Left(full.X - shape.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(full.Y - shape.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(full.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Opacity(shown) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			menu := ui.Column().Key("account-menu").Style(s.Position(s.Absolute), s.Left(full.X-shape.X), s.Top(full.Y-shape.Y), s.Width(full.W), s.Padding(accountPad), s.Gap(1), s.TextColor(p.text), s.Opacity(shown)).Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户")
			if blur := (1 - shown) * 6; blur > 0.05 && a.motion == motionFull {
				menu.Blur(blur)
			}
			menu.Children(func() {
				a.accountItems(open)
				// Room for the row, which shows over it.
				// TODO(mygo 1.0): .Height(r.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("account-room").Style(s.Height(r.H))
			})
			if b := menu.LayoutBounds(); b.H > 0 {
				a.accountMenuH = b.H
			}
		})
		// The row, over the pane, where it is in the sidebar: the menu's
		// last row. Its hover only shows as the pane goes.
		// TODO(mygo 1.0): .Left(r.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(r.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Size(r.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(…), s.Height(…), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		here := ui.ButtonBase().Key("account-here").Style(s.Position(s.Absolute), s.Left(r.X), s.Top(r.Y), s.Width(r.W), s.Height(r.H), s.Padding(0, 8, 0, 8), s.Gap(10), s.Radius(lerp(8, 14, clamp01(k))), s.Align(s.Center), s.Justify(s.Start), s.TextColor(p.text)).FocusRing(false).
			Label(prof.Nickname).Expanded(open)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if here.Hovered() {
			if f := 1 - smoothstep(0, 0.35, k); f > 0 {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				here.Style(s.Background(p.hover.Alpha(float32(p.hover.A) / 255 * f)))
			}
		}
		here.Children(func() { a.accountRowContent(prof) })
		// A press outside the pane puts it away, the row's too: the click
		// that follows on the row must not open it again.
		// TODO(mygo 1.0): PressedOutside() is gone: run the code in .OnPressOutside(func() { … })
		if open && (pane.PressedOutside() || pane.OverlayShortcut(0, ui.KeyEscape)) {
			a.accountOpen, a.accountShut = false, c.Now()
		}
		// TODO(mygo 1.0): this handler changes a.accountOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		here.OnClick(func() {
			switch {
			case open:
				a.accountOpen = false
			case c.Now().Sub(a.accountShut) > 300*time.Millisecond:
				a.accountOpen = true // again, as it goes
			}
		})
	})
}
