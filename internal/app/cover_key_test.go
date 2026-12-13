package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A cover box is made again as its own picture arrives, and not when
// another picture anywhere arrives: its DynamicOn follows its cover
// key's signal (artwork.go), where the cache's global revision
// remade every showing cover on any arrival — a long list loading
// repainted all of them per picture.
func TestCoverBoxFollowsOnlyItsOwnPicture(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	// One picture in the cache, so the box shows it from the start.
	a.art.add(netease.Sized("cover-one", 96), &artwork{bmp: ui.NewBitmap(coverTestImage()), used: time.Now(), size: 1})
	tt := ui.NewTester(func() {
		a.cover("cover-one", 96, 48, 8)
	}, 300, 300)
	tt.Frame()
	made := tt.Stats().Made
	// Pictures arrive elsewhere: the watched box's work must not grow.
	for i := 0; i < 5; i++ {
		a.art.add(netease.Sized("other", 96), &artwork{bmp: ui.NewBitmap(coverTestImage()), used: time.Now(), size: 1})
		tt.Frame()
	}
	if delta := tt.Stats().Made - made; delta > 4 {
		t.Fatalf("5 unrelated arrivals remade the cover %d times (global revision?)", delta)
	}
	// Its own picture arriving again does remake it.
	a.art.add(netease.Sized("cover-one", 96), &artwork{bmp: ui.NewBitmap(coverTestImage()), used: time.Now(), size: 1})
	tt.Frame()
	if tt.Stats().Made <= made {
		t.Fatal("its own picture arriving did not remake the cover")
	}
}
