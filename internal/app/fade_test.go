package app

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A cover shows once its bitmap is there: what shows it follows the bitmap
// as it loads, and the fade in is the Enter transition artImage gives it,
// which the Tester plays. The bitmap is a signal here, as the app's covers
// are made again as they arrive.
func TestArtShowsWhenReady(t *testing.T) {
	bmp := ui.NewSignal[*ui.Bitmap](nil)
	var in bool
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			in = artIn(bmp.Get())
			artImage(bmp.Get(), 4)
		})
	}, 100, 100)
	tt.Frame()
	if in {
		t.Fatalf("shown while loading")
	}
	bmp.Set(ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4))))
	tt.Frame()
	if !in {
		t.Errorf("a cover ready at once not shown")
	}
}
