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

// A settings switch stays where it was clicked after its own
// rebuild: the knob's animated place follows the signal itself,
// not the value a Watch's first apply hands back (the one last
// run through with), or every switch springs back to where the
// page opened -- the setting reads true while the knob sits on
// the wrong side, with nothing on screen to trust.
func TestSettingsSwitchKnobStays(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Normalize = false
	a.openSettingsAt(settingsPlayback)
	tt := ui.NewTester(func() { a.settingsPanel() }, 1200, 900)
	tt.Frame()
	settle(tt)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	tt.Click("音量均衡")
	for i := 0; i < 10; i++ {
		tt.Frame()
	}
	settle(tt)
	if !a.settings.Normalize {
		t.Fatalf("switch did not stay on after click (setting=%v)", a.settings.Normalize)
	}
	if sig := a.kitSigBool["normalize"]; sig == nil || !sig.Peek() {
		t.Fatalf("normalize signal did not stay on after click")
	}
	// And back off again, staying off.
	tt.Click("音量均衡")
	for i := 0; i < 10; i++ {
		tt.Frame()
	}
	settle(tt)
	if a.settings.Normalize {
		t.Fatalf("switch did not stay off after second click")
	}
	if sig := a.kitSigBool["normalize"]; sig == nil || sig.Peek() {
		t.Fatalf("normalize signal did not stay off after second click")
	}
}
