package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

var white = style.RGB(255, 255, 255)

// npSettle is how long Now Playing takes to come or go, its spring at rest.
const npSettle = 640 * time.Millisecond

// npTextStart is when the playback controls and lyrics begin to appear.
const npTextStart = 0.45

// npPageBackground fades out what the transparent view still shows through
// before the page is unmounted, and fades it back after it is built again.
func npPageBackground(progress float32) float32 {
	return 1 - easeRange(progress, 0.52, 1)
}

// How Now Playing opens and closes. They end at rest rather than settling as
// a spring does, for what flies to land with nothing left of its speed, and
// closing starts gently, or it would cross the handover in a couple of frames.
var (
	npOpening = ui.Animation{Duration: 580 * time.Millisecond, Ease: ui.CubicBezier(0.32, 0.72, 0, 1)}
	npClosing = ui.Animation{Duration: 500 * time.Millisecond, Ease: ui.CubicBezier(0.42, 0, 0.12, 1)}
)

// npState tracks Now Playing opening and closing, and reports whether it is
// open and whether it has come to rest, open or closed. Call it once a
// build, before the window's content.
func (a *app) npState() (open, settled bool) {
	c := ui.Current()
	open = a.nowPlaying && a.pl.Current() != nil
	now := c.Now()
	if open != a.npOpen {
		a.npOpen, a.npChangedAt = open, now
		// The window buttons light over its dark backdrop, and as the
		// theme over the pages (Windows).
		if a.win != nil {
			buttons := mygo.ThemeSystem
			if open {
				buttons = mygo.ThemeDark
			}
			a.win.SetWindowButtonsTheme(buttons)
		}
	}
	remaining := npSettle - now.Sub(a.npChangedAt)
	if remaining > 0 {
		// Each build must ask again. Another redraw during the transition
		// can replace the previous timer before the backdrop is released.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(remaining)
	}
	return open, remaining <= 0
}

// npProgress is shared by the playback view and the page beneath it, so
// their handover stays in sync even if the animation reverses midway.
func (a *app) npProgress(root ui.Element, open bool) float32 {
	to, move := float32(0), npClosing
	if open {
		to, move = 1, npOpening
	}
	if a.motion == motionOff || a.pl.Current() == nil {
		return to
	}
	return clamp01(root.AnimateTo("now-playing", to, move))
}

// nowPlayingLayer holds Now Playing over the whole window, growing out of
// the player bar as it opens and folding back into it as it closes: the
// bar's shape opens up to the window, showing the view through it, the view
// staying put where it is at full size, so that nothing in it stretches.
func (a *app) nowPlayingLayer(open, settled bool) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	// The player measures the analysis only while its pane shows.
	player.SetAnalyzing(open && a.npPane == paneAnalysis)
	if !open || a.npPane != paneAnalysis {
		// Shown again, its sleeve is there already, not coming in.
		a.an.sleeveTrack = 0
	}
	k := a.npK
	dim := 0.4 * k
	if a.settings.GlobalGlass {
		dim *= npPageBackground(k)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dim > 0.001 {
		// TODO(mygo 1.0): .Opacity(dim) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("now-playing-dim").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(style.RGB(0, 0, 0)), style.Opacity(dim)).PassThrough(true)

	}
	layer := ui.Box().Key("now-playing-layer").Style(style.Position(style.Absolute))
	if !open && settled || a.pl.Current() == nil {
		// Closed: nothing to paint or click.
		if a.backdropCache.canvas != nil || a.backdropCache.before != nil {
			a.releaseSoon()
		}
		a.backdropCache = backdropCache{}
		// TODO(mygo 1.0): .Invisible is an attribute now: put s.Invisible(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Bottom is an attribute now: put s.Bottom(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Right is an attribute now: put s.Right(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		layer.Style(style.Top(0)).Style(style.Left(0)).Style(style.Right(0)).Style(style.Bottom(0)).Hidden(true)
		a.queueAt, a.wallState.track, a.wallState.find = -1, 0, wallFind{}
		a.npK = 0
		return
	}
	if !open {
		// On its way out, the window under it takes the clicks.
		layer.PassThrough(true)
	}
	from := a.barBox
	if from.W <= 0 {
		from = ui.Rect{Y: h - playerBarHeight, W: w, H: playerBarHeight}
	}
	r := lerpRect(from, ui.Rect{W: w, H: h}, k)
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
	layer.Style(style.Left(r.X)).Style(style.Top(r.Y)).Style(style.Width(r.W)).Style(style.Height(r.H))
	if k < 1 {
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		layer.Clip()
	}
	layer.Children(func() {
		// TODO(mygo 1.0): .Left(-r.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(-r.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Size(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(…), s.Height(…), or the style s.Dynamic(func() s.Attr {…})
		full := ui.Box().Key("now-playing-full").Style(style.Position(style.Absolute), style.Left(-r.X), style.Top(-r.Y), style.Width(w), style.Height(h))
		if k < 1 {
			full.Effect(nowPlayingReveal{rect: r, radius: from.H / 2 * (1 - k)})
		}
		full.Children(func() {
			a.nowPlayingView()
			// Over the view, not in it: they don't fade with it, for what they
			// take over from in the bar has left.
			a.flights(a.pl.Current(), k)
		})
	})
}

// Round the composite in one draw. Clipping the subtree itself makes each
// transformed child share a changing clip mask the size of the reveal.
// The composite has the window's fixed size throughout the transition.
type nowPlayingReveal struct {
	rect   ui.Rect
	radius float32
}

func (nowPlayingReveal) EffectMargin() ui.Point { return ui.Point{} }

func (r nowPlayingReveal) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	src := ui.Rect{X: inset.X, Y: inset.Y, W: box.W * scale, H: box.H * scale}
	p.Clip(r.rect, r.radius, func() { p.ImageRegion(content, src, box, ui.ImageOptions{}) })
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView() {
	c := ui.Current()
	pl := a.pl
	tr := pl.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	art := a.art.get(netease.Sized(tr.Album.PicURL, 600), true)
	shown := a.npArt
	tint := style.RGB(120, 120, 130)
	if shown != nil && !shown.failed {
		tint = shown.tint
	}
	accent := tint.Mix(white, 0.45)
	a.glowColor = tint.Mix(white, 0.75)
	a.npScrub.lamp = a.settings.NpLight

	root := ui.Box().Key("now-playing").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(style.Hex("#0b0b0d")), style.TextColor(white))
	artOpacity := float32(1)
	// TODO(mygo 1.0): c.Vibrancy().Get() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if a.settings.GlobalGlass && c.Vibrancy().Get() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		root.Style(style.Background(style.Transparent))
		artOpacity = 0.53
	}
	// The pointer is over the view whenever it is in the window.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	pointerIn := root.Hovered()
	a.npPointer = pointerIn
	calm := a.npCalmness(root, pointerIn)
	// The tabs and the buttons over the view show with the pointer in it,
	// unless it has been still a while.
	// A menu open from it (律动效果, the song's menu) takes the pointer out
	// of the view, over it: the controls stay while it is open, the one
	// it came from among them.
	controls := (pointerIn || a.menu.open) && !a.more.npCalm.calm
	k := a.npK
	if k < 1 {
		// The view comes in through the bar's glass, and what is on it later,
		// once there is room for it.
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		root.Style(ui.LiveOpacity(easeRange(k, 0, 0.3)))
	}
	if !commentable(tr) {
		a.npComments = false
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	a.npDrawer = ui.NewAnimated(b2f(a.npCommentsOut()), npDrawerMove)
	root.Children(func() {
		a.backdrop(shown, tint, artOpacity)

		// Over the backdrop, which is positioned too: positioned elements
		// paint over those in the flow.
		body := ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() { a.nowPlayingBody(tr, art, accent, w, h, controls, calm) })
		if k < 1 {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			body.Style(ui.LiveOpacity(easeRange(k, npTextStart, 0.95)))
		}
		a.commentDrawer(tr, w)
		a.npCalmCover()
	})
}

func (a *app) nowPlayingBody(tr *netease.Track, art *artwork, accent style.Color, w, h float32, pointerIn bool, calm float32) {
	c := ui.Current()
	a.commentsFor(tr)
	a.npSpot = flightSpot{radius: 14, track: white.Alpha(0.18), fill: white.Alpha(0.9), smoke: accent.Mix(white, 0.35)}
	// An episode has what it is about and its captions in place of lyrics;
	// a song, lyrics in place of those.
	switch program := tr.ProgramID != 0; {
	case program && (a.npPane == paneWall || a.npPane == paneWiki || a.npPane == paneAnalysis):
		a.npPane = paneQueue
	case program && (a.npPane == paneLyrics || a.npPane == paneStage):
		a.npPane = paneProgram
		if a.captionsOn() {
			a.npPane = paneCaptions
		}
	case program && a.npPane == paneCaptions && !a.captionsShown():
		a.npPane = paneProgram
	case !program && (a.npPane == paneProgram || a.npPane == paneCaptions):
		a.npPane = a.lyricsPaneChosen()
	case a.npPane == paneWiki && !wikiShown(tr):
		a.npPane = a.lyricsPaneChosen()
	case a.npPane == paneComments:
		// The comments are a drawer now, not a pane.
		a.npPane, a.npComments = paneLyrics, true
	}
	if a.npPane != paneQueue {
		a.queueAt = -1
	}
	if a.npPane != paneWall {
		a.wallState.track, a.wallState.find = 0, wallFind{}
	}
	{
		// The top strip drags the window; the chevron closes the view,
		// showing only while the pointer is in the window, as the pane tabs do.
		// In full screen there is no window to drag.
		strip := ui.Row().Style(style.Height(topBar()), style.Justify(style.Center), style.Align(style.Center))
		if !a.npFull {
			strip.DragWindow()
		}
		strip.Children(func() {
			reveal(ui.Box().Key("close-reveal"), pointerIn).Children(func() {
				// TODO(mygo 1.0): this handler changes a.nowPlaying, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				iconButton(iconDown, 22, white.Alpha(0.7), "关闭").OnClick(func() {
					a.nowPlaying = false
				})
			})
		})
		a.fullScreenButton(pointerIn)
		if a.npPane == paneStage {
			// The stage takes the whole view: the lyrics are the show, the
			// controls a slim bar at the foot.
			// Calm, all but the lyrics and the progress fade away, as on
			// the lyrics.
			tabs := npTabsRow(w)
			npFade(reveal(tabs, pointerIn), npCalmFade(calm)).Children(func() {
				a.paneTabs(tabs)
				a.stageStyleButton()
			})
			a.stage(tr, accent)
			a.stageBar(tr, art, accent, calm)
			return
		}
		if a.npPane == paneAnalysis {
			// The analysis takes the whole view too.
			tabs := npTabsRow(w)
			npFade(reveal(tabs, pointerIn), npCalmFade(calm)).Children(func() { a.paneTabs(tabs) })
			a.analysisPane(tr, art, accent, w, h, pointerIn, calm)
			return
		}
		if a.npPane == paneWall {
			// The wall takes the whole view too, under the song playing.
			a.wallPane(tr, art, accent, w, h, pointerIn)
			return
		}
		if a.npPortraitView(w, h) {
			// Tall, the cover and the controls go over the lyrics (#74).
			tabs := npTabsRow(w)
			npFade(reveal(tabs, pointerIn), npCalmFade(calm)).Children(func() { a.paneTabs(tabs) })
			a.npPortrait(tr, art, accent, w, h, calm)
			return
		}

		// The cover's column is laid out for two moments, awake and calm,
		// and goes between the two as Now Playing calms, everything in it
		// moving on one curve: its width holds what both need, for the
		// lyrics beside it not to wrap anew as it goes. Awake, the cover is
		// as large as the room the tabs over it and what goes under it
		// leave; calm, what folds up and the tabs are gone, and it grows
		// into their room. Too short for a cover over the title (under
		// npCardCover), it goes beside it, small, as the mini window's card
		// has it, and from there grows over it as the view calms.
		cs := &a.more.npCalm
		infoH, under := cs.infoH, cs.under
		if infoH <= 0 {
			infoH = 52
		}
		if under <= 0 {
			under = npRestGuess - 80
		}
		bar := topBar()
		big := func(room, under float32) float32 {
			return min(npSideMax(w), room-npTitleGap-infoH-under)
		}
		coverA := big(h-bar-npRowFoot-2*(npTabsHeight+npTabsGap), under)
		coverC := coverA
		if a.settings.NpCalm {
			coverC = max(coverA, big(h-bar-npCalmFoot, under-cs.foldedTotal()))
		}
		// With some slack, for a window resized about the threshold not to
		// go between the two at every step.
		card := func(cover float32, was bool) bool {
			if was {
				return cover < npCardCover+npCardSlack
			}
			return cover < npCardCover
		}
		cardA, cardC := card(coverA, cs.cardA), card(coverC, cs.cardC)
		cs.cardA, cs.cardC = cardA, cardC
		cardS := max(72, min(112, (h-bar)*0.2))
		side := float32(npSideLeast)
		if !cardA {
			side = max(side, coverA)
		}
		if !cardC {
			side = max(side, coverC)
		}
		lay := npCalmLay(calm)
		// What is in the column is as wide as the cover as it is now, for the
		// progress and the controls to line up with it; the room the column
		// keeps past it, for the calm cover, stays empty.
		inner := float32(npSideLeast)
		switch {
		case cardA && !cardC:
			inner = max(inner, lerp(cardS, coverC, lay))
		case !cardA:
			inner = max(inner, lerp(coverA, coverC, lay))
		}
		// Narrow, the heart, comments and menu go under the artist: beside
		// the title they left it a few letters.
		// By the column awake, which calming does not change.
		stacked := cardA || max(npSideLeast, coverA) < npStackWidth
		// Calming, the controls first fade (npCalmFade), then the column
		// closes up and the cover grows, on one curve (npCalmLay).
		// Calm, the room under the column for the lyrics' tools is gone.
		foot := lerp(npRowFoot, npCalmFoot, lay)
		padX := npSideX(w)
		// The comments, out, take their room from the pane's right, where
		// the window has it to spare.
		padR := padX + a.npDrawer*npDrawerRoom(w)
		a.more.npPaneW = w - padX - padR - side - npGapX(w)
		tabs := npTabsRow(w)
		npFade(reveal(tabs, pointerIn), npCalmFade(calm)).Children(func() { a.paneTabs(tabs) })
		// TODO(mygo 1.0): .Padding(padR) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(npGapX(w)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := ui.Row().Key("np-row").Style(style.Grow(1), style.Padding(0, padR, foot, padX), style.Gap(npGapX(w)), style.Align(style.Stretch))
		row.Children(func() {
			var coverTop float32
			var volume ui.Element
			col := ui.Column().Key("np-side").Style(style.Width(inner), style.Justify(style.Center), style.Gap(0))
			col.Children(func() {
				coverTop = ui.Box().Key("cover-top").Style(style.Height(0)).LayoutBounds().Y
				// A card going over to a cover over the title: how far.
				k := float32(0)
				if cardA && !cardC {
					k = lay
				}
				titleSize := float32(22)
				if cardA {
					titleSize = lerp(19, 22, k)
				}
				var infoEl ui.Element
				info := func() { a.npInfo(tr, titleSize) }
				actions := func(size float32) { a.npActions(tr, size) }
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case cardA:
					// The card, and on the way to a cover over the title: the
					// cover and what plays placed by hand, each between where
					// the card has it and where the cover over the title would.
					cover := lerp(cardS, coverC, k)
					if cardC {
						cover = cardS
					}
					cardH := max(cardS, infoH)
					// Room for what plays under the cover is made by the time it
					// fades in there, halfway.
					blockH := max(cardH, cover+(npTitleGap+infoH)*clamp01(k*2))
					// TODO(mygo 1.0): .Height(blockH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key("np-card").Style(style.Width(inner), style.Height(blockH)).Children(func() {
						// TODO(mygo 1.0): .Top(lerp((cardH-cardS)/2, 0, k)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Key("np-card-cover").Style(style.Position(style.Absolute), style.Left(0), style.Top(lerp((cardH-cardS)/2, 0, k))).Children(func() {
							a.npCover(tr, art, cover)
						})
						// What plays cannot slide across the cover growing under
						// it: it fades out beside the cover, and in under it.
						infoEl = ui.Column().Key("np-info").Style(style.Position(style.Absolute), style.Gap(4))
						if k < 0.5 {
							infoEl.Style(style.Left(cover + 16)).Style(style.Top((max(cover, infoH) - infoH) / 2)).Style(style.Width(max(40, inner-cover-16))).Style(ui.LiveOpacity(1 - k*2))
						} else {
							infoEl.Style(style.Left(0)).Style(style.Top(cover + npTitleGap)).Style(style.Width(inner)).Style(ui.LiveOpacity(k*2 - 1))
						}
						infoEl.Children(info)
					})
				default:
					a.npCover(tr, art, lerp(coverA, coverC, lay))
					if stacked {
						infoEl = ui.Column().Key("np-info").Style(style.Margin(npTitleGap, 0, 0, 0), style.Gap(4)).Children(info)
					}
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if stacked {
					gap := float32(6)
					if cardA {
						gap = lerp(14, 6, k)
					}
					// The heart and the comments at the left, the menu at the
					// right, as under a song in a list. Calm, they fold up.
					a.npFold("np-actions", calm, func() {
						ui.Row().Key("np-actions").Style(style.Padding(gap, 0, 10, 0), style.Margin(0, -6, 0, -6), style.Gap(14), style.Align(style.Center)).Children(func() {
							actions(20)
							ui.Spacer()
							// TODO(mygo 1.0): songMenu no longer takes a context: give the key to the element it makes with .Key
							a.songMenu(tr, 20, white.Alpha(0.7))
						})
					})
					// Folded, what plays keeps some room under it.
					ui.Box().Style(style.Height(10 * lay))
				} else {
					ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(npTitleGap+8, 0, 18, 0)).Children(func() {
						infoEl = ui.Column().Key("np-info").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(info)
						npFade(ui.Row().Key("np-actions").Style(style.Gap(8), style.Align(style.Center)), npCalmFade(calm)).Children(func() {
							actions(22)
							// TODO(mygo 1.0): songMenu no longer takes a context: give the key to the element it makes with .Key
							a.songMenu(tr, 22, white.Alpha(0.7)).Style(style.Margin(0, -8, 0, 0))
						})
					})
				}
				volume = a.npControls(tr, accent, calm)
				// How tall what is under the cover came out, for the cover's
				// size in the next frame.
				// How tall what plays and what goes under it came out awake,
				// for the cover's sizes in the next frame.
				end := ui.Box().Key("np-end").Style(style.Height(0)).LayoutBounds().Y
				if ib, cv := infoEl.LayoutBounds(), a.npSpot.cover; calm == 0 && ib.H > 0 && cv.H > 0 && end > 0 {
					got := end - max(ib.Y+ib.H, cv.Y+cv.H)
					if math.Abs(float64(ib.H-cs.infoH)) > 0.5 || math.Abs(float64(got-cs.under)) > 0.5 {
						cs.infoH, cs.under = ib.H, got
						// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
						c.AnimationFrame()
					}
				}
			})
			// The rest of the column's room, for the lyrics to stay put.
			// TODO(mygo 1.0): .Margin(-npGapX(w)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key("np-side-room").Style(style.Width(side-inner), style.Margin(0, -npGapX(w), 0, 0))
			tools := lyricToolsNone

			pane := ui.Column().Key("pane").Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
			pane.Children(func() {
				// The pane starts level with the cover beside it, but below the
				// tabs, which start level with the pane's top: they come and go
				// with the pointer, so they sit out of the flow, never over it.
				b := pane.LayoutBounds()
				// It stays put as the view calms: the lyrics would slide.
				if b.H > 0 && coverTop > 0 && calm == 0 {
					if top := max(coverTop-b.Y, npTabsHeight+8); top != a.npPaneTop {
						a.npPaneTop = top
						c.AnimationFrame()
					}
				} else {
					c.AnimationFrame() // not laid out yet: the next frame places it
				}
				// Eased: going over to the card or back moves the cover's top,
				// which the lyrics would follow in one jump.
				// TODO(mygo 1.0): .Height(pane.AnimateTo("pane-top", a.npPaneTop, ui.Animation{Duration: 300 * time.Millisecond, Ease: motionEase})) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
				ui.Box().Style(style.Height(pane.AnimateTo("pane-top", a.npPaneTop, ui.Animation{Duration: 300 * time.Millisecond, Ease: motionEase})))
				tools = a.npPaneBody(tr, h)
			})
			// The lyrics' tools go under the volume, in the room the column
			// leaves at its foot: out of its flow, which moves nothing in it.
			if tools != lyricToolsNone && calm < 0.5 {
				r, s, v := row.LayoutBounds(), col.LayoutBounds(), volume.LayoutBounds()
				if v.H == 0 {
					c.AnimationFrame() // not laid out yet: the next frame places them
					return
				}
				a.lyricTools(tr.ID, ui.Rect{X: s.X - r.X, Y: v.Y + v.H - r.Y + 12, W: s.W}, tools)
			}
		})
	}
}

// Now Playing grows with its window rather than keeping to a column in the
// middle of it: in a wide window the room beside the cover's column, the
// gap after it, the cover and the lyrics' type all grow, so that the
// lyrics, still set from the left, take the width rather than leaving its
// right empty. Past npMaxWidth the two keep together in the middle.

// npMaxWidth is how wide the cover's column and the pane beside it go, at
// most.
const npMaxWidth = 1680

// npSideX is how far in from the sides of a view w wide the cover's column
// and the pane are: a share of the width, at least 72.
func npSideX(w float32) float32 {
	return max(72, w*0.075, (w-npMaxWidth)/2)
}

// npGapX is the room between the cover's column and the pane.
func npGapX(w float32) float32 {
	return max(64, min(136, w*0.055))
}

// npSideMax is how large the cover goes in a view w wide, room allowing.
func npSideMax(w float32) float32 {
	return min(w*0.34, 540)
}

// npLyricGrow is how much larger than at its usual size the lyrics are set
// in a pane paneW wide: none up to 640, at most a quarter more.
func npLyricGrow(paneW float32) float32 {
	return max(1, min(1.25, 1+(paneW-640)/1600))
}

// npLyricEdge is how far from the lyrics pane's top and foot their lines
// fade out.
const npLyricEdge = 72

// npTabsHeight is how tall the row of Now Playing's tabs is, for what is
// under it to start below it.
const npTabsHeight = 28

const (
	npTabsGap = 16 // between the tabs and the cover under them, at least
	npRowFoot = 44 // under the cover's column, for the lyrics' tools
	// npCalmFoot is kept under the column calm: with none, a wide window
	// at its least height grew the cover until the progress touched its
	// foot, half out of sight (the user, 1.3.3-test.1).
	npCalmFoot   = 28
	npRestGuess  = 270 // what goes under the cover, before it is laid out
	npCoverLeast = 96  // the cover's least size, in the shortest window
	npSideLeast  = 280 // how narrow the cover's column goes
	// npStackWidth is the column's width under which the heart, comments
	// and menu go under the title rather than beside it.
	npStackWidth = 380
	// npCardCover is how large the cover must come out over the title;
	// smaller, it goes beside it (the card).
	npCardCover = 150
	npCardSlack = 16 // how much larger it must be to leave the card
	npTitleGap  = 28 // between the cover and the title under it
)

// npPaneBody fills Now Playing's pane with the one chosen, and says which of
// the lyrics' tools it has use for.
func (a *app) npPaneBody(tr *netease.Track, h float32) lyricToolSet {
	switch a.npPane {
	case paneLyrics:
		return a.lyricsPane(tr, h)
	case paneComments:
		a.commentsPane(a.commentsFor(tr))
	case paneWiki:
		a.wikiPane(tr)
	case paneProgram:
		a.programPane(tr)
	case paneCaptions:
		a.captionsPane(tr, h)
	default:
		a.queuePane()
	}
	return lyricToolsNone
}

// npInfo is what plays, under or beside the cover: the title, and the
// singers under it.
func (a *app) npInfo(tr *netease.Track, titleSize float32) {
	if r := a.pl.Radio(); r != "" {
		a.radioChip(r)
	}
	_, title := a.marqueeLine("np-title", tr.Name, titleSize, 700, -0.3)
	a.npSpot.title = title.LayoutBounds()
	// Match fly-title's grayscale glyph coverage so landing on Windows
	// does not snap from grayscale AA to ClearType RGB subpixel fringes
	// after the opening motion finishes.
	title.Style(style.Translate(-1e-4, 0))
	if a.npTitleFlying() {
		title.Style(ui.LiveOpacity(float32(0)))
	}
	if !tr.Explicit() {
		a.artistLinks(tr, white.Alpha(0.6), white, true).Style(style.FontSize(15), style.SingleLine(true))
		return
	}
	// Its E before the singers (#87), not by the title, which flies.
	ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
		explicitBadge(white.Alpha(0.6), style.RGB(28, 28, 32), 14)
		a.artistLinks(tr, white.Alpha(0.6), white, true).Style(style.FontSize(15), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
	})
}

// npActions are the heart, the comments and, in a room, the two listening,
// by what plays.
func (a *app) npActions(tr *netease.Track, size float32) {
	// TODO(mygo 1.0): likeCountButton no longer takes a context: give the key to the element it makes with .Key
	a.likeCountButton(tr, size, white.Alpha(0.7))
	// TODO(mygo 1.0): commentCountButton no longer takes a context: give the key to the element it makes with .Key
	a.commentCountButton(tr, size, white.Alpha(0.7))
	if a.inTogether() {
		// In a room, the two: what opens it (the song menu's row
		// does too).
		// TODO(mygo 1.0): togetherAvatars no longer takes a context: give the key to the element it makes with .Key
		a.togetherAvatars(size, white, style.RGB(40, 36, 46))
	}
	a.dislikeButton(tr, size, white.Alpha(0.7))
}

// npControls are the progress, the times by it, play and the volume, under
// what plays; calm, all but the progress fold up. It returns the volume's
// row, which the lyrics' tools go under.
func (a *app) npControls(tr *netease.Track, accent style.Color, calm float32) ui.Element {
	pl := a.pl
	var volume ui.Element
	// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
	scrub := a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
	a.npSpot.scrub = scrub.LayoutBounds()
	a.flown(scrub)
	// As tall with the quality's badge as without it: the badge goes
	// while the next song loads, and the column would move with it.
	a.npFold("np-times", calm, func() {
		ui.Row().Style(style.Height(16), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(clock(pl.Position())).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
			ui.Spacer()
			if tr.ProgramID != 0 {
				// An episode's speed, where a song shows its quality.
				a.speedButton()
			} else {
				a.qualityBadge()
			}
			ui.Spacer()
			status := "-" + clock(pl.Duration()-pl.Position())
			if pl.Loading() {
				status = "正在缓冲…"
			}
			// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(status).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
		})
	})
	// Calm, the controls fold up, play too: what plays is all
	// there is to see.
	a.npFold("np-transport", calm, func() {
		ui.Box().Style(style.Padding(14, 0, 18, 0)).Children(func() {
			a.playFlies = a.flown
			a.transport(white, white.Alpha(0.45), accent, 28)
			a.playFlies = nil
			a.npSpot.play = a.playSpot
		})
	})
	a.npFold("np-volume", calm, func() {
		volume = ui.Row().Key("np-volume-row").Style(style.Justify(style.Center)).Children(func() {
			a.npVolume(28, white.Alpha(0.7), white.Alpha(0.18), white.Alpha(0.5))
		})
	})
	return volume
}

// npTabsRow is the row of Now Playing's tabs, in the same place for every
// pane, so that they stay put going from one to another: at the top, level
// with the cover's left. They start from the left, so that only the last,
// the comments, moves as its count changes.
func npTabsRow(w float32) ui.Element {
	// TODO(mygo 1.0): .Left(npSideX(w)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Row().Key("tabs").Style(style.Position(style.Absolute), style.Top(topBar()), style.Left(npSideX(w)), style.Height(npTabsHeight), style.Gap(6), style.Align(style.Center))
}

// reveal fades e in while the pointer is in the window, and out when it
// leaves.
func reveal(e ui.Element, shown bool) ui.Element {
	// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
	pose := style.Transform{}
	if shown {
		pose = style.Transform{}
	}
	return e.AnimatePose(pose, ui.Animation{Duration: 200 * time.Millisecond})
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows an
// episode's in place of either.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneComments
	paneProgram
	paneCaptions
	paneWall
	paneWiki
	paneAnalysis
)

// npTab is a tab of Now Playing: its pane, and what it says.
type npTab struct {
	pane  int
	label string
}

// npTabs returns the tabs of Now Playing, in order, for what plays: ⌘1
// chooses the first, ⌘2 the second, and on.
func (a *app) npTabs() []npTab {
	if tr := a.pl.Current(); tr != nil && tr.ProgramID != 0 {
		tabs := []npTab{{paneProgram, "简介"}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, "字幕"})
		}
		return append(tabs, npTab{paneQueue, "待播清单"})
	}
	// The comments have no tab: they come out from the right, in their
	// drawer, from the comments button (ui_comment_drawer.go).
	tabs := []npTab{{paneLyrics, "歌词"}, {paneStage, "律动"}, {paneAnalysis, "分析"}, {paneQueue, "待播清单"}, {paneWall, "选歌"}}
	if wikiShown(a.pl.Current()) {
		tabs = append(tabs, npTab{paneWiki, "百科"})
	}
	return tabs
}

// paneTabs fills row with the tabs of Now Playing, a pill sliding under them
// to the one chosen, which it finds laid out in the frame before.
func (a *app) paneTabs(row ui.Element) {
	c := ui.Current()
	move := ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.12}}
	x, w, h := row.AnimateTo("pill-x", a.npPill.X, move), row.AnimateTo("pill-w", a.npPill.W, move), a.npPill.H
	// Drawn on the row, under the tabs: over them, it would bend their words.
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if w <= 0 {
			return
		}
		pill := ui.Rect{X: r.X + x, Y: r.Y + (r.H-h)/2, W: w, H: h}
		p.Fill(pill, white.Alpha(0.14), h/2)
	})
	for _, t := range a.npTabs() {
		label := t.label
		if t.pane == paneComments {
			label = a.commentsTab()
		}
		tab := a.paneTab(t.pane, label)
		if t.pane == a.npPane {
			b, r := tab.LayoutBounds(), row.LayoutBounds()
			if at := (ui.Rect{X: b.X - r.X, W: b.W, H: b.H}); at != a.npPill && b.W > 0 {
				a.npPill = at
				// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
				c.AnimationFrame()
			}
		}
	}
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song.
func (a *app) choosePane(i int) {
	a.npPane = i
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
}

// radioChip says which radio plays, over the title: a click on it, or on
// its cross, leaves the radio, playing on the song.
func (a *app) radioChip(name string) {
	icon, exit := iconRadio, "退出私人 FM"
	switch {
	case name == heartRadio:
		icon, exit = iconHeartFill, "退出心动模式"
	case isRoam(name):
		exit = "退出风格漫游"
	}
	chip := ui.ButtonBase().Key("radio-chip").Style(style.Gap(5), style.Padding(3, 6, 3, 8), style.Margin(0, 0, 4, -8), style.Radius(999), style.Align(style.Center), style.AlignSelf(style.Start)).FocusRing(false).Label(exit).Tooltip(exit)
	bg, fg, cross := style.Transparent, white.Alpha(0.6), float32(0.5)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })


	chip.Style(style.Hover(style.Background(white.Alpha(0.12)), style.TextColor(white.Alpha(0.85)), style.Opacity(1)))
	chip.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
	// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	chip.Style(style.Background(style.Transparent)).Style(style.TextColor(fg))
	chip.Children(func() {
		ui.Icon(icon).Style(style.Width(12), style.Height(12))
		ui.Text(radioLabel(name)).Style(style.FontSize(11.5), style.FontWeight(700), style.LetterSpacing(0.3))
		ui.Icon(iconX).Style(style.Width(11), style.Height(11), style.Opacity(cross))
	})
	chip.OnClick(func() {
		a.exitRadio()
	})
}

// qualityTier is the quality a stream plays at, as the badge under the
// progress names it, and the badge's color: "" for one under lossless, or a
// lossless one not yet decoded far enough to tell. NetEase serves a better
// file than its level says: asked for Hi-Res, it answered "lossless" for
// every song of a listener's cache, a third of them 24-bit or 96 kHz, where
// its own lossless goes to 48 kHz/16-bit at most; and a FLAC of the
// listener's own is "lossless" by its name. So the file decides too: past
// 48 kHz or 16 bits, Hi-Res. 超清母带 only NetEase can say (1.4.1-test.11).
func qualityTier(st *netease.Stream, rate, bits int) (string, style.Color) {
	if st == nil {
		return "", style.Color{}
	}
	switch {
	case st.Level == "jymaster":
		return "超清母带", style.Hex("#d8b4ff")
	case st.Level == "hires" || bits == 1:
		return "Hi-Res", style.Hex("#ffb86b")
	case !netease.Lossless(st.Level) || rate <= 0:
		return "", style.Color{}
	case bits >= 24 || rate > 48000:
		return "Hi-Res", style.Hex("#ffb86b")
	}
	return "无损", style.Hex("#f5d58a")
}

// qualityBadge marks a lossless stream, Hi-Res or 超清母带, as it plays. It
// is as tall as the row of times it sits in: taller, its top was cut off
// as the row folded open again after Now Playing calmed (1.4.1-test.10).
func (a *app) qualityBadge() {
	rate, bits := a.pl.SourceFormat()
	label, ink := qualityTier(a.pl.Stream(), rate, bits)
	if label == "" {
		return
	}
	// TODO(mygo 1.0): .Border(ink.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key("quality-badge").Style(style.Height(16), style.Padding(0, 6), style.Radius(4), style.Align(style.Center), style.Justify(style.Center), style.BorderWidth(1), style.BorderColor(ink.Alpha(0.55))).
		Label("音质：" + label).Children(func() {
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(9.5), style.FontWeight(800), style.LetterSpacing(0.6), style.TextColor(ink), style.SingleLine(true))
	})
}

// stageBar is the slim bar along the foot of the stage: what plays, where
// it is, and the controls.
func (a *app) stageBar(tr *netease.Track, art *artwork, accent style.Color, calm float32) {
	a.tickTimes()
	pl := a.pl
	ui.Column().Style(style.Padding(0, 48, 28, 48), style.Gap(10)).Children(func() {
		// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
		a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
		// Calm, what plays and the controls fade, the progress stays.
		npFade(ui.Row().Key("stage-controls"), npCalmFade(calm)).Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(12), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if bmp := bitmap(art); bmp != nil {
					cov := ui.Box().Key(tr.ID).Style(style.Width(44), style.Height(44)).Label("律动封面")
					a.coverContext(cov, tr)
					in := artIn(cov, bmp)
					cov.Children(func() { artImage(bmp, 8, in) })
				}
				ui.Column().Style(style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(tr.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))
					a.artistLinks(tr, white.Alpha(0.55), white).Style(style.FontSize(12), style.SingleLine(true))
				})
				// TODO(mygo 1.0): likeCountButton no longer takes a context: give the key to the element it makes with .Key
				a.likeCountButton(tr, 17, white.Alpha(0.6))
				// TODO(mygo 1.0): commentCountButton no longer takes a context: give the key to the element it makes with .Key
				a.commentCountButton(tr, 17, white.Alpha(0.6))
				a.dislikeButton(tr, 17, white.Alpha(0.6))
				// TODO(mygo 1.0): songMenu no longer takes a context: give the key to the element it makes with .Key
				a.songMenu(tr, 17, white.Alpha(0.6)).Style(style.Margin(0, 0, 0, -10))
			})
			a.transport(white, white.Alpha(0.45), white, 22)
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(clock(pl.Position())+" / "+clock(pl.Duration())).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func (a *app) paneTab(i int, label string) ui.Element {
	b := ui.ButtonBase().Key(i).Style(style.Padding(6, 14), style.Radius(999)).FocusRing(false).Label(label)
	bg, fg := style.Transparent, white.Alpha(0.55)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if a.npPane == i {
		fg = white
	} else if b.Hovered() {
		bg = white.Alpha(0.06)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(style.Background(b.AnimateColor("bg", bg, motionHover)))
	b.Children(func() {
		if i != paneComments {
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(fg))
			return
		}
		// The count rolls as it changes, from one song's to the next.
		n, text := a.commentCount(), ""
		if n > 0 {
			text = " " + count(n)
		}
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("评论").Style(style.FontSize(13), style.FontWeight(600), style.TextColor(fg))
		rollCount(&a.tabCount, n, text, fg)
	})
	b.OnClick(func() {
		a.choosePane(i)
	})
	return b
}

// lyricsPane shows the lyrics of tr, and reports which of their tools to
// show with them.
func (a *app) lyricsPane(tr *netease.Track, h float32) lyricToolSet {
	c := ui.Current()
	pl := a.pl
	lines, loaded := a.shownLyrics()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(lines) == 0 {
		col := ui.Column().Style(style.Grow(1))
		if loaded {
			// TODO(mygo 1.0): .Center is an attribute now: put s.Align(s.Center), s.Justify(s.Center) in the element's Style, given a signal or a function of the state
			col.Center()
		}
		dim, _ := a.quietShown(col, tr, lines, loaded)
		quietUnder(col, dim)
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(npShimmer())
				return
			}
			// TODO(mygo 1.0): .TextColor(white.Alpha(0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("纯音乐，请欣赏").Style(style.FontSize(24), style.FontWeight(700), style.TextColor(white.Alpha(0.4)))
		})
		a.quietCard(dim, h*0.18)
		// Nothing to size or time: the settings are at the top right.
		return lyricToolsNone
	}
	if lyrics.IsPlain(lines) {
		// Tall, the lyrics have the width of the view: centered in it.
		a.plainLyrics("plain-lyrics", lines, 24*a.lyricScale(), a.more.npPortrait)
		return lyricToolsPlain
	}
	shift := a.lyricShift(tr.ID)
	pos := pl.Position() + shift
	cur := lyrics.Index(lines, pos)
	// Redraw as the next line begins.
	if pl.Playing() && cur+1 < len(lines) {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	if a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
		a.lyricScroll, a.lyricGlide = ui.ScrollState{}, lyricGlide{}
	}
	beforeY := a.lyricScroll.Y
	lag := a.lyricGlide.step(&a.lyricScroll)

	scroll := ui.ScrollView().Key("lyrics").Style(style.Grow(1), style.Padding(0, 8, h*0.5, 0)).TrackScroll(&a.lyricScroll)
	a.lyricFace(scroll)
	// The lines dissolve at the pane's edges rather than being cut there:
	// a blurred line cut in half showed as a hard seam. The perspective
	// lyrics fade the pane as a whole, through an image of it; the flat
	// ones fade each line by where it is (linesStyle.edges), which costs
	// nothing: redrawing the image each frame made resizing the window
	// stutter.
	// Tall, the drum fades its lines as they turn away, and by the pane's
	// edges as the flat ones do: through the pane's image, the lines it
	// scales were drawn about points as far below them as the pane is
	// from the window's top, and those before the one sung crowded onto it.
	drum := a.settings.LyricPerspective && a.more.npPortrait
	if a.settings.LyricPerspective && !drum {
		scroll.Effect(scrollEdgeFade{depth: 72, top: easeRange(a.lyricScroll.Y, 0, 16), bottom: 1})
	}
	st := linesStyle{size: 30 * a.lyricScale() * npLyricGrow(a.more.npPaneW), weight: 800, lineHeight: 1.25, shift: shift,
		edges: !a.settings.LyricPerspective || drum, scrolled: a.lyricScroll.Y - beforeY,
		// Tall, the flat lyrics have the width of the view under the cover:
		// set from the left, they left its right half empty. The perspective
		// ones keep to their arc, which turns about their left ends.
		center: a.more.npPortrait && !a.settings.LyricPerspective}
	if a.settings.LyricPerspective {
		st.tilt = 2 * clamp01(float32(a.settings.LyricTilt))
		if a.motion != motionOff {
			st.bounce = clamp01(float32(a.settings.LyricBounce))
		}
	}
	if box := scroll.LayoutBounds(); st.tilt > 0 && box.H > 0 && drum {
		// Tall, the lyrics go round a drum: the line sung flat and centered
		// two fifths of the way down the pane, those before and after it
		// turning away over the top and under the foot (npDrum). The arc,
		// set beside the cover, turned the whole pane about its left edge
		// and put the line sung by the window's height, a little under the
		// head: across the width, the lines slid off down to the right.
		// By the room the pane shows, under the head and over its foot: the
		// scroll's own box runs past it.
		st.focusY = max(1, min(box.H, h-npPortraitFoot-box.Y)*npDrumFocus)
		st.arcY = box.Y + st.focusY + lag + a.lyricScroll.Y - beforeY
		st.drumR = npDrumRadius(st.size, st.tilt, st.focusY)
		st.center = true
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		scroll.Style(style.Padding(st.focusY, 8, max(h*0.5, box.H-st.focusY), 0))
	} else if box := scroll.LayoutBounds(); st.tilt > 0 && box.H > 0 {
		// The sung line passes through the rightmost point of the arc.
		st.focusY = max(1, min(box.H, h*0.53-box.Y))
		st.arcY = box.Y + st.focusY + lag + a.lyricScroll.Y - beforeY
		st.arcInset, st.arcRadius = min(125, box.W*0.17), box.H*0.82
		// TODO(mygo 1.0): 3D transforms are attributes in 1.0 (s.Perspective)
		// TODO(mygo 1.0): 3D transforms are attributes in 1.0 (s.RotateY), with s.Perspective
		// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		scroll.Style(style.Padding(st.focusY, 8+st.arcInset*st.tilt, max(h*0.5, box.H-st.focusY), 0)).
			TransformOrigin(0, st.focusY/box.H).RotateY(-19 * st.tilt).Perspective(max(700, box.W*2.7))
	}
	// The perspective lyrics blur as they always did; the regular view
	// as the listener chose. Never to save power.
	st.blurLevel = clamp01(float32(a.settings.LyricBlurLevel))
	st.blur = (st.focusY > 0 || a.settings.LyricBlur) && !a.settings.PowerSaver && st.blurLevel > 0
	dim, quiet := a.quietShown(scroll, tr, lines, loaded)
	if dim > 0.98 {
		// Under the hot comment, gone, not drawn faint.
		// TODO(mygo 1.0): .Invisible is an attribute now: put s.Invisible(…) in the element's Style, given a signal or a function of the state
		scroll.Hidden(true)
	}
	defer a.quietCard(dim, h*0.18)
	st.quiet = quiet
	a.timedLines(scroll, lines, pos, cur, lag, st, nil)
	return lyricToolsAll
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type; quiet nearly hides them, under a hot comment.
type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
	focusY     float32 // active line's anchor in the pane, or 0 in the regular view
	blur       bool    // the lines other than the one sung are blurred
	blurLevel  float32 // how much, 0 to 1, 0.5 as designed
	edges      bool    // lines fade as they near the pane's top and foot
	// scrolled is how far the offset moved since the lines were laid out
	// last, which their bounds are of: the frame the glide jumps to the
	// next line, they show that much higher than they were laid out.
	scrolled  float32
	arcY      float32 // arc center in the previous layout's coordinates
	arcInset  float32 // horizontal room reserved for the arc's rightmost point
	arcRadius float32
	tilt      float32 // 1 preserves the original arc, 0 uses the flat layout
	center    bool    // the lines are centered in the pane, not set from the left
	drumR     float32 // the radius of the drum the lines go round, tall, or 0
	bounce    float32 // the strength of the automatic scroll's overshoot
	quiet     bool
	shift     time.Duration // how early they run, as a line clicked seeks
}

// lineEdge is how much of a line shows by the lyrics pane's top and foot,
// view: b is where it was laid out last, scrolled how far the offset has
// moved since, and lag how far the glide holds it back. The frame the glide
// jumps to the next line, the offset moves a line on and lag holds the lines
// back as far: they show where they were. Faded by where they were laid out,
// held back by lag alone, they faded as a line lower, and the line gone out
// at the top showed for that frame, a flash at the lyrics' top (#202).
func lineEdge(b, view ui.Rect, scrolled, lag float32) float32 {
	mid := b.Y + b.H/2 - scrolled - lag - view.Y
	return min(easeRange(mid, 0, npLyricEdge), easeRange(view.H-mid, 0, npLyricEdge))
}

// timedLines fills scroll with lines that follow the track playing at
// pos: the line at cur lit, and brought to a third of the way down once
// it changes, but none with cur -1 before the first; a click on one seeks
// to it. The lines are held back by lag, how far the glide to the line
// lit has still to go (lyricGlide). foot, if set, follows the lines.
func (a *app) timedLines(scroll ui.Element, lines []lyrics.Line, pos time.Duration, cur int, lag float32, st linesStyle, foot func()) {
	c := ui.Current()
	pl := a.pl
	var active ui.Element
	view := scroll.LayoutBounds()
	scroll.Children(func() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ui.Column().Style(style.Gap(6)).Style(style.Translate(0, -lag)).Children(func() {
			for i, l := range lines {
				l = a.npLine(l)
				align := style.Start
				if st.center {
					align = style.Center
				}
				line := ui.ButtonBase().Key(i).Style(style.Direction(style.Vertical), style.Align(align), style.Padding(10, 12), style.Radius(14), style.Gap(6)).FocusRing(false).Label(l.Text)
				on := i == cur
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				hovered := line.Hovered()
				alpha := float32(0.28)
				if on {
					alpha = 1
				} else if hovered {
					alpha = 0.55
				}
				blur := float32(0)
				if st.blur && cur >= 0 && !on && !hovered && !line.FocusVisible() {
					distance := abs32(float32(i - cur))
					alpha *= 1 - 0.5*clamp01((distance-1)/4)
					k := 2 * st.blurLevel
					blur = min(4*k, 0.9*distance*k)
				}
				if st.quiet {
					// Nearly gone under a hot comment.
					alpha *= quietFaded
				}
				edge := float32(1)
				if b := line.LayoutBounds(); st.edges && view.H > 0 && b.H > 0 {
					if edge = lineEdge(b, view, st.scrolled, lag); edge < 1 && st.drumR == 0 {
						// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
						line.Style(ui.LiveOpacity(edge))
					}
				}
				if hovered {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					line.Style(style.Background(white.Alpha(0.06)))
				}
				// The line sung stands up out of the rest (#354): they are
				// drawn smaller, it at its size, 1.25 times theirs,
				// so that it wraps where it is laid out. On the drum the
				// drum sizes them, and they keep near it.
				scale := float32(npLineRest)
				if st.drumR > 0 {
					scale = 0.94
				}
				if on {
					scale = 1
				}
				if st.center {
					// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
					line.TransformOrigin(0.5, 0.5)
				} else {
					line.TransformOrigin(0, 0.5)
				}
				if bounds := line.LayoutBounds(); st.arcRadius > 0 && bounds.H > 0 {
					// The left end follows a circle; the line turns gently
					// outward with its radius as the lyrics roll past.
					r := st.arcRadius
					dy := bounds.Y + bounds.H/2 - st.arcY
					dy = max(-0.8*r, min(0.8*r, dy))
					dx := float32(math.Sqrt(float64(r*r - dy*dy)))
					angle := float32(math.Atan2(float64(dy), float64(dx))) * (0.45 * 180 / math.Pi)
					line.Style(style.Rotate(angle * st.tilt)).Style(style.Translate(max(0, st.arcInset-(r-dx))*st.tilt, 0))
				}
				if bounds := line.LayoutBounds(); st.drumR > 0 && bounds.H > 0 {
					d := npDrumAt(bounds.Y+bounds.H/2-st.arcY, st.drumR)
					// Its light follows the drum frame by frame, not on the
					// fade's curve, which would lag behind it turning.
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					line.Style(style.Translate(0, d.shift)).Style(style.ScaleX(d.scale), style.ScaleY(d.scale*d.squash)).Style(ui.LiveOpacity(d.light * edge))
				}
				line.AnimatePose(style.Transform{Scale: scale}, a.npLineMotion())
				glows := on && a.settings.NpLight && !st.quiet
				line.Children(func() {
					// The line fades as a pose, in frames that only paint, rather
					// than building the view at the display's rate as it does.
					text := ui.Column().Style(style.Align(align), style.Gap(6))
					// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 - alpha was left out)
					text.AnimatePose(style.Transform{}, ui.Animation{Duration: 380 * time.Millisecond})
					if st.blur {
						// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
						text.Blur(text.AnimateTo("depth", blur, ui.Animation{Duration: 300 * time.Millisecond}))
					}
					var sungAt ui.Element
					hasSung := false
					text.Children(func() {
						sung := ui.Box().Key("sung")
						sungAt, hasSung = sung, true
						sung.Children(func() {
							if len(l.Words) > 0 {
								// Every line of words is built the same, lit or not:
								// the line coming in turned from one text into
								// a run per word, laid out anew, and the
								// lyrics hitched as they moved on (a viewer, 1.3.1).
								// The line sung keeps it for its room, unseen,
								// and is painted over it lit as far as it is
								// sung, through and across its words (跟唱高亮).
								// TODO(mygo 1.0): .FontSize(st.size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .FontWeight(st.weight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .LineHeight(st.lineHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								words := ui.RichText(func() {}).Key("words").Style(style.FontSize(st.size), style.FontWeight(style.Weight(st.weight)), style.LineHeight(st.lineHeight), style.LetterSpacing(npLyricSpacing))
								if st.center {
									// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
									words.Style(style.TextAlign(style.Center))
								}
								words.Children(func() {
									for wi, wd := range l.Words {
										ui.Text(wd.Text).Key(wi).Style(style.TextColor(white))
									}
								})
								if on {
									// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
									words.Style(ui.LiveOpacity(float32(0)))
									sung.Draw(func(p *ui.Painter, r ui.Rect) { a.paintLineSung(p, r, l, st) })
								}
							} else {
								// TODO(mygo 1.0): .FontSize(st.size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .FontWeight(st.weight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .LineHeight(st.lineHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								t := ui.Text(l.Text).Style(style.FontSize(st.size), style.FontWeight(style.Weight(st.weight)), style.LineHeight(st.lineHeight), style.LetterSpacing(npLyricSpacing), style.TextColor(white))
								if st.center {
									// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
									t.Style(style.TextAlign(style.Center))
								}
							}
						})
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if l.Translation != "" && a.settings.LyricTrans {
							// TODO(mygo 1.0): .TextColor(white.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							t := ui.Text(l.Translation).Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.7)))
							if st.center {
								// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
								t.Style(style.TextAlign(style.Center))
							}
						} else if l.Roman != "" && a.settings.LyricRoman {
							// How it reads, where the translation goes (1.4.0).
							// TODO(mygo 1.0): .TextColor(white.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							t := ui.Text(l.Roman).Key("roman").Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.7)))
							if st.center {
								// TODO(mygo 1.0): .TextAlign is an attribute now: put s.TextAlign(…) in the element's Style, given a signal or a function of the state
								t.Style(style.TextAlign(style.Center))
							}
						}
					})
					// The glow over the line sung, where it was laid out, outside
					// the text: in it, the depth blur clearing as the line came on
					// cut the glow to the text's box, a hard-edged block for the
					// first 0.3 s of each line (test.41).
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if glows && hasSung {
						if sb, lb := sungAt.LayoutBounds(), line.LayoutBounds(); sb.W > 0 && sb.H > 0 {
							// TODO(mygo 1.0): .Left(sb.X - lb.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Top(sb.Y - lb.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Size(sb.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(…), s.Height(…), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Key("glow-at").Style(style.Position(style.Absolute), style.Left(sb.X-lb.X), style.Top(sb.Y-lb.Y), style.Width(sb.W), style.Height(sb.H)).PassThrough(true).Children(func() {
								a.lineGlow(l, st)
							})
						}
					}
				})
				line.OnClick(func() {
					pl.Seek(l.At - st.shift)
				})
				if on {
					active = line
				}
			}
		})
		if foot != nil {
			foot()
		}
	})
	box := scroll.LayoutBounds()
	// The regular view too: the comments drawer narrows and widens the
	// pane, the lines wrap again, and the offset kept would show lines not
	// sung yet until the next one came (#56).
	focus := lyricFocus{st.focusY, box.W, box.H, st.size, st.tilt, a.lyricFamily(), a.settings.LyricTrans, a.settings.LyricRoman}
	// Wait for layout to take the new padding or type size before measuring the target.
	if focus != a.lyricGlide.focus {
		a.lyricGlide.focus = focus
		// The new layout may move the offset to keep it in range: not the
		// listener scrolling.
		a.lyricGlide.reflowed = true
		a.lyricAt = -2
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
		return
	}
	// Bring the line sung to the center of the arc, or a third of the way down.
	// Not while the listener looks through the lines.
	if cur != a.lyricAt && !a.lyricGlide.holding(scroll) {
		if st.focusY == 0 {
			box = scroll.Bounds()
		}
		target := float32(0)
		if active.Valid() {
			// Where the glide is going, without where it still is.
			if lb := active.LayoutBounds(); lb.H > 0 && box.H > 0 {
				target = lb.Y - box.Y + a.lyricScroll.Y - box.H*0.3
				if st.focusY > 0 {
					target = lb.Y + lb.H/2 - box.Y + a.lyricScroll.Y - st.focusY
				}
			} else {
				return // not laid out yet: the next frame scrolls
			}
		}
		a.lyricAt = cur
		a.lyricGlide.to(&a.lyricScroll, min(max(0, target), a.lyricScroll.MaxY), st.bounce)
		if a.npK < 0.5 {
			// Opening: they are there, rather than scrolling as the view grows.
			a.lyricGlide.on = false
		}
	}
}

// lyricFocus records the layout inputs that can move the line relative to the arc.
type lyricFocus struct {
	y, width, height, size, tilt float32
	font                         string
	translation, roman           bool
}

// lyricGlide scrolls the lyrics to the line sung with a damped spring.
// ScrollTo moves the offset in every frame,
// and MyGo builds the view again in the frame after each that moved it,
// and its spring creeps over the last pixel for half a second: with a line
// following another every second or two, most of a song. So the offset
// goes to the line at once, in one frame, and the lines are held back by
// what the glide has still to go, its lag, which settles to nothing within
// half a pixel.
type lyricGlide struct {
	on                     bool
	a, b, decay, frequency float64
	start                  time.Time
	// The offset it goes to, set in the next frame (pending), with the lag
	// that holds the lines back from it: the layout of the frame that
	// chose it takes the offset too, the lines built without the lag.
	target  float32
	pending bool
	set     float32 // the offset it set
	// When the listener last scrolled the lines: they stay where they
	// were taken for a while (lyricHold), to pick a line from.
	took  time.Time
	focus lyricFocus
	// The layout changed last frame: an offset moved with it is no
	// scroll of the listener.
	reflowed bool
}

// lyricHold is how long the lines stay where the listener scrolled them
// before following the song again; lyricHoldOver, while the pointer
// stays over them.
const (
	lyricHold     = 4 * time.Second
	lyricHoldOver = 10 * time.Second
)

// holding reports whether the lines stay where the listener scrolled
// them, rather than following the song.
func (g *lyricGlide) holding(scroll ui.Element) bool {
	c := ui.Current()
	if g.took.IsZero() {
		return false
	}
	hold := lyricHold
	if scroll.Hovered() {
		hold = lyricHoldOver
	}
	if left := hold - c.Now().Sub(g.took); left > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(left + 20*time.Millisecond)
		return true
	}
	g.took = time.Time{}
	return false
}

// lyricOmega is the spring's ω: a line or two away, it comes within half a
// pixel in about 800 ms.
const lyricOmega = 10

// at returns the lag at now, and how fast it changes, in DIPs a second.
func (g *lyricGlide) at(now time.Time) (lag, v float64) {
	if !g.on {
		return 0, 0
	}
	t := now.Sub(g.start).Seconds()
	e := math.Exp(-g.decay * t)
	if g.frequency == 0 {
		lag := g.a + g.b*t
		return lag * e, (g.b - g.decay*lag) * e
	}
	sin, cos := math.Sincos(g.frequency * t)
	lag = g.a*cos + g.b*sin
	return lag * e, (g.frequency*(g.b*cos-g.a*sin) - g.decay*lag) * e
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// to scrolls s to target from the next frame, gliding from where it
// shows, at the speed it went if it was on its way.
func (g *lyricGlide) to(s *ui.ScrollState, target, bounce float32) {
	c := ui.Current()
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(s.Y) + lag
	g.target, g.pending = target, true
	g.on = !c.Preferences().ReduceMotion
	g.start, g.a = now, shown-float64(target)
	// Long seeks should land gently as well. Limit the bounce of a jump
	// across many lines without changing the speed of ordinary line changes.
	strength := float64(bounce) * 220 / max(220, math.Abs(g.a))
	ratio := 1 - 0.45*strength
	g.decay = lyricOmega * ratio
	g.frequency = lyricOmega * math.Sqrt(1-ratio*ratio)
	g.b = v + g.decay*g.a
	if g.frequency > 0 {
		g.b /= g.frequency
	}
	// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
	c.AnimationFrame()
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// step returns the lag of the lines in this frame, and asks for the next
// while there is one. The listener scrolling stops the glide where it
// shows, and holds the lines there a while.
func (g *lyricGlide) step(s *ui.ScrollState) float32 {
	c := ui.Current()
	if g.pending {
		s.Y, g.set, g.pending = g.target, g.target, false
	}
	reflowed := g.reflowed
	g.reflowed = false
	lag, v := g.at(c.Now())
	if s.Y != g.set && reflowed {
		g.set = s.Y
	} else if s.Y != g.set {
		// The listener took over: the offset takes what showed.
		if g.on {
			s.Y, g.on = max(0, min(s.Y+float32(lag), s.MaxY)), false
		}
		g.set, g.took = s.Y, c.Now()
		return 0
	}
	if !g.on {
		return 0
	}
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return 0
	}
	// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
	c.AnimationFrame()
	return float32(lag)
}

// queuePane lists the whole queue in play order, the track playing marked
// among the others: a click plays one there, and the list stays as it is.
func (a *app) queuePane() {
	a.queueRows(&a.queueList, &a.queueAt, queueLook{
		text: white, head: white.Alpha(0.5), artist: white.Alpha(0.55), time: white.Alpha(0.4),
		on: white.Alpha(0.12), hover: white.Alpha(0.08), pill: white.Alpha(0.1), dark: a.nowPlaying,
	}, 58, 42)
}

// npLineRest is how large Now Playing's lines are drawn beside the line
// sung, which is at its size.
const npLineRest = 0.8

// npLineMotion is how a line grows as it is sung and shrinks back after: a
// spring with motion full, a short ease without one lite, at once off.
func (a *app) npLineMotion() ui.Animation {
	switch a.motion {
	case motionOff:
		return ui.Animation{}
	case motionLite:
		return ui.Animation{Duration: 220 * time.Millisecond, Ease: motionEase}
	}
	return ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}}
}
