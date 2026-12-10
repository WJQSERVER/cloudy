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
	if !p.contents && k >= 0.99 {
		// The panel has all but finished growing: its content shows.
		p.contents, p.contactsAt = true, now
		came()
	}
	if p.contents && !p.chat {
		if now.Sub(p.contactsAt) >= rowStep {
			p.chat = true
			came()
		} else {
			c.After(rowStep-now.Sub(p.contactsAt), func() { p.admit(k, open, mode, changed...) })
		}
	}
}
