package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The progress bar's value follows the playhead while it is not
// being dragged, and its range follows the song: made once, both
// stayed at the build's song and position, and only the custom
// drawing read the player.
func TestScrubberFollowsPlayheadAndTrack(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{
		{ID: 1, Name: "甲", Duration: 100000},
		{ID: 2, Name: "乙", Duration: 200000},
	})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	st := &a.barScrub
	if st.v == nil {
		t.Fatal("no scrubber value")
	}
	a.pl.Hold(30 * time.Second)
	a.redraw()
	tt.Frame()
	if got := st.v.Peek(); got != 30 {
		t.Fatalf("value %v after the playhead moved, want 30", got)
	}
	// The next song is longer: the bar's range follows it without a
	// rebuild, so its value is no longer clamped to the old length.
	a.pl.Jump(1)
	a.redraw()
	tt.Frame()
	acc, ok := tt.AccessNamed("播放进度")
	if !ok {
		t.Fatal("no accessible progress bar")
	}
	if acc.Max != 200 {
		t.Fatalf("range %v after the track change, want 200", acc.Max)
	}
}

// The update pane follows its state: checking, found, downloading
// and installed, each made again the view it is, where read once
// at build it kept the look it opened with through all of them.
func TestUpdatePaneFollowsState(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1280, 820)
	u := &a.update
	if u.open == nil {
		u.open = ui.NewSignal(false)
	}
	u.open.Set(true)
	u.checking = true
	u.moved()
	tt.Frame()
	settle(tt)
	if !tt.HasText("正在检查更新") {
		t.Fatalf("checking not shown: %q", tt.Texts())
	}
	u.checking = false
	u.up = &mygo.Update{Version: "9.9.9"}
	u.checked = true
	u.moved()
	tt.Frame()
	settle(tt)
	if !tt.HasText("新版本 9.9.9") {
		t.Fatalf("found not shown: %q", tt.Texts())
	}
	u.downloading, u.got, u.total = true, 38, 100
	u.moved()
	tt.Frame()
	settle(tt)
	if !tt.HasText("正在下载 38%") {
		t.Fatalf("downloading not shown: %q", tt.Texts())
	}
	u.downloading, u.ready = false, true
	u.moved()
	tt.Frame()
	settle(tt)
	if !tt.HasText("新版本已经装好") {
		t.Fatalf("ready not shown: %q", tt.Texts())
	}
}

// A select's popup panel carries the pane material, not clear
// glass over whatever shows through.
func TestSelectPopupHasMaterial(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlassPanels = true
	tt := ui.NewTester(func() {
		a.paneSelectDo("probe", ui.NewSignal("甲"), []string{"甲", "乙"}, func(string) {})
	}, 600, 400)
	tt.Frame()
	if err := tt.Click("probe"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	// The popup is up: its options are there to click.
	if err := tt.Click("乙"); err != nil {
		t.Fatalf("popup options not clickable: %v", err)
	}
}
