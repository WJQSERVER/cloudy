package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestZZNamingDebug(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("新建歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	t.Logf("texts %q", tt.Texts())
	t.Logf("focused name %v", tt.Focused("歌单名称"))
	tt.Type("  周末  ")
	tt.Frame()
	t.Logf("after typing %q, name %q", tt.Texts(), a.naming.name)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
}
