package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The mini window can be dragged larger or smaller by its edges and
// corners, within a range, and lays itself out for the room it has:
//
//   - a strip, when it is short: the disc, the title and the controls in a
//     row, the wheel turning the volume with its percent in place of the
//     artists;
//   - as it always was, a little taller;
//   - a card, tall and wide: the cover beside the title, the line sung and
//     the one after it, the controls and the volume;
//   - a square, tall and narrow: the cover filling it, and all that over
//     its foot.

const (
	miniMinW, miniMaxW = 260, 720
	miniMinH, miniMaxH = 64, 440
	miniGrip           = 6  // how far in from an edge the pointer resizes
	miniCorner         = 14 // and from a corner
)

type miniLayout int

const (
	miniStrip miniLayout = iota
	miniStandard
	miniCard
	miniSquare
)

// miniLayoutOf is the layout of a mini window w by h.
func miniLayoutOf(w, h float32) miniLayout {
	switch {
	case h < 100:
		return miniStrip
	case h < 170:
		return miniStandard
	case w >= h*1.45:
		return miniCard
	}
	return miniSquare
}

// miniSize is the mini window's size, as it was left, within the range.
func (a *app) miniSize() (int, int) {
	w, h := a.settings.MiniW, a.settings.MiniH
	if w == 0 || h == 0 {
		return miniW, miniH
	}
	return min(max(w, miniMinW), miniMaxW), min(max(h, miniMinH), miniMaxH)
}

// miniResize is a resize of the mini window under way: from which edges,
// and where the window and the pointer were as it began. On Windows it
// follows the pointer and the button over the whole screen, from a
// goroutine, rather than the grip's own press: a grip is a few DIPs wide,
// and a pointer moving faster than the window grows leaves it at once.
type miniResize struct {
	key            string
	left, top      bool // the edges that move: else the right and the foot
	horiz, vert    bool // which ways it resizes
	from           mygo.Rectangle
	pointer        mygo.Point
	shownW, shownH int
	gen            int  // which resize, for what the goroutine posts
	tracked        bool // the goroutine follows it
}

// miniGrips are the mini window's edges and corners, which resize it.
func (a *app) miniGrips() {
	c := ui.Current()
	type grip struct {
		key                    string
		left, top, horiz, vert bool
		cursor                 s.CursorShape
	}
	grips := []grip{
		{"n", false, true, false, true, s.CursorResizeNS},
		{"s", false, false, false, true, s.CursorResizeNS},
		{"w", true, false, true, false, s.CursorResizeEW},
		{"e", false, false, true, false, s.CursorResizeEW},
		{"nw", true, true, true, true, s.CursorResizeNWSE},
		{"se", false, false, true, true, s.CursorResizeNWSE},
		{"ne", false, true, true, true, s.CursorResizeNESW},
		{"sw", true, false, true, true, s.CursorResizeNESW},
	}
	r := &a.more.miniResize
	held := false
	for _, g := range grips {
		// TODO(mygo 1.0): .Cursor(g.cursor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Cursor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := ui.ButtonBase().Key("grip-"+g.key).Style(s.Position(s.Absolute), s.Cursor(g.cursor)).FocusRing(false).Label("调整迷你窗口大小")
		switch g.key {
		case "n":
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			b.Style(s.Top(0)).Style(s.Left(miniCorner)).Style(s.Right(miniCorner)).Style(s.Height(miniGrip))
		case "s":
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
			b.Style(s.Bottom(0)).Style(s.Left(miniCorner)).Style(s.Right(miniCorner)).Style(s.Height(miniGrip))
		case "w":
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			b.Style(s.Left(0)).Style(s.Top(miniCorner)).Style(s.Bottom(miniCorner)).Style(s.Width(miniGrip))
		case "e":
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			b.Style(s.Right(0)).Style(s.Top(miniCorner)).Style(s.Bottom(miniCorner)).Style(s.Width(miniGrip))
		case "nw":
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			b.Style(s.Top(0)).Style(s.Left(0)).Size(miniCorner, miniCorner)
		case "se":
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
			b.Style(s.Bottom(0)).Style(s.Right(0)).Size(miniCorner, miniCorner)
		case "ne":
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
			b.Style(s.Top(0)).Style(s.Right(0)).Size(miniCorner, miniCorner)
		case "sw":
			// TODO(mygo 1.0): .Size is an attribute now: put s.Width(…), s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
			b.Style(s.Bottom(0)).Style(s.Left(0)).Size(miniCorner, miniCorner)
		}
		// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
		if b.DoubleClicked() {
			// As it was at first.
			a.setMiniBounds(a.miniBoundsFor(miniW, miniH, g.left, g.top))
			a.settings.MiniW, a.settings.MiniH = 0, 0
			a.settings.save()
			continue
		}
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if !b.Pressed() || a.miniWin == nil {
			continue
		}
		held = true
		if r.key == "" {
			a.startMiniResize(g.key, g.left, g.top, g.horiz, g.vert)
		}
	}
	switch {
	case r.key == "" || r.tracked:
	case held:
		a.miniResizeTo(mygo.Screen.CursorScreenPoint())
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
	default:
		a.endMiniResize()
	}
}

func (a *app) startMiniResize(key string, left, top, horiz, vert bool) {
	r := &a.more.miniResize
	gen := r.gen + 1
	*r = miniResize{key: key, left: left, top: top, horiz: horiz, vert: vert, gen: gen,
		from: a.miniWin.Bounds(), pointer: mygo.Screen.CursorScreenPoint()}
	if _, known := primaryButtonDown(); !known {
		return
	}
	r.tracked = true
	go func() {
		tick := time.NewTicker(8 * time.Millisecond)
		defer tick.Stop()
		var last mygo.Point
		for range tick.C {
			down, _ := primaryButtonDown()
			p := mygo.Screen.CursorScreenPoint()
			if down && p == last {
				continue
			}
			last = p
			a.post(func() {
				if r.gen != gen || r.key == "" {
					return
				}
				a.miniResizeTo(p)
				if !down {
					a.endMiniResize()
				}
			})
			if !down {
				return
			}
		}
	}()
}

// miniResizeTo resizes the mini window for the pointer at p.
func (a *app) miniResizeTo(p mygo.Point) {
	r := &a.more.miniResize
	w, h := r.from.Width, r.from.Height
	if r.horiz {
		dx := p.X - r.pointer.X
		if r.left {
			dx = -dx
		}
		w = min(max(r.from.Width+dx, miniMinW), miniMaxW)
	}
	if r.vert {
		dy := p.Y - r.pointer.Y
		if r.top {
			dy = -dy
		}
		h = min(max(r.from.Height+dy, miniMinH), miniMaxH)
	}
	if w == r.shownW && h == r.shownH {
		return
	}
	r.shownW, r.shownH = w, h
	nb := mygo.Rectangle{X: r.from.X, Y: r.from.Y, Width: w, Height: h}
	if r.left {
		nb.X = r.from.X + r.from.Width - w
	}
	if r.top {
		nb.Y = r.from.Y + r.from.Height - h
	}
	a.setMiniBounds(nb)
}

// endMiniResize keeps the size let go at for the next time.
func (a *app) endMiniResize() {
	r := &a.more.miniResize
	if r.shownW > 0 {
		a.settings.MiniW, a.settings.MiniH = r.shownW, r.shownH
		a.settings.save()
	}
	*r = miniResize{gen: r.gen}
}

// miniBoundsFor is the mini window at size w by h, keeping the edges that
// do not move where they are.
func (a *app) miniBoundsFor(w, h int, left, top bool) mygo.Rectangle {
	b := a.miniWin.Bounds()
	nb := mygo.Rectangle{X: b.X, Y: b.Y, Width: w, Height: h}
	if left {
		nb.X = b.X + b.Width - w
	}
	if top {
		nb.Y = b.Y + b.Height - h
	}
	return nb
}

func (a *app) setMiniBounds(b mygo.Rectangle) {
	if a.miniWin == nil {
		return
	}
	a.miniWin.SetBounds(b)
	a.settings.MiniX, a.settings.MiniY = b.X, b.Y
}

// miniView is what plays, in small: over its cover's colors, as Now Playing,
// with how far it has played and how loud along with what controls it.
func (a *app) miniView() {
	c := ui.Current()
	a.floatTheme()
	a.followCover()
	pl := a.pl
	tr := pl.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	layout := miniLayoutOf(w, h)
	// TODO(mygo 1.0): .Radius(miniRadius(layout, h)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(a.miniSurface()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := ui.Box().Key("mini").Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(miniRadius(layout, h)), s.TextColor(white), s.Background(a.miniSurface()), s.BorderWidth(1), s.BorderColor(white.Alpha(0.14)))
	locked := a.settings.MiniLocked
	if !locked {
		root.DragWindow()
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	over := root.Hovered()
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	root.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputPointerDown && ev.Button == 1 {
			// Its panel, from anywhere on it: a narrow strip has no room
			// for the gear. Taken here, not with RightClicked, which makes
			// the window's handle a button that a press no longer moves.
			miniRightClick(a)
			return true
		}
		if a.scrollVolume(ev) {
			a.more.miniVolumeAt = c.Now()
			return true
		}
		return false
	})
	root.Children(func() {
		switch layout {
		case miniStrip:
			a.miniStripView(tr, w, h, over)
		case miniStandard:
			a.miniStandardView(tr, w, over)
		case miniCard:
			a.miniCardView(tr, w, h, over)
		default:
			a.miniSquareView(tr, w, h, over)
		}
		if !locked {
			a.miniGrips()
		}
	})
	// ← and → go back and on there too.
	a.seekKeys()
	switch {
	case layout >= miniCard && pl.Playing():
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(200 * time.Millisecond) // the line sung
	case pl.Playing():
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Second)
	}
}

func miniRadius(l miniLayout, h float32) float32 {
	if l == miniStrip {
		return min(26, h/2)
	}
	return 26
}

// restoreFromMini is what a click on the mini window's cover does; tests
// count it. Set in init: closeMini leads back to miniCover.
var restoreFromMini func(*app)

func init() { restoreFromMini = (*app).closeMini }

// miniRightClick is what a right click on the mini window does: its panel;
// tests count it.
var miniRightClick = (*app).toggleMiniMore

// miniCover is the cover at size: the disc, turning, while small; else the
// cover, square. Hovered, it dims under the expand mark, and a click on it
// goes back to the main window. As a button it is no handle of the window,
// as the rest of it is: it does not move the window.
func (a *app) miniCover(tr *netease.Track, size float32, square bool) {
	box := ui.ButtonBase().Key("mini-cover").Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Cursor(s.CursorPointer)).FocusRing(false).
		Label("迷你窗口封面")
	a.more.miniCoverAt = box.LayoutBounds()
	radius := size / 2
	if square && tr != nil {
		radius = 14
	}
	a.more.miniCoverRound = radius
	box.OnClick(func() {
		restoreFromMini(a)
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := box.Hovered()
	box.Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case tr == nil:
			ui.Box().Style(s.Width(size), s.Height(size), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.Background(white.Alpha(0.08))).Children(func() { mascotView(size * 0.72) })
		case square:
			ui.Box().Style(s.Width(size), s.Height(size), s.Radius(14), s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -6, Color: s.RGBA(0, 0, 0, 0.45)})).Children(func() {
				a.coverFill(tr.Album.PicURL, miniArtPx(size, size), 14)
			})
		case !a.miniSpins():
			// Still, as chosen, or as motion is less (#204).
			a.cover(tr.Album.PicURL, 120, size, size/2)
		default:
			frame := discSmooth
			if size < 60 {
				frame = discFrame
			}
			a.barDisc(tr, size, frame)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if hovered {
			mark := min(24, max(16, size*0.28))
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(radius), s.Align(s.Center), s.Justify(s.Center), s.Background(s.RGBA(0, 0, 0, 0.35)), s.TextColor(white)).PassThrough(true).
				Children(func() {
					ui.Icon(iconExpand).Style(s.Width(mark), s.Height(mark))
				})
		}
	})
}

// miniTitle is the title and the artists, or the volume's percent in the
// artists' place while the wheel turns it, where there is no slider.
func (a *app) miniTitle(tr *netease.Track, size float32, percent bool) {
	c := ui.Current()
	ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
		name, sub := "未在播放", ""
		if tr != nil {
			name, sub = tr.Name, firstArtist(tr)
		}
		a.marqueeLine("mini-title", name, size, 700, 0)
		if percent {
			if since := c.Now().Sub(a.more.miniVolumeAt); !a.more.miniVolumeAt.IsZero() && since < volumeShown {
				// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
				c.After(volumeShown - since)
				sub = fmt.Sprintf("音量 %d%%", int(a.volume*100+0.5))
			}
		}
		ui.Text(sub).Style(s.FontSize(size*0.86), s.TextColor(white.Alpha(0.62)), s.SingleLine(true))
	})
}

// miniBack goes back to the main window, after the lock if lock and the
// gear of its panel if gear.
func (a *app) miniBack(over, lock, gear bool) {
	if lock {
		a.miniLock(over)
	}
	if gear {
		a.miniGear(over)
	}
	ink := white.Alpha(0.35)
	if over {
		ink = white.Alpha(0.85)
	}
	// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
	iconButton(iconExpand, 14, ink, "回到主窗口").Style(s.Width(26), s.Height(26), s.NoShrink(true)).Tooltip("回到主窗口").OnClick(func() {
		a.closeMini()
	})
}

// miniControls are previous, play and next, then as room allows the heart
// and the lyrics on the desktop.
func (a *app) miniControls(tr *netease.Track, scale float32, extras bool) {
	pl := a.pl
	bw, bh := 30*scale, 28*scale
	// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
	iconButton(iconPrev, 14*scale, white, "上一首").Style(s.Width(bw), s.Height(bh)).OnClick(func() {
		pl.Prev()
	})
	// TODO(mygo 1.0): playButton no longer takes a context: give the key to the element it makes with .Key
	playButton(pl.Playing(), 18*scale, white).Style(s.Width(bw), s.Height(bh)).OnClick(func() {
		pl.TogglePlay()
	})
	// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
	iconButton(iconNext, 14*scale, white, "下一首").Style(s.Width(bw), s.Height(bh)).OnClick(func() {
		pl.Next()
	})
	if !extras {
		return
	}
	if tr != nil && tr.LocalPath == "" {
		// TODO(mygo 1.0): heartButton no longer takes a context: give the key to the element it makes with .Key
		a.heartButton(tr, 14*scale, white, s.Hex("#ff3b43"), iconHeart, iconHeartFill).Style(s.Width(bw), s.Height(bh))
	}
	desk, tip := white.Alpha(0.45), "打开桌面歌词"
	if a.settings.DeskLyrics {
		desk, tip = white, "关闭桌面歌词"
	}
	// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
	iconButton(iconSubtitles, 14*scale, desk, tip).Style(s.Width(bw), s.Height(bh)).OnClick(func() {
		a.toggleDeskLyrics()
	})
}

// miniVolume is the speaker and the slider, width wide in all.
func (a *app) miniVolume(width float32) {
	ui.Row().Key("mini-volume").Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		a.muteButton(white.Alpha(0.75))
		a.volumeBar("mini-volume-bar", max(48, width-36), white.Alpha(0.75), white.Alpha(0.18), white.Alpha(0.9),
			&a.more.miniVolumeAt, a.miniSurface().Alpha(0.92))
	})
}

func (a *app) miniScrubber() ui.Element {
	// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
	return a.scrubber(&a.miniScrub, white.Alpha(0.18), white.Alpha(0.85), 14, s.Color{})
}

// miniStripView is the strip: everything in a row.
func (a *app) miniStripView(tr *netease.Track, w, h float32, over bool) {
	disc := h - 20
	ui.Row().Key("strip").Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 12, 0, 10), s.Gap(10), s.Align(s.Center)).Children(func() {
		a.miniCover(tr, disc, false)
		a.miniTitle(tr, 13.5, true)
		ui.Row().Style(s.Gap(0), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			a.miniControls(tr, 1, w >= 380)
		})
		a.miniBack(over, w >= 340, w >= 300)
	})
	a.miniScrubber().Style(s.Position(s.Absolute), s.Left(h/2), s.Right(h/2), s.Bottom(-3))
}

// miniStandardView is the mini window as it always was.
func (a *app) miniStandardView(tr *netease.Track, w float32, over bool) {
	ui.Row().Key("top").Style(s.Position(s.Absolute), s.Top(12), s.Left(14), s.Right(12), s.Gap(13), s.Align(s.Start)).Children(func() {
		a.miniCover(tr, miniDisc, false)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Start)).Children(func() {
				a.miniTitle(tr, 14, w < 380)
				a.miniBack(over, true, true)
			})
			ui.Row().Style(s.Gap(2), s.Align(s.Center), s.Margin(3, 0, 0, -6)).Children(func() {
				a.miniControls(tr, 1, w >= 330)
				if w >= 380 {
					ui.Spacer()
					a.miniVolume(min(128, w-330))
				}
			})
		})
	})
	a.miniScrubber().Style(s.Position(s.Absolute), s.Left(18), s.Right(18), s.Bottom(5))
}

// miniLyric is the line sung, and under it what 原文下方 asks for or the
// one after it.
func (a *app) miniLyric(tr *netease.Track, size float32, center bool) {
	main, next := "", ""
	if tr != nil {
		lines, _ := a.shownLyrics()
		main, next, _ = a.lyricPair(lines)
		if main == "" && next == "" {
			main = tr.Album.Name
		}
	}
	a.lyricLines("mini-lyric", main, next, size, 4, 8, center)
}

// lyricPair is what the mini window and the analysis show of lines where
// the song is: the line sung, and under it what 原文下方 asks for, its
// translation or how it reads, or else the next line with words (#296).
// cur is the line sung, -1 before the first.
func (a *app) lyricPair(lines []lyrics.Line) (main, next string, cur int) {
	cur = lyrics.Index(lines, a.lyricPos())
	if cur < 0 || cur >= len(lines) {
		if len(lines) > 0 {
			next = lines[0].Text
		}
		return "", next, -1
	}
	l := lines[cur]
	switch {
	case l.Translation != "" && a.settings.LyricTrans:
		return l.Text, l.Translation, cur
	case l.Roman != "" && a.settings.LyricRoman:
		return l.Text, l.Roman, cur
	}
	for _, n := range lines[cur+1:] {
		if n.Text != "" {
			return l.Text, n.Text, cur
		}
	}
	return l.Text, "", cur
}

// lyricLines shows main, large, and next under it, smaller and faint, as
// the mini window has them: a new line rises rise into place as the one
// before rises away, and the line under it changes along. Centered, a long
// line takes two lines rather than ending in an ellipsis.
func (a *app) lyricLines(key, main, next string, size, gap, rise float32, center bool) ui.Element {
	col := ui.Column().Key(key).Style(s.Gap(gap), s.MinWidth(0), s.Align(s.Stretch))
	a.lyricFace(col)
	col.Children(func() {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		line := ui.Text(main).Key(main).Style(s.FontSize(size), s.FontWeight(700), s.TextColor(white.Alpha(0.95))).
			Style(appear(motionPane, false, &motion{Y: rise}, &motion{Y: -rise})...)
		after := ui.Text(next).Key("next"+next).Style(s.FontSize(size*0.78), s.TextColor(white.Alpha(0.5)))
		if center {
			// TODO(mygo 1.0): .LineHeight is an attribute now: put s.LineHeight(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MaxLines is an attribute now: put s.MaxLines(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
			line.Style(s.TextAlign(s.Center)).MaxLines(2).LineHeight(1.3)
			// TODO(mygo 1.0): .MaxLines is an attribute now: put s.MaxLines(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
			after.Style(s.TextAlign(s.Center)).MaxLines(1)
		} else {
			// TODO(mygo 1.0): .SingleLine is an attribute now: put s.SingleLine(…) in the element's Style, given a signal or a function of the state
			line.SingleLine()
			// TODO(mygo 1.0): .SingleLine is an attribute now: put s.SingleLine(…) in the element's Style, given a signal or a function of the state
			after.SingleLine()
		}
	})
	return col
}

// miniCardView is the card: the cover beside all the rest.
func (a *app) miniCardView(tr *netease.Track, w, h float32, over bool) {
	side := min(h-32, w*0.42, 300)
	scale := min(1.3, max(1, h/220))
	ui.Row().Key("card").Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 18, 16, 16), s.Gap(18), s.Align(s.Center)).Children(func() {
		a.miniCover(tr, side, true)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(side), s.Gap(0)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Start)).Children(func() {
				a.miniTitle(tr, 16*scale, false)
				a.miniBack(over, true, true)
			})
			ui.Spacer()
			a.miniLyric(tr, 15*scale, false)
			ui.Spacer()
			ui.Row().Style(s.Gap(2), s.Align(s.Center), s.Margin(0, 0, 4, -6)).Children(func() {
				a.miniControls(tr, scale, true)
				ui.Spacer()
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				a.miniScrubber().Style(s.Grow(1))
				if w-side >= 330 {
					a.miniVolume(120)
				}
			})
		})
	})
}

// miniSquareView is the square: the cover filling it, the rest over its
// foot, on a shade that keeps it legible. A moment after the pointer leaves
// it, all but the lyrics fade away and the lyrics settle, larger and in the
// middle, low on the cover, as an album's sleeve would set them; the
// pointer coming back brings the rest back at once.
func (a *app) miniSquareView(tr *netease.Track, w, h float32, over bool) {
	c := ui.Current()
	now := c.Now()
	if over || a.more.miniResize.key != "" {
		a.more.miniHoverAt = now
	}
	idle := false
	if since := now.Sub(a.more.miniHoverAt); !a.more.miniHoverAt.IsZero() && since >= miniIdleAfter {
		idle = true
	} else if !over {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(miniIdleAfter - since)
	}
	if a.more.miniHoverAt.IsZero() {
		a.more.miniHoverAt = now
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(miniIdleAfter)
	}
	anim := ui.Box().Key("square-idle").Style(s.Position(s.Absolute), s.Width(0), s.Height(0)).PassThrough(true)
	target := float32(0)
	if idle {
		target = 1
	}
	dur := 520 * time.Millisecond
	if !idle {
		dur = 220 * time.Millisecond // back at once for the pointer
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	k := ui.NewAnimated(target, ui.Animation{Duration: dur, Ease: ui.EaseInOut})

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tr != nil {
		ui.Box().Key("square-art").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(26)).PassThrough(true).Children(func() {
			a.coverFill(tr.Album.PicURL, miniArtPx(w, h), 26)
		})
		a.more.miniCoverAt, a.more.miniCoverRound = ui.Rect{X: 0, Y: 0, W: w, H: h}, 26
	}
	ui.Box().Key("square-shade").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(26)).PassThrough(true).
		Draw(func(p *ui.Painter, r ui.Rect) { drawSquareShade(p, r, k.Get()) })

	scale := min(1.3, max(1, w/300))
	rest := 1 - k
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if rest > 0.01 {
		// TODO(mygo 1.0): .Opacity(rest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Position(s.Absolute), s.Top(10), s.Right(10), s.Opacity(rest)).Children(func() { a.miniBack(true, true, true) })
		// TODO(mygo 1.0): .Opacity(rest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ui.Column().Key("square-foot").Style(s.Position(s.Absolute), s.Left(18), s.Right(18), s.Bottom(14), s.Gap(6), s.Align(s.Stretch), s.Opacity(rest)).Style(s.Translate(0, 10*k)).Children(func() {
			a.miniTitle(tr, 17*scale, false)
			if h >= 260 {
				a.miniLyric(tr, 14*scale, false)
			}
			ui.Row().Style(s.Gap(2), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				a.miniControls(tr, scale, true)
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				a.miniScrubber().Style(s.Grow(1))
				if w >= 340 {
					a.miniVolume(110)
				}
			})
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if k > 0.01 {
		// Alone, the lyrics: centered, low, and a size larger, rising into
		// place as the rest goes, straight on the cover, with nothing under
		// them.
		// TODO(mygo 1.0): .Opacity(k) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("square-lyric").Style(s.Position(s.Absolute), s.Left(22), s.Right(22), s.Bottom(h*0.1+8), s.Align(s.Center), s.Opacity(k.Get)).Style(s.Translate(0, 14*(1-k))).PassThrough(true).Children(func() {
			a.miniLyric(tr, 19*scale, true)
		})
	}
}

// miniIdleAfter is how long after the pointer leaves the square that all
// but its lyrics fade away.
const miniIdleAfter = 1500 * time.Millisecond

// drawSquareShade darkens the cover of the square where things are over it:
// its top a little, for its buttons, and its foot, for the rest. Idle (k
// 1), with only the lyrics over it, nothing: the cover shows as it is.
func drawSquareShade(p *ui.Painter, r ui.Rect, k float32) {
	top := 0.25 * (1 - k)
	mid := 0.15 * (1 - k)
	foot := 0.78 * (1 - k)
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: s.RGBA(0, 0, 0, top), At: 0}, {Color: s.RGBA(0, 0, 0, 0), At: 0.22},
		{Color: s.RGBA(0, 0, 0, mid), At: lerp(0.42, 0.55, k)}, {Color: s.RGBA(0, 0, 0, foot), At: 1},
	}}, 26)
}

// miniArtPx is the size the mini window asks its cover at, w by h, in a few
// steps, for the morph and the window to share one image.
func miniArtPx(w, h float32) int {
	switch side := max(w, h) * 1.5; {
	case side <= 240:
		return 240
	case side <= 480:
		return 480
	}
	return 800
}

// applyMiniLayer keeps the mini window over the other windows, or, kept on
// the desktop, under them.
func (a *app) applyMiniLayer() {
	if a.miniWin == nil {
		return
	}
	a.miniWin.SetAlwaysOnTop(!a.settings.MiniDesk)
	a.sinkMini()
}

// sinkMini puts the mini window back under the others, when it is kept on
// the desktop.
func (a *app) sinkMini() {
	if a.miniWin != nil && a.settings.MiniDesk && a.more.miniResize.key == "" {
		sinkWindow(a.miniWin.NativeHandle())
	}
}

// miniOnInk is the ink of the mini window's buttons for what is on: the
// lock locked, the panel open.
var miniOnInk = s.Hex("#7cc4ff")

// miniLock holds the mini window where it is, at its size, or lets it go
// (#196): in the place the pin had, which went into the panel. Its
// buttons work all the same.
func (a *app) miniLock(over bool) {
	ink, tip, icon := white.Alpha(0.35), "锁定位置和大小", iconUnlock
	if over {
		ink = white.Alpha(0.85)
	}
	if a.settings.MiniLocked {
		ink, tip, icon = miniOnInk, "解除锁定", iconLock
	}
	// TODO(mygo 1.0): roundButton no longer takes a context: give the key to the element it makes with .Key
	lock := roundButton(13, ink, tip).Style(s.Width(26), s.Height(26), s.NoShrink(true)).Tooltip(tip)
	lock.Children(func() {
		// The shackle closes or opens as the icon changes, on a little
		// spring, the old one fading.
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		ui.Icon(icon).Key(icon).Style(s.Width(13), s.Height(13)).
			Style(appear(motionPress, false, &motion{Scale: 0.7}, &motion{Scale: 0.7})...)
	})
	// TODO(mygo 1.0): this handler changes a.settings.MiniLocked, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	lock.OnClick(func() {
		a.settings.MiniLocked = !a.settings.MiniLocked
		a.settings.save()
	})
}

// miniGear opens the mini window's panel, or closes it.
func (a *app) miniGear(over bool) {
	ink := white.Alpha(0.35)
	if over {
		ink = white.Alpha(0.85)
	}
	if a.more.miniMore.win != nil {
		ink = miniOnInk
	}
	// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
	gear := iconButton(iconSettings, 14, ink, "迷你窗口设置").Style(s.Width(26), s.Height(26), s.NoShrink(true)).Tooltip("设置")
	gear.OnClick(func() {
		a.toggleMiniMore()
	})
}

// miniSpins reports whether the mini window's record turns: unless kept
// still, as the bar's, with full motion.
func (a *app) miniSpins() bool { return !a.settings.MiniStill && a.motion == motionFull }
