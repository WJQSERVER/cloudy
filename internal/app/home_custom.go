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
	homeRevision.Set(homeRevision.Peek() + 1)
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
	homeRevision.Set(homeRevision.Peek() + 1)
	a.changed()
}

// resetHome puts the sections back as they were at first.
func (a *app) resetHome() {
	a.settings.HomeOrder, a.settings.HomeHidden = nil, nil
	homeRevision.Set(homeRevision.Peek() + 1)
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
	// The drawer follows a signal of its own, seeded from the app's,
	// for the row and the drawer made again as it opens (deckSettings
	// has it so): a plain bool toggled in the click was read once at
	// build, so the row never opened, however often it was clicked.
	if a.homeDrawerSig == nil {
		a.homeDrawerSig = ui.NewSignal(a.homeDrawer)
	}
	open := a.homeDrawerSig
	ui.DynamicOn(open.Get, func(showing bool) {
		label := "管理"
		if showing {
			label = "收起"
		}
		k.opens("home-manage", label+"首页模块", "首页模块", a.homeSummary(), showing, func() {
			a.homeDrawer = !a.homeDrawer
			open.Set(a.homeDrawer)
		})
		if !k.probe {
			drawer("home-drawer", showing, func() {
				ui.Box().Style(style.Padding(0, 20, 16, 20)).Children(func() { a.homeManager(k.ink) })
			})
		}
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
		return ui.Text(words).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(ink.muted), style.Margin(10, 0, 4, 4))
	}
	words := func(sec homeSection) {
		ui.Icon(sec.icon).Style(style.Width(16), style.Height(16), style.TextColor(ink.muted), style.NoShrink(true))
		ui.Text(sec.label).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(ink.text), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))
	}
	const rowH, rowGap = float32(44), float32(6)
	const step = rowH + rowGap
	d := &a.homeSort
	if d.dragging == nil {
		d.dragging, d.dy = ui.NewSignal(false), ui.NewSignal(float32(0))
	}
	// The drag is kept in signals: the row dragged and how far, which every
	// row's place follows as it makes room.
	drag, dragging := d.dy, d.dragging
	dragID := ui.NewSignal("")
	from := func() int {
		if !dragging.Get() {
			return -1
		}
		return slices.Index(shown, dragID.Get())
	}
	to := func() int {
		f := from()
		if f < 0 {
			return -1
		}
		return max(0, min(len(shown)-1, f+int(math.Round(float64(drag.Get()/step)))))
	}
	slot := func(i int) int {
		f, t := from(), to()
		switch {
		case f < 0 || i == f:
			return i
		case f < i && i <= t:
			return i - 1
		case t <= i && i < f:
			return i + 1
		}
		return i
	}
	glide := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.15}}
	last := len(shown) <= 1
	row := func(i int, id string) {
		sec, _ := homeSectionOf(id)
		var pressY float32
		pressed := false
		r := ui.Row().Key(id).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(rowH),
			style.Gap(10), style.Padding(6, 8, 6, 8), style.Radius(14), style.Background(ink.hover),
			style.Align(style.Center), style.Cursor(style.CursorGrab),
			ui.Animate(&ui.Transition{Pose: true, Colors: true, Shadow: true, Animation: glide}),
		).Label("拖动排序 " + sec.label)
		r.Style(style.Dynamic(func() style.Attr {
			if dragging.Get() && dragID.Get() == id {
				lo, hi := -float32(i)*step-6, float32(len(shown)-1-i)*step+6
				lifted := style.Hex("#ffffff")
				if a.pal.dark {
					lifted = style.Hex("#323238")
				}
				y := float32(i)*step + max(lo, min(hi, drag.Get()))
				return style.Of(
					style.Pose(style.Transform{Y: y, Scale: 1.02}), style.ZIndex(1),
					style.Cursor(style.CursorGrabbing), style.Background(lifted),
					style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: -8, Color: style.RGBA(0, 0, 0, 0.35)}),
				)
			}
			return style.Pose(style.Transform{Y: float32(slot(i)) * step})
		}))
		r.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				pressed, pressY = true, ev.Window.Y
			case ui.PointerMove:
				if !pressed {
					return
				}
				dy := ev.Window.Y - pressY
				if !dragging.Get() {
					if abs32(dy) < 4 || dragID.Get() != "" && dragID.Get() != id {
						return
					}
					dragging.Set(true)
					dragID.Set(id)
					d.id = id
				}
				if dragID.Get() == id {
					drag.Set(dy)
				}
			case ui.PointerRelease, ui.PointerCancel:
				pressed = false
				if !dragging.Get() || dragID.Get() != id {
					return
				}
				f, t := from(), to()
				dragging.Set(false)
				drag.Set(0)
				if f >= 0 && t != f {
					moved := slices.Delete(slices.Clone(shown), f, f+1)
					moved = slices.Insert(moved, t, id)
					a.homeReorder(moved)
				}
			}
		})
		r.Children(func() {
			ui.Box().Style(style.Width(14), style.Height(20), style.NoShrink(true)).Draw(func(p *ui.Painter, b ui.Rect) {
				for x := range 2 {
					for y := range 3 {
						p.Fill(ui.Rect{X: b.X + 3 + float32(x)*6, Y: b.Y + 3 + float32(y)*6, W: 2.5, H: 2.5}, ink.faint, 1.25)
					}
				}
			})
			words(sec)
			hide := iconButton(iconEyeOff, 16, ink.muted, "隐藏 "+sec.label).Disabled(last)
			if last {
				hide.Tooltip("至少保留一个模块").Style(ui.LiveOpacity(0.35))
			}
			hide.OnClick(func() {
				a.setHomeShown(id, false)
			})
		})
	}
	ui.Column().Style(style.Gap(6)).Children(func() {
		ui.Row().Style(style.Align(style.Center)).Children(func() {
			caption("显示中 · 拖动调整顺序，从上到下就是首页的顺序").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0))
			ui.Show(func() bool { return !a.settings.homeDefault() }, func() {
				reset := ui.ButtonBase().Key("home-reset").Style(style.Padding(4, 8), style.Radius(8)).FocusRing(false).Label("恢复默认")
				// A text action, in the accent as the settings' are (k.button).
				fg := a.pal.accent
				reset.Style(
					style.Hover(style.TextColor(fg.Mix(ink.text, 0.25))),
					ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}),
					style.Margin(10, 0, 4, 0),
				).Children(func() {
					ui.Text("恢复默认").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(a.pal.accent))
				})
				reset.OnClick(func() {
					a.resetHome()
				})
			})
		})
		ui.Box().Key("shown").Style(style.Height(float32(len(shown))*step - rowGap)).Children(func() {
			for i, id := range shown {
				row(i, id)
			}
		})
		ui.Show(func() bool { return len(hidden) > 0 }, func() {
			caption("已隐藏")
			for _, id := range hidden {
				sec, _ := homeSectionOf(id)
				ui.Row().Key(id).Style(style.Height(rowH), style.Gap(10), style.Padding(6, 8, 6, 8), style.Radius(14), style.Background(ink.hover), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(14), style.Height(20), style.NoShrink(true))
					words(sec)
					settingButton(ink, "显示", iconPlus, false, false).Label("显示 " + sec.label).OnClick(func() {
						a.setHomeShown(id, true)
					})
				})
			}
		})
	})
}
