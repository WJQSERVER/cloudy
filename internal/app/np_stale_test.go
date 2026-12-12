package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The lyrics pane follows lyrics arriving after it was made: built on
// the skeleton (no lines yet), the lines show when they land, where
// the made-once pane kept the skeleton up forever (a redraw alone
// rebuilds nothing). Same-track replacement (word-by-word lines
// replacing plain ones) goes the same way.
func TestLyricsPaneFollowsLateLyrics(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1, Name: "曲", Duration: 180000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(func() { a.lyricsPane(&tr, 600) }, 600, 600)
	tt.Frame()
	has := func(s string) bool {
		for _, x := range tt.Texts() {
			if strings.Contains(x, s) {
				return true
			}
		}
		return false
	}
	if has("第一行内容") {
		t.Fatal("lines show before they exist")
	}
	lines := []lyrics.Line{
		{At: time.Second, End: 2 * time.Second, Text: "第一行内容", Timed: true, Words: []lyrics.Word{{Text: "第", Start: time.Second, End: 2 * time.Second}}},
		{At: 2 * time.Second, End: 3 * time.Second, Text: "第二行内容", Timed: true, Words: []lyrics.Word{{Text: "第", Start: 2 * time.Second, End: 3 * time.Second}}},
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(1500 * time.Millisecond)
	// The pane notices through shownLyrics, which the arrival
	// bumped: give it the frame the rev asks for.
	_, _ = a.shownLyrics()
	tt.Frame()
	settle(tt)
	if !has("第一行内容") {
		t.Fatalf("late lyrics never showed: %v", tt.Texts())
	}
	// Replacement lines for the same song show at the next tick.
	repl := []lyrics.Line{
		{At: time.Second, End: 2 * time.Second, Text: "替换第一行", Timed: true, Words: []lyrics.Word{{Text: "替", Start: time.Second, End: 2 * time.Second}}},
		{At: 2 * time.Second, End: 3 * time.Second, Text: "替换第二行", Timed: true, Words: []lyrics.Word{{Text: "替", Start: 2 * time.Second, End: 3 * time.Second}}},
	}
	a.pl.SetLyrics(repl)
	a.pl.Hold(2500 * time.Millisecond)
	if a.lyricTick == nil {
		a.lyricTick = ui.NewSignal(0)
	}
	a.lyricTick.Set(a.lyricTick.Peek() + 1)
	tt.Frame()
	settle(tt)
	if !has("替换第一行") {
		t.Fatalf("replacement lyrics never showed: %v", tt.Texts())
	}
}
