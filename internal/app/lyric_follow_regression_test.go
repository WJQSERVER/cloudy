package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The plain lyrics page follows the song line by line: advancing the
// tick at the next line's begin remakes the lines with the new line
// sung lit and scrolled to, where a redraw alone repainted the first
// line sung in place forever.
func TestLyricsPageFollowsLines(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1, Name: "曲", Duration: 180000}
	a.pl.Cue([]netease.Track{tr})
	lines := []lyrics.Line{
		{At: time.Second, End: 2 * time.Second, Text: "第一行", Timed: true, Words: []lyrics.Word{{Text: "第", Start: time.Second, End: 2 * time.Second}}},
		{At: 2 * time.Second, End: 3 * time.Second, Text: "第二行", Timed: true, Words: []lyrics.Word{{Text: "第", Start: 2 * time.Second, End: 3 * time.Second}}},
		{At: 3 * time.Second, End: 4 * time.Second, Text: "第三行", Timed: true, Words: []lyrics.Word{{Text: "第", Start: 3 * time.Second, End: 4 * time.Second}}},
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(1500 * time.Millisecond)
	tt := ui.NewTester(func() { a.lyricsPane(&tr, 600) }, 600, 600)
	tt.Frame()
	if a.lyricAt != 0 {
		t.Fatalf("first line: lyricAt=%d, want 0", a.lyricAt)
	}
	// The next line begins: the tick the page follows advances.
	a.pl.Hold(2500 * time.Millisecond)
	if a.lyricTick == nil {
		a.lyricTick = ui.NewSignal(0)
	}
	a.lyricTick.Set(a.lyricTick.Peek() + 1)
	tt.Frame()
	settle(tt)
	if a.lyricAt != 1 {
		t.Fatalf("after the tick: lyricAt=%d, want 1", a.lyricAt)
	}
}

// Each tick remakes the lines in the DynamicOn's group, in the
// scroll: the lines of a tick are one copy, not one more copy stacked
// under the ones laid out before it. Appending them to the one
// ScrollView on every tick kept every column ever made alive in it
// (a whole column per line change, ever growing, 1.4.7b5).
func TestLyricsTickDoesNotAccumulateColumns(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1, Name: "曲", Duration: 180000}
	a.pl.Cue([]netease.Track{tr})
	var lines []lyrics.Line
	for i := 0; i < 6; i++ {
		at := time.Duration(i+1) * time.Second
		lines = append(lines, lyrics.Line{
			At: at, End: at + time.Second, Text: "第一行内容", Timed: true,
			Words: []lyrics.Word{{Text: "第", Start: at, End: at + time.Second}},
		})
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(1500 * time.Millisecond)
	tt := ui.NewTester(func() { a.lyricsPane(&tr, 600) }, 600, 600)
	copies := func() int {
		n := 0
		for _, s := range tt.Texts() {
			if strings.Contains(s, "第一行内容") {
				n++
			}
		}
		return n
	}
	tt.Frame()
	if got := copies(); got != len(lines) {
		t.Fatalf("at build: %d copies of the lines, want %d", got, len(lines))
	}
	for i := 0; i < 5; i++ {
		a.pl.Hold(time.Duration(2500+i*1000) * time.Millisecond)
		if a.lyricTick == nil {
			a.lyricTick = ui.NewSignal(0)
		}
		a.lyricTick.Set(a.lyricTick.Peek() + 1)
		tt.Frame()
		settle(tt)
		if got := copies(); got != len(lines) {
			t.Fatalf("after tick %d: %d copies of the lines, want %d (columns accumulating)", i+1, got, len(lines))
		}
		if a.lyricAt != i+1 {
			t.Fatalf("after tick %d: lyricAt=%d, want %d", i+1, a.lyricAt, i+1)
		}
	}
}

// Lyrics arriving after the pane was made show: a first load tells no
// one through the player's change (showLyrics calls it only as they load
// again), so the pane follows them on the player's tick.
func TestLateLyricsShow(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1, Name: "曲", Duration: 180000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.Hold(1500 * time.Millisecond)
	tt := ui.NewTester(func() { a.lyricsPane(&tr, 600) }, 600, 600)
	tt.Frame()
	if tt.HasText("第一行") {
		t.Fatal("lyrics showed before they were set")
	}
	a.pl.SetLyrics([]lyrics.Line{
		{At: time.Second, End: 2 * time.Second, Text: "第一行", Timed: true, Words: []lyrics.Word{{Text: "第", Start: time.Second, End: 2 * time.Second}}},
		{At: 2 * time.Second, End: 3 * time.Second, Text: "第二行", Timed: true, Words: []lyrics.Word{{Text: "第", Start: 2 * time.Second, End: 3 * time.Second}}},
	})
	// The player's tick, as a sync moves it.
	playerTick.Set(playerTick.Peek() + 1)
	tt.Frame()
	settle(tt)
	if !tt.HasText("第一行") {
		t.Fatal("late lyrics did not show")
	}
}

// A song with no lyrics leaves the loading skeleton once they have
// loaded: the empty set is the same before and after, so the loaded flag
// is what the pane has to follow.
func TestNoLyricsLeavesSkeleton(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1, Name: "曲", Duration: 180000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.Hold(1500 * time.Millisecond)
	tt := ui.NewTester(func() { a.lyricsPane(&tr, 600) }, 600, 600)
	tt.Frame()
	if tt.HasText("纯音乐，请欣赏") {
		t.Fatal("said before the lyrics loaded")
	}
	// Loaded, with nothing: the song has no lyrics.
	a.pl.SetLyrics(nil)
	playerTick.Set(playerTick.Peek() + 1)
	tt.Frame()
	settle(tt)
	if !tt.HasText("纯音乐，请欣赏") {
		t.Fatal("no lyrics loaded, and the pane stayed on its skeleton")
	}
}

// While a menu is open over the lyrics, the lines hold where
// they are: the menu's list takes the wheel, and a follow that
// kept moving the lines would scroll under the menu it opened
// over. Closing the menu lets the song take them again.
func TestLyricsHoldWhileMenuOpen(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1, Name: "曲", Duration: 180000}
	a.pl.Cue([]netease.Track{tr})
	lines := []lyrics.Line{
		{At: time.Second, End: 2 * time.Second, Text: "第一行", Timed: true, Words: []lyrics.Word{{Text: "第", Start: time.Second, End: 2 * time.Second}}},
		{At: 2 * time.Second, End: 3 * time.Second, Text: "第二行", Timed: true, Words: []lyrics.Word{{Text: "第", Start: 2 * time.Second, End: 3 * time.Second}}},
		{At: 3 * time.Second, End: 4 * time.Second, Text: "第三行", Timed: true, Words: []lyrics.Word{{Text: "第", Start: 3 * time.Second, End: 4 * time.Second}}},
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(1500 * time.Millisecond)
	tt := ui.NewTester(func() { a.lyricsPaneNow(&tr, 600) }, 600, 600)
	tt.Frame()
	if a.lyricAt != 0 {
		t.Fatalf("first line: lyricAt=%d, want 0", a.lyricAt)
	}
	// The menu opens over the lyrics: advancing to the next line
	// no longer moves them.
	menuOpen.Set(true)
	a.pl.Hold(2500 * time.Millisecond)
	if a.lyricTick == nil {
		a.lyricTick = ui.NewSignal(0)
	}
	a.lyricTick.Set(a.lyricTick.Peek() + 1)
	tt.Frame()
	settle(tt)
	if a.lyricAt != 0 {
		t.Fatalf("with menu open: lyricAt=%d, want held at 0", a.lyricAt)
	}
	// The menu closes: the next line takes them again.
	menuOpen.Set(false)
	a.pl.Hold(3500 * time.Millisecond)
	a.lyricTick.Set(a.lyricTick.Peek() + 1)
	tt.Frame()
	settle(tt)
	if a.lyricAt != 2 {
		t.Fatalf("after menu closed: lyricAt=%d, want 2", a.lyricAt)
	}
}

// A settings switch writes the setting it shows, and stays showing
// it after the rebuild its own change causes: its signal is the
// app's, kept across rebuilds, not made per build.
func TestSettingsSwitchWritesAndStays(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	k := &settingsKit{a: a, ink: a.inkOn(false)}
	on := false
	sig := k.sigBool("probe-switch", on)
	if sig.Peek() {
		t.Fatal("seeded on")
	}
	sig.Set(true)
	on = sig.Peek()
	if !on {
		t.Fatal("the switch did not write its setting")
	}
	a.changed()
	if got := k.sigBool("probe-switch", on); !got.Peek() {
		t.Fatal("the switch snapped back after its own rebuild")
	}
	// A choice the control itself made is not reseeded away by a
	// caller opening with the pre-choice seed (the setting it has
	// not written yet): the signal already past the opening value
	// stands, as with segmentedOf.
	if got := k.sigBool("probe-switch", false); !got.Peek() {
		t.Fatal("the switch's own choice was reseeded away")
	}
	// The page moving the setting elsewhere while the control still
	// holds its opening value is followed.
	k2 := &settingsKit{a: a, ink: a.inkOn(false)}
	_ = k2.sigBool("probe-switch-2", false)
	if got := k2.sigBool("probe-switch-2", true); !got.Peek() {
		t.Fatal("the switch did not follow the page moving it")
	}
}

// A settings dropdown choice is kept across the rebuild its choice
// causes: its signal is the app's, not made per build.
func TestSettingsChooseWritesAndStays(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	k := &settingsKit{a: a, ink: a.inkOn(false)}
	sig := k.sigStr("probe-choose", "自动")
	sig.Set("镜像源 1")
	a.changed()
	if got := k.sigStr("probe-choose", "镜像源 1"); got.Peek() != "镜像源 1" {
		t.Fatalf("dropdown snapped back to %q", got.Peek())
	}
}

// A settings slider's signal is kept across rebuilds: a value
// dragged to (written to the setting on let-go) is still there
// after the rebuild the let-go causes.
func TestSettingsSliderKeptAcrossRebuild(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	k := &settingsKit{a: a, ink: a.inkOn(false)}
	sig := k.sigFloat("probe-slider", 0.25)
	sig.Set(0.75)
	a.changed()
	if got := k.sigFloat("probe-slider", 0.75); got.Peek() != 0.75 {
		t.Fatalf("slider value %v, want 0.75", got.Peek())
	}
}
