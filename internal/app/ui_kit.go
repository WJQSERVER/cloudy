package app

import (
	"fmt"
	"time"
	"weak"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// scrollEdgeFade changes the alpha of the scrolled content itself. Narrow
// bands blend the layer on the GPU and CPU without drawing a colored veil.
type scrollEdgeFade struct {
	depth, top, bottom float32
}

func (scrollEdgeFade) EffectMargin() ui.Point { return ui.Point{} }

func (f scrollEdgeFade) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	draw := func(from, to, alpha float32) {
		src := ui.Rect{X: inset.X, Y: inset.Y + from*scale, W: box.W * scale, H: (to - from) * scale}
		dst := ui.Rect{X: box.X, Y: box.Y + from, W: box.W, H: to - from}
		p.ImageRegion(content, src, dst, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	edge := min(f.depth, box.H/4)
	top, bottom := float32(0), box.H
	if f.top > 0 {
		top = edge
	}
	if f.bottom > 0 {
		bottom -= edge
	}
	draw(top, bottom, 1)
	const bands = 24
	for i := range bands {
		from, to := edge*float32(i)/bands, edge*float32(i+1)/bands
		alpha := easeRange((from+to)/2, 0, edge)
		if f.top > 0 {
			draw(from, to, lerp(1, alpha, f.top))
		}
		if f.bottom > 0 {
			draw(box.H-to, box.H-from, lerp(1, alpha, f.bottom))
		}
	}
}

// palette holds the app's colors, for the light and the dark appearance.
type palette struct {
	dark      bool
	bg        style.Color // the content's background
	sidebar   style.Color // under the sidebar where no material shows
	text      style.Color
	muted     style.Color
	faint     style.Color
	hairline  style.Color
	hover     style.Color
	press     style.Color
	accent    style.Color
	onAccent  style.Color
	cardShade style.Color
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:      true,
			bg:        style.Hex("#141416"),
			sidebar:   style.Hex("#1c1c1f"),
			text:      style.Hex("#f5f5f7"),
			muted:     style.RGBA(235, 235, 245, 0.56),
			faint:     style.RGBA(235, 235, 245, 0.3),
			hairline:  style.RGBA(255, 255, 255, 0.07),
			hover:     style.RGBA(255, 255, 255, 0.06),
			press:     style.RGBA(255, 255, 255, 0.1),
			accent:    style.Oklch(0.66, 0.2, 22),
			onAccent:  style.Hex("#ffffff"),
			cardShade: style.RGBA(0, 0, 0, 0.45),
		}
	}
	return palette{
		bg:        style.Hex("#ffffff"),
		sidebar:   style.Hex("#f4f4f6"),
		text:      style.Hex("#1d1d1f"),
		muted:     style.RGBA(60, 60, 67, 0.62),
		faint:     style.RGBA(60, 60, 67, 0.32),
		hairline:  style.RGBA(0, 0, 0, 0.07),
		hover:     style.RGBA(0, 0, 0, 0.04),
		press:     style.RGBA(0, 0, 0, 0.08),
		accent:    style.Oklch(0.6, 0.21, 24),
		onAccent:  style.Hex("#ffffff"),
		cardShade: style.RGBA(0, 0, 0, 0.16),
	}
}

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton(icon *ui.SVG, size float32, color style.Color, label string) ui.Element {
	b := roundButton(size, color, label)
	b.Children(func() { ui.Icon(icon).Style(style.Width(size), style.Height(size)) })
	return b
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other.
func (a *app) playButton(size float32, color style.Color) ui.Element {
	b := roundButton(size, color, "播放/暂停")
	// The glyph follows whether it plays (playRev counts the
	// player's syncs), where the button built with it kept the
	// build's: the bar, the mini and the analysis each made it
	// once and it stood wrong until the next rebuild.
	b.Children(func() {
		// playRev is read first, as the signal of the player's syncs:
		// Playing alone is a plain field, which a key never follows.
		// The key it returns is compared, so the glyph is rebuilt only
		// as it changed, not on every sync.
		ui.DynamicOn(func() bool {
			_ = a.playRevSig().Get()
			return a.pl.Playing()
		}, func(playing bool) {
			playPause(b, playing, size)
		})
	})
	return b
}

// playPause draws the icon of b, a button that plays and pauses: the
// icon coming enters as the one going leaves, with a little spring.
func playPause(b ui.Element, playing bool, size float32) {
	icon := iconPlay
	if playing {
		icon = iconPause
	}
	ui.Box().Style(style.Width(size), style.Height(size)).Children(func() {
		ui.Icon(icon).Key(icon).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size),
			style.Enter(style.Opacity(0), style.Scale(0.4)),
			style.Exit(style.Opacity(0), style.Scale(0.4)),
			ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}}}),
		)
	})
}

// roundButton is the button of iconButton, without its icon.
func roundButton(size float32, color style.Color, label string) ui.Element {
	return ui.ButtonBase().Style(
		style.Width(size+16), style.Height(size+16), style.Align(style.Center), style.Justify(style.Center),
		style.Radius(999), style.TextColor(color),
		style.Background(style.Transparent),
		style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14))),
		style.Pressed(style.Scale(0.88)),
		ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: motionHover}),
	).Label(label)
}

// pillButton is a rounded button with an icon and a label.
func pillButton(icon *ui.SVG, label string, bg, fg style.Color) ui.Element {
	b := pillBase(bg, fg)
	b.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

// pillIcon is a pillButton with no words, round, label its tooltip.
func pillIcon(icon *ui.SVG, label string, bg, fg style.Color) ui.Element {
	b := pillBase(bg, fg).Style(style.Padding(0, 0, 0, 0), style.Width(36), style.Justify(style.Center), style.NoShrink(true)).Label(label).Tooltip(label)
	b.Children(func() { ui.Icon(icon).Style(style.Width(14), style.Height(14)) })
	return b
}

// pillBase is the capsule of a pillButton, with nothing on it yet.
func pillBase(bg, fg style.Color) ui.Element {
	return ui.ButtonBase().Style(
		style.Height(36), style.Padding(0, 18, 0, 18), style.Gap(8), style.Radius(999), style.Align(style.Center), style.TextColor(fg),
		style.Background(bg),
		style.Hover(style.Background(bg.Mix(style.RGB(255, 255, 255), 0.12))),
		style.Pressed(style.Scale(0.96)),
		ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: motionHover}),
	)
}

type trackCoverKey struct {
	account int
	id      int64
	local   string
}

func (a *app) trackCoverIdentity(tr *netease.Track) any {
	if tr.ID != 0 {
		return trackCoverKey{account: a.accountGen, id: tr.ID}
	}
	if tr.LocalPath != "" {
		return trackCoverKey{account: a.accountGen, local: tr.LocalPath}
	}
	return nil
}

// coverBitmap fetches url at px and, when hold is true, keeps the element's
// last displayed artwork while a replacement URL loads. If fallbackPx > 0 and
// nothing is held yet, an already-cached copy at fallbackPx fills in while px
// loads.
func (a *app) coverBitmap(key any, url string, px, fallbackPx int) *ui.Bitmap {
	art := a.art.get(netease.Sized(url, px), false)
	bmp := bitmap(art)
	if key == nil {
		if bmp == nil && fallbackPx > 0 {
			bmp = bitmap(a.art.peek(netease.Sized(url, fallbackPx)))
		}
		return bmp
	}
	// The last image shown for the row key, kept alive through cache
	// eviction and while a replacement for the same song loads: state of
	// the app's, as it outlives the row it shows in (ui.Local before 1.0).
	held := a.heldArt[key]
	switch {
	case url == "":
		held = nil
	case bmp != nil:
		held = art
	case bitmap(held) != nil:
		bmp = bitmap(held)
	case fallbackPx > 0:
		if small := a.art.peek(netease.Sized(url, fallbackPx)); bitmap(small) != nil {
			held = small
			bmp = small.bmp
		}
	}
	if held == nil {
		a.unholdArt(key)
	} else {
		a.holdArt(key, held)
	}
	return bmp
}

// heldArtLimit is how many covers are held: those on screen, and a few
// pages back, the cache loading again what is let go.
const heldArtLimit = 128

// holdArt keeps art as the last cover of key, counting it as asked for
// now, and lets the least recently asked go past the limit: held covers
// live outside the art cache's budget, so an unbounded hold outgrew it.
func (a *app) holdArt(key any, art *artwork) {
	if a.heldArt == nil {
		a.heldArt = map[any]*artwork{}
	}
	if a.heldArtAt == nil {
		a.heldArtAt = map[any]uint64{}
	}
	a.heldArtSeq++
	a.heldArt[key] = art
	a.heldArtAt[key] = a.heldArtSeq
	for len(a.heldArt) > heldArtLimit {
		var oldest any
		var at uint64
		for k, v := range a.heldArtAt {
			if oldest == nil || v < at {
				oldest, at = k, v
			}
		}
		if oldest == nil {
			break
		}
		a.unholdArt(oldest)
	}
}

// unholdArt lets the cover held for key go: the cache can load it again.
func (a *app) unholdArt(key any) {
	delete(a.heldArt, key)
	delete(a.heldArtAt, key)
	delete(a.heldArtURL, key)
}

// cover shows an artwork, or a placeholder of the same size while it loads.
func (a *app) cover(url string, px int, size, radius float32) ui.Element {
	return a.coverBox(nil, url, px, size, radius)
}

// trackCover shows a song's cover and keeps its last displayed image while a
// replacement URL for the same song loads.
func (a *app) trackCover(tr *netease.Track, px int, size, radius float32) ui.Element {
	return a.coverBox(a.trackCoverIdentity(tr), tr.Album.PicURL, px, size, radius)
}

func (a *app) coverBox(key any, url string, px int, size, radius float32) ui.Element {
	p := a.pal
	box := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(radius), style.Align(style.Center), style.Justify(style.Center))
	if key != nil {
		box.Key(key)
	}
	// Made again as its picture arrives: the placeholder built while
	// loading is replaced by the picture then, and no other cover's
	// arrival remakes it (its own key's signal, artwork.go). The
	// group is the box's child: the picture is absolute, placed from
	// its parent's edges, so made beside the box it filled the row
	// instead (TestTrackRowCoverStaysInItsBox). The picture goes in
	// a box made by the run itself, inside the group: Children-ing
	// into box here would keep every run's picture in it (the
	// DynamicOn only replaces what its group holds).
	coverKey := netease.Sized(url, px)
	box.Children(func() {
		ui.DynamicOn(a.art.keyAt(coverKey).Get, func(int) {
			bmp := a.coverBitmap(key, url, px, 0)
			in := artIn(bmp)
			if !in {
				box.Style(style.Background(p.hover))
			} else {
				box.Style(style.Background(style.Transparent))
			}
			// PassThrough: the picture is decoration on the box; the
			// box's own hover and clicks (a cover's play overlay, a
			// row's press) must still see the pointer. ZIndex below
			// the box's other children: a run made again moves its
			// picture to the end of the box's children, where an
			// overlay the caller put on the cover after it would be
			// under it.
			inner := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.ZIndex(-1), style.Width(size), style.Height(size)).PassThrough(true)
			inner.Children(func() {
				if !in {
					ui.Icon(iconNote).Style(style.Width(size*0.3), style.Height(size*0.3), style.TextColor(p.faint))
				}
				artImageFade(bmp, radius, a.artFadeFirst(key, bmp) && a.motionLevel() != motionOff, size)
			})
		})
	})
	return box
}

// bitmap returns the cover of art, nil while it loads.
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

// artFade is how an artwork fades in over its placeholder.
var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artIn reports whether bmp is ready to show, in place of its placeholder.
func artIn(bmp *ui.Bitmap) bool { return bmp != nil }

// artImage fills its parent with bmp, its corners rounded by radius, fading
// in over its placeholder as it is made.
func artImage(bmp *ui.Bitmap, radius float32) { artImageFade(bmp, radius, true) }

// artFadeFirst reports whether bmp's first showing for key fades in,
// marking it shown: a cover replaced by a later picture swaps at
// once, as it did when the element outlived its pictures. Keyless
// covers track their bitmap weakly: a strong key there pinned
// every bitmap ever shown for the life of the process.
func (a *app) artFadeFirst(key any, bmp *ui.Bitmap) bool {
	if bmp == nil {
		return false
	}
	weakKey := key == nil
	if weakKey {
		key = weak.Make(bmp)
	}
	if a.artFadeOnce == nil {
		a.artFadeOnce = map[any]bool{}
	}
	// Dead weak keys (collected bitmaps) are swept as they are
	// met: left alone they would grow as the signals once did.
	for k := range a.artFadeOnce {
		if wp, ok := k.(weak.Pointer[ui.Bitmap]); ok && wp.Value() == nil {
			delete(a.artFadeOnce, k)
		}
	}
	if a.artFadeOnce[key] {
		return false
	}
	a.artFadeOnce[key] = true
	return true
}

// artImageFade is artImage with the fade-in only on a first showing:
// a picture replaced by a later one swaps at once, as it did when
// the element outlived its pictures. A size over 0 gives the picture
// that box outright: an absolute fill that sizes from its insets
// alone can take the row's width instead of its cover box's when
// the picture is replaced before the box has settled -- the box
// and its inner are given the size outright so no parent width
// remains to misread (TestTrackRowCoverStaysInItsBox).
func artImageFade(bmp *ui.Bitmap, radius float32, fade bool, size ...float32) {
	if bmp == nil {
		return
	}
	attrs := []style.Attr{
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius),
	}
	if len(size) > 0 && size[0] > 0 {
		attrs = append(attrs, style.Width(size[0]), style.Height(size[0]))
	}
	img := ui.Image(bmp).Fit(ui.Cover).Style(attrs...)
	if fade {
		img.Style(
			style.Enter(style.Opacity(0)),
			ui.Animate(&ui.Transition{Opacity: true, Animation: artFade}),
		)
	}
}

// clock formats a duration as minutes and seconds.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// plays formats a play count as people in China read it.
func plays(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f亿", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f万", n/1e4)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}

// greeting returns what to say at this hour.
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

// bars draws n bars of an equalizer in r, from the levels of what plays,
// smoothed in st between frames; idle bars rest low.
type barState struct {
	h    [player.Bands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [player.Bands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color style.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := player.Bands / n
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

// segmented is a segmented control: segments of one width in a quiet
// track, with nothing between them, the one chosen raised on a capsule
// that slides to the next as it changes, its name in the text's own
// color and weight where the others' are muted. It reports whether
// the user chose another. It is the app's one segmented control: the
// settings, the pages' tabs, the effects and the support page all use
// it (the albums' list/grid switch draws the same with its own glide).
func (a *app) segmented(selected *int, labels ...string) bool {
	return a.segmentedControl(selected, labels, true, nil)
}

// segment is one segment of a segmented control: its words, or an icon
// with the words as its name and tooltip.
type segment struct {
	label string
	icon  *ui.SVG
	tip   string
}

// The segmented control's measures: a track 30 tall, the capsule inset by
// 3, both round at the ends (999); an icon's segment is 38 wide.
const (
	segHeight = 30
	segInset  = 3
	segIconW  = 38
)

// segmentColors are a segmented control's track, its capsule and a held
// segment's shade, on dark or on light: the albums' switch has them too.
func segmentColors(dark bool) (track, capsule, press style.Color) {
	if dark {
		return white.Alpha(0.07), white.Alpha(0.17), white.Alpha(0.07)
	}
	return style.RGBA(0, 0, 0, 0.055), white, style.RGBA(0, 0, 0, 0.06)
}

// segmentedControl can hide its selection while another mode plays, and
// handles a click on the already selected segment as well as a new one.
// segmentedSig is a segmented control of words whose choice is the
// signal itself.
func (a *app) segmentedSig(selected *ui.Signal[int], labels []string, pick func(int)) {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l}
	}
	a.segmentedAt("", selected, segs, true, pick)
}

func (a *app) segmentedControl(selected *int, labels []string, active bool, pick func(int)) bool {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l}
	}
	return a.segmentedOf("", selected, segs, active, pick)
}

// segmentedIcons is a segmented control of icons, named by labels.
func (a *app) segmentedIcons(selected *int, icons []*ui.SVG, labels []string, pick func(int)) bool {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l, icon: icons[i]}
	}
	return a.segmentedOf("", selected, segs, true, pick)
}

// segmentedTips is a segmented control of words, each explained by its tip
// as the pointer rests on it.
func (a *app) segmentedTips(selected *int, labels, tips []string) bool {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l, tip: tips[i]}
	}
	return a.segmentedOf("", selected, segs, true, nil)
}

// segmentedNamed is a segmented control of words named as a whole, as
// assistive technology reads it: 歌词文件格式 for LRC / SRT. pick hears the
// choice as it is made, the return being of this build only.
func (a *app) segmentedNamed(name string, selected *int, pick func(int), labels ...string) bool {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l}
	}
	return a.segmentedOf(name, selected, segs, true, pick)
}

func (a *app) segmentedOf(name string, selected *int, segs []segment, active bool, pick func(int)) bool {
	// The control's own signal follows the page's, and writes back to it
	// as the listener chooses another segment. The bool form's return
	// compares the signal with the value this build opened with, and a
	// rebuild that follows a choice opens with the chooser's value
	// already written back to *selected — released before this build's
	// caller reseeds *selected from the (still unwritten) setting, which
	// would erase the choice. So the choice is read off the signal
	// itself, kept with the app by control (segSig): a build reseeds it
	// from its own seed only when the seed differs from what the
	// previous build opened with, so a choice made since then is still
	// the signal's value here, whichever value the caller seeded with.
	segKey := name
	for _, seg := range segs {
		segKey += "\x00" + seg.label
	}
	if a.segSig == nil {
		a.segSig = map[string]*ui.Signal[int]{}
		a.segSeed = map[string]int{}
	}
	sel, ok := a.segSig[segKey]
	seed := *selected
	if !ok {
		sel = ui.NewSignal(seed)
		a.segSig[segKey] = sel
		a.segSeed[segKey] = seed
	} else if a.segSeed[segKey] != seed && sel.Peek() == a.segSeed[segKey] {
		// The caller seeded a different value than this control last
		// opened with, and the signal still holds that opening value:
		// the caller moved it (a page remade for another song), so
		// follow. A seed that differs because the caller reseeded from
		// its still-unwritten setting after a choice (the signal already
		// holds the chooser's value, past the opening one) is not
		// followed — the choice is what this build acts on.
		sel.Set(seed)
		a.segSeed[segKey] = seed
	}
	// The watch that writes a choice back to *selected is made by the
	// build that made the control, and goes with it — a rebuild's own
	// watch therefore writes to this build's *selected. Registering it
	// at the signal's birth (as before) would keep writing to the first
	// build's variable, which later builds reseed in vain. Its first
	// apply runs at registration with prev the zero value, not the seed,
	// so that one is skipped: *selected already holds the seed.
	first := true
	ui.Watch(sel.Get, func(i, prev int) {
		if first {
			first = false
			return
		}
		if i != prev {
			*selected = i
		}
	})
	moved := a.segmentedAt(name, sel, segs, active, pick)
	if picked := sel.Peek() != seed; picked || moved {
		// Hand the choice back in *selected, ahead of the caller's
		// setting: the caller acts on this return and writes its
		// setting from *selected, so the choice must be there — a
		// caller that reseeds from the setting on its next build would
		// otherwise erase it before it is ever read.
		*selected = sel.Peek()
		a.segSeed[segKey] = sel.Peek()
		return true
	}
	return false
}

// segmentedAt is segmentedOf, the choice in the signal itself: the signal
// the page keeps, which the control sets as the listener chooses.
func (a *app) segmentedAt(name string, sel *ui.Signal[int], segs []segment, active bool, pick func(int)) bool {
	t := ui.Current().Theme()
	const height, inset = segHeight, segInset
	width := float32(0)
	for _, seg := range segs {
		if seg.icon != nil {
			width = max(width, segIconW)
			continue
		}
		width = max(width, ui.ShapeText(seg.label, style.FontSize(13), 0).Width+30)
	}
	track, capsule, press := segmentColors(t.Dark)
	// What chose here is told once as it is chosen (pick). Watch runs once
	// as it registers (its first apply has prev 0, not the value it opened
	// with), so the opening value is skipped by comparing it with what the
	// control opened with rather than by counting firings — a chooser that
	// settles on the same value a later rebuild opens with must still hear
	// the choice that led there.
	opened := sel.Peek()
	if pick != nil {
		ui.Watch(sel.Get, func(i, _ int) {
			if i != opened {
				pick(i)
			}
		})
	}
	parts := ui.SegmentedBase(sel)
	if name != "" {
		parts.Group.Label(name)
	}
	// Full motion, or full as it was chosen in this very control: the
	// slide away from it still lifts.
	liquid := !a.settings.PowerSaver && !a.settings.opaque && (a.motion == motionFull || time.Since(a.mk.fullAt) < 800*time.Millisecond)
	if a.motion == motionFull {
		a.mk.fullAt = time.Now()
	}
	slide := ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}}
	if liquid {
		slide = lensSlide
	}
	at := ui.NewAnimated(float32(sel.Peek()), slide)
	ui.Watch(func() float32 { return float32(sel.Get()) }, func(cur, _ float32) { at.Set(cur) })
	n := len(segs)
	hasSelection := func() bool { return active && sel.Get() >= 0 && sel.Get() < n }
	hasSelectionNow := func() bool { return active && sel.Peek() >= 0 && sel.Peek() < n }
	dark := t.Dark
	// lift is how far the capsule has risen into a lens of liquid glass,
	// as it is held or slides to another segment: it falls back as it
	// lands.
	held := ui.NewSignal(false)
	lift := ui.NewAnimated(0, lensLiftDown)
	ui.Watch(func() bool { return held.Get() || abs32(at.Get()-float32(sel.Get())) > 0.02 }, func(up, _ bool) {
		if up {
			lift.Animate(1, lensLiftUp)
		} else {
			lift.Set(0)
		}
	})
	group := parts.Group.Style(style.Height(height), style.Padding(inset), style.Radius(999), style.Background(track))
	group.Draw(func(p *ui.Painter, r ui.Rect) {
		pos, l := at.Peek(), lift.Peek()
		pill := ui.Rect{X: r.X + inset + pos*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !hasSelectionNow() || l >= 0.999 {
			return
		}
		stay, round := 1-l, pill.H/2
		if dark {
			p.Shadow(pill, round, 0, 1, 4, 0, style.RGBA(0, 0, 0, 0.28*stay))
		} else {
			p.Shadow(pill, round, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.16*stay))
			p.Shadow(pill, round, 0, 2, 6, 0, style.RGBA(0, 0, 0, 0.08*stay))
		}
		p.Fill(pill, capsule.Alpha(stay), round)
	})
	ui.Watch(at.Get, func(_, _ float32) { group.Repaint() })
	ui.Watch(lift.Get, func(_, _ float32) { group.Repaint() })
	// The segment that last held focus, by control: a page made again
	// (as choosing here makes it) takes the focus with the old
	// elements, and the arrows then stop working until the next click.
	segKey := name
	for _, seg := range segs {
		segKey += "\x00" + seg.label
	}
	memory := func() (int, bool) {
		i, ok := a.segFocus[segKey]
		return i, ok && i >= 0 && i < n
	}
	segEls := make([]ui.Element, n)
	segHovers := make([]*ui.Signal[bool], n)
	// The segments this control just made, for the seek keys' guard
	// (focusedInSegmented): a rebuild replaces them wholesale, so a
	// control not remade since keeps asking about live elements.
	a.segElsNow = append(a.segElsNow[:0], make([]ui.Element, 0, n)...)
	group.Children(func() {
		for i, seg := range segs {
			i, seg := i, seg
			el := parts.Segment().Style(
				style.Width(width), style.Height(height-2*inset), style.Radius(999),
				style.Align(style.Center), style.Justify(style.Center),
				style.Pressed(style.Background(press)),
				ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}),
			).Label(seg.label)
			if seg.icon != nil {
				el.Tooltip(seg.label)
			} else if seg.tip != "" {
				el.Tooltip(seg.tip)
			}
			hover := ui.NewSignal(false)
			segEls[i], segHovers[i] = el, hover
			a.segElsNow = append(a.segElsNow, el)
			ui.Watch(el.Focused, func(on, _ bool) {
				if on {
					if a.segFocus == nil {
						a.segFocus = map[string]int{}
					}
					a.segFocus[segKey] = i
				}
			})
			el.OnHover(func(in bool) { hover.Set(in) })
			on := func() bool { return hasSelection() && i == sel.Get() }
			// One handler: the press records where the capsule goes from,
			// and holds the lens while on the chosen segment.
			el.OnPress(func(down bool) {
				if down {
					a.mk.segAt = el.Bounds()
					if a.segFocus == nil {
						a.segFocus = map[string]int{}
					}
					a.segFocus[segKey] = i
				}
				if on() {
					held.Set(down)
				}
			})
			el.Children(func() {
				ink := func() style.Color {
					switch {
					case on():
						return style.Palette.Text
					case hover.Get():
						return style.Palette.Text
					}
					return style.Palette.Text.Alpha(0.62)
				}
				if seg.icon != nil {
					ui.Icon(seg.icon).Style(style.Width(15), style.Height(15), style.TextColor(ink))
					return
				}
				ui.Text(seg.label).Style(
					style.FontSize(13), style.SingleLine(true),
					style.TextColor(ink),
					style.FontWeight(func() style.Weight {
						if on() {
							return 600
						}
						return 400
					}),
				)
			})
		}
		// Made again under the pointer that chose from it (above):
		// give the focus back to that segment on the next frame,
		// once hover is known. Pointer elsewhere: not stolen.
		if idx, ok := memory(); ok {
			// Hover is only known once the new segments have laid
			// out under the pointer: a few frames, not one.
			left := 30
			ui.OnFrame(func(ui.Frame) bool {
				if segHovers[idx].Peek() {
					segEls[idx].Focus()
					return false
				}
				left--
				return left > 0
			})
		}
		if !liquid {
			return
		}
		ui.Dynamic(func() {
			l := lift.Get()
			if !hasSelection() || l <= 0.01 {
				return
			}
			// The lens: larger than the capsule, the names under it bent
			// through it.
			a.liquidLens("lens", ui.Rect{X: inset + at.Get()*width, Y: inset, W: width, H: height - 2*inset}, l, 0.1, 0.2)
		})
	})
	// Whether the choice moved since this build opened with it. With a
	// callback it has already run; without one (the bool form's callers),
	// it is read by the build that follows the choice — a rebuild the
	// watch writing the page's value back does not by itself cause, and
	// which the old immediate-mode return got for free. A build is only
	// made again for a choice when what follows it reads the choice, as
	// a settings page rebuilds itself on its revision.
	return sel.Peek() != opened
}

// paged is how a list loaded a page at a time is coming along.
type paged struct {
	loaded  bool // whether the first page came
	loading bool
	more    bool   // whether there is a page after those loaded
	err     string // why the last page didn't load
}

// pageFoot ends a list loaded a page at a time, asking next for the next
// page once it is within a screen of coming into view: where the last
// failed, it says so, with a button to try again.
func (a *app) pageFoot(pg *paged, next func()) {
	foot := ui.Row().Key("foot").Style(style.Height(56), style.Gap(12), style.Align(style.Center), style.Justify(style.Center))
	foot.Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case pg.loading:
			// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("正在加载…").Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
		case pg.err != "":
			// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(pg.err).Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
			ui.Button("重试").Key("retry").OnClick(func() {
				next()
			})
		}
	})
	// As the foot comes into view, the next page is asked for: a body
	// cannot read where the foot is laid out, but the engine tells the
	// element what shows of it.
	shown := foot.InView(ui.InViewOptions{})
	ui.Effect(func() {
		if shown.Get() && pg.more && !pg.loading && pg.err == "" {
			next()
		}
	})
}
