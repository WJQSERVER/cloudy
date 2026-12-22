package app

import (
	"image"
	"image/color"
	"testing"
	"time"

	style "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// solidCoverHalf is half magenta, half cyan: a picture stretched
// or spilled past its box shows as unequal halves, or halves
// outside the box (in the probe it filled the whole track row).
func solidCoverHalfCover() *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := range 96 {
		for x := range 96 {
			if x < 48 {
				im.SetRGBA(x, y, color.RGBA{R: 220, G: 40, B: 200, A: 255})
			} else {
				im.SetRGBA(x, y, color.RGBA{R: 40, G: 200, B: 220, A: 255})
			}
		}
	}
	return im
}

// A song row's cover stays in its own box: the picture is made
// inside the cover box (coverBox's group is its child), so the
// picture's absolute fill is placed from the box's edges. Made
// beside the box, the group belonged to the row, and the picture
// filled the row — every later cover in it looked stretched over
// the row, and a replacement run made it again.
func TestTrackRowCoverStaysInItsBox(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Motion = "full"
	a.motion = motionFull
	tr := netease.Track{ID: 1, Name: "曲", Duration: 180000, Album: netease.Album{PicURL: "cover-half"}}
	a.pl.Cue([]netease.Track{tr})
	a.art.add(netease.Sized("cover-half", 96), &artwork{bmp: ui.NewBitmap(solidCoverHalfCover()), used: time.Now(), size: 1})
	tt := ui.NewTester(func() { a.trackRows([]netease.Track{tr}, true, func() {}) }, 800, 200)
	tt.Frame()
	settle(tt)

	// The cover is the box at the row's start, 38x38: both halves
	// show inside it, and neither half anywhere else.
	for round := range 2 {
		r, ok := tt.Find("曲")
		if !ok {
			t.Fatal("row not found")
		}
		img := tt.Image()
		var mag, cyn image.Rectangle
		seenM, seenC := false, false
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				p := img.RGBAAt(x, y)
				switch {
				case p.R > 180 && p.G < 100 && p.B > 150:
					if !seenM {
						mag = image.Rect(x, y, x+1, y+1)
						seenM = true
					} else {
						mag = mag.Union(image.Rect(x, y, x+1, y+1))
					}
				case p.G > 150 && p.R < 100 && p.B > 150:
					if !seenC {
						cyn = image.Rect(x, y, x+1, y+1)
						seenC = true
					} else {
						cyn = cyn.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
		}
		if !seenM || !seenC {
			t.Fatalf("round %d: cover halves missing (magenta %v, cyan %v)", round, seenM, seenC)
		}
		// Both halves together are one square no wider than the
		// 38px cover box (with its hover scale left at rest), tall
		// as wide, inside the row: spilling past the box showed
		// the picture stretched over the whole 744px row.
		box := mag.Union(cyn)
		if box.Dx() > 40 || box.Dy() > 40 || box.Dx() > box.Dy()+2 || box.Dy() > box.Dx()+2 {
			t.Fatalf("round %d: picture is %dx%d at %v, not one 38px square in the row %v", round, box.Dx(), box.Dy(), box, r)
		}
		if mag.Dx() == 0 || cyn.Dx() == 0 || mag.Max.X != cyn.Min.X || mag.Min.Y != cyn.Min.Y || mag.Dx() > cyn.Dx()*3/2 || cyn.Dx() > mag.Dx()*3/2 {
			t.Fatalf("round %d: halves are not two halves of one picture: magenta %v cyan %v", round, mag, cyn)
		}
		if round == 0 {
			// Its picture arriving again remakes it, wherever it
			// was made: still inside the box the second time.
			a.art.add(netease.Sized("cover-half", 96), &artwork{bmp: ui.NewBitmap(solidCoverHalfCover()), used: time.Now(), size: 1})
			tt.Frame()
			settle(tt)
		}
	}
}

// A disc built before its picture arrives shows it when the picture
// comes, without being rebuilt: barDisc captures its bitmap at
// build (ui_expand.go), so a late arrival left it grey until the
// bar happened to be remade -- opening the song's page and back.
func TestBarDiscShowsLatePicture(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Motion = "full"
	a.motion = motionFull
	tr := &netease.Track{ID: 1, Name: "曲", Duration: 180000, Album: netease.Album{PicURL: "disc-late"}}
	a.pl.Cue([]netease.Track{*tr})
	tt := ui.NewTester(func() {
		ui.Box().Key("holder").Style(style.Width(48), style.Height(48)).Children(func() { a.barDisc(tr, 48, discFrame) })
	}, 200, 200)
	tt.Frame()
	redPx := func(img *image.RGBA) int {
		n := 0
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				p := img.RGBAAt(x, y)
				if p.R > 180 && p.G < 120 && p.B < 120 {
					n++
				}
			}
		}
		return n
	}
	if n := redPx(tt.Image()); n > 0 {
		t.Fatalf("disc already shows the cover before it arrives (%d red pixels)", n)
	}
	// The picture arrives after the disc was built.
	a.art.add(netease.Sized("disc-late", 120), &artwork{bmp: ui.NewBitmap(solidCover(color.RGBA{R: 220, G: 40, B: 40, A: 255})), used: time.Now(), size: 1})
	tt.Frame()
	tt.Advance(discFrame)
	tt.Frame()
	if n := redPx(tt.Image()); n < 100 {
		t.Fatalf("disc still grey after its picture arrived (%d red pixels, want a 48px disc)", n)
	}
}

// A sidebar playlist row's chosen look follows the route: made
// once, it kept the build's route, so clicking another of my
// playlists left the tint on the one left behind.
func TestSidebarPlaylistSelectionFollowsRoute(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Motion = "full"
	a.motion = motionFull
	a.route.Set(route{page: pagePlaylist, id: 1})
	lists := []netease.Playlist{{ID: 1, Name: "第一首歌单"}, {ID: 2, Name: "第二首歌单"}}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(240)).Children(func() { a.playlistRows(lists, true) })
	}, 300, 200)
	tt.Frame()
	settle(tt)

	// The pill is laid only under the chosen row (navRowContent):
	// finding it under a row's rect is the chosen look itself,
	// where a colour would depend on the theme's wash.
	pillAt := func(name string) bool {
		pr, pok := tt.Find("选中")
		rr, rok := tt.Find(name)
		if !rok {
			t.Fatalf("%s row not found", name)
		}
		return pok && pr.Y >= rr.Y && pr.Y < rr.Y+rr.H && pr.X >= rr.X && pr.X < rr.X+rr.W
	}
	if !pillAt("第一首歌单") || pillAt("第二首歌单") {
		t.Fatalf("at route 1: pill under first %v, second %v", pillAt("第一首歌单"), pillAt("第二首歌单"))
	}
	a.route.Set(route{page: pagePlaylist, id: 2})
	tt.Frame()
	settle(tt)
	if pillAt("第一首歌单") || !pillAt("第二首歌单") {
		t.Fatalf("at route 2: pill under first %v, second %v (selection did not follow)", pillAt("第一首歌单"), pillAt("第二首歌单"))
	}
	a.nowPlaying.Set(true)
	tt.Frame()
	settle(tt)
	if pillAt("第一首歌单") || pillAt("第二首歌单") {
		t.Fatalf("under Now Playing a pill is still shown")
	}
}

// The Now Playing cover shows its picture when it arrives, without the
// view being made again: it was taken at build, and a late 800 stayed
// gray until something else rebuilt the layer.
func TestNowPlayingCoverShowsLatePicture(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := &netease.Track{ID: 1, Name: "曲", Duration: 180000, Album: netease.Album{PicURL: "np-late"}}
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(180), style.Height(180)).Children(func() { a.npCover(tr, nil, 180) })
	}, 200, 200)
	tt.Frame()
	redPx := func() int {
		img := tt.Image()
		n := 0
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				p := img.RGBAAt(x, y)
				if p.R > 180 && p.G < 120 && p.B < 120 {
					n++
				}
			}
		}
		return n
	}
	if n := redPx(); n > 0 {
		t.Fatalf("the cover shows before its picture arrives (%d red pixels)", n)
	}
	a.art.add(netease.Sized("np-late", 800)+"#backdrop", &artwork{bmp: ui.NewBitmap(solidCover(color.RGBA{R: 220, G: 40, B: 40, A: 255})), used: time.Now(), size: 1})
	tt.Frame()
	settle(tt)
	if n := redPx(); n < 500 {
		t.Fatalf("the cover stayed gray after its picture arrived (%d red pixels)", n)
	}
}

// The colors Now Playing takes from the cover follow it as it arrives:
// npArt is a plain field, and the views reading it are made once.
func TestNpArtSignalFollowsCover(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1, Name: "曲", Duration: 180000, Album: netease.Album{PicURL: "np-colors"}}
	a.pl.Cue([]netease.Track{tr})
	tt := ui.NewTester(func() {
		a.followCover()
		ui.Box()
	}, 200, 200)
	tt.Frame()
	before := a.npArtSig().Peek()
	// Another cover's arrival is nothing to it.
	a.art.add(netease.Sized("elsewhere", 600), &artwork{bmp: ui.NewBitmap(coverTestImage()), used: time.Now(), size: 1})
	tt.Frame()
	if got := a.npArtSig().Peek(); got != before {
		t.Fatalf("an unrelated cover counted %d times", got-before)
	}
	a.art.add(netease.Sized("np-colors", 600)+"#backdrop", &artwork{bmp: ui.NewBitmap(coverTestImage()), used: time.Now(), size: 1})
	tt.Frame()
	if a.npArt == nil || a.npArtSig().Peek() <= before {
		t.Fatalf("the playing cover arriving did not count (npArt %v)", a.npArt)
	}
}

// A page's aura shows as its blurred cover arrives, not only if it was
// there as the page was made: it was read once, and a cover on its way
// left the page without one until the next page.
func TestPageAuraShowsLateBackdrop(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	var page ui.Element
	tt := ui.NewTester(func() {
		page = ui.Box().Style(style.Width(400), style.Height(300))
		a.pageAura(page, "aura-late")
	}, 400, 300)
	tt.Frame()
	sample := func() color.RGBA {
		return tt.Image().RGBAAt(200, 100)
	}
	if p := sample(); int(p.R) > int(p.G)+20 {
		t.Fatalf("the aura shows before its cover arrives: %v", p)
	}
	a.art.add(netease.Sized("aura-late", 600)+"#backdrop", &artwork{backdrop: ui.NewBitmap(solidCover(color.RGBA{R: 200, G: 30, B: 30, A: 255})), used: time.Now(), size: 1})
	// The effect runs on the arrival's flush, and asks for the paint
	// after it: the next frame draws it.
	tt.Frame()
	tt.Frame()
	if p := sample(); int(p.R) <= int(p.G)+20 {
		t.Fatalf("the aura stayed away after its cover arrived: %v", p)
	}
}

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
