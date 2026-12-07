// The data a page loads, which its view follows.

package app

import "github.com/egoist/mygo/ui"

// pageData is data a page follows: a revision counted as it changes, so
// the view of it is made again when what it loads lands, as it was each
// frame before 1.0.
type pageData struct {
	rev *ui.Signal[int]
}

// at is the revision signal, made as first asked for: a page may be made
// without one.
func (d *pageData) at() *ui.Signal[int] {
	if d.rev == nil {
		d.rev = ui.NewSignal(0)
	}
	return d.rev
}

// moved counts a change of the data, the page made again.
func (d *pageData) moved() { d.at().Set(d.at().Get() + 1) }
