package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestZZSegmentAlone(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	sel := 0
	tt := ui.NewTester(func() { a.segmented(&sel, "甲", "乙") }, 300, 100)
	tt.Frame()
	if err := tt.Click("乙"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if sel != 1 {
		t.Fatalf("sel %d", sel)
	}
}
