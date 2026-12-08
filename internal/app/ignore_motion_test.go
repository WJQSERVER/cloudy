package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// With Windows's animation effects off the app keeps still, unless the
// listener asked it to move anyway (PR #28); its own 关闭 still stills it,
// and the row offering it shows only where it changes something.
func TestIgnoreSystemMotion(t *testing.T) {
	defer ui.SetIgnoreReduceMotion(false)
	a := newTestApp()
	a.settings = defaultSettings()
	less := ui.Preferences{ReduceMotion: true}
	// The window is made once, with the desktop asking for less motion and
	// what the settings say of ignoring it: each change makes it again, as
	// the desktop's settings do.
	mount := func() *ui.Tester {
		a.changed()
		return ui.NewTesterWith(a.view, 1100, 760, ui.TesterOptions{Preferences: less, ReduceMotion: !a.settings.IgnoreSystemMotion})
	}
	mount()
	if a.motion != motionOff {
		t.Fatalf("the desktop asks for less motion, motion is %d, want off", a.motion)
	}
	a.settings.IgnoreSystemMotion = true
	mount()
	if a.motion != motionFull {
		t.Fatalf("ignoring the desktop, motion is %d, want full", a.motion)
	}
	a.settings.Motion = "off"
	mount()
	if a.motion != motionOff {
		t.Fatalf("the app's own 关闭, motion is %d, want off", a.motion)
	}
	a.settings.Motion = ""
	a.settings.IgnoreSystemMotion = false
	mount()
	if a.motion != motionOff {
		t.Fatalf("no longer ignoring the desktop, motion is %d, want off", a.motion)
	}

	// The row: there while the desktop asks for less motion, not otherwise.
	a.settingsView.open.Set(true)
	a.settingsView.tab = settingsAppearance
	settingsTab.Set(settingsAppearance)
	tt := mount()
	if _, ok := tt.Find("无视系统动效设置"); !ok {
		t.Error("no 无视系统动效设置 while the desktop asks for less motion")
	}
	tt = ui.NewTesterWith(a.view, 1100, 760, ui.TesterOptions{})
	if _, ok := tt.Find("无视系统动效设置"); ok {
		t.Error("无视系统动效设置 shown where it changes nothing")
	}
}
