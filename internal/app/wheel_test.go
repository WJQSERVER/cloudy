package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Choosing a wheel follow in settings stores it and takes it at
// once: the window's notches travel as chosen from the next frame.
func TestWheelFollowSetting(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.openSettingsAt(settingsSystem)
	tt := ui.NewTester(func() { a.settingsPanel() }, 1200, 900)
	settle(tt)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	r, ok := tt.Find("60ms")
	if !ok {
		t.Fatal("wheel follow's 60ms choice not shown")
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if a.settings.Wheel != "glide60" {
		t.Fatalf("wheel setting is %q, want glide60 saved", a.settings.Wheel)
	}
	if got := a.settings.wheelModeOf(); got != ui.WheelGlide60 {
		t.Fatalf("wheel mode is %v, want WheelGlide60", got)
	}
	// The stored choice survives the settings reload as its mode.
	a.settings.Wheel = "linear"
	if got := a.settings.wheelModeOf(); got != ui.WheelLinear {
		t.Fatalf("linear stored as %v, want WheelLinear", got)
	}
	a.settings.Wheel = ""
	if got := a.settings.wheelModeOf(); got != ui.WheelGlide150 {
		t.Fatalf("unset stored as %v, want the default WheelGlide150", got)
	}
}
