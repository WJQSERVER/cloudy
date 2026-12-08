package app

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestDbgExit(t *testing.T) {
	open := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.DialogBase(open, func(back, panel ui.Element) {
			panel.Style(s.Exit(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true}))
			ui.Text("hello")
		})
	}, 200, 200)
	tt.Frame()
	open.Set(true)
	tt.Frame()
	open.Set(false)
	tt.Frame()
	t.Logf("one frame after close: %v", tt.HasText("hello"))
	tt.Advance(1e9)
	tt.Frame()
	t.Logf("a second after close: %v", tt.HasText("hello"))
}
