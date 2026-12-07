package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The more panel's choices: the style, the color, a color of one's own,
// and the font.

// deskChoice is a capsule among choices, filled as fill has it, its label
// in ink; chosen, ringed and checked.
func (a *app) deskChoice(key, label string, chosen bool, fill func(ui.Element), ink style.Color, do func()) {
	fade := ui.Animation{Duration: 140 * time.Millisecond}
	b := ui.ButtonBase().Key(key).Style(style.Height(32), style.Grow(1), style.Basis(0), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Gap(5)).FocusRing(false).Label(label)
	fill(b)
	ring, width := white.Alpha(0.1), float32(1)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case chosen:
		ring, width = white, 2
	case b.Hovered():
		ring = white.Alpha(0.45)
	}
	press := style.Transform{}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		press.Scale = 0.95
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(style.BorderWidth(width), style.BorderColor(b.AnimateColor("ring", ring, fade))).AnimatePose(press, ui.Snappy).Children(func() {
		if chosen {
			ui.Icon(iconCheck).Style(style.Width(11), style.Height(11), style.TextColor(ink))
		}
		ui.Text(label).Style(style.FontSize(11.5), style.FontWeight(700), style.TextColor(ink), style.SingleLine(true))
	})
	b.OnClick(func() {
		do()
	})
}

// deskChoiceRows lays n choices out three to a row, each as choice has it.
func deskChoiceRows(key string, n int, choice func(i int)) {
	ui.Column().Key(key).Style(style.Gap(7), style.Padding(8)).Children(func() {
		for row := 0; row < n; row += 3 {
			ui.Row().Key(row).Style(style.Gap(7)).Children(func() {
				for i := row; i < row+3; i++ {
					if i < n {
						choice(i)
					} else {
						ui.Box().Key(i).Style(style.Grow(1), style.Basis(0))
					}
				}
			})
		}
	})
}

// deskStylePicks are the lyrics' styles, a capsule each.
func (a *app) deskStylePicks(lamp style.Color) {
	s := &a.settings
	deskChoiceRows("styles", len(deskStyles), func(i int) {
		d := deskStyles[i]
		chosen := s.DeskStyle == d.id || (s.DeskStyle == "" && d.id == "glass")
		a.deskChoice("style-"+d.id, d.label, chosen, func(e ui.Element) {
			if chosen {
				e.Style(style.Background(lamp.Alpha(0.2)))
			} else {
				e.Style(style.Background(white.Alpha(0.06)))
			}
		}, white.Alpha(0.92), func() {
			s.DeskStyle = d.id
			a.deskMoreSet(false)
		})
	})
}

// inkOn returns the color words read in on c.
func inkOn(c style.Color) style.Color {
	if luminance(c) > 0.5 {
		return style.RGBA(18, 18, 22, 0.88)
	}
	return white
}

// deskSwatches are the colors the lyrics can light in, each a capsule of
// itself with its name in it, three to a row, and the picker of one's own
// under them while it is open.
func (a *app) deskSwatches(lamp style.Color) {
	s, m := &a.settings, &a.desk.more
	cover := a.pal.accent
	if accent, ok := a.coverAccent(); ok {
		cover = accent
	}
	type swatch struct {
		id, label string
		color     style.Color
	}
	all := []swatch{{"", "跟随封面", cover}, {"accent", "主题色", a.pal.accent}}
	for _, d := range deskColors {
		all = append(all, swatch{d.id, d.label, d.color})
	}
	own := deskHSV(m.h, m.sat, m.val)
	all = append(all, swatch{"custom", "自定义", own})
	ui.Column().Key("colors").Children(func() {
		deskChoiceRows("swatches", len(all), func(i int) {
			sw := all[i]
			if sw.id == "custom" {
				a.deskChoice("sw-custom", "自定义", strings.HasPrefix(s.DeskColor, "#"), func(e ui.Element) {
					e.LinearGradient(ui.LinearGradient{From: own, To: own.Mix(white, 0.25), Angle: 90})
				}, inkOn(own), func() {
					m.pick = !m.pick
					s.DeskColor = hexOf(own)
					a.deskMoreSet(false)
				})
				return
			}
			fill := func(e ui.Element) { e.Style(style.Background(sw.color)) }
			if sw.id == "" {
				// The cover's, as it changes from song to song.
				fill = func(e ui.Element) {
					e.LinearGradient(ui.LinearGradient{From: cover, To: cover.Mix(white, 0.35), Angle: 90})
				}
			}
			a.deskChoice("sw-"+sw.id, sw.label, s.DeskColor == sw.id, fill, inkOn(sw.color), func() {
				s.DeskColor = sw.id
				m.pick = false
				a.deskMoreSet(false)
			})
		})
		if m.pick {
			a.deskColorPicker()
		}
	})
}

// deskColorPicker picks a color of one's own, as the pickers everyone knows
// do: its saturation across and brightness up a square of its hue, its hue
// on a rainbow under it, and the color with its hex and its red, green and
// blue, each to type.
func (a *app) deskColorPicker() {
	s, m := &a.settings, &a.desk.more
	color := deskHSV(m.h, m.sat, m.val)
	pressed := false
	set := func(save bool) {
		s.DeskColor = hexOf(deskHSV(m.h, m.sat, m.val))
		if save {
			a.changed()
		}
		if a.deskWin != nil {
			a.deskWin.Invalidate()
		}
	}
	knob := func(p *ui.Painter, x, y, r float32, fill style.Color) {
		p.Fill(ui.Rect{X: x - r - 1, Y: y - r + 0.5, W: 2*r + 2, H: 2*r + 2}, style.RGBA(0, 0, 0, 0.28), r+1)
		k := ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}
		p.Fill(k, fill, r)
		p.Border(k, white, 2.5, r)
	}
	ui.Column().Key("picker").Style(style.Gap(12), style.Margin(0, 8, 8, 8), style.Padding(12), style.Radius(14), style.Background(style.RGBA(0, 0, 0, 0.2)), style.BorderWidth(1), style.BorderColor(white.Alpha(0.06))).Children(func() {
		// The square: white into the hue across, all into black down.
		sq := ui.Box().Key("sv").Style(style.Height(150), style.Cursor(style.CursorCrosshair))
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if sq.Pressed() {
			pressed = true
			// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
			x, y, _ := sq.PointerPosition()
			if r := sq.LayoutBounds(); r.W > 0 && r.H > 0 {
				m.sat, m.val = clamp01(x/r.W), 1-clamp01(y/r.H)
				set(false)
			}
		}
		sq.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, deskHSV(m.h, 1, 1), 10)
			p.FillGradient(r, ui.LinearGradient{From: white, To: white.Alpha(0), Angle: 90}, 10)
			p.FillGradient(r, ui.LinearGradient{From: style.RGBA(0, 0, 0, 0), To: style.RGB(0, 0, 0), Angle: 180}, 10)
			knob(p, r.X+m.sat*r.W, r.Y+(1-m.val)*r.H, 8, color)
		})
		// The hue, a rainbow around the wheel.
		bar := ui.Box().Key("hue").Style(style.Height(18), style.Cursor(style.CursorPointer))
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if bar.Pressed() {
			pressed = true
			x, _, _ := bar.PointerPosition()
			if w := bar.LayoutBounds().W; w > 0 {
				m.h = min(clamp01(x/w), 0.999)
				set(false)
			}
		}
		bar.Draw(func(p *ui.Painter, r ui.Rect) {
			strip := ui.Rect{X: r.X, Y: r.Y + 3, W: r.W, H: r.H - 6}
			p.Clip(strip, strip.H/2, func() {
				w := strip.W / 6
				for i := range 6 {
					seg := ui.Rect{X: strip.X + float32(i)*w - 0.5, Y: strip.Y, W: w + 1, H: strip.H}
					p.FillGradient(seg, ui.LinearGradient{From: deskHSV(float32(i)/6, 1, 1), To: deskHSV(float32(i+1)/6, 1, 1), Angle: 90}, 0)
				}
			})
			p.Border(strip, white.Alpha(0.12), 1, strip.H/2)
			knob(p, r.X+m.h*r.W, r.Y+r.H/2, 9, deskHSV(m.h, 1, 1))
		})
		// The color, and its numbers to type.
		ui.Row().Key("fields").Style(style.Gap(8), style.Align(style.End)).Children(func() {
			// TODO(mygo 1.0): .Background(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key("chip").Style(style.Width(30), style.Height(30), style.Radius(8), style.Background(color), style.BorderWidth(1), style.BorderColor(white.Alpha(0.25)), style.NoShrink(true))
			typing := false
			a.deskField("hex", "HEX", &m.hex, 2.2, &typing, func(v string) {
				if col, ok := deskColorOf("#" + strings.TrimPrefix(strings.TrimSpace(v), "#")); ok {
					m.h, m.sat, m.val = toHSVKeep(col, m.h)
					set(true)
				}
			})
			for i, name := range []string{"R", "G", "B"} {
				a.deskField(name, name, &m.rgb[i], 1, &typing, func(v string) {
					n, err := strconv.Atoi(strings.TrimSpace(v))
					if err != nil || n < 0 || n > 255 {
						return
					}
					col := deskHSV(m.h, m.sat, m.val)
					switch i {
					case 0:
						col.R = uint8(n)
					case 1:
						col.G = uint8(n)
					default:
						col.B = uint8(n)
					}
					m.h, m.sat, m.val = toHSVKeep(col, m.h)
					set(true)
				})
			}
			if !typing {
				// Not typed in: the fields show the color, for the next frame.
				m.syncFields(deskHSV(m.h, m.sat, m.val))
			}
		})
	})
	// Saved once it is let go, not at every step of a drag.
	if pressed {
		m.dragging = true
	} else if m.dragging {
		m.dragging = false
		a.changed()
	}
}

// syncFields shows color in the picker's fields.
func (m *deskMore) syncFields(color style.Color) {
	m.hex = strings.TrimPrefix(hexOf(color), "#")
	m.rgb = [3]string{strconv.Itoa(int(color.R)), strconv.Itoa(int(color.G)), strconv.Itoa(int(color.B))}
}

// deskField is a field of the color picker, its name over it, grow wide
// among the others. While it has the keyboard it sets *typing, and what is
// typed in it goes to typed.
func (a *app) deskField(key, name string, value *string, grow float32, typing *bool, typed func(string)) {
	ui.Column().Key("field-"+key).Style(style.Grow(grow), style.Basis(0), style.MinWidth(0), style.Gap(4)).Children(func() {
		ui.Text(name).Style(style.FontSize(10), style.FontWeight(700), style.TextColor(white.Alpha(0.45)), style.TextAlign(style.Center))
		box := ui.Row().Key("box").Style(style.Height(30), style.Padding(0, 6), style.Radius(8), style.Align(style.Center), style.Background(white.Alpha(0.07)))
		box.Children(func() {
			before := *value
			in := ui.TextInputBase(value).Key("in").Style(style.Grow(1), style.MinWidth(0), style.FontSize(12.5), style.TextColor(white), style.TextAlign(style.Center)).Label(name)
			if in.Focused() {
				*typing = true
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				box.Style(style.BorderWidth(1), style.BorderColor(white.Alpha(0.5)))
				if *value != before {
					typed(*value)
				}
			} else {
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				box.Style(style.BorderWidth(1), style.BorderColor(white.Alpha(0.08)))
			}
		})
	})
}

// deskFontSelect is the desktop lyrics' font: a select showing the font
// chosen in itself, that opens a search and a list of the fonts on offer
// and the system's, each in itself.
func (a *app) deskFontSelect(lamp style.Color) {
	s, m := &a.settings, &a.desk.more
	fade := ui.Animation{Duration: 140 * time.Millisecond}
	label, family := "跟随歌词字体", a.deskFamily()
	switch {
	case s.DeskFont == deskDefaultFont:
		label = "默认"
	case s.DeskFont != "":
		label = fontOf(s.DeskFont).label
	}
	ui.Column().Key("font").Style(style.Padding(6), style.Gap(6)).Children(func() {
		b := ui.ButtonBase().Key("select").Style(style.Height(44), style.Padding(0, 14), style.Gap(10), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label("桌面歌词字体")
		bg := white.Alpha(0.06)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() || m.fonts {
			bg = white.Alpha(0.1)
		}
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		b.Style(style.Background(b.AnimateColor("bg", bg, fade))).Style(s.BorderWidth(1), s.BorderColor(white.Alpha(0.08))).Children(func() {
			// TODO(mygo 1.0): .Font(family) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("Aa").Style(style.Font(family), style.FontSize(15), style.FontWeight(700), style.TextColor(lamp), style.Width(26))
			// TODO(mygo 1.0): .Font(family) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.Font(family), style.FontSize(13.5), style.FontWeight(600), style.TextColor(white), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true))
			turn := float32(0)
			if m.fonts {
				turn = 180
			}
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			ui.Icon(iconDown).Style(style.Width(12), style.Height(12), style.TextColor(white.Alpha(0.6))).
				AnimatePose(style.Transform{Rotate: turn}, ui.Animation{Duration: 200 * time.Millisecond})
		})
		// TODO(mygo 1.0): this handler changes m.fonts, m.query, m.names, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			m.fonts = !m.fonts
			m.query = ""
			if m.fonts && m.names == nil {
				m.names = systemFontNames()
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !m.fonts {
			ui.Text("只用于桌面歌词，不影响播放页").Style(style.FontSize(11), style.TextColor(white.Alpha(0.42)), style.Margin(0, 4))
			return
		}
		// The search, over the list.
		field := ui.Row().Key("search").Style(style.Height(34), style.Padding(0, 10), style.Gap(7), style.Radius(8), style.Align(style.Center), style.Background(white.Alpha(0.07)))
		field.Children(func() {
			ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(white.Alpha(0.5)))
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep m.query in a *ui.Signal and pass it
			in := ui.TextInputBase(&m.query).
				Placeholder("搜索字体").Key("query").Style(style.Grow(1), style.MinWidth(0), style.FontSize(12.5), style.TextColor(white)).
				Label("搜索字体").AutoFocus()
			if in.Focused() {
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				field.Style(style.BorderWidth(1), style.BorderColor(lamp.Alpha(0.7)))
			} else {
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				field.Style(style.BorderWidth(1), style.BorderColor(white.Alpha(0.08)))
			}
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if m.query != "" && iconButton(iconX, 10, white.Alpha(0.6), "清除搜索").Style(style.Width(20), style.Height(20)).Clicked() {
				m.query = ""
			}
		})
		a.deskFontList(lamp)
	})
}

// A deskFontItem is a font of the list: a heading, or a font to choose.
type deskFontItem struct {
	id, label, family, heading string
}

// deskFontList is the list of fonts under the search: those on offer, then
// the system's, those the search finds, only those in view laid out, each
// drawn in its own font, which the system loads the first time.
func (a *app) deskFontList(lamp style.Color) {
	s, m := &a.settings, &a.desk.more
	query := strings.ToLower(strings.TrimSpace(m.query))
	if query != m.seen {
		m.seen, m.list.Y = query, 0
	}
	finds := func(label string) bool { return query == "" || strings.Contains(strings.ToLower(label), query) }
	var offered []deskFontItem
	if finds("跟随歌词字体") {
		offered = append(offered, deskFontItem{id: "", label: "跟随歌词字体", family: a.lyricFamily()})
	}
	for _, f := range a.fontChoices() {
		id := f.id
		if id == "" {
			id = deskDefaultFont
		}
		if !finds(f.label) {
			continue
		}
		family := ""
		if f.id == "" || a.fontsLoaded[f.id] || (len(f.files) == 0 && f.imported == "") {
			family = familyOf(f.id)
		}
		offered = append(offered, deskFontItem{id: id, label: f.label, family: family})
	}
	var system []deskFontItem
	for _, name := range m.names {
		if finds(name) {
			system = append(system, deskFontItem{id: systemFontPrefix + name, label: name, family: name})
		}
	}
	var items []deskFontItem
	if len(offered) > 0 {
		items = append(append(items, deskFontItem{heading: "常用"}), offered...)
	}
	if len(system) > 0 {
		items = append(append(items, deskFontItem{heading: fmt.Sprintf("本机字体（%d）", len(system))}), system...)
	}
	const listH = 240
	first := max(0, int(m.list.Y/deskFontRow)-4)
	last := min(len(items), int((m.list.Y+listH)/deskFontRow)+5)
	first = min(first, last)
	fade := ui.Animation{Duration: 120 * time.Millisecond}
	ui.ScrollView().Key("fonts").Style(style.Height(listH), style.Radius(14), style.Background(style.RGBA(0, 0, 0, 0.16)), style.Padding(4)).TrackScroll(&m.list).Children(func() {
		if len(items) == 0 {
			ui.Text("没有找到匹配的字体").Style(style.FontSize(12), style.TextColor(white.Alpha(0.45)), style.Margin(16, 12))
			return
		}
		// TODO(mygo 1.0): .Height(float32(first * deskFontRow)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("before").Style(style.Height(float32(first * deskFontRow)))
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := first; i < last; i++ {
			it := items[i]
			if it.heading != "" {
				ui.Row().Key(i).Style(style.Height(deskFontRow), style.Padding(0, 10), style.Align(style.End)).Children(func() {
					ui.Text(it.heading).Style(style.FontSize(10.5), style.FontWeight(700), style.TextColor(white.Alpha(0.42)), style.Margin(0, 0, 6, 0))
				})
				continue
			}
			chosen := s.DeskFont == it.id
			b := ui.ButtonBase().Key(i).Style(style.Height(deskFontRow), style.Padding(0, 10), style.Gap(8), style.Radius(8), style.Align(style.Center)).FocusRing(false).Label(it.label)
			bg := style.Transparent
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case chosen:
				bg = lamp.Alpha(0.18)
			case b.Hovered():
				bg = white.Alpha(0.07)
			}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			b.Style(style.Background(b.AnimateColor("bg", bg, fade))).Children(func() {
				t := ui.Text(it.label).Style(style.FontSize(13.5), style.TextColor(white.Alpha(0.92)), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true))
				if it.family != "" {
					// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
					t.Font(it.family)
				}
				if chosen {
					ui.Icon(iconCheck).Style(style.Width(12), style.Height(12), style.TextColor(lamp))
				}
			})
			// TODO(mygo 1.0): this handler changes s.DeskFont, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				if f := fontOf(it.id); f.id != "" {
					a.loadFontOf(f.id)
				}
				s.DeskFont = it.id
				a.deskMoreSet(false)
			})
		}
		// TODO(mygo 1.0): .Height(float32((len(items) - last) * deskFontRow)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("after").Style(style.Height(float32((len(items) - last) * deskFontRow)))
	})
}

// toHSVKeep is toHSV, keeping hue h where c is grey and has none.
func toHSVKeep(c style.Color, h float32) (float32, float32, float32) {
	nh, s, v := toHSV(c)
	if s == 0 {
		nh = h
	}
	return nh, s, v
}
