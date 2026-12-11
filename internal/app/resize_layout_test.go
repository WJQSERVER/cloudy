package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Resizing the window renarrows the sidebar to leave the page its room, and
// widening restores it, with no page change in between.
func TestResizeRenarrowsSidebar(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	route := a.route.Get()
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	edge := func() ui.Rect {
		r, ok := tt.Find("调整侧边栏宽度")
		if !ok {
			t.Fatal("no sidebar edge")
		}
		return r
	}
	// The edge sits at the sidebar's right edge: its width less its own.
	if r, want := edge(), a.sideWidth(1400)-6; r.X != want {
		t.Fatalf("at 1400 the edge is at %v, want %v", r.X, want)
	}
	tt.Resize(800, 900)
	tt.Frame()
	if r, want := edge(), a.sideWidth(800)-6; r.X != want {
		t.Fatalf("at 800 the edge is at %v, want %v: the sidebar did not renarrow", r.X, want)
	}
	tt.Resize(1400, 900)
	tt.Frame()
	if r, want := edge(), a.sideWidth(1400)-6; r.X != want {
		t.Fatalf("back at 1400 the edge is at %v, want %v", r.X, want)
	}
	if got := a.route.Get(); got != route {
		t.Fatalf("resizing changed the page: %v, was %v", got, route)
	}
}
