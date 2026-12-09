package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type privatePresentation struct {
	completeAt, contactsAt time.Time
	contents, chat         bool
}

// Cancel requests immediately and keep the visible tree for the shared dialog
// exit. Forced closes use closePrivateMessages directly.
func (a *app) requestPrivateClose() {
	d := &a.dm
	if !d.open.Get() {
		return
	}
	p, contacts, messages := d.presentation, d.contactsIn, d.messagesIn
	a.closePrivateMessages()
	if a.motion != motionOff && p.contents {
		d.presentation, d.contactsIn, d.messagesIn = p, contacts, messages
	}
	a.redraw()
}

func (p *privatePresentation) admit(k float32, open bool, mode int, changed ...func()) {
	came := func() {
		for _, f := range changed {
			f()
		}
	}
	c := ui.Current()
	if !open {
		return
	}
	if mode == motionOff {
		p.contents, p.chat = true, true
		came()
		return
	}
	now := c.Now()
	if !p.contents && k == 1 {
		if p.completeAt.IsZero() {
			p.completeAt = now
		}
		if now.After(p.completeAt) {
			p.contents, p.contactsAt = true, now
			came()
		} else {
			// The panel has finished growing: the content shows a moment
			// later, once the glass is in.
			c.After(time.Millisecond, func() { p.admit(k, open, mode) })
		}
	}
	if p.contents && !p.chat {
		if now.Sub(p.contactsAt) >= rowStep {
			p.chat = true
			came()
		} else {
			c.After(rowStep-now.Sub(p.contactsAt), func() { p.admit(k, open, mode) })
		}
	}
}
