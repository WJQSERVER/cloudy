package app

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// solidCover is one flat colour's picture: the colour marks where a
// copy of the cover shows, so a test can tell which picture is up.
func solidCover(c color.RGBA) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			im.SetRGBA(x, y, c)
		}
	}
	return im
}

// hasColor reports whether any pixel of img is c.
func hasColor(img image.Image, c color.RGBA) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if uint8(r>>8) == c.R && uint8(g>>8) == c.G && uint8(bl>>8) == c.B && uint8(a>>8) == c.A {
				return true
			}
		}
	}
	return false
}

// The cover box follows the pictures arriving: a replacement for the
// same cover shows, the one it replaced does not. Its run made the
// picture under the box itself, outside its group, so every arrival
// left one more picture in the box, painted over by the next: a page
// of covers loading stacked dozens per card (the lyric column
// problem, at cover frequency). The run now makes its picture in a
// fill box inside the group, so a run's picture leaves with the next
// run — the same picture shows, which is what this checks; the
// stacking itself is one the Tester cannot count, as the copies
// paint over one another exactly.
func TestCoverBoxShowsTheLatestPicture(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	red := color.RGBA{R: 220, G: 40, B: 40, A: 255}
	blue := color.RGBA{R: 40, G: 40, B: 220, A: 255}
	a.art.add("cover-pile", &artwork{bmp: ui.NewBitmap(solidCover(red)), used: time.Now(), size: 1})
	tt := ui.NewTester(func() {
		ui.Column().Style().Children(func() {
			a.cover("cover-pile", 96, 64, 0)
			a.coverFill("cover-pile", 96, 0)
		})
	}, 300, 300)
	tt.Frame()
	settle(tt)
	if !hasColor(tt.Image(), red) {
		t.Fatal("the first picture does not show")
	}
	a.art.add("cover-pile", &artwork{bmp: ui.NewBitmap(solidCover(blue)), used: time.Now(), size: 1})
	tt.Frame()
	settle(tt)
	img := tt.Image()
	if hasColor(img, red) {
		t.Fatal("the replaced picture still shows under the new one")
	}
	if !hasColor(img, blue) {
		t.Fatal("the replacement picture does not show")
	}
}
