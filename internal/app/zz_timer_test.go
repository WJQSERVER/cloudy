package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestZZTimer(t *testing.T) {
	ran := 0
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.After(5*time.Millisecond, func() { ran++ })
	}, 100, 100)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	t.Logf("timer ran %d", ran)
}
