package app

import (
	"math"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The desktop lyrics' more panel: what shows with the line (its
// translation, its reading, the next line), the color they light in, their
// style and their own font. A window of its own beside the lyrics, never
// over them, so that what changes shows as it changes, of the tools' stuff.

const (
	deskMoreW, deskMoreH = 340, 584
	deskMoreEdge         = 18 // around the panel, for its shadow
	deskMoreGap          = 14 // between it and the lyrics
	// deskDefaultFont is DeskFont for the app's default font, which ""
	// isn't: that follows the lyrics' font.
	deskDefaultFont = "default"
	// deskFontRow is how tall a font is in the font list.
	deskFontRow = 36
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// deskMore is the panel's own state.
type deskMore struct {
	opened   time.Time
	fonts    bool // the font list is open
	pick     bool // the color picker is open
	h, sat   float32
	val      float32
	dragging bool // a color being dragged, saved as it is let go
	// opacityDrag is the opacity being dragged, saved as it is let go.
	opacityDrag bool
	names       []string
	at          mygo.Point // where placeDeskMore put it
	list        ui.ScrollState
	// query is the font search; seen what the list was scrolled for.
	query, seen string
	// hex and rgb are the color's fields, as typed while one has the
	// keyboard, else as the color has them.
	hex string
	rgb [3]string
}

// deskColors are the colors the desktop lyrics can light in, besides the
// cover's, the app's and one of the listener's own.
var deskColors = []struct {
	id, label string
	color     style.Color
}{
	{"sakura", "樱花粉", style.RGB(255, 138, 176)},
	{"coral", "珊瑚橙", style.RGB(255, 136, 92)},
	{"lemon", "柠檬黄", style.RGB(246, 210, 72)},
	{"mint", "薄荷绿", style.RGB(74, 214, 160)},
	{"cyan", "青碧", style.RGB(56, 204, 214)},
	{"sky", "天空蓝", style.RGB(84, 164, 255)},
	{"grape", "葡萄紫", style.RGB(168, 122, 255)},
	{"rose", "玫瑰红", style.RGB(240, 72, 104)},
	{"snow", "纯白", style.RGB(255, 255, 255)},
	{"gold", "香槟金", style.RGB(222, 186, 120)},
}

// deskColorOf returns the color of id: one of deskColors, or one of the
// listener's own as #rrggbb.
func deskColorOf(id string) (style.Color, bool) {
	if hex, ok := strings.CutPrefix(id, "#"); ok && len(hex) == 6 {
		if n, err := strconv.ParseUint(hex, 16, 32); err == nil {
			return style.RGB(uint8(n>>16), uint8(n>>8), uint8(n)), true
		}
	}
	for _, d := range deskColors {
		if d.id == id {
			return d.color, true
		}
	}
	return style.Color{}, false
}

// hsv returns the color of hue h, saturation s and value v, each 0 to 1.
func deskHSV(h, s, v float32) style.Color {
	h = float32(math.Mod(float64(h), 1)) * 6
	i := int(h)
	f := h - float32(i)
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	var r, g, b float32
	switch i % 6 {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	default:
		r, g, b = v, p, q
	}
	return style.RGB(uint8(r*255+0.5), uint8(g*255+0.5), uint8(b*255+0.5))
}

// toHSV returns the hue, saturation and value of c, each 0 to 1.
func toHSV(c style.Color) (h, s, v float32) {
	r, g, b := float32(c.R)/255, float32(c.G)/255, float32(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	v, d := hi, hi-lo
	if hi > 0 {
		s = d / hi
	}
	switch {
	case d == 0:
		h = 0
	case hi == r:
		h = float32(math.Mod(float64((g-b)/d), 6)) / 6
	case hi == g:
		h = ((b-r)/d + 2) / 6
	default:
		h = ((r-g)/d + 4) / 6
	}
	if h < 0 {
		h++
	}
	return h, s, v
}

// toggleDeskMore opens the more panel, or closes it.
func (a *app) toggleDeskMore() {
	if a.desk.moreWin != nil {
		a.closeDeskMore()
		return
	}
	// The press on the button closed it, as one outside it: not opened
	// again by the click it ends in.
	if time.Since(a.desk.moreShut) < 400*time.Millisecond {
		return
	}
	a.openDeskMore()
}

// openDeskMore opens the more panel beside the lyrics. On nothing, as the
// lyrics' own window is: a flyout of the tray's icon where there is one,
// that takes the keyboard, for the font search and the color's numbers,
// and closes as a menu does, on a press outside it or Escape.
func (a *app) openDeskMore() {
	if a.deskWin == nil {
		return
	}
	w, h := deskMoreW+2*deskMoreEdge, deskMoreH+2*deskMoreEdge
	var win *mygo.Window
	if a.tray != nil {
		win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Focusable: true, Width: w, Height: h, Content: ui.View(a.deskMoreView)})
	} else {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: mygo.App.Name() + " 桌面歌词设置", Panel: true, Hidden: true, Frameless: true, Transparent: true,
			DisableShadow: true, DisableResize: true, AlwaysOnTop: true, SkipTaskbar: true,
			Width: w, Height: h, Content: ui.View(a.deskMoreView),
		})
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.closeDeskMore()
		}
	})
	m := &a.desk.more
	m.opened, m.fonts, m.query = time.Now(), false, ""
	c, _ := deskColorOf(a.settings.DeskColor)
	if strings.HasPrefix(a.settings.DeskColor, "#") {
		m.h, m.sat, m.val = toHSV(c)
	} else if m.val == 0 {
		m.h, m.sat, m.val = 0.92, 0.45, 1
	}
	a.desk.moreWin = win
	// A flyout goes back by its anchor, the tray's icon, as windows of the
	// app move or change size (the lyrics' own, as a line is added): put
	// back beside the lyrics then.
	win.OnMove(func() {
		if a.desk.moreWin == win {
			if b := win.Bounds(); (mygo.Point{X: b.X, Y: b.Y}) != a.desk.more.at {
				a.post(a.placeDeskMore)
			}
		}
	})
	win.Show()
	a.placeDeskMore()
	win.SetAlwaysOnTop(true)
}

// placeDeskMore puts the more panel beside the lyrics, where it is open: to
// their right, their left, over their window or under it, the first where
// it is on their screen whole, else where most of it is.
func (a *app) placeDeskMore() {
	win := a.desk.moreWin
	if win == nil || a.deskWin == nil {
		return
	}
	b := a.deskWin.Bounds()
	body := mygo.Rectangle{X: b.X + int(a.desk.bodyAt.X), Y: b.Y + int(a.desk.bodyAt.Y), Width: int(a.desk.bodyAt.W), Height: int(a.desk.bodyAt.H)}
	if body.Width == 0 {
		body = b
	}
	w, h := deskMoreW+2*deskMoreEdge, deskMoreH+2*deskMoreEdge
	wa := mygo.Screen.DisplayNearestPoint(mygo.Point{X: body.X + body.Width/2, Y: body.Y + body.Height/2}).WorkArea
	clampX := func(x int) int { return max(wa.X, min(x, wa.X+wa.Width-w)) }
	clampY := func(y int) int { return max(wa.Y, min(y, wa.Y+wa.Height-h)) }
	cy := clampY(body.Y + body.Height/2 - h/2)
	cx := clampX(body.X + body.Width/2 - w/2)
	type spot struct{ x, y int }
	spots := []spot{
		{body.X + body.Width + deskMoreGap - deskMoreEdge, cy}, // right
		{body.X - deskMoreGap - w + deskMoreEdge, cy},          // left
		{cx, b.Y - h + deskMoreEdge - 4},                       // over the window, tools and all
		{cx, b.Y + b.Height - deskMoreEdge + 4},                // under it
	}
	best, bestIn := spots[0], -1
	for _, s := range spots {
		// How much of it is on the screen.
		in := max(0, min(s.x+w, wa.X+wa.Width)-max(s.x, wa.X)) * max(0, min(s.y+h, wa.Y+wa.Height)-max(s.y, wa.Y))
		if in == w*h {
			best = s
			break
		}
		if in > bestIn {
			best, bestIn = s, in
		}
	}
	a.desk.more.at = mygo.Point{X: clampX(best.x), Y: clampY(best.y)}
	win.SetPosition(a.desk.more.at.X, a.desk.more.at.Y)
}

// closeDeskMore closes the more panel, if open.
func (a *app) closeDeskMore() {
	if a.desk.moreWin == nil {
		return
	}
	a.desk.moreShut = time.Now()
	if a.desk.more.dragging {
		a.desk.more.dragging = false
		a.changed()
	}
	a.dropFloat(&a.desk.moreWin)
	if a.deskWin != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.deskWin.Invalidate()
	}
}

// deskMoreSet saves a change from the panel and shows it on the lyrics: the
// window grown or shrunk too if fit, for the lines it shows.
func (a *app) deskMoreSet(fit bool) {
	a.changed()
	if fit {
		a.fitDeskSize()
	}
	if a.deskWin != nil {
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		a.deskWin.Invalidate()
	}
}

// deskMoreView is the more panel: a card of the tools' stuff, its head and
// its groups one under another, scrolling if they don't fit. Made again
// as a setting it shows changes (its picks read them at build): the
// panel stayed on its opening choices while the lyrics themselves
// changed under it.
func (a *app) deskMoreView() {
	ui.DynamicOn(a.settingsRev.Get, func(int) { a.deskMoreViewNow() })
}

func (a *app) deskMoreViewNow() {
	a.floatTheme()
	s := &a.settings
	lamp := a.deskLookOf("glass").sung
	lines, _ := a.shownLyrics()
	hasTrans, hasRoman := false, false
	for _, l := range lines {
		hasTrans = hasTrans || l.Translation != ""
		hasRoman = hasRoman || l.Roman != ""
	}
	ui.Box().Key("edge").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(deskMoreEdge)).Children(func() {
		// TODO(mygo 1.0): .Background(a.miniSurface().Alpha(0.97)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		card := ui.Column().Key("card").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(26), style.Background(a.miniSurface().Alpha(0.97)), style.BorderWidth(1), style.BorderColor(white.Alpha(0.12)), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -10, Color: style.RGBA(0, 0, 0, 0.6)}), style.Overflow(style.Clip))
		if a.motion != motionOff {
			// It comes in from a little lower and smaller, or only fades
			// with less motion.
			enter := []style.Attr{style.Opacity(0)}
			if a.motion == motionFull {
				enter = append(enter, style.Y(10), style.Scale(0.97))
			}
			card.Style(style.Enter(enter...), ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.14}}}))
		}
		card.Children(func() {
			// A glow of the lyrics' color at the top, faint.
			// TODO(mygo 1.0): .Gradient(lamp.Alpha(0.16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.GradientFill(ui.LinearGradient{…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key("glow").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Height(120), ui.GradientFill(ui.LinearGradient{From: lamp.Alpha(0.16), To: lamp.Alpha(0), Angle: 180})).PassThrough(true)
			a.deskMoreHead(lamp)
			ui.ScrollView().Key("body").Style(style.Grow(1), style.Padding(2, 14, 16, 14), style.Gap(4)).Children(func() {
				note := func(says string, has bool, what string) string {
					if has || len(lines) == 0 {
						return says
					}
					return "当前歌曲没有" + what
				}
				a.deskGroup("外语歌词", func(rule func()) {
					a.deskToggle("trans", "意译", note("中文翻译，显示在原文下方（竖排在左侧）", hasTrans, "翻译"), &s.DeskTrans, true, lamp)
					rule()
					a.deskToggle("roman", "音译", note("按读音标在原文上方（竖排在右侧），可与意译同时显示", hasRoman, "音译"), &s.DeskRoman, true, lamp)
				})
				a.deskGroup("显示", func(rule func()) {
					a.deskToggle("next", "下一句", "没有翻译时在下方预告下一句", &s.DeskNext, false, lamp)
					rule()
					a.deskToggleDo("words", "整行亮起", "当前这一句整句一起亮起；关闭时唱到哪里亮到哪里", !s.DeskWords, lamp, func(on bool) {
						s.DeskWords = !on
						a.deskMoreSet(false)
					})
					rule()
					a.deskToggleDo("swap", "换句动画", "新的一句从下方浮上，上一句向上淡出", !s.DeskStill, lamp, func(on bool) {
						s.DeskStill = !on
						a.deskMoreSet(false)
					})
					rule()
					a.deskToggle("hide", "停止播放时隐藏", "继续播放时自动出现", &s.DeskHideStopped, false, lamp)
					if runtime.GOOS == "windows" {
						// The same switch as the settings' 全屏时也显示: off, a
						// game or a video full screen hides them (fullscreenInFront).
						rule()
						a.deskToggle("over-fullscreen", "全屏时也显示", "关闭时，全屏游戏或视频会自动隐藏歌词", &s.DeskOverFullscreen, false, lamp)
					}
				})
				a.deskGroup("窗口", func(rule func()) {
					a.deskToggleDo("down", "固定在桌面", "放在其他窗口下面，不挡住正在用的软件", s.DeskDown, lamp, func(on bool) {
						s.DeskDown = on
						a.deskMoreSet(false)
						a.applyDeskLyrics()
					})
					rule()
					a.deskToggleDo("no-unlock", "锁定后隐藏解锁按钮", "防止误点，可从托盘菜单或快捷键解锁", s.DeskNoUnlock, lamp, func(on bool) {
						s.DeskNoUnlock = on
						a.deskMoreSet(false)
					})
				})
				a.deskGroup("排版", func(rule func()) {
					if !s.DeskVertical {
						a.deskAlignPicks(lamp)
						rule()
					}
					a.deskOpacitySlider(lamp)
				})
				a.deskGroup("样式", func(func()) { a.deskStylePicks(lamp) })
				a.deskGroup("配色", func(func()) { a.deskSwatches(lamp) })
				a.deskGroup("字体", func(func()) { a.deskFontSelect(lamp) })
			})
		})
	})
}

// deskMoreHead is the panel's head: what it is, over what it does, and a
// button that closes it.
func (a *app) deskMoreHead(lamp style.Color) {
	fade := ui.Animation{Duration: 140 * time.Millisecond}
	ui.Row().Key("head").Style(style.Padding(16, 14, 10, 16), style.Gap(11), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Background(lamp.Alpha(0.18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(lamp.Alpha(0.3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("tile").Style(style.Width(34), style.Height(34), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.Background(lamp.Alpha(0.18)), style.BorderWidth(1), style.BorderColor(lamp.Alpha(0.3)), style.TextColor(lamp)).Children(func() {
			ui.Icon(iconLyrics).Style(style.Width(17), style.Height(17))
		})
		ui.Column().Key("titles").Style(style.Grow(1), style.Gap(2)).Children(func() {
			ui.Text("桌面歌词").Style(style.FontSize(15), style.FontWeight(700), style.TextColor(white))
			ui.Text("改动会立刻显示在歌词上").Style(style.FontSize(11), style.TextColor(white.Alpha(0.5)))
		})
		b := ui.ButtonBase().Key("close").Style(style.Width(28), style.Height(28), style.Radius(14), style.Align(style.Center), style.Justify(style.Center),
			style.Background(white.Alpha(0.06)), style.TextColor(white.Alpha(0.7)),
			style.Hover(style.Background(white.Alpha(0.14)), style.TextColor(white)),
			ui.Animate(&ui.Transition{Colors: true, Animation: fade})).FocusRing(false).Label("关闭")
		b.Children(func() {
			ui.Icon(iconX).Style(style.Width(11), style.Height(11))
		})
		b.OnClick(func() {
			a.post(a.closeDeskMore)
		})
	})
}

// deskGroup is a group of the panel: its heading over a card of what it
// holds, rule drawing a hairline between two of its rows.
func (a *app) deskGroup(heading string, body func(rule func())) {
	ui.Column().Key("group-"+heading).Style(style.Gap(7), style.Margin(10, 0, 0, 0)).Children(func() {
		ui.Text(heading).Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(white.Alpha(0.5)), style.Margin(0, 4, 0, 4))
		card := ui.Column().Key("card").Style(style.Radius(14), style.Background(white.Alpha(0.045)), style.BorderWidth(1), style.BorderColor(white.Alpha(0.07)), style.Padding(4))
		card.Children(func() {
			n := 0
			body(func() {
				n++
				ui.Box().Key(n).Style(style.Height(1), style.Margin(0, 12), style.Background(white.Alpha(0.06)))
			})
		})
	})
}

// deskToggle is a row of a group that turns a setting on or off.
func (a *app) deskToggle(key, label, note string, on *bool, fit bool, lamp style.Color) {
	a.deskToggleWith(key, label, note, on, fit, lamp, nil)
}

// deskToggleWith is deskToggle, doing set with what it is turned to, as it
// is turned.
func (a *app) deskToggleWith(key, label, note string, on *bool, fit bool, lamp style.Color, set func(bool)) {
	fade := ui.Animation{Duration: 140 * time.Millisecond}
	b := ui.ButtonBase().Key(key).Style(style.Padding(9, 10), style.Gap(12), style.Radius(14), style.Align(style.Center),
		style.Hover(style.Background(white.Alpha(0.05))),
		ui.Animate(&ui.Transition{Colors: true, Animation: fade})).FocusRing(false).Label(label)
	lit := ui.NewSignal(*on)
	b.Children(func() {
		ui.Column().Key("words").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).PassThrough(true).Children(func() {
			ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.94)))
			if note != "" {
				ui.Text(note).Style(style.FontSize(11), style.TextColor(white.Alpha(0.48)))
			}
		})
		a.deskSwitchOf(lit.Get, lamp)
	})
	b.OnClick(func() {
		lit.Set(!lit.Get())
		*on = lit.Get()
		if set != nil {
			set(lit.Get())
		}
		a.deskMoreSet(fit)
	})
}

// deskSwitch is a switch, on or off, lit in lamp.
func (a *app) deskSwitch(on bool, lamp style.Color) {
	a.deskSwitchOf(func() bool { return on }, lamp)
}

// deskSwitchOf is deskSwitch, its state read from on as it changes: a
// signal's Get, or a plain value held in a closure.
func (a *app) deskSwitchOf(on func() bool, lamp style.Color) {
	fade := ui.Animation{Duration: 180 * time.Millisecond}
	lit := func(yes, no style.Color) func() style.Color {
		return func() style.Color {
			if on() {
				return yes
			}
			return no
		}
	}
	track := ui.Box().Key("switch").Style(
		style.Width(38), style.Height(22), style.Radius(999), style.NoShrink(true),
		style.Background(lit(lamp, white.Alpha(0.12))),
		style.BorderWidth(1), style.BorderColor(lit(lamp.Mix(white, 0.3), white.Alpha(0.1))),
		ui.Animate(&ui.Transition{Colors: true, Animation: fade}),
	).PassThrough(true)
	track.Children(func() {
		ui.Box().Key("knob").Style(
			style.Width(18), style.Height(18), style.Radius(999), style.Position(style.Absolute), style.Top(1),
			style.Left(func() float32 {
				if on() {
					return 17
				}
				return 1
			}),
			style.Background(white),
			style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 4, Color: style.RGBA(0, 0, 0, 0.35)}),
			ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.22}}}),
		).PassThrough(true)
	})
}

// deskToggleDo is a row of a group with a switch, on, that does set with
// what it is turned to.
func (a *app) deskToggleDo(key, label, note string, on bool, lamp style.Color, set func(bool)) {
	v := on
	a.deskToggleWith(key, label, note, &v, false, lamp, set)
}

// deskAlignPicks are where lying lines line up, a capsule each (#173).
func (a *app) deskAlignPicks(lamp style.Color) {
	s := &a.settings
	deskChoiceRows("aligns", len(deskAligns), func(i int) {
		d := deskAligns[i]
		chosen := s.DeskAlign == d.id
		a.deskChoice("align-"+d.label, d.label, chosen, func(e ui.Element) {
			if chosen {
				e.Style(style.Background(lamp.Alpha(0.2)))
			} else {
				e.Style(style.Background(white.Alpha(0.06)))
			}
		}, white.Alpha(0.92), func() {
			s.DeskAlign = d.id
			a.deskMoreSet(false)
		})
	})
}

// deskOpacitySlider sets how opaque the lyrics are, from deskOpacityMin to
// whole, by 5 %: a track lit in lamp up to its knob, the value beside its
// name (#173). Saved once let go, not at every step of a drag.
func (a *app) deskOpacitySlider(lamp style.Color) {
	s, m := &a.settings, &a.desk.more
	v := ui.NewSignal(a.deskOpacity())
	ui.Column().Key("opacity").Style(style.Gap(8), style.Padding(10, 10, 12, 10)).Children(func() {
		ui.Row().Key("head").Style(style.Align(style.Center)).Children(func() {
			ui.Text("不透明度").Style(style.FontSize(13), style.FontWeight(600), style.TextColor(white.Alpha(0.94)), style.Grow(1))
			ui.Text(func() string { return strconv.Itoa(int(math.Round(float64(v.Get())*100))) + "%" }).
				Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.6)))
		})
		bar := ui.Box().Key("track").Style(style.Height(20), style.Cursor(style.CursorPointer)).Label("歌词不透明度")
		take := func(x float32) {
			if w := bar.LayoutBounds().W; w > 0 {
				k := clamp01(x / w)
				o := deskOpacityMin + (1-deskOpacityMin)*float64(k)
				o = math.Round(o*20) / 20
				if o >= 1 {
					o = 0
				}
				if o != s.DeskOpacity {
					s.DeskOpacity = o
					v.Set(float32(o))
					if a.deskWin != nil {
						a.deskWin.Invalidate()
					}
				}
			}
		}
		bar.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				m.opacityDrag = true
				take(ev.X)
			case ui.PointerMove:
				if m.opacityDrag {
					take(ev.X)
				}
			case ui.PointerRelease, ui.PointerCancel:
				if m.opacityDrag {
					m.opacityDrag = false
					a.changed()
				}
			}
		})
		bar.Draw(func(p *ui.Painter, r ui.Rect) {
			v := a.deskOpacity()
			k := (v - deskOpacityMin) / (1 - deskOpacityMin)
			track := ui.Rect{X: r.X, Y: r.Y + r.H/2 - 3, W: r.W, H: 6}
			p.Fill(track, white.Alpha(0.12), 3)
			p.Fill(ui.Rect{X: track.X, Y: track.Y, W: track.W * k, H: track.H}, lamp, 3)
			x := r.X + k*r.W
			x = max(r.X+9, min(x, r.X+r.W-9))
			knob := ui.Rect{X: x - 9, Y: r.Y + r.H/2 - 9, W: 18, H: 18}
			p.Shadow(knob, 9, 0, 1, 4, 0, style.RGBA(0, 0, 0, 0.35))
			p.Fill(knob, white, 9)
		})
	})
}
