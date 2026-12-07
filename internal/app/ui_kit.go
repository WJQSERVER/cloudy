package app

import (
	"fmt"
	"time"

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
func playButton(playing bool, size float32, color style.Color) ui.Element {
	b := roundButton(size, color, "播放/暂停")
	b.Children(func() { playPause(b, playing, size) })
	return b
}

// playPause draws the icon of b, a button that plays and pauses: as it
// goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func playPause(b ui.Element, playing bool, size float32) {
	to := float32(0)
	if playing {
		to = 1
	}
	v := ui.NewAnimated(to, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box().Style(style.Width(size), style.Height(size)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, icon := range []struct {
			svg   *ui.SVG
			shown float32
		}{{iconPlay, 1 - v}, {iconPause, v.Get()}} {
			if icon.shown <= 0.01 {
				continue
			}
			s := 0.4 + 0.6*icon.shown
			// TODO(mygo 1.0): .Opacity(min(icon.shown, 1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			ui.Icon(icon.svg).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size), style.Opacity(min(icon.shown, 1))).Style(style.ScaleX(s), style.ScaleY(s))
		}
	})
}

// roundButton is the button of iconButton, without its icon.
func roundButton(size float32, color style.Color, label string) ui.Element {
	b := ui.ButtonBase().Style(style.Width(size+16), style.Height(size+16), style.Align(style.Center), style.Justify(style.Center), style.Radius(999), style.TextColor(color)).Label(label)
	bg := style.Transparent
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })


	b.Style(style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14))))
	b.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(style.Background(style.Transparent))
	pose := style.Transform{}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		pose.Scale = 0.88
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	b.AnimatePose(pose, ui.Snappy)
	return b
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
	b := ui.ButtonBase().Style(style.Height(36), style.Padding(0, 18, 0, 18), style.Gap(8), style.Radius(999), style.Align(style.Center), style.TextColor(fg))
	fill := bg
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })


	b.Style(style.Hover(style.Background(bg.Mix(style.RGB(255, 255, 255), 0.12))))
	b.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(style.Background(bg))
	pose := style.Transform{}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		pose.Scale = 0.96
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	b.AnimatePose(pose, ui.Snappy)
	return b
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
	if a.heldArt == nil {
		a.heldArt = map[any]*artwork{}
	}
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
		delete(a.heldArt, key)
	} else {
		a.heldArt[key] = held
	}
	return bmp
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
	bmp := a.coverBitmap(key, url, px, 0)
	in := artIn(box, bmp)
	if in < 1 {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Style(style.Background(p.hover))
	}
	box.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if in < 1 {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Opacity(1 - in) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconNote).Style(style.Width(size*0.3), style.Height(size*0.3), style.TextColor(p.faint), style.Opacity(1-in))
		}
		artImage(bmp, radius, in)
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

// artIn returns how far bmp has faded in on el, the element that shows it
// or its placeholder: over a moment once it loads while el shows, and at
// once if it was ready as el first showed.
func artIn(el ui.Element, bmp *ui.Bitmap) float32 {
	if bmp == nil {
		return el.Jump("art", 0)
	}
	return el.AnimateTo("art", 1, artFade)
}

// artImage fills its parent with bmp, its corners rounded by radius, as
// far faded in as in.
func artImage(bmp *ui.Bitmap, radius, in float32) {
	if bmp == nil || in <= 0 {
		return
	}
	img := ui.Image(bmp).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius))
	if in < 1 {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		img.Style(ui.LiveOpacity(in))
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
// assistive technology reads it: 歌词文件格式 for LRC / SRT.
func (a *app) segmentedNamed(name string, selected *int, labels ...string) bool {
	segs := make([]segment, len(labels))
	for i, l := range labels {
		segs[i] = segment{label: l}
	}
	return a.segmentedOf(name, selected, segs, true, nil)
}

func (a *app) segmentedOf(name string, selected *int, segs []segment, active bool, pick func(int)) bool {
	c := ui.Current()
	t := c.Theme()
	const height, inset = segHeight, segInset
	width := float32(0)
	for _, s := range segs {
		if s.icon != nil {
			width = max(width, segIconW)
			continue
		}
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		w, _ := c.MeasureText(0, ui.Span{Text: s.label, Style: style.FontSize(13)})
		width = max(width, w+30)
	}
	track, capsule, press := segmentColors(t.Dark)
	before := *selected
	parts := ui.SegmentedBase(selected)
	if name != "" {
		parts.Track.Label(name)
	}
	if pick != nil {
		parts.Track.OnChange(func() { pick(*selected) })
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
	at := parts.Track.AnimateTo("at", float32(*selected), slide)
	n := len(segs)
	hasSelection := active && *selected >= 0 && *selected < n
	dark := t.Dark
	// lift is how far the capsule has risen into a lens of liquid glass,
	// as it is held or slides to another segment: it falls back as it
	// lands.
	var lift float32
	held := false
	parts.Track.Height(height).Padding(inset).Radius(999).Background(track).Draw(func(p *ui.Painter, r ui.Rect) {
		pill := ui.Rect{X: r.X + inset + at*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !hasSelection || lift >= 0.999 {
			return
		}
		stay, round := 1-lift, pill.H/2
		if dark {
			p.Shadow(pill, round, 0, 1, 4, 0, style.RGBA(0, 0, 0, 0.28*stay))
		} else {
			p.Shadow(pill, round, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.16*stay))
			p.Shadow(pill, round, 0, 2, 6, 0, style.RGBA(0, 0, 0, 0.08*stay))
		}
		p.Fill(pill, capsule.Alpha(stay), round)
	}).Children(func() {
		for i, s := range segs {
			// TODO(mygo 1.0): .Segment() takes no index in 1.0: the first call makes segment 0, the next segment 1, so call it in their order (it was i)
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			seg := parts.Segment().Style(style.Width(width)).Style(style.Height(height - 2*inset)).Center().Radius(999).Label(s.label)
			if s.icon != nil {
				seg.Tooltip(s.label)
			} else if s.tip != "" {
				seg.Tooltip(s.tip)
			}
			if pick != nil {
				seg.OnClick(func() { pick(i) })
			}
			on := hasSelection && i == *selected
			if i == *selected && *selected != before {
				a.mk.segAt = seg.Bounds()
			}
			bg := style.Transparent
			if seg.Pressed() && !on {
				bg = press
			}
			seg.Background(seg.AnimateColor("bg", bg, motionHover))
			color, weight := style.Palette.Text.Alpha(0.62), 400
			if on {
				color, weight = style.Palette.Text, 600
			} else if seg.Hovered() {
				color = style.Palette.Text
			}
			color = seg.AnimateColor("ink", color, motionHover)
			seg.Children(func() {
				if s.icon != nil {
					// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(s.icon).Style(style.Width(15), style.Height(15), style.TextColor(color))
					return
				}
				// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(s.label).Style(style.FontSize(13), style.FontWeight(style.Weight(weight)), style.TextColor(color), style.SingleLine(true))
			})
			if on && seg.Pressed() {
				held = true
			}
		}
		if !liquid {
			return
		}
		lift = lensLift(parts.Track, at, float32(*selected), held)
		if !hasSelection || lift <= 0.01 {
			return
		}
		// The lens: larger than the capsule, the names under it bent
		// through it.
		a.liquidLens("lens", ui.Rect{X: inset + at*width, Y: inset, W: width, H: height - 2*inset}, lift, 0.1, 0.2)
	})
	return *selected != before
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
	c := ui.Current()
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
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	_, h := sz.Width, sz.Height
	if b := foot.Bounds(); pg.more && !pg.loading && pg.err == "" && b.W > 0 && b.Y < 2*h {
		next()
	}
}
