package app

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/player"
)

// The sound effects, as a pane of their own from a song's details: on the
// left the presets, each drawn as the curve it makes; on the right what
// the sound is now, the ten bands as one curve to drag, the finer
// controls, and the sound placed round the head and in a room. They shape
// every song, and are kept.

// effectsView is the pane: open or not, and whether what was changed has
// yet to be heard at once and kept.
type effectsView struct {
	open      bool
	openUI    *ui.Signal[bool]
	presetUI  *ui.Signal[string]
	compareUI *ui.Signal[bool]
	dirty     bool
	held      bool // a slider is being dragged, this frame
	compare   bool // the effects are off while 按住听原声 is held
}

// openSignal is whether the pane shows, as the dialog following it reads it:
// open is kept in step for the code reading it as a value.
func (v *effectsView) openSignal() *ui.Signal[bool] {
	if v.openUI == nil {
		v.openUI = ui.NewSignal(v.open)
	}
	return v.openUI
}

// presetSignal is the preset the effects are at, as the pane's elements
// follow it.
func (a *app) presetSignal() *ui.Signal[string] {
	if a.effects.presetUI == nil {
		a.effects.presetUI = ui.NewSignal(a.settings.EffectsPreset)
	}
	return a.effects.presetUI
}

// compareSignal is whether 按住听原声 is held, as the pane's words follow it.
func (a *app) compareSignal() *ui.Signal[bool] {
	if a.effects.compareUI == nil {
		a.effects.compareUI = ui.NewSignal(a.effects.compare)
	}
	return a.effects.compareUI
}

// effectPreset is a starting point: the bands, and how much of the bass,
// the room, the voice and the evening out, and what it is called.
type effectPreset struct {
	id, label, desc string
	bands           [10]float64
	bass, width     float64
	vocal, loud     float64
}

// effectPresets are the presets the pane offers, the first leaving the
// sound as it is.
var effectPresets = []effectPreset{
	{"flat", "原声", "不做处理，保留录音原貌", [10]float64{}, 0, 0, 0, 0},
	{"pop", "流行", "人声靠前，节奏明快", [10]float64{-1, 0, 1.5, 3, 3.5, 2.5, 1, 0, 1, 1.5}, 0.15, 0.1, 0.2, 0},
	{"rock", "摇滚", "鼓点有力，吉他明亮", [10]float64{4, 3, 2, 0, -1.5, -1, 1, 2.5, 3.5, 4}, 0.2, 0.15, 0, 0},
	{"jazz", "爵士", "温暖松弛，像在小酒馆", [10]float64{3, 2, 1, 2, -1, -1, 0, 1, 2, 3}, 0, 0.2, 0, 0},
	{"classical", "古典", "层次开阔，弦乐通透", [10]float64{4, 3, 2, 1, -1, -1, 0, 2, 3, 4}, 0, 0.3, 0, 0},
	{"electronic", "电子", "低频饱满，高频闪亮", [10]float64{4, 3.5, 1, 0, -2, 1.5, 1, 1, 3, 4}, 0.35, 0.25, 0, 0},
	{"vocal", "人声", "突出歌声，听清每个字", [10]float64{-2, -2, -1, 1, 3, 4, 3.5, 1.5, 0, -1}, 0, 0, 0.6, 0},
	{"bass", "重低音", "低频下潜，鼓点更震撼", [10]float64{6, 5, 4, 2, 0, 0, 0, 0, 0, 0}, 0.5, 0, 0, 0},
	{"night", "夜间", "高音柔和，音量平稳不吵人", [10]float64{0, 0, 0, 0, 0, 0, -1, -2, -3.5, -5}, 0, 0, 0, 0.6},
}

// customPreset is what the effects are once the listener shaped them.
const customPreset = "custom"

// iconHeadphones is the icon of 按住听原声.
var iconHeadphones = strokeIcon(`<path d="M4 15v-3a8 8 0 0 1 16 0v3"/><path d="M4 15h3v5H5a1 1 0 0 1-1-1z"/><path d="M20 15h-3v5h2a1 1 0 0 0 1-1z"/>`)

func (a *app) openEffects() {
	a.effects.open = true
	a.effects.openSignal().Set(true)
	a.presetSignal().Set(a.settings.EffectsPreset)
	a.redraw()
}

// effectsChanged has what plays shaped as the settings say: heard at once
// once no slider is held, rather than after the second decoded ahead, and
// kept then.
func (a *app) effectsChanged() {
	a.pl.SetEffects(a.currentEffects(), false)
	a.effects.dirty = true
}

// effectsSettle hears and keeps what changed, once nothing is held.
func (a *app) effectsSettle() {
	if !a.effects.dirty || a.effects.held {
		return
	}
	a.effects.dirty = false
	a.pl.SetEffects(a.currentEffects(), true)
	a.settings.save()
}

// usePreset starts from p, turning the effects on.
func (a *app) usePreset(p effectPreset) {
	e := &a.settings.Effects
	e.On, e.Bands, e.Bass, e.Width, e.Vocal, e.Loudness = true, p.bands, p.bass, p.width, p.vocal, p.loud
	a.settings.EffectsPreset = p.id
	a.presetSignal().Set(p.id)
	a.effectsChanged()
	a.effectsSettle()
}

// shaped marks the effects the listener's own, turned on, as the curve or
// a finer control moved.
func (a *app) shaped() {
	a.settings.Effects.On = true
	a.settings.EffectsPreset = customPreset
	a.presetSignal().Set(customPreset)
	a.effectsChanged()
}

// presetLabel names the preset the effects are at.
func (a *app) presetLabel() string {
	for _, p := range effectPresets {
		if p.id == a.settings.EffectsPreset {
			return p.label
		}
	}
	switch a.settings.EffectsPreset {
	case customPreset:
		return "自定义"
	case smartPreset:
		return "智能音效"
	case moodPreset:
		return "情绪调音"
	}
	return effectPresets[0].label
}

// presetDesc says in a line what the preset the effects are at does: for
// those that choose themselves, what they chose for this song.
func (a *app) presetDesc() string {
	e := a.settings.Effects
	switch {
	case !e.On:
		return "音效已关闭，选一个预设就会打开"
	case a.effects.compare:
		return "正在听原声，松开恢复"
	}
	for _, p := range effectPresets {
		if p.id == a.settings.EffectsPreset {
			return p.desc
		}
	}
	switch a.settings.EffectsPreset {
	case smartPreset:
		if a.auto.note != "" {
			return a.auto.note + " · 每首歌自动挑选，切歌时平滑过渡"
		}
		return "按网易云的曲风，每首歌自动挑选最合适的预设"
	case moodPreset:
		if a.auto.note != "" {
			return a.auto.note
		}
		return "读取歌曲的情绪标签和歌词，按情绪调音"
	}
	return "拖动曲线上的点调整，双击归零"
}

// effectsFollowAuto shows, while the effects choose themselves, what they
// chose: the curve and the finer controls are where the song's are, so
// that moving one goes on from there.
func (a *app) effectsFollowAuto() {
	if a.effects.held || !a.autoOn() || a.auto.fx == nil {
		return
	}
	e, fx := &a.settings.Effects, a.auto.fx
	e.Bands, e.Bass, e.Treble, e.Width, e.Depth, e.Vocal, e.Loudness = fx.Bands, fx.Bass, fx.Treble, fx.Width, fx.Depth, fx.Vocal, fx.Loudness
}

// effectsDialog is the pane of the effects: the presets down the left, and
// on the right the curve, the finer controls, the space and the room.
func (a *app) effectsDialog() {
	v := &a.effects
	open := v.openSignal()
	ui.Effect(func() { v.open = open.Get() })
	ui.Watch(open.Get, func(o, _ bool) {
		if !o && v.compare {
			a.effectsCompare(false)
		}
	})
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		ink := a.inkOn(false)
		e := &a.settings.Effects
		c := ui.Current()
		v.held = false
		a.effectsFollowAuto()
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.35)))
		panel.Style(style.Width(func() float32 { return min(760, c.Size().Get().Width-80) }), style.MaxHeight(func() float32 { return c.Size().Get().Height - 56 }), style.TextColor(ink.text),
			style.Enter(style.Opacity(0), style.Scale(0.97)), style.Exit(style.Opacity(0)),
			ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: motionPane}))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			ui.Row().Style(style.Padding(20, 20, 12, 28), style.Gap(14), style.Align(style.Center)).Children(func() {
				ui.Text("音效").Style(style.FontSize(20), style.FontWeight(700), style.Grow(1))
				effectsOn := ui.NewSignal(e.On)
				ui.Watch(effectsOn.Get, func(on bool, _ bool) {
					if e.On == on {
						return
					}
					e.On = on
					a.effectsChanged()
					a.effectsSettle()
				})
				ui.Watch(a.presetSignal().Get, func(string, string) {
					if effectsOn.Peek() != e.On {
						effectsOn.Set(e.On)
					}
				})
				settingSwitch(effectsOn).Label("开启音效")
				iconButton(iconX, 16, ink.muted, "关闭").OnClick(func() {
					open.Set(false)
				})
			})
			ui.ScrollView().Key("effects-scroll").Style(style.Shrink(1), style.MinHeight(0), style.Padding(4, 28, 26, 28)).Children(func() {
				ui.Row().Style(style.Align(style.Stretch)).Children(func() {
					a.effectsRail(ink)
					ui.Box().Style(style.Width(1), style.NoShrink(true), style.Background(ink.line), style.Margin(0, 24, 0, 22))
					ui.Column().Key("fx-main").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						a.effectsNow(ink)
						a.equalizer(ink)
						a.effectsFine(ink)
						ui.Box().Style(style.Height(1), style.Background(ink.line), style.Margin(16, 0, 10, 0))
						a.effectsSpace(ink)
					})
				})
			})
		})
	})
}

// effectsCompare turns the effects off while 按住听原声 is held, and back
// as it lets go, heard at once either way.
func (a *app) effectsCompare(held bool) {
	if a.effects.compare == held {
		return
	}
	a.effects.compare = held
	a.compareSignal().Set(held)
	fx := a.currentEffects()
	if held {
		fx.On = false
	}
	a.pl.SetEffects(fx, true)
	a.redraw()
}

// railHeading is a group's name in the presets' rail.
func railHeading(ink paneInk, title string, top float32) {
	ui.Text(title).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(ink.faint), style.Margin(top, 0, 6, 10))
}

// effectsRail is the presets down the left: those that choose themselves,
// those of a kind of music, each drawn as its curve, and the listener's own.
func (a *app) effectsRail(ink paneInk) {
	ui.Column().Key("fx-rail").Style(style.Width(176), style.NoShrink(true), style.Gap(2)).Children(func() {
		ui.DynamicOn(a.presetSignal().Get, func(id string) {
			railHeading(ink, "自动", 2)
			for _, m := range []struct {
				id, label string
				icon      *ui.SVG
			}{{smartPreset, "智能音效", iconWand}, {moodPreset, "情绪调音", iconHeart}} {
				icon := m.icon
				a.railItem("auto-"+m.id, m.label, id == m.id, func(col style.Color) {
					ui.Box().Style(style.Width(30), style.Height(16), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(icon).Style(style.Width(15), style.Height(15), style.TextColor(col))
					})
				}, func() {
					a.useAuto(m.id)
				})
			}
			railHeading(ink, "风格", 14)
			for i := range effectPresets {
				p := &effectPresets[i]
				a.railItem("preset-"+p.id, p.label, id == p.id, func(col style.Color) {
					bands := p.bands
					ui.Box().Style(style.Width(30), style.Height(16), style.NoShrink(true)).Draw(func(pt *ui.Painter, r ui.Rect) { drawShape(pt, r, bands, col) })
				}, func() {
					a.usePreset(*p)
				})
			}
			ui.Box().Style(style.Height(1), style.Background(ink.line), style.Margin(8, 10, 8, 10))
			a.railItem("preset-custom", "自定义", id == customPreset, func(col style.Color) {
				ui.Box().Style(style.Width(30), style.Height(16), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) { drawFaders(p, r, col) })
			}, func() {
				if id != customPreset {
					// From where the sound is now.
					a.shaped()
				}
			})
		})
	})
}

// railItem is a preset in the rail: its glyph and its name, on a quiet fill
// while it is chosen, the glyph in the accent while the effects are on. It
// reports a click.
func (a *app) railItem(key, label string, chosen bool, glyph func(col style.Color), onClick func()) {
	ink := a.inkOn(false)
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Start), style.Height(32), style.Radius(8), style.Padding(0, 10, 0, 10), style.Gap(10),
		style.Pressed(style.Scale(0.98)), ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: ui.Snappy})).
		FocusRing(false).Label(label).OnClick(onClick)
	bg := style.Transparent
	text, weight := ink.muted, 400
	col := ink.faint
	switch {
	case chosen:
		bg, text, weight, col = ink.hover, ink.text, 600, ink.muted
		if a.settings.Effects.On {
			col = a.pal.accent
		}
	default:
		b.Style(style.Hover(style.Background(ink.text.Alpha(0.035))))
	}
	b.Style(style.Background(bg))
	b.Children(func() {
		glyph(col)
		ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(style.Weight(weight)), style.TextColor(text), style.SingleLine(true))
	})
}

// effectsNow is what the effects are at: the preset's name, what it does,
// and 按住听原声.
func (a *app) effectsNow(ink paneInk) {
	e := &a.settings.Effects
	preset := a.presetSignal()
	compare := a.compareSignal()
	label := ui.NewMemo(func() string {
		preset.Get()
		return a.presetLabel()
	})
	desc := ui.NewMemo(func() string {
		preset.Get()
		compare.Get()
		return a.presetDesc()
	})
	on := ui.NewMemo(func() bool {
		preset.Get()
		return e.On
	})
	ui.Row().Style(style.Align(style.Start), style.Gap(12)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(label).Style(style.FontSize(19), style.FontWeight(600), style.TextColor(func() style.Color {
				if !on.Get() {
					return ink.muted
				}
				return ink.text
			}), style.SingleLine(true))
			ui.Text(desc).Style(style.FontSize(12.5), style.TextColor(ink.muted), style.MaxLines(2), style.LineHeight(1.4))
		})
		b := ui.ButtonBase().Key("fx-compare").Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Height(28), style.Padding(0, 12, 0, 12), style.Gap(6), style.Radius(999), style.NoShrink(true)).
			FocusRing(false).Label("按住听原声").Disabled(func() bool { return !on.Get() })
		b.Style(style.Background(style.Transparent), style.Hover(style.Background(ink.hover)), style.Pressed(style.Background(ink.press)),
			style.BorderWidth(0.5), style.BorderColor(ink.line), style.TextColor(ink.muted),
			ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
		b.Style(style.Opacity(func() float32 {
			if !on.Get() {
				return 0.5
			}
			return 1
		}))
		b.Children(func() {
			ui.Icon(iconHeadphones).Style(style.Width(14), style.Height(14))
			ui.Text("按住听原声").Style(style.FontSize(12.5), style.SingleLine(true))
		})
		b.OnPress(func(down bool) { a.effectsCompare(down && e.On) })
	})
}

// eqHeight is how tall the equalizer's bands run.
const eqHeight = 128

// knobEQ is the size of a band's point on the curve.
const knobEQ = 10

// equalizer is the ten bands as one curve, filled to the zero line, a
// point on it for each band to drag up or down. Held to hear the sound as it
// was, it lies flat.
func (a *app) equalizer(ink paneInk) {
	e := &a.settings.Effects
	live := e.On && !a.effects.compare
	color := ink.faint
	if live {
		color = a.pal.accent
	}
	fill, _ := a.cardColors()
	box := ui.Column().Key("eq").Style(style.Margin(14, 0, 0, 0), style.Padding(22, 8, 10, 8), style.Radius(14), style.Background(fill))
	box.Children(func() {
		row := ui.Row().Key("eq-bands").Style(style.Align(style.Stretch))
		var bands [10]*ui.Signal[float64]
		for i := range e.Bands {
			i := i
			bands[i] = ui.NewSignal(e.Bands[i])
			ui.Watch(bands[i].Get, func(g float64, _ float64) {
				if e.Bands[i] == g {
					// A preset put it here.
					return
				}
				e.Bands[i] = g
				a.shaped()
			})
		}
		ui.Watch(a.presetSignal().Get, func(string, string) {
			for i := range bands {
				if g := e.Bands[i]; g != bands[i].Peek() {
					bands[i].Set(g)
				}
			}
		})
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			flat := a.effects.compare
			top := r.Y + knobEQ/2
			span := float32(eqHeight - knobEQ)
			yOf := func(g float32) float32 { return top + span*(1-(g+player.EffectRange)/(2*player.EffectRange)) }
			for _, g := range []float32{12, 6, -6, -12} {
				p.Fill(ui.Rect{X: r.X + 10, Y: yOf(g) - 0.5, W: r.W - 20, H: 1}, ink.text.Alpha(0.04), 0)
			}
			zero := yOf(0)
			p.Fill(ui.Rect{X: r.X + 10, Y: zero - 0.5, W: r.W - 20, H: 1}, ink.text.Alpha(0.1), 0)
			col := r.W / float32(len(bands))
			pts := make([]ui.Point, len(bands))
			for i, g := range bands {
				v := g.Peek()
				if flat {
					v = 0
				}
				pts[i] = ui.Point{X: r.X + col*(float32(i)+0.5), Y: yOf(float32(v))}
			}
			area := (&ui.Path{}).MoveTo(pts[0].X, zero).LineTo(pts[0].X, pts[0].Y)
			curveThrough(area, pts)
			area.LineTo(pts[len(pts)-1].X, zero).Close()
			p.FillPath(area, color.Alpha(0.1))
			p.StrokePath(curveThrough((&ui.Path{}).MoveTo(pts[0].X, pts[0].Y), pts), 2, color)
		})
		// The curve reads the bands as it paints: paint it again as they move.
		ui.Effect(func() {
			for _, g := range bands {
				g.Get()
			}
			row.Repaint()
		})
		row.Children(func() {
			for i := range e.Bands {
				ui.Column().Key(i).Style(style.Grow(1), style.Basis(0), style.Align(style.Center), style.Gap(6)).Children(func() {
					a.bandSlider(i, bands[i], color, ink)
					ui.Text(freqLabel(player.EffectBands[i])).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(ink.faint))
				})
			}
		})
	})
}

// curveThrough adds to path, which is at pts[0], a curve through the rest
// of pts, as smooth as Catmull-Rom makes it.
func curveThrough(path *ui.Path, pts []ui.Point) *ui.Path {
	for i := 0; i+1 < len(pts); i++ {
		p0, p1, p2, p3 := pts[max(i-1, 0)], pts[i], pts[i+1], pts[min(i+2, len(pts)-1)]
		path.CubeTo(p1.X+(p2.X-p0.X)/6, p1.Y+(p2.Y-p0.Y)/6, p2.X-(p3.X-p1.X)/6, p2.Y-(p3.Y-p1.Y)/6, p2.X, p2.Y)
	}
	return path
}

// drawShape draws bands small in r, a preset's glyph: its curve, ±7 dB
// to the edges.
func drawShape(p *ui.Painter, r ui.Rect, bands [10]float64, col style.Color) {
	pts := make([]ui.Point, len(bands))
	for i, g := range bands {
		g = max(-7, min(7, g))
		pts[i] = ui.Point{X: r.X + 1 + (r.W-2)*float32(i)/float32(len(bands)-1), Y: r.Y + r.H/2 - float32(g/7)*(r.H/2-1.5)}
	}
	p.StrokePath(curveThrough((&ui.Path{}).MoveTo(pts[0].X, pts[0].Y), pts), 1.5, col)
}

// drawFaders draws three faders small in r, the glyph of 自定义.
func drawFaders(p *ui.Painter, r ui.Rect, col style.Color) {
	for i, at := range []float32{0.35, 0.7, 0.5} {
		x := r.X + r.W*(0.25+0.25*float32(i))
		p.Fill(ui.Rect{X: x - 0.75, Y: r.Y + 1, W: 1.5, H: r.H - 2}, col.Alpha(0.55), 0.75)
		y := r.Y + 1 + (r.H-2)*(1-at)
		p.Fill(ui.Rect{X: x - 3, Y: y - 1.5, W: 6, H: 3}, col, 1.5)
	}
}

// bandSlider is band i, standing up over the curve: up lifts it, down
// cuts it. It shows its point on the curve at g, where the curve is drawn
// now, and its gain above while it is pointed at or held.
func (a *app) bandSlider(i int, val *ui.Signal[float64], color style.Color, ink paneInk) {
	label := freqLabel(player.EffectBands[i]) + "Hz"
	ui.Box().Key("band-box").Children(func() {
		hot := ui.NewSignal(false)
		sl := ui.SliderBase(val, -player.EffectRange, player.EffectRange, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.5}).Key("band").
			Style(style.Width(28), style.Height(eqHeight), style.Padding(knobEQ/2, 0, knobEQ/2, 0), style.Cursor(style.CursorResizeNS)).FocusRing(false).Label(label).
			Tooltip(label + " · 双击归零")
		sl.OnHover(hot.Set)
		sl.OnPress(func(down bool) {
			hot.Set(down)
			a.effects.held = down
			if !down {
				a.effectsSettle()
			}
		})
		sl.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
				val.Set(0)
			}
		})
		tag := ui.AnimateTo(func() float32 {
			if hot.Get() {
				return 1
			}
			return 0
		}, motionHover)
		size := ui.AnimateTo(func() float32 {
			if hot.Get() {
				return knobEQ + 3
			}
			return knobEQ
		}, ui.Snappy)
		sl.Draw(func(p *ui.Painter, r ui.Rect) {
			top, foot := r.Y+knobEQ/2, r.Y+r.H-knobEQ/2
			f := (float32(val.Peek()) + player.EffectRange) / (2 * player.EffectRange)
			y := foot - (foot-top)*f
			sz := size.Peek()
			if k := tag.Peek(); k > 0.01 {
				p.Fill(ui.Rect{X: r.X + r.W/2 - 0.5, Y: top, W: 1, H: foot - top}, ink.text.Alpha(0.06*k), 0.5)
			}
			k := ui.Rect{X: r.X + (r.W-sz)/2, Y: y - sz/2, W: sz, H: sz}
			p.Shadow(k, sz/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.18))
			p.Fill(k, white, sz/2)
			p.Border(k, color, 1.6, sz/2)
		})
		ui.Effect(func() {
			hot.Get()
			tag.Get()
			size.Get()
			val.Get()
			sl.Repaint()
		})
		// The gain, over the column while it is pointed at.
		ui.Text(func() string { return gainLabel(val.Get()) }).Style(style.FontSize(10.5), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(ink.muted), style.SingleLine(true), style.Position(style.Absolute), style.Top(-18), style.Left(0), style.Right(0), style.TextAlign(style.Center),
			style.Opacity(func() float32 { return tag.Get() }))
	})
}

// fineControls are the finer controls: what each moves, its name, what it
// does, and whether it goes down as well as up.
var fineControls = []struct {
	key, label, tip string
	lo              float64
}{
	{"bass", "低音", "低音：向左减弱，向右加强", -1},
	{"treble", "高音", "高音：向左减弱，向右加强", -1},
	{"vocal", "人声", "人声增强：居中的人声更靠前、更清楚，伴奏不受影响", 0},
	{"loud", "响度", "响度均衡：压低过响的段落、抬起轻柔的段落", 0},
	{"depth", "纵深", "环绕深度：声音前后的层次", 0},
	{"width", "声场", "声场宽度：左右声场更开阔", 0},
}

// fineValue is where the finer control of key is.
func fineValue(e *player.Effects, key string) *float64 {
	switch key {
	case "bass":
		return &e.Bass
	case "treble":
		return &e.Treble
	case "vocal":
		return &e.Vocal
	case "loud":
		return &e.Loudness
	case "depth":
		return &e.Depth
	}
	return &e.Width
}

// effectsFine is the finer controls, two by two, and 重置 while any is
// moved.
func (a *app) effectsFine(ink paneInk) {
	e := &a.settings.Effects
	sigs := make([]*ui.Signal[float64], len(fineControls))
	for i := range fineControls {
		sigs[i] = ui.NewSignal(*fineValue(e, fineControls[i].key))
	}
	moved := ui.NewSignal(fineMoved(e))
	ui.Watch(a.presetSignal().Get, func(string, string) {
		for i := range fineControls {
			if v := *fineValue(e, fineControls[i].key); v != sigs[i].Peek() {
				sigs[i].Set(v)
			}
		}
		moved.Set(fineMoved(e))
	})
	ui.Row().Style(style.Align(style.Center), style.Height(22), style.Margin(18, 0, 4, 0)).Children(func() {
		ui.Text("细调").Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(ink.faint), style.Grow(1))
		ui.Show(moved.Get, func() {
			b := ui.ButtonBase().Key("enhance-reset").Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(4), style.Height(22), style.Padding(0, 6, 0, 6), style.Radius(8)).
				FocusRing(false).Label("重置细调")
			b.Style(style.Hover(style.TextColor(ink.text)))
			b.Style(style.TextColor(ink.faint)).Children(func() {
				ui.Icon(iconReload).Style(style.Width(12), style.Height(12))
				ui.Text("重置").Style(style.FontSize(12))
			})
			b.OnClick(func() {
				for _, f := range fineControls {
					*fineValue(e, f.key) = 0
				}
				for i := range sigs {
					sigs[i].Set(0)
				}
				a.shaped()
				moved.Set(false)
			})
		})
	})
	ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(28), style.GapY(2)).Children(func() {
		for i := range fineControls {
			f := &fineControls[i]
			ui.Row().Key(f.key).Style(style.Align(style.Center), style.Gap(12), style.Height(32), style.MinWidth(0)).Children(func() {
				ui.Text(f.label).Style(style.FontSize(13), style.Width(30), style.NoShrink(true), style.SingleLine(true)).Tooltip(f.tip)
				a.effectSlider(f.tip, sigs[i], f.lo, 0, nil, func(x float64) {
					if p := fineValue(e, f.key); *p != x {
						*p = x
						a.shaped()
						moved.Set(fineMoved(e))
					}
				})
			})
		}
	})
}

// fineMoved reports whether any of the finer controls is away from 0.
func fineMoved(e *player.Effects) bool {
	for _, f := range fineControls {
		if *fineValue(e, f.key) != 0 {
			return true
		}
	}
	return false
}

// effectsSpace is the sound placed round the head, how fast it goes round
// in 8D, and the room it plays in: these go with any preset.
func (a *app) effectsSpace(ink paneInk) {
	e := &a.settings.Effects
	label := func(s string) {
		ui.Text(s).Style(style.FontSize(13), style.Width(30), style.NoShrink(true), style.SingleLine(true))
	}
	spatial := []string{"", player.Spatial8D, player.Spatial360}
	at := 0
	for i, id := range spatial {
		if e.Spatial == id {
			at = i
		}
	}
	space := ui.NewSignal(at)
	ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Height(38)).Children(func() {
		label("空间")
		a.segmentedSig(space, []string{"关", "8D 环绕", "360° 环绕"}, func(i int) {
			if e.Spatial == spatial[i] {
				return
			}
			e.Spatial = spatial[i]
			if e.Spatial != "" {
				e.On = true
			}
			a.effectsChanged()
		})
		ui.Spacer()
		ui.Text("戴耳机效果最好").Style(style.FontSize(12), style.TextColor(ink.faint), style.SingleLine(true))
	})
	ui.Show(func() bool { return space.Get() == 1 }, func() {
		orbit := ui.NewSignal(e.Orbit)
		period := ui.NewMemo(func() string { return fmt.Sprintf("约 %.0f 秒一圈", 16-12*orbit.Get()) })
		ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Height(34)).Children(func() {
			ui.Text("转速").Style(style.FontSize(13), style.Width(30), style.NoShrink(true), style.TextColor(ink.muted), style.SingleLine(true))
			a.effectSlider("转速", orbit, 0, 200, period.Get, func(x float64) {
				if e.Orbit == x {
					return
				}
				e.Orbit = x
				a.effectsChanged()
			})
		})
	})
	room := 0
	labels := make([]string, len(player.Rooms))
	for i, r := range player.Rooms {
		labels[i] = r.Label
		if r.ID == e.Room {
			room = i
		}
	}
	place := ui.NewSignal(room)
	ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Height(38), style.Margin(6, 0, 0, 0)).Children(func() {
		label("环境")
		a.segmentedSig(place, labels, func(i int) {
			if e.Room == player.Rooms[i].ID {
				return
			}
			e.Room = player.Rooms[i].ID
			if e.Room != "" {
				e.On = true
			}
			a.effectsChanged()
		})
	})
}

// useAuto has the effects choose themselves for each song, by id: by
// genre, or by mood.
func (a *app) useAuto(id string) {
	a.settings.Effects.On = true
	a.settings.EffectsPreset = id
	a.presetSignal().Set(id)
	a.auto.song, a.auto.fx, a.auto.note = 0, nil, ""
	a.autoFollow()
	a.effectsChanged()
}

// effectSlider is the slider of an effect, from lo, -1 or 0, to 1, and how
// much beside it, or note if one is given: one that goes down and up fills
// from its middle, and a double click puts it back to 0. It is width wide,
// or as wide as there is room for at 0; changed is called as it moves.
func (a *app) effectSlider(label string, val *ui.Signal[float64], lo float64, width float32, note func() string, changed func(float64)) {
	ink := a.inkOn(false)
	row := ui.Row().Key(label).Style(style.Gap(10), style.Align(style.Center))
	if width == 0 {
		row.Style(style.Grow(1), style.Shrink(1), style.MinWidth(0))
	}
	row.Children(func() {
		ui.Watch(val.Get, func(x float64, _ float64) { changed(x) })
		hot := ui.NewSignal(false)
		sl := ui.SliderBase(val, lo, 1, ui.SliderOptions{Step: 0.01}).Key("slider").Style(style.Height(22), style.Cursor(style.CursorPointer)).FocusRing(false).Label(label)
		if width == 0 {
			sl.Style(style.Grow(1), style.Shrink(1), style.MinWidth(60))
		} else {
			sl.Style(style.Width(width))
		}
		sl.OnHover(hot.Set)
		sl.OnPress(func(down bool) {
			hot.Set(down)
			a.effects.held = down
			if !down {
				a.effectsSettle()
			}
		})
		sl.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
				val.Set(0)
			}
		})
		thick := ui.AnimateTo(func() float32 {
			if hot.Get() {
				return 4
			}
			return 3
		}, ui.Snappy)
		accent := ink.faint
		if a.settings.Effects.On {
			accent = a.pal.accent
		}
		sl.Draw(func(p *ui.Painter, r ui.Rect) {
			const knob = 14
			th := thick.Peek()
			at, from := float32((val.Peek()-lo)/(1-lo)), float32(-lo/(1-lo))
			y := r.Y + (r.H-th)/2
			span := r.W - knob
			x := func(f float32) float32 { return r.X + knob/2 + span*f }
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: th}, ink.press, th/2)
			if lo < 0 {
				// The middle, where it does nothing.
				p.Fill(ui.Rect{X: x(from) - 0.5, Y: y - 3, W: 1, H: th + 6}, ink.faint, 0)
			}
			a0, a1 := min(x(from), x(at)), max(x(from), x(at))
			p.Fill(ui.Rect{X: a0, Y: y, W: max(a1-a0, 0.1), H: th}, accent, th/2)
			k := ui.Rect{X: x(at) - knob/2, Y: r.Y + (r.H-knob)/2, W: knob, H: knob}
			p.Shadow(k, knob/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.25))
			p.Fill(k, white, knob/2)
		})
		ui.Effect(func() {
			hot.Get()
			thick.Get()
			val.Get()
			sl.Repaint()
		})
		if note != nil {
			ui.Text(note).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(ink.faint), style.SingleLine(true))
			return
		}
		ui.Text(func() string { return effectAmount(val.Get(), lo) }).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(ink.faint), style.Width(38), style.NoShrink(true), style.TextAlign(style.End))
	})
}

// effectAmount says how much of an effect from lo there is: 0, 40%, +15%.
func effectAmount(v, lo float64) string {
	n := int(math.Round(math.Abs(v) * 100))
	switch {
	case n == 0:
		return "0"
	case lo >= 0:
		return strconv.Itoa(n) + "%"
	case v > 0:
		return "+" + strconv.Itoa(n) + "%"
	}
	return "−" + strconv.Itoa(n) + "%"
}

// gainLabel says a band's gain: +3, -2.5, 0.
func gainLabel(g float64) string {
	switch {
	case g == 0:
		return "0"
	case g == float64(int(g)):
		return fmt.Sprintf("%+d", int(g))
	}
	return fmt.Sprintf("%+.1f", g)
}

// freqLabel says a band's frequency: 31, 1k, 16k.
func freqLabel(f float64) string {
	if f >= 1000 {
		return strconv.Itoa(int(f/1000)) + "k"
	}
	return strconv.Itoa(int(f))
}

// effectsNote is what the menu says of the effects beside their name.
func (a *app) effectsNote() string {
	if !a.settings.Effects.On {
		return "关闭"
	}
	return a.presetLabel()
}
