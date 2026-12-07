package app

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The home page's sections under the calendar are the listener's to
// order, and to hide (#228): 今日为你推荐, 私人雷达, 官方榜单 and 推荐歌单.
// They are changed in the settings (首页与侧栏 → 首页 → 首页模块), as the
// sidebar's contents are. One shows at least.

// A homeSection is a section of the home page.
type homeSection struct {
	id, label string
	icon      *ui.SVG
}

// homeSections are the sections, in the order the page has them unless the
// listener chose another.
var homeSections = []homeSection{
	{id: "daily", label: "今日为你推荐", icon: iconSparkles},
	{id: "radar", label: "私人雷达", icon: iconRadar},
	{id: "charts", label: "官方榜单", icon: iconCharts},
	{id: "playlists", label: "推荐歌单", icon: iconNote},
}

// homeSectionOf returns the section of id.
func homeSectionOf(id string) (homeSection, bool) {
	for _, s := range homeSections {
		if s.id == id {
			return s, true
		}
	}
	return homeSection{}, false
}

// homeOrder returns the ids of all the sections in the order the listener
// chose, those unknown dropped and those it never knew of (added since)
// where they come by default, after the one before them.
func (s settings) homeOrder() []string {
	var out []string
	for _, id := range s.HomeOrder {
		if _, ok := homeSectionOf(id); ok && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for i, sec := range homeSections {
		if slices.Contains(out, sec.id) {
			continue
		}
		at := 0
		if i > 0 {
			at = slices.Index(out, homeSections[i-1].id) + 1
		}
		out = slices.Insert(out, at, sec.id)
	}
	return out
}

// homeOn reports whether the home page shows id: all show when the
// settings would hide every one.
func (s settings) homeOn(id string) bool {
	if !slices.Contains(s.HomeHidden, id) {
		return true
	}
	for _, sec := range homeSections {
		if !slices.Contains(s.HomeHidden, sec.id) {
			return false
		}
	}
	return true
}

// homeShown is how many sections the page shows.
func (s settings) homeShown() int {
	n := 0
	for _, sec := range homeSections {
		if s.homeOn(sec.id) {
			n++
		}
	}
	return n
}

// homeDefault reports whether the sections are as they were at first.
func (s settings) homeDefault() bool {
	for i, id := range s.homeOrder() {
		if id != homeSections[i].id || !s.homeOn(id) {
			return false
		}
	}
	return true
}

// setHomeShown shows id on the home page, or hides it: never the last one.
func (a *app) setHomeShown(id string, on bool) {
	s := &a.settings
	if !on && s.homeOn(id) && s.homeShown() <= 1 {
		return
	}
	s.HomeHidden = slices.DeleteFunc(slices.Clone(s.HomeHidden), func(x string) bool { return x == id })
	if !on {
		s.HomeHidden = append(s.HomeHidden, id)
	}
	a.changed()
}

// homeReorder keeps shown, the ids of the sections shown, as their order,
// those hidden where they were.
func (a *app) homeReorder(shown []string) {
	order := a.settings.homeOrder()
	k := 0
	for i, id := range order {
		if a.settings.homeOn(id) && k < len(shown) {
			order[i] = shown[k]
			k++
		}
	}
	a.settings.HomeOrder = order
	a.changed()
}

// resetHome puts the sections back as they were at first.
func (a *app) resetHome() {
	a.settings.HomeOrder, a.settings.HomeHidden = nil, nil
	a.changed()
}

// homeSummary names what the home page shows: its sections in order, and
// how many are hidden.
func (a *app) homeSummary() string {
	var shown []string
	hidden := 0
	for _, id := range a.settings.homeOrder() {
		sec, _ := homeSectionOf(id)
		if a.settings.homeOn(id) {
			shown = append(shown, sec.label)
		} else {
			hidden++
		}
	}
	text := strings.Join(shown, "、")
	if hidden > 0 {
		text += "（隐藏了 " + strconv.Itoa(hidden) + " 个）"
	}
	return text
}

// homeSettings is the sections' row in the settings, whose button opens
// the list of them under it, as the sidebar's does.
func (a *app) homeSettings(k *settingsKit) {
	c := k.c
	open := a.homeDrawer
	label := "管理"
	if open {
		label = "收起"
	}
	k.opens("home-manage", label+"首页模块", "首页模块", a.homeSummary(), open, func() { a.homeDrawer = !open })
	if k.probe {
		return
	}
	drawer(c, "home-drawer", open, func() {
		ui.Box().Style(style.Padding(0, 20, 16, 20)).Children(func() { a.homeManager(k.ink) })
	})
}

// homeManager is the home page's sections: those shown, in their order,
// each dragged by its row to a new place, the others making room, each
// with a button that hides it but the last; those hidden after, each with
// a button that shows it again; and, changed, a button that puts them
// back as they were. As the sidebar's (sideManager).
func (a *app) homeManager(ink paneInk) {
	s := &a.settings
	var shown, hidden []string
	for _, id := range s.homeOrder() {
		if s.homeOn(id) {
			shown = append(shown, id)
		} else {
			hidden = append(hidden, id)
		}
	}
	caption := func(words string) ui.Element {
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		return ui.Text(words).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(ink.muted), style.Margin(10, 0, 4, 4))
	}
	words := func(sec homeSection) {
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(sec.icon).Style(style.Width(16), style.Height(16), style.TextColor(ink.muted), style.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(ink.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(sec.label).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(ink.text), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))
	}
	const rowH, rowGap = float32(44), float32(6)
	const step = rowH + rowGap
	d := &a.homeSort
	if d.dragging && !slices.Contains(shown, d.id) {
		d.dragging = false
	}
	from, to := -1, -1
	if d.dragging {
		from = slices.Index(shown, d.id)
		to = max(0, min(len(shown)-1, from+int(math.Round(float64(d.dy/step)))))
	}
	slot := func(i int) int {
		switch {
		case from < 0 || i == from:
			return i
		case from < i && i <= to:
			return i - 1
		case to <= i && i < from:
			return i + 1
		}
		return i
	}
	glide := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.15}}
	last := len(shown) <= 1
	row := func(i int, id string) {
		sec, _ := homeSectionOf(id)
		// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		r := ui.Row().Key(id).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(rowH), style.Gap(10), style.Padding(6, 8, 6, 8), style.Radius(14), style.Background(ink.hover), style.Align(style.Center), style.Cursor(style.CursorGrab)).Label("拖动排序 " + sec.label)
		dragged := d.dragging && d.id == id
		// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
		if _, dy, ok := r.Dragged(); ok {
			if !d.dragging || d.id != id {
				*d = sideSort{id: id, dragging: true}
			}
			d.dy += dy
			dragged = true
		}
		// TODO(mygo 1.0): DragEnded() is gone: use .OnDragging(func(bool) { … })
		if _, _, ok := r.DragEnded(); ok && d.dragging && d.id == id {
			if from >= 0 && to != from {
				moved := slices.Delete(slices.Clone(shown), from, from+1)
				moved = slices.Insert(moved, to, id)
				a.homeReorder(moved)
			}
			d.dragging, dragged = false, false
		}
		pose := style.Transform{Y: float32(slot(i)) * step}
		if dragged {
			lo, hi := -float32(i)*step-6, float32(len(shown)-1-i)*step+6
			pose = style.Transform{Y: float32(i)*step + max(lo, min(hi, d.dy)), Scale: 1.02}
			lifted := style.Hex("#ffffff")
			if a.pal.dark {
				lifted = style.Hex("#323238")
			}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
			r.Cursor(style.CursorGrabbing).Shadow(0, 10, 24, -8, style.RGBA(0, 0, 0, 0.35)).Background(lifted)
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			r.AnimatePose(pose, ui.Animation{Spring: ui.SpringOptions{Duration: 70 * time.Millisecond}})
		} else {
			r.AnimatePose(pose, glide)
		}
		r.Children(func() {
			ui.Box().Style(style.Width(14), style.Height(20), style.NoShrink(true)).Draw(func(p *ui.Painter, b ui.Rect) {
				for x := range 2 {
					for y := range 3 {
						p.Fill(ui.Rect{X: b.X + 3 + float32(x)*6, Y: b.Y + 3 + float32(y)*6, W: 2.5, H: 2.5}, ink.faint, 1.25)
					}
				}
			})
			words(sec)
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			hide := iconButton(iconEyeOff, 16, ink.muted, "隐藏 "+sec.label).Disabled(last)
			if last {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				hide.Tooltip("至少保留一个模块").Style(ui.LiveOpacity(0.35))
			}
			hide.OnClick(func() {
				a.setHomeShown(id, false)
			})
		})
	}
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Row().Style(style.Align(style.Center)).Children(func() {
			caption("显示中 · 拖动调整顺序，从上到下就是首页的顺序").Grow(1).Shrink(1).MinWidth(0)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !s.homeDefault() {
				reset := ui.ButtonBase().Key("home-reset").Style(style.Padding(4, 8), style.Radius(8)).FocusRing(false).Label("恢复默认")
				// A text action, in the accent as the settings' are (k.button).
				fg := a.pal.accent
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })


				reset.Style(s.Hover(s.TextColor(fg.Mix(ink.text, 0.25))))
				reset.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				reset.Style(s.Margin(10, 0, 4, 0)).Children(func() {
					// TODO(mygo 1.0): .TextColor(a.pal.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
					ui.Text("恢复默认").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(a.pal.accent))
				})
				reset.OnClick(func() {
					a.resetHome()
				})
			}
		})
		// TODO(mygo 1.0): .Height(float32(len(shown))*step - rowGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("shown").Style(style.Height(float32(len(shown))*step - rowGap)).Children(func() {
			for i, id := range shown {
				if !(d.dragging && d.id == id) {
					row(i, id)
				}
			}
			if from >= 0 {
				row(from, d.id)
			}
		})
		if len(hidden) > 0 {
			caption("已隐藏")
			for _, id := range hidden {
				sec, _ := homeSectionOf(id)
				// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key(id).Style(style.Height(rowH), style.Gap(10), style.Padding(6, 8, 6, 8), style.Radius(14), style.Background(ink.hover), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(14), style.Height(20), style.NoShrink(true))
					words(sec)
					// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
					settingButton(ink, "显示", iconPlus, false, false).Label("显示 " + sec.label).OnClick(func() {
						a.setHomeShown(id, true)
					})
				})
			}
		}
	})
}
