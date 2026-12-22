package app

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The play button's glyph follows the player: its key re-runs on the
// player's syncs (playRev, the signal) and shows whether it plays (a
// plain field, which a key alone never follows). Bumped without a state
// change it remakes nothing; a pause remakes the glyph.
func TestPlayButtonGlyphFollowsPlaying(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "曲", Duration: 180000}})
	tt := ui.NewTester(func() { a.playButton(28, style.RGB(30, 30, 30)) }, 60, 60)
	tt.Frame()
	made := tt.Stats().Made
	// A sync with nothing changed: the key compares equal.
	a.playRevSig().Set(a.playRevSig().Peek() + 1)
	tt.Frame()
	if d := tt.Stats().Made - made; d > 2 {
		t.Fatalf("a sync with the same state remade %d elements", d)
	}
	// A pause: the key re-runs and its value changed.
	was := a.pl.Playing()
	a.pl.TogglePlay()
	if a.pl.Playing() == was {
		t.Skip("the fixture does not toggle")
	}
	a.playRevSig().Set(a.playRevSig().Peek() + 1)
	tt.Frame()
	t.Logf("made before %d after %d", made, tt.Stats().Made)
	if tt.Stats().Made <= made {
		t.Fatal("pausing did not remake the play glyph")
	}
}
