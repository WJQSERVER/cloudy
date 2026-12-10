package app

import (
	"fmt"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// Menu opening must ignore a hidden search focus without stealing visible editing.
func TestNowPlayingSpaceWithRetainedSearchFocus(t *testing.T) {
	for _, glass := range []bool{false, true} {
		t.Run(fmt.Sprintf("glass=%v", glass), func(t *testing.T) {
			a := transitionPlaylist()
			a.settings.GlobalGlass = glass
			out := audio.NewPlayer(&silence{})
			out.SetVolume(0)
			out.Play()
			a.pl.Attach(out)
			defer out.Close()
			defer a.dismissSuggestions()
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Key(ui.Cmd, ui.KeyF)
			tt.Frame()
			if !tt.Focused("搜索") {
				t.Fatal("search not focused")
			}
			// Equivalent to menu.go's Ctrl+L action; it does not move internal focus.
			a.nowPlaying.Set(!a.nowPlaying.Get() && a.pl.Current() != nil)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			if !a.nowPlaying.Get() {
				t.Fatal("playback did not open")
			}
			tt.Key(0, ui.KeySpace)
			tt.Frame()
			if a.pl.Playing() {
				t.Fatal("Space did not pause with hidden search focus")
			}
			tt.Key(0, ui.KeySpace)
			tt.Frame()
			if !a.pl.Playing() {
				t.Fatal("Space did not resume exactly once")
			}
			a.nowPlaying.Set(false)
			tt.Frame()
			tt.Advance(70 * time.Millisecond)
			a.nowPlaying.Set(true)
			tt.Frame()
			tt.Advance(40 * time.Millisecond)
			tt.Key(ui.Cmd, ui.KeyF)
			tt.Advance(time.Second)
			tt.Frame()
			if a.nowPlaying.Get() || !tt.Focused("搜索") {
				t.Fatal("Ctrl+F failed to restore search")
			}
			before := a.query
			// A key types its text in 1.0 as the platform's input method
			// sends it, not as a key the window shortcuts see.
			tt.Type(" ")
			if a.query != before+" " || !a.pl.Playing() {
				t.Fatal("visible search Space was intercepted")
			}
			tt.Compose("输入法", 2)
			tt.Key(0, ui.KeySpace)
			tt.Frame()
			if !a.pl.Playing() {
				t.Fatal("composition Space paused playback")
			}
			tt.Compose("", 0)
			a.nowPlaying.Set(true)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Key(0, ui.KeyEscape)
			tt.Advance(time.Second)
			tt.Frame()
			if a.nowPlaying.Get() {
				t.Fatal("Escape failed to close")
			}
		})
	}
}

// Playback's Space must leave a foreground dialog and shortcut recording alone.
func TestNowPlayingSpaceLeavesForegroundInput(t *testing.T) {
	a := transitionPlaylist()
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()
	tt := ui.NewTester(a.view, 1200, 800)
	a.nowPlaying.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	a.naming.open.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.Focused("歌单名称") {
		t.Fatal("dialog input not focused")
	}
	before := a.naming.name
	// A key types its text in 1.0 as the platform's input method sends it.
	tt.Type(" ")
	if a.naming.name != before+" " || !a.pl.Playing() {
		t.Fatal("dialog Space was intercepted")
	}
	a.naming.open.Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	a.keys.setup.open.Set(true)
	a.keys.setup.recording.Set("play")
	tt.Frame()
	tt.Advance(time.Second)
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !a.pl.Playing() {
		t.Fatal("recording Space paused playback")
	}
}
