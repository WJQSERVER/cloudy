package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The row of the song playing is lit (tint, equalizer bars, accent
// title) on every list page: made again as the current track changes
// (trackRev in the list key), where the rows built once kept the
// build's song lit through every later track. Pausing does not
// clear it: it marks the current song, playing or paused.
func TestTrackRowsFollowTheCurrentTrack(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Motion = "full"
	a.motion = motionFull
	a.route.Set(route{page: pagePlaylist, id: 1})
	tracks := []netease.Track{
		{ID: 101, Name: "AlphaSong", Artists: []netease.Artist{{Name: "Singer"}}, Album: netease.Album{Name: "Album"}, Duration: 200000},
		{ID: 102, Name: "BetaSong", Artists: []netease.Artist{{Name: "Singer"}}, Album: netease.Album{Name: "Album"}, Duration: 200000},
		{ID: 103, Name: "GammaSong", Artists: []netease.Artist{{Name: "Singer"}}, Album: netease.Album{Name: "Album"}, Duration: 200000},
	}
	a.pl.Cue(tracks)
	tt := ui.NewTester(func() {
		c := ui.Current()
		a.pal = paletteFor(c.Theme())
		a.toolRows(&tracks, false, func() {})
	}, 1000, 600)
	tt.Frame()
	tt.Frame()
	tinted := func(name string) bool {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("row %q not found", name)
		}
		// The row's tint at its left edge: white when not current.
		p := tt.Image().RGBAAt(int(r.X+4), int(r.Y+r.H/2))
		return p.R != 255 || p.G != 255 || p.B != 255
	}
	if !tinted("AlphaSong") || tinted("BetaSong") || tinted("GammaSong") {
		t.Fatal("at build: the first song is not the lit one")
	}
	a.pl.Jump(1)
	a.trackChanged()
	tt.Frame()
	tt.Frame()
	if tinted("AlphaSong") || !tinted("BetaSong") {
		t.Fatal("the lit row did not follow the track change")
	}
	a.pl.Jump(2)
	a.trackChanged()
	tt.Frame()
	tt.Frame()
	if !tinted("GammaSong") || tinted("BetaSong") {
		t.Fatal("the lit row did not follow the second track change")
	}
	// Paused: still the current song, still lit.
	a.pl.TogglePlay()
	a.trackChanged()
	tt.Frame()
	tt.Frame()
	if !tinted("GammaSong") {
		t.Fatal("pausing cleared the current song's lit row")
	}
}
