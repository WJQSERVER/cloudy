package app

import (
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Dark turning light shows as a round of the light theme growing out of
// the control, the rest of the window dark until it reaches it, and then
// the reveal leaves the window as it is.
func TestThemeRevealGrowsFromTheControl(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	// The Tester paints no window material: with glass on, the panes
	// are see-through white in its image whatever the theme. Opaque
	// panes carry the luma this checks.
	a.settings.SidebarGlass, a.settings.MainGlass = false, false
	a.settings.LiquidGlass, a.settings.GlassPanels = false, false
	tt := ui.NewTesterWith(a.view, 1100, 760, ui.TesterOptions{Dark: true})
	tt.Frame()
	luma := func(x, y int) float64 {
		img := tt.Image()
		s := float64(img.Bounds().Dx()) / 1100
		c := img.RGBAAt(int(float64(x)*s), int(float64(y)*s))
		return (float64(c.R) + float64(c.G) + float64(c.B)) / 3
	}
	near, far := [2]int{60, 600}, [2]int{1060, 120}
	darkNear, darkFar := luma(near[0], near[1]), luma(far[0], far[1])

	// The view sets its own theme (for the accent), after which the
	// Tester's SetDark no longer follows system: apply as the app's
	// own apply does, by setting the window's theme light.
	r := &themeReveal{a: a, origin: ui.Point{X: 40, Y: 640}, dark: true, apply: func() {
		if a.mainC != nil {
			t := *a.mainC.Theme()
			t.Dark = false
			a.mainC.SetTheme(&t)
		}
	}}
	a.reveal = r
	a.revealMoved()
	tt.Frame() // keeps the window as it was
	if r.old == nil {
		t.Fatal("the window as it was is not kept")
	}
	// What post would run, with a window.
	r.applied = time.Now()
	r.apply()
	tt.Frame()
	if r.start.IsZero() {
		t.Fatal("the reveal did not start as the theme changed")
	}
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	midNear, midFar := luma(near[0], near[1]), luma(far[0], far[1])
	if dir := os.Getenv("REVEAL_FRAMES"); dir != "" {
		f, _ := os.Create(dir + "/mid.png")
		png.Encode(f, tt.Image())
		f.Close()
	}
	if midNear <= darkNear+40 {
		t.Errorf("by the control it is still dark: %.0f, was %.0f", midNear, darkNear)
	}
	if midFar > darkFar+10 {
		t.Errorf("far from the control it is light already: %.0f, was %.0f", midFar, darkFar)
	}
	for range 20 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	if a.reveal != nil {
		t.Error("the reveal did not end")
	}
	if luma(far[0], far[1]) <= darkFar+40 {
		t.Errorf("the window did not end light: %.0f", luma(far[0], far[1]))
	}
}
