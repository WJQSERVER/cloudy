package app

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A cover shows once its bitmap is there: the fade in is the Enter
// transition artImage gives it, which the Tester plays.
func TestArtShowsWhenReady(t *testing.T) {
	var bmp *ui.Bitmap
	var in bool
	tt := ui.NewTester(func() { in = artIn(bmp) }, 100, 100)
	tt.Frame()
	if in {
		t.Fatalf("shown while loading")
	}
	bmp = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	tt.Frame()
	if !in {
		t.Errorf("a cover ready at once not shown")
	}
}
