package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// What shows under a line (nothing, translation, romanization) is a
// setting the made lyrics pane reads at build: changing it in the
// settings, with the pane open, remakes the lines, where the
// made-once pane kept showing the build's choice forever.
func TestLyricsUnderFollowsTheSetting(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricTrans = true
	tr := netease.Track{ID: 1, Name: "曲", Duration: 180000}
	a.pl.Cue([]netease.Track{tr})
	lines := []lyrics.Line{
		{At: time.Second, End: 2 * time.Second, Text: "第一行", Translation: "first line", Roman: "ichi", Timed: true, Words: []lyrics.Word{{Text: "第", Start: time.Second, End: 2 * time.Second}}},
		{At: 2 * time.Second, End: 3 * time.Second, Text: "第二行", Translation: "second line", Roman: "ni", Timed: true, Words: []lyrics.Word{{Text: "第", Start: 2 * time.Second, End: 3 * time.Second}}},
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(1500 * time.Millisecond)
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
	if !has("first line") {
		t.Fatalf("translation does not show: %v", tt.Texts())
	}
	a.setLyricUnder(2)
	tt.Frame()
	settle(tt)
	if has("first line") || !has("ichi") {
		t.Fatalf("romanization did not take over: %v", tt.Texts())
	}
	a.setLyricUnder(0)
	tt.Frame()
	settle(tt)
	if has("first line") || has("ichi") {
		t.Fatalf("neither shows under the line any more: %v", tt.Texts())
	}
}
