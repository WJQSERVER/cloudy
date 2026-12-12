package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Choosing a segment of a pick writes *i back and the setting it seeds
// from, as the watch in ui_kit.go's segmentedOf carries the choice past
// the rebuild the choice causes: the control's signal reseeds per build,
// so the choice must be noted outside it (segPicked, by control) for the
// build that follows to act on it once.
func TestPickBoolWritesSetting(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Motion = "lite"
	s := &a.settings
	modes := []string{"", "lite", "off"}
	idx := 1
	var view func()
	view = func() {
		// Tracked, as settingsBody's is: the body reads settingsRev, so a
		// choice that bumps it (changed) remakes the body — and only then
		// does the bool form's return get read on a build that follows it.
		ui.Dynamic(func() {
			_ = a.settingsRev.Get()
			// The row seeds i from the setting as it is made, as the
			// settings' rows do.
			for k, m := range modes {
				if m == s.Motion {
					idx = k
				}
			}
			if a.segmented(&idx, "完整", "精简", "关闭") {
				s.Motion = modes[idx]
				a.changed()
			}
		})
	}
	tt := ui.NewTester(view, 800, 600)
	tt.Frame()
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	// What a real caller does once the choice is acted on (changed()):
	// the revision the page follows moves, remaking the body. Here it is
	// moved outside any flush, as a handler would.
	a.settingsRev.Set(a.settingsRev.Get() + 1)
	tt.Frame()
	tt.Frame()
	if s.Motion != "off" {
		t.Fatalf("pick did not write Motion: %q (idx=%d)", s.Motion, idx)
	}
}

// A select's choice writes *selected back, and the build following it
// (a settings revision) acts on the choice once: the rebuild opens
// with the chosen value already seeded, so a plain per-build signal
// would miss it. The revision is moved by the test between frames, as
// a handler's would (setting it inside the Dynamic's own flush cycles).
func TestPaneSelectWritesBack(t *testing.T) {
	a := newTestApp()
	chosen := "标准"
	acted := 0
	var view func()
	view = func() {
		ui.Dynamic(func() {
			_ = a.settingsRev.Get()
			if a.valueSelect("音质", &chosen, []string{"标准", "无损", "Hi-Res"}) {
				acted++
			}
		})
	}
	tt := ui.NewTester(view, 800, 600)
	tt.Frame()
	if err := tt.Click("音质"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("无损"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	a.settingsRev.Set(a.settingsRev.Get() + 1)
	tt.Frame()
	tt.Frame()
	if chosen != "无损" {
		t.Fatalf("select did not write back: %q", chosen)
	}
	if acted != 1 {
		t.Fatalf("following build acted %d times, want 1", acted)
	}
}

// Closing the shortcut editor mid-recording unpauses the global keys:
// the pause is keyed to the recording, not to the dialog's build.
func TestShortcutCloseUnpauses(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalKeys = true
	oldRegister, oldUnregister := registerShortcut, unregisterShortcut
	held := map[string]bool{}
	registerShortcut = func(acc string, fn func()) error { held[acc] = true; return nil }
	unregisterShortcut = func(acc string) { delete(held, acc) }
	defer func() { registerShortcut, unregisterShortcut = oldRegister, oldUnregister }()
	a.applyGlobalKeys()
	a.openShortcutEditor()
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	a.keys.setup.recording.Set("play")
	a.pauseKeys(true)
	if len(held) != 0 {
		t.Fatalf("recording did not pause: %v", held)
	}
	a.keys.setup.recording.Set("")
	a.keys.setup.open.Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if len(held) == 0 {
		t.Fatal("leaving mid-recording left the global keys paused")
	}
}

// A menu's frozen size is let go as it closes, so the page follows the
// next resize instead of staying at the size it opened at.
func TestMenuFrozenReleased(t *testing.T) {
	a := newTestApp()
	a.menuFrozen = &ui.Size{Width: 800, Height: 600}
	menuOpen.Set(true)
	a.closeMenu()
	if a.menuFrozen != nil {
		t.Fatal("frozen size kept after close")
	}
}
