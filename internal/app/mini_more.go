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

// miniMore is the panel's own state.
type miniMore struct {
	win  *mygo.Window
	shut time.Time // when it last closed
	list *ui.ListElement[int, int64]
	at   int // the queue's row brought into view, -1 as it opens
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
	m.win, m.at = win, -1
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
	a.floatTheme()
	s := &a.settings
	lamp := a.pal.accent
	ui.Box().Key("edge").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(deskMoreEdge)).Children(func() {
		card := ui.Column().Key("card").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(26), style.Background(a.miniSurface().Alpha(0.97)), style.BorderWidth(1), style.BorderColor(white.Alpha(0.12)), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -10, Color: style.RGBA(0, 0, 0, 0.6)}), style.Overflow(style.Clip))
		if a.motion != motionOff {
			// It comes in from a little lower and smaller, or only fades
			// with less motion.
			enter := []style.Attr{style.Opacity(0)}
			if a.motion == motionFull {
				enter = append(enter, style.Y(10), style.Scale(0.97))
			}
			card.Style(append(enter,
				style.Enter(enter...),
				ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.14}}}))...)
		}
		card.Children(func() {
			a.miniMoreHead()
			ui.Column().Key("body").Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 14, 14, 14)).Children(func() {
				a.deskGroup("窗口", func(rule func()) {
					a.miniToggle("desk", "固定在桌面", &s.MiniDesk, false, lamp)
					rule()
					a.miniToggle("spin", "唱片转动", &s.MiniStill, true, lamp)
				})
				// The queue changes from the main window too: made again
				// as it does, where it kept the rows it opened with.
				ui.DynamicOn(func() i2key2 { return i2key2{rev: a.queueRev.Get(), track: a.trackRev.Get()} }, func(i2key2) {
					a.miniQueue(lamp)
				})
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
		b.Style(
			style.Background(white.Alpha(0.06)), style.TextColor(white.Alpha(0.7)),
			style.Hover(style.Background(white.Alpha(0.14)), style.TextColor(white)),
			ui.Animate(&ui.Transition{Colors: true, Animation: fade}),
		).Children(func() {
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
	lit := ui.NewSignal(*on)
	b := ui.ButtonBase().Key(key).Style(style.Height(44), style.Padding(0, 10, 0, 10), style.Gap(12), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(label)
	b.Style(
		style.Background(style.Transparent),
		style.Hover(style.Background(white.Alpha(0.05))),
		ui.Animate(&ui.Transition{Colors: true, Animation: fade}),
	).Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.94)), style.Grow(1)).PassThrough(true)
		a.deskSwitchOf(func() bool { return lit.Get() != inverted }, lamp)
	})
	b.OnClick(func() {
		lit.Set(!lit.Get())
		*on = lit.Get()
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
					m.list.ScrollTo(cur, 0)
				}
				m.at = cur
			}
			m.list = ui.List(order, func(i int) int64 { return queue[i].ID }, func(i int, r ui.ListRow) {
				a.miniQueueRow(&queue[i], i, r.Index() == cur, lamp)
			})
			m.list.Key("list").Style(style.Grow(1), style.Padding(4), style.Gap(2))
		})
	})
}

// miniQueueRow is a song of the panel's queue, the i-th of the queue.
func (a *app) miniQueueRow(tr *netease.Track, i int, playing bool, lamp style.Color) {
	row := ui.ButtonBase().Key(tr.ID).Style(style.Height(miniMoreRowH), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(tr.Name)
	bg, hover := white.Alpha(0), white.Alpha(0.05)
	if playing {
		bg, hover = white.Alpha(0.1), white.Alpha(0.1)
	}
	row.Style(
		style.Background(bg),
		style.Hover(style.Background(hover)),
		ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}),
	)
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
