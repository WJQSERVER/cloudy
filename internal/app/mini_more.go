package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The mini window's panel: a window of its own beside it, as the desktop
// lyrics' more panel is, opened by the gear at its top right (or a right
// click on it). It holds what the mini window is (kept on the desktop,
// its record turning) and the queue, to play another song of it (#204,
// #205): the mini window itself has no room for them.

const (
	miniMoreW, miniMoreH = 300, 452
	miniMoreGap          = 10 // between it and the mini window
)

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// miniMore is the panel's own state.
type miniMore struct {
	win    *mygo.Window
	shut   time.Time // when it last closed
	frames int
	list   ui.ListState
	at     int // the queue's row brought into view, -1 as it opens
}

// toggleMiniMore opens the panel, or closes it.
func (a *app) toggleMiniMore() {
	m := &a.more.miniMore
	if m.win != nil {
		a.closeMiniMore()
		return
	}
	// The press on the gear closed it, as one outside it: not opened
	// again by the click it ends in.
	if time.Since(m.shut) < 400*time.Millisecond {
		return
	}
	a.openMiniMore()
}

// openMiniMore opens the panel beside the mini window: a flyout of the
// tray's icon where there is one, which closes as a menu does, on a press
// outside it or Escape.
func (a *app) openMiniMore() {
	if a.miniWin == nil {
		return
	}
	w, h := miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge
	var win *mygo.Window
	if a.tray != nil {
		win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Focusable: true, Width: w, Height: h, Content: ui.View(a.miniMoreView)})
	} else {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: mygo.App.Name() + " 迷你窗口设置", Panel: true, Hidden: true, Frameless: true, Transparent: true,
			DisableShadow: true, DisableResize: true, AlwaysOnTop: true, SkipTaskbar: true,
			Width: w, Height: h, Content: ui.View(a.miniMoreView),
		})
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.closeMiniMore()
		}
	})
	m := &a.more.miniMore
	m.win, m.frames, m.at = win, 0, -1
	// A flyout goes back by its anchor as the app's windows move: put
	// back beside the mini window then.
	win.OnMove(func() {
		if m.win == win {
			a.post(a.placeMiniMore)
		}
	})
	win.Show()
	a.placeMiniMore()
	win.SetAlwaysOnTop(true)
}

// placeMiniMore puts the panel beside the mini window: under it, over it,
// to its right or its left, the first where it is on the screen whole.
func (a *app) placeMiniMore() {
	win := a.more.miniMore.win
	if win == nil || a.miniWin == nil {
		return
	}
	b := a.miniWin.Bounds()
	w, h := miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge
	wa := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}).WorkArea
	x, y := miniMoreSpot(b, wa, w, h)
	if cur := win.Bounds(); cur.X != x || cur.Y != y {
		win.SetPosition(x, y)
	}
}

// miniMoreSpot is where a panel w by h goes beside the mini window b, on a
// screen whose work area is wa: its own edge, for its shadow, overlapping.
func miniMoreSpot(b, wa mygo.Rectangle, w, h int) (int, int) {
	e, gap := deskMoreEdge, miniMoreGap
	// Lined up with the window's right edge, under it or over it; beside
	// it, with its top.
	alignX := b.X + b.Width - w + e
	spots := [][2]int{
		{alignX, b.Y + b.Height + gap - e},
		{alignX, b.Y - gap - h + e},
		{b.X + b.Width + gap - e, b.Y - e},
		{b.X - gap - w + e, b.Y - e},
	}
	clampX := func(x int) int { return max(wa.X, min(x, wa.X+wa.Width-w)) }
	clampY := func(y int) int { return max(wa.Y, min(y, wa.Y+wa.Height-h)) }
	best, bestIn := spots[0], -1
	for _, s := range spots {
		in := max(0, min(s[0]+w, wa.X+wa.Width)-max(s[0], wa.X)) * max(0, min(s[1]+h, wa.Y+wa.Height)-max(s[1], wa.Y))
		if in == w*h {
			return s[0], s[1]
		}
		if in > bestIn {
			best, bestIn = s, in
		}
	}
	return clampX(best[0]), clampY(best[1])
}

// closeMiniMore closes the panel, if open.
func (a *app) closeMiniMore() {
	m := &a.more.miniMore
	if m.win == nil {
		return
	}
	m.shut = time.Now()
	a.dropFloat(&m.win)
	if a.miniWin != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.miniWin.Invalidate()
	}
}

// miniMoreSet saves a change from the panel and shows it on the mini window.
func (a *app) miniMoreSet() {
	a.settings.save()
	a.applyMiniLayer()
	if a.miniWin != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.miniWin.Invalidate()
	}
}

// miniMoreView is the panel: its head, what the mini window is, and the
// queue under it, which takes the room left.
func (a *app) miniMoreView() {
	c := ui.Current()
	a.floatTheme()
	s, m := &a.settings, &a.more.miniMore
	lamp := a.pal.accent
	// It comes in from a little lower and smaller, once.
	m.frames++
	pose := style.Transform{}
	if m.frames <= 1 && a.motion != motionOff {
		// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
		pose = style.Transform{Y: 10, Scale: 0.97}
		if a.motion == motionLite {
			// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
			pose = style.Transform{}
		}
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
	}
	ui.Box().Key("edge").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(deskMoreEdge)).Children(func() {
		// TODO(mygo 1.0): .Background(a.miniSurface().Alpha(0.97)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		card := ui.Column().Key("card").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(26), style.Background(a.miniSurface().Alpha(0.97)), style.BorderWidth(1), style.BorderColor(white.Alpha(0.12)), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -10, Color: style.RGBA(0, 0, 0, 0.6)}), style.Overflow(style.Clip))
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		card.AnimatePose(pose, ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.14}})
		card.Children(func() {
			a.miniMoreHead()
			ui.Column().Key("body").Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 14, 14, 14)).Children(func() {
				a.deskGroup("窗口", func(rule func()) {
					a.miniToggle("desk", "固定在桌面", &s.MiniDesk, false, lamp)
					rule()
					a.miniToggle("spin", "唱片转动", &s.MiniStill, true, lamp)
				})
				a.miniQueue(lamp)
			})
		})
	})
}

// miniMoreHead is the panel's head: what it is, and a button that closes it.
func (a *app) miniMoreHead() {
	fade := ui.Animation{Duration: 140 * time.Millisecond}
	ui.Row().Key("head").Style(style.Padding(16, 14, 6, 18), style.Gap(11), style.Align(style.Center)).Children(func() {
		ui.Text("迷你窗口").Style(style.FontSize(15), style.FontWeight(700), style.TextColor(white), style.Grow(1))
		b := ui.ButtonBase().Key("close").Style(style.Width(28), style.Height(28), style.Radius(14), style.Align(style.Center), style.Justify(style.Center)).FocusRing(false).Label("关闭")
		bg, fg := white.Alpha(0.06), white.Alpha(0.7)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			bg, fg = white.Alpha(0.14), white
		}
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		b.Style(style.Background(b.AnimateColor("bg", bg, fade))).TextColor(b.AnimateColor("fg", fg, fade)).Children(func() {
			ui.Icon(iconX).Style(style.Width(11), style.Height(11))
		})
		b.OnClick(func() {
			a.post(a.closeMiniMore)
		})
	})
}

// miniToggle is a row of the panel that turns a setting on or off: on
// shows it on, or, inverted, off.
func (a *app) miniToggle(key, label string, on *bool, inverted bool, lamp style.Color) {
	fade := ui.Animation{Duration: 140 * time.Millisecond}
	b := ui.ButtonBase().Key(key).Style(style.Height(44), style.Padding(0, 10, 0, 10), style.Gap(12), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(label)
	bg := style.Transparent
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		bg = white.Alpha(0.05)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(style.Background(b.AnimateColor("bg", bg, fade))).Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.94)), style.Grow(1)).PassThrough(true)
		a.deskSwitch(*on != inverted, lamp)
	})
	// TODO(mygo 1.0): this handler changes *on, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		*on = !*on
		a.miniMoreSet()
	})
}

// miniMoreRowH is how tall a song of the panel's queue is.
const miniMoreRowH = 48

// miniQueue is the queue, in the order it plays, the song playing lit and
// in view as it opens: a click plays another.
func (a *app) miniQueue(lamp style.Color) {
	pl, m := a.pl, &a.more.miniMore
	order, cur := pl.PlayOrder()
	queue := pl.Queue()
	ui.Column().Key("queue").Style(style.Grow(1), style.MinHeight(0), style.Gap(7), style.Margin(14, 0, 0, 0)).Children(func() {
		head := "待播清单"
		if len(order) > 0 {
			head = fmt.Sprintf("待播清单 · %d 首", len(order))
		}
		ui.Text(head).Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(white.Alpha(0.5)), style.Margin(0, 4, 0, 4))
		card := ui.Column().Key("card").Style(style.Grow(1), style.MinHeight(0), style.Radius(14), style.Background(white.Alpha(0.045)), style.BorderWidth(1), style.BorderColor(white.Alpha(0.07)), style.Overflow(style.Clip))
		card.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(order) == 0 {
				ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text("待播清单是空的").Style(style.FontSize(12.5), style.TextColor(white.Alpha(0.45)))
				})
				return
			}
			if cur >= 0 && cur != m.at {
				if m.at < 0 {
					m.list.ScrollTo(max(cur-1, 0), style.Start)
				} else {
					m.list.ScrollIntoView(cur)
				}
				m.at = cur
			}
			m.list.Key = func(row int) any { return queue[order[row]].ID }
			// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
			ui.List(&m.list, len(order), func(r int) {
				i := order[r]
				a.miniQueueRow(&queue[i], i, r == cur, lamp)
			}).Key("list").
				Style(style.Grow(1), style.Padding(4), style.Gap(2))
		})
	})
}

// miniQueueRow is a song of the panel's queue, the i-th of the queue.
func (a *app) miniQueueRow(tr *netease.Track, i int, playing bool, lamp style.Color) {
	row := ui.ButtonBase().Key(tr.ID).Style(style.Height(miniMoreRowH), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(tr.Name)
	bg := white.Alpha(0)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case playing:
		bg = white.Alpha(0.1)
	case row.Hovered():
		bg = white.Alpha(0.05)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	row.Style(style.Background(row.AnimateColor("bg", bg, motionHover)))
	a.pressPose(row, 0.99)
	if !tr.Playable() {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		row.Style(ui.LiveOpacity(0.4))
	}
	row.Children(func() {
		a.cover(tr.Album.PicURL, 96, 32, 8).Style(style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).PassThrough(true).Children(func() {
			name := white.Alpha(0.86)
			if playing {
				name = white
			}
			ui.Text(tr.Name).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(name), style.SingleLine(true))
			ui.Text(tr.ArtistNames()).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.5)), style.SingleLine(true))
		})
		if playing {
			a.nowPlayingBars()
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	row.OnClick(func() {
		if !playing {
			if tr.Playable() {
				a.pl.Jump(i)
			} else {
				a.playGrey([]netease.Track{*tr}, 0, func() { a.pl.Jump(i) })
			}
		}
	})
}
