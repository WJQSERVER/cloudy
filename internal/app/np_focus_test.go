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
			println("DBG search valid", a.searchBox.Valid(), "focused", a.searchBox.Focused(), "np", a.nowPlaying.Get(), "open", a.npOpen, "playing", a.pl.Playing())
			calls := 0
			a.pl.Changed = func() { calls++; println("DBG changed", calls) }
			println("DBG takes text", a.mainC.FocusTakesText())
			tree := tt.Access()
			println("DBG focus id", tree.Focus)
			for _, n := range tree.Nodes {
				if n.ID == tree.Focus {
					println("DBG FOCUS", int(n.Role), n.Label, n.Value, n.Bounds.X, n.Bounds.Y, n.Bounds.W, n.Bounds.H)
				}
			}
			for _, lb := range []string{"播放/暂停", "专辑封面", "关闭", "搜索", "喜欢", "播放列表"} {
				println("DBG focus", lb, tt.Focused(lb))
			}
			tt.Key(0, ui.KeySpace)
			tt.Frame()
			println("DBG after playing", a.pl.Playing(), "query", fmt.Sprintf("%q", a.query))
			println("DBG after first", a.pl.Playing())
			a.pl.TogglePlay()
			println("DBG direct toggle", a.pl.Playing())
			a.pl.TogglePlay()
			println("DBG direct toggle2", a.pl.Playing())
			tt.Key(0, ui.KeySpace)
			tt.Frame()
			println("DBG after second", a.pl.Playing())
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
			tt.Key(0, ui.KeySpace)
			tt.Frame()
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
	tt.Key(0, ui.KeySpace)
	tt.Frame()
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
