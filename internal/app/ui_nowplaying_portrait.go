package app

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Tall, as a window on a screen turned on its side is, Now Playing puts the
// cover and the controls in a row over the lyrics, which take the width
// under them (#74). Beside the cover, the column, centered on the screen's
// height, left the lyrics a strip as narrow as the window less the cover,
// and started them level with the cover, a third of the way down: the room
// over them stayed empty.

const (
	// npPortraitEnter is how many times taller than wide the view must be
	// to go over to the tall layout, and npPortraitLeave how much it must
	// come back under to leave it: a window resized about the threshold
	// would go between the two at every step.
	npPortraitEnter = 1.2
	npPortraitLeave = 1.1
	npPortraitGap   = 40  // between the head and the lyrics under it
	npPortraitColW  = 520 // how wide the column by the cover goes
	// npPortraitFoot is kept under the lyrics, for their tools: some more
	// than beside the cover, where the tools have the column's foot too.
	npPortraitFoot = npRowFoot + 12
)

// npPortraitView reports whether Now Playing in a view w wide and h high is
// laid out tall.
func (a *app) npPortraitView(w, h float32) bool {
	k := float32(npPortraitEnter)
	if a.more.npPortrait {
		k = npPortraitLeave
	}
	a.more.npPortrait = h > w*k
	return a.more.npPortrait
}

// npPortraitCover is how large the cover is, laid out tall, in a view w
// wide and h high: under a third of the width, a quarter of the height.
func npPortraitCover(w, h float32) float32 {
	return max(npCardCover, min(w*0.3, h*0.24, npSideMax(w)))
}

// npPortrait lays Now Playing out tall: the cover and, beside it, what
// plays and the controls, then the pane chosen under them, the width of
// the view. Calm, the controls fold up beside the cover, which stays, as
// do the lyrics.
func (a *app) npPortrait(tr *netease.Track, art *artwork, accent style.Color, w, h, calm float32) {
	c := ui.Current()
	padX := npSideX(w)
	// The comments, out, take their room from the lyrics' right, where the
	// window has it to spare; the head stays.
	padR := padX + a.npDrawer*npDrawerRoom(w)
	gap := max(40, npGapX(w)*0.75)
	cover := npPortraitCover(w, h)
	colW := max(npSideLeast, min(npPortraitColW, w-2*padX-cover-gap))
	a.more.npPaneW = w - padX - padR
	// As tall as the cover, or as what goes beside it awake if that is
	// taller: calming folds it up, and the lyrics under it would move.
	headH := max(cover, a.more.npHeadH)
	page := ui.Column().Key("np-portrait").Style(style.Grow(1), style.Padding(npTabsHeight+npTabsGap, 0, npPortraitFoot, 0))
	page.Children(func() {
		var col ui.Element
		// TODO(mygo 1.0): .Height(headH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("np-head").Style(style.Height(headH), style.Padding(0, padX, 0, padX), style.Gap(gap), style.Align(style.Center)).Children(func() {
			a.npCover(tr, art, cover)
			// TODO(mygo 1.0): .Width(colW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			col = ui.Column().Key("np-side").Style(style.Width(colW), style.Gap(0))
			col.Children(func() {
				ui.Column().Key("np-info").Style(style.Gap(4)).Children(func() { a.npInfo(tr, 22) })
				// The heart and the comments at the left, the menu at the
				// right, as under a song in a list. Calm, they fold up.
				a.npFold("np-actions", calm, func() {
					ui.Row().Key("np-actions").Style(style.Padding(6, 0, 10, 0), style.Margin(0, -6, 0, -6), style.Gap(14), style.Align(style.Center)).Children(func() {
						a.npActions(tr, 20)
						ui.Spacer()
						// TODO(mygo 1.0): songMenu no longer takes a context: give the key to the element it makes with .Key
						a.songMenu(tr, 20, white.Alpha(0.7))
					})
				})
				a.npControls(tr, accent, calm)
			})
		})
		if b := col.LayoutBounds(); calm == 0 && b.H > 0 && math.Abs(float64(b.H-a.more.npHeadH)) > 0.5 {
			a.more.npHeadH = b.H
			// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
			c.AnimationFrame()
		}
		tools := lyricToolsNone
		// TODO(mygo 1.0): .Margin(padR) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		pane := ui.Column().Key("pane").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MinHeight(0), style.Margin(npPortraitGap, padR, 0, padX))
		pane.Children(func() { tools = a.npPaneBody(tr, h) })
		// The lyrics' tools go under the lyrics, in the room the view
		// leaves at its foot.
		if tools != lyricToolsNone && calm < 0.5 {
			p, pg := pane.LayoutBounds(), page.LayoutBounds()
			if p.H == 0 {
				c.AnimationFrame() // not laid out yet: the next frame places them
				return
			}
			a.lyricTools(tr.ID, ui.Rect{X: p.X - pg.X, Y: p.Y + p.H - pg.Y + 8, W: p.W}, tools)
		}
	})
}

// The drum the perspective lyrics go round, laid out tall: the lines are
// laid out flat, down the pane, and each is drawn where it would be on a
// drum whose front is level with the line sung, npDrumFocus of the way down
// the pane, its axis across it. A line a distance s down from the front
// would be an angle s/r round: drawn r·sin of it from the front, turned
// as far away, smaller as far as it went back, fainter the further round
// it is, and gone over the top or under the foot. It turns away as a
// face of the drum seen square on does, squashed to the cosine of its
// angle: each line turned in 3D about its own axis drew elsewhere than
// it was hit.
const (
	npDrumFocus = 0.4  // how far down the pane the line sung is
	npDrumDepth = 1100 // the distance the drum is seen from
	npDrumMost  = 1.45 // the furthest round a line is drawn, in radians
)

// npDrumRadius is the drum's radius for lines size high, the tilt the
// listener set (0 to 2) and room, how far the pane runs over the line
// sung: at the usual tilt each line goes about a tenth of a right angle
// further round than the one before it, at the most about a fifth; at
// none, the drum is flat. A window taller than the drum at the usual tilt
// reaches makes it larger, as much at every tilt, for its lines to fill
// the pane rather than leave it bare over and under them.
func npDrumRadius(size, tilt, room float32) float32 {
	pitch := size*1.25 + 26 // a line and the room about it
	usual := pitch / 0.16
	// Lines are gone a little short of the drum's top (npDrumAt's light).
	grow := max(1, room/(usual*0.95))
	return grow * pitch / max(0.01, 0.16*tilt)
}

// npDrumPose is where a line goes on the drum: shift is how far to move
// it from where it was laid out, scale how much smaller it is for being
// further back, squash how much shorter for turning away, and light how
// much of it shows.
type npDrumPose struct {
	shift, scale, squash, light float32
}

// npDrumAt is the pose of a line laid out s below the drum's front (above
// it, negative), on a drum r in radius.
func npDrumAt(s, r float32) npDrumPose {
	th := max(-npDrumMost, min(npDrumMost, s/r))
	sin, cos := math.Sincos(float64(th))
	y := r * float32(sin)
	back := r * (1 - float32(cos))
	return npDrumPose{
		shift:  y - s,
		scale:  npDrumDepth / (npDrumDepth + back),
		squash: float32(cos),
		light:  clamp01(1 - abs32(th)/npDrumMost*1.15),
	}
}
