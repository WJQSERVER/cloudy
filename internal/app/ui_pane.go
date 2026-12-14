package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Panes are what floats over the app: menus, popovers, dialogs, toasts and
// the settings. All take their look from pane, so that they are of one
// material, dark glass or, with settings.GlassPanels off, plain.

// A paneInk holds the colors of what is on a pane.
type paneInk struct {
	text, muted, faint style.Color
	hover, press, line style.Color
}

// inkOn returns the colors for a pane, white where it is dark. onDark is for
// a pane over Now Playing, which is dark whatever the theme.
func (a *app) inkOn(onDark bool) paneInk {
	if onDark || a.pal.dark {
		return paneInk{white, white.Alpha(0.6), white.Alpha(0.42), white.Alpha(0.1), white.Alpha(0.16), white.Alpha(0.1)}
	}
	ink := style.Hex("#1d1d1f")
	return paneInk{ink, ink.Alpha(0.62), ink.Alpha(0.42), ink.Alpha(0.07), ink.Alpha(0.12), ink.Alpha(0.1)}
}

// pane gives e the look of a pane, rounded by radius: a menu's, a
// popover's or a toast's (sceneMenu). Glass lightens what shows through in
// a light theme: a dark pane there takes more of its tint.
func (a *app) pane(e ui.Element, radius float32, onDark bool) ui.Element {
	e.Style(style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: -12, Color: style.RGBA(0, 0, 0, 0.45)}))
	return a.paneSurfaceAt(e, radius, onDark, 0, sceneMenu)
}

// dialogPane is pane for a dialog or the settings (sceneDialog), which may
// be glazed apart from the menus.
func (a *app) dialogPane(e ui.Element, radius float32, onDark bool) ui.Element {
	e.Style(style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: -12, Color: style.RGBA(0, 0, 0, 0.45)}))
	return a.paneSurfaceAt(e, radius, onDark, 0, sceneDialog)
}

// paneGrowing is pane for a pane on its way to its size, whose shorter side
// there is basis: its glass is the one of that size all the way, rather
// than changing, blurring more and more, with each size on the way.
func (a *app) paneGrowing(e ui.Element, radius float32, onDark bool, basis float32) ui.Element {
	e.Style(style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: -12, Color: style.RGBA(0, 0, 0, 0.45)}))
	return a.paneSurfaceAt(e, radius, onDark, basis, sceneMenu)
}

// paneSurface is pane without its shadow, for a pane that casts its own.
func (a *app) paneSurface(e ui.Element, radius float32, onDark bool) ui.Element {
	return a.paneSurfaceAt(e, radius, onDark, 0, sceneMenu)
}

// paneSurfaceAt is paneSurface in the material of a pane whose shorter
// side is basis, if not 0, whatever its size now, glazed as the listener
// chose for its scene: liquid glass, by default, or frosted.
//
// The material is bound live (MaterialFunc, following settingsRev):
// a pane is made once, and a glass choice made while it shows — the
// settings' own glass kind picks, a material preset, the desktop asking
// for opaque — must re-glaze this pane at once. Read once at build, the
// settings pane kept the look it opened with (glass ghosting over a
// plain page, or plain over a glass page) until reopened, and every
// other pane kept its build's too. The plain look is a nil material,
// which paints the Background again (plainPane's), so the switch
// between plain and glass is one binding.
func (a *app) paneSurfaceAt(e ui.Element, radius float32, onDark bool, basis float32, scene glassScene) ui.Element {
	e.Style(style.Radius(radius))
	dark := onDark || a.pal.dark
	// The plain look, for a nil material to fall back to, is a binding
	// of its own, following the same revision: a Style set inside the
	// material binding would re-apply on its own flush, not this paint.
	// So the fill is a func() style.Color reading the settings, and the
	// border follows glass.
	e.Style(style.Background(func() style.Color {
		if a.settingsRev != nil {
			a.settingsRev.Get()
		}
		_ = a.settings.paneKey(scene)
		if !a.settings.glassIn(scene) {
			if onDark || a.pal.dark {
				return style.Hex("#232327")
			}
			return style.Hex("#f6f6f8")
		}
		return style.Transparent
	}), style.BorderWidth(func() float32 {
		if a.settingsRev != nil {
			a.settingsRev.Get()
		}
		_ = a.settings.paneKey(scene)
		if !a.settings.glassIn(scene) {
			return 0.5
		}
		if a.settings.frosted(scene) {
			return 0.5
		}
		return 0
	}), style.BorderColor(func() style.Color {
		if a.settingsRev != nil {
			a.settingsRev.Get()
		}
		_ = a.settings.paneKey(scene)
		switch {
		case !a.settings.glassIn(scene):
			if onDark || a.pal.dark {
				return white.Alpha(0.12)
			}
			return style.RGBA(0, 0, 0, 0.12)
		case a.pal.dark:
			return white.Alpha(0.14)
		case onDark:
			return white.Alpha(0.14)
		}
		return style.RGBA(0, 0, 0, 0.1)
	}))
	e.MaterialFunc(func() ui.Material {
		if a.settingsRev != nil {
			a.settingsRev.Get()
		}
		_ = a.settings.paneKey(scene)
		switch {
		case !a.settings.glassIn(scene):
			return nil
		case !a.settings.frosted(scene):
			return a.paneGlass(dark, basis, scene)
		}
		switch {
		case a.pal.dark:
			return glass.Glass{Tint: style.RGBA(14, 14, 18, 0.62), Basis: basis}
		case onDark:
			return glass.Glass{Tint: style.RGBA(14, 14, 18, 0.86), Basis: basis}
		}
		return glass.Glass{Tint: style.RGBA(250, 250, 252, 0.58), Basis: basis}
	})
	return e
}

// frostPane glazes e in frosted glass, the glass plugin's, tinted for the
// words on it to read over anything. Kept for callers that paint a frosted
// pane once (paneSurfaceAt binds its own now, live).
func (a *app) frostPane(e ui.Element, onDark bool, basis float32) ui.Element {
	switch {
	case a.pal.dark:
		return e.Material(glass.Glass{Tint: style.RGBA(14, 14, 18, 0.62), Basis: basis}).Style(style.BorderWidth(0.5), style.BorderColor(white.Alpha(0.14)))
	case onDark:
		return e.Material(glass.Glass{Tint: style.RGBA(14, 14, 18, 0.86), Basis: basis}).Style(style.BorderWidth(0.5), style.BorderColor(white.Alpha(0.14)))
	}
	return e.Material(glass.Glass{Tint: style.RGBA(250, 250, 252, 0.58), Basis: basis}).Style(style.BorderWidth(0.5), style.BorderColor(style.RGBA(0, 0, 0, 0.1)))
}

// A menuAction is a row of a menu: what it does, or more rows it opens.
type menuAction struct {
	label string // what it says, in full
	// title and note say it in two parts where there is room for them: the
	// name of what it opens, and what kind of thing that is.
	title, note string
	icon        *ui.SVG
	checked     bool
	tag         string // the membership it needs, marked as NetEase marks it: "VIP" or "SVIP"
	// locked, if set, says why it cannot be chosen: it shows dimmed, and a
	// press says so, keeping the menu open.
	locked string
	danger bool // it deletes: red under the pointer
	do     func()
	sub    [][]menuAction
	// key tells the row apart from others of the same label, as two of the
	// listener's playlists of one name (#365); nil, its label does.
	key any
	// pictured shows cover in place of its icon, or a cover's place while
	// it has none: a playlist's, for the listener to know it by more than
	// its name (viewers' ask, 2026-12-05).
	pictured bool
	cover    string
}

// TODO(mygo 1.0): ui.Element is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// paneMenu is the menu open, one at a time, in a pane of its own over all:
// behind a button, or where the pointer pressed.
type paneMenu struct {
	open     bool
	x, y     float32
	up       float32 // what it rises from, where there is no room below y
	onDark   bool
	groups   [][]menuAction
	head     func(ink paneInk)
	sub      *menuAction // what shows in place of groups, if anything
	anchor   ui.Element  // the control it opens under, for a window that changes size
	anchored bool
	closedAt time.Time  // when a press outside closed it
	query    string     // what a long list in it is searched for
	at       ui.Rect    // where it showed, which it goes from as it closes
	from     ui.Rect    // what it grows out of: its button, or a little of itself round the pointer
	fromR    float32    // the corner radius of from
	source   uint64     // the element pressed for it with the secondary button, which keeps its hover
	src      ui.Element // that element, to close the menu once it moves, as its list scrolls
	srcAt    ui.Rect    // where it was laid out as the menu opened
	natural  float32    // how tall the page showing is, laid out, for the pane to ease to as pages change
	rise     bool       // it opened upward from up, chosen as it opened
	page     string     // the page showing: "" the menu, else the label of its sub
	pageAt   time.Time  // when page came, for the page coming in to wait for the one going
}

// menuSearchFrom is how many rows a menu's list has for a search over it:
// the playlists to add a song to, say.
const menuSearchFrom = 9

// menuSearchHeight is how tall the search of a long list is.
const menuSearchHeight = 40

// listed is the list of m that shows: its groups, or those of its sub.
func (m *paneMenu) listed() [][]menuAction {
	if m.sub != nil {
		return m.sub.sub
	}
	return m.groups
}

// searchable reports whether m's list is long enough for a search.
func (m *paneMenu) searchable() bool {
	n := 0
	for _, g := range m.listed() {
		n += len(g)
	}
	return n >= menuSearchFrom
}

// matching keeps of groups the actions whose names have q, and the groups
// with any left.
func matching(groups [][]menuAction, q string) [][]menuAction {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return groups
	}
	var out [][]menuAction
	for _, g := range groups {
		var kept []menuAction
		for _, act := range g {
			name := act.title
			if name == "" {
				name = act.label
			}
			if strings.Contains(strings.ToLower(name+" "+act.note), q) {
				kept = append(kept, act)
			}
		}
		if len(kept) > 0 {
			out = append(out, kept)
		}
	}
	return out
}

// menuWidth is how wide a menu is; the heights are what its rows take, to
// place it before it is built.
const (
	menuWidth      = 268
	menuRowHeight  = 39
	menuLineHeight = 9
	menuHeadHeight = 66
	menuListHeight = 300
	menuTallest    = 520 // the most a menu's own groups take before they scroll
)

// menuRows is how tall groups are in a menu.
func menuRows(groups [][]menuAction) float32 {
	h := float32(0)
	for i, g := range groups {
		if i > 0 {
			h += menuLineHeight
		}
		h += float32(len(g)) * menuRowHeight
	}
	return h
}

// height returns how tall m shows in a window winH tall.
func (m *paneMenu) height(winH float32) float32 {
	search := float32(0)
	if m.searchable() {
		search = menuSearchHeight
	}
	if m.sub != nil {
		return 12 + menuRowHeight + menuLineHeight + search + min(menuRows(m.sub.sub), menuListHeight)
	}
	return m.chrome() + search + min(menuRows(m.groups), m.room(winH))
}

// chrome is how tall a menu is around its groups: its padding, and its head
// if it has one.
func (m *paneMenu) chrome() float32 {
	h := float32(12)
	if m.head != nil {
		h += menuHeadHeight
	}
	return h
}

// room is how tall the groups of m may be before they scroll: a long menu,
// such as the playlists to add a song to, keeps in the window.
func (m *paneMenu) room(winH float32) float32 {
	room := winH - 16 - m.chrome()
	if m.searchable() {
		room -= menuSearchHeight
	}
	return max(min(room, menuTallest), 3*menuRowHeight)
}

// frozenSize is the window size content is frozen at while a menu
// is open, so the element it anchored to is not made again under
// it on a resize (its handle would go stale and the menu would
// stay where it opened); layouts still move it, and the menu
// follows. Read in a DynamicOn key, it tracks the menu's own signal.
func (a *app) frozenSize() (ui.Size, bool) {
	if menuOpen.Get() && a.menuFrozen != nil {
		return *a.menuFrozen, true
	}
	return ui.Size{}, false
}

// openMenu opens a menu at x, y, rising from up where there is no room below.
func (a *app) openMenu(x, y, up float32, onDark bool, groups [][]menuAction, head func(ink paneInk)) {
	if a.mainC != nil {
		sz := a.mainC.Size().Get()
		a.menuFrozen = &sz
	}
	// Grown out of a little box at the press, unless its button is known.
	a.menu = paneMenu{open: true, x: x, y: y, up: up, onDark: onDark, groups: groups, head: head,
		from: ui.Rect{X: x - 10, Y: y - 10, W: 20, H: 20}, fromR: 10}
	menuSub.Set(nil)
	menuQuery.Set("")
	menuOpen.Set(true)
	menuRev.Set(menuRev.Get() + 1)
	a.redraw()
}

// menuBelow opens a menu under b, a button, unless the press on b just closed
// it: a click on a button of an open menu closes it, as a press outside it.
func (a *app) menuBelow(b ui.Element, onDark bool, groups [][]menuAction, head func(ink paneInk)) {
	if ui.Current().Now().Sub(a.menu.closedAt) < 300*time.Millisecond {
		return
	}
	r := b.Bounds()
	a.openMenu(r.X, r.Y+r.H+8, r.Y-8, onDark, groups, head)
	// It grows out of its button, and back into it.
	a.menu.from, a.menu.fromR = r, min(r.H/2, 14)
	b.Ref(&a.menu.anchor)
	a.menu.anchored = true
}

// contextMenu opens a menu where the secondary button presses el.
func (a *app) contextMenu(el ui.Element, onDark bool, groups func() [][]menuAction, head func(ink paneInk)) {
	if a.menu.open && a.menu.source != 0 && a.menu.source == el.ID() {
		el.Ref(&a.menu.src) // kept, to find it where it is now
	}
	// OnPointer chains (two handlers run the last given first), so a row
	// made again under a rebuild stacking another onto the element it
	// reuses would run this one once per rebuild — and every run after
	// the first reads "menu open" and dismisses what the first opened,
	// so the menu would not show at all. Guarded per element: set once,
	// and the handler reads groups and head fresh at the press, so a row
	// remade with another song still opens for that song. The menuCtx
	// map lives with the app's other per-element state (segFocus).
	if a.menuCtx == nil {
		a.menuCtx = map[uint64]bool{}
	}
	if a.menuCtx[el.ID()] {
		return
	}
	a.menuCtx[el.ID()] = true
	// The element goes with its row or page: its guard goes with it,
	// or the map kept one entry per element ever made.
	id := el.ID()
	ui.OnCleanup(func() { delete(a.menuCtx, id) })
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 1 {
			return
		}
		// A second right click closes the menu open, wherever it lands, rather
		// than open another (1.3.12, the user's ask): the press closed it as a
		// press outside, just now, or it is still open, its overlay built later.
		if a.menu.open || ui.Current().Now().Sub(a.menu.closedAt) < 300*time.Millisecond {
			a.dismissMenu()
			return
		}
		r := el.Bounds()
		a.openMenu(r.X+ev.X, r.Y+ev.Y, r.Y+ev.Y, onDark, groups(), head)
		a.menu.source = el.ID()
		el.Ref(&a.menu.src)
	})
}

// menuOpen is whether the menu shows, and menuSub the submenu shown in place
// of its groups: the menu's own signals, app.menu holding the same for the
// code reading it as a value.
var (
	menuOpen = ui.NewSignal(false)
	menuSub  = ui.NewSignal[*menuAction](nil)
	// menuRev counts the menus opened: one opened in place of another, while
	// the first is still shown, is made anew by it.
	menuRev = ui.NewSignal(0)
)

// menuQuery is what a long menu's list is searched for: the search field's
// signal, shared by the pages of the menu open.
var menuQuery = ui.NewSignal("")

// closeMenu puts the menu away.
func (a *app) closeMenu() {
	a.menu.open = false
	menuOpen.Set(false)
	// The frozen size goes with the menu: while it stands, the content
	// under the menu is laid out at the size it opened at (frozenSize),
	// and a resize during the closing fade would otherwise never be
	// picked up, leaving the page at the old size until the next open.
	a.menuFrozen = nil
	// Kept a moment, to fold back into what opened it.
	if a.menuClosing != nil && a.motion != motionOff {
		a.menuClosing.Set(true)
		ui.Current().After(300*time.Millisecond, func() { a.menuClosing.Set(false) })
	}
}

// dismissMenu puts the menu away as a press outside it, Escape or its
// source moving away did: stamped, so the press that dismissed it does
// not open a menu again at once (menuBelow, contextMenu). A menu put
// away by choosing from it is not stamped, and may be asked for again
// straight away.
func (a *app) dismissMenu() {
	a.menu.closedAt = ui.Current().Now()
	a.closeMenu()
}

// menuShow is what the menu open is made of: rebuilt as any of it changes,
// while the growth's own animation moves it without a rebuild. The search
// text is not part of the key: it rebuilds only the list inside the pane
// (the Dynamic there follows menuQuery), so typing in the search keeps
// the focus and the scroll the rebuild would otherwise reset.
type menuShow struct {
	open bool
	sub  *menuAction
	w, h float32
	rev  int
}

// menuOverlay builds the menu open, if one is: over the button that opened
// it, or the pointer.
func (a *app) menuOverlay() {
	m := &a.menu
	size := ui.Current().Size()
	// Shown while it goes too: the closing fade is the growth's.
	ui.Show(func() bool { return menuOpen.Get() || a.menuClosing != nil && a.menuClosing.Get() }, func() {
		ui.Overlay(func() {
			// What it shows is made anew as it changes; how far it has grown
			// is read by the pane's bindings as frames come, not here, which
			// would make it anew every frame.
			ui.DynamicOn(func() menuShow {
				sz := size.Get()
				return menuShow{open: menuOpen.Get(), sub: menuSub.Get(), w: sz.Width, h: sz.Height, rev: menuRev.Get()}
			}, func(sh menuShow) {
				open := sh.open
				// How far it has grown out of what opened it.
				k := a.growK("menu", open, growOpen)
				if !open && k <= growGone {
					m.source = 0
					return
				}
				w, h := sh.w, sh.h
				ink := a.inkOn(m.onDark)
				sub := sh.sub
				m.sub = sub
				// What it was opened on moved, or left: its list scrolled,
				// under the wheel. The menu goes, as a context menu does
				// (1.3.12).
				if m.source != 0 && m.src.Valid() {
					// Its list may scroll under it: looked at each frame while it
					// shows, for the menu goes as what it opened on moves away.
					ui.OnFrame(func(ui.Frame) bool {
						if !menuOpen.Get() {
							return false
						}
						// Layout, not shown bounds: a row still coming in
						// (its entrance shift) must not read as moved.
						if b := m.src.LayoutBounds(); b.H > 0 {
							if m.srcAt.H == 0 {
								m.srcAt = b
							} else if abs32(b.Y-m.srcAt.Y) > 2 || abs32(b.X-m.srcAt.X) > 2 {
								a.dismissMenu()
								return false
							}
						}
						return true
					})
				}
				if m.anchored && m.anchor.Valid() {
					r := m.anchor.LayoutBounds()
					if r.W <= 0 || r.H <= 0 {
						m.sub = nil
						menuSub.Set(nil)
						a.closeMenu()
						return
					}
					m.x, m.y, m.up = r.X, r.Y+r.H+8, r.Y-8
					// It grows out of its button, and back into it.
					m.from, m.fromR = r, min(r.H/2, 14)
					// Its place is read here, before the layout
					// that moves it (a resize): follow it on
					// frames and be made again where it went.
					anchor := m.anchor
					ui.OnFrame(func(ui.Frame) bool {
						if !menuOpen.Get() || !anchor.Valid() {
							return false
						}
						r := anchor.LayoutBounds()
						if r.W <= 0 {
							return true
						}
						if abs32(r.X-m.from.X) > 2 || abs32(r.Y-m.from.Y) > 2 {
							menuRev.Set(menuRev.Get() + 1)
							return false
						}
						return true
					})
				}
				x, y := min(max(m.x, 8), w-menuWidth-8), m.y
				tall := m.height(h)
				// Up or down is chosen once, as it opens: a page of it
				// taller or shorter keeps the side it opened to.
				if m.at.W == 0 {
					m.rise = y+tall > h-8
				}
				if m.rise {
					y = max(m.up-tall, 8)
				}
				m.at = ui.Rect{X: x, Y: y, W: menuWidth, H: tall}
				if !m.anchored {
					// Out of the pointer: a little of itself round it, as the
					// menus grew. Risen, it grows up out of where it rose
					// from, pushed down from the window's top or not.
					ox, oy := m.x, m.y
					if m.rise {
						oy = m.up
					}
					const shrink = 0.86
					m.from = ui.Rect{X: ox + (x-ox)*shrink, Y: oy + (y-oy)*shrink, W: menuWidth * shrink, H: tall * shrink}
					m.fromR = 20
				}
				full := ui.Rect{X: x, Y: y, W: menuWidth, H: tall}
				spec := growSpec{key: "menu", k: k, open: open, from: m.from, fromRadius: m.fromR, full: full, guess: tall, radius: 20, onDark: m.onDark}
				if m.rise {
					// Its pages rest on its bottom, by its button.
					spec.rest = h
				}
				shape, _ := a.growPane(spec, func(panel ui.Element) {
					panel.Style(
						style.Padding(6), style.Gap(1), style.TextColor(ink.text),
					).Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("菜单")
					panel.Children(func() {
						// The menu and a list of it are pages: the list comes in
						// place of the menu, and back the other way.
						if sub != nil {
							a.menuRowIn(menuAction{label: "返回", title: sub.label, icon: iconBack}, false, menuIcon, ink).OnClick(func() {
								menuSub.Set(nil)
								m.sub = nil
								menuQuery.Set("")
							})
							menuLine(ink)
							a.menuSearch(ink)
							ui.ScrollView().Key("menu-list").Style(style.MaxHeight(menuListHeight), style.Gap(1)).Children(func() {
								ui.Dynamic(func() { a.menuGroups(matching(sub.sub, menuQuery.Get()), menuSlot(sub.sub), ink) })
							})
							return
						}
						if m.head != nil {
							m.head(ink)
							menuLine(ink)
						}
						a.menuSearch(ink)
						slot := menuSlot(m.groups)
						if room := m.room(h); menuRows(m.groups) > room {
							ui.ScrollView().Key("menu-groups").Style(style.MaxHeight(room), style.Gap(1)).Children(func() {
								ui.Dynamic(func() { a.menuGroups(matching(m.groups, menuQuery.Get()), slot, ink) })
							})
						} else {
							ui.Dynamic(func() { a.menuGroups(matching(m.groups, menuQuery.Get()), slot, ink) })
						}
					})
				})
				// Only a menu still open is dismissed by a press outside
				// it: during its closing fade the shape is still there,
				// and stamping that press would refuse the click on the
				// button asking for it again just after.
				shape.OnPressOutside(func() {
					if a.menu.open {
						a.dismissMenu()
					}
				})
				shape.OverlayShortcut(0, ui.KeyEscape, func() {
					if a.menu.open {
						a.dismissMenu()
					}
				})
			})
		})
	})
}

// menuHeld reports whether el is what the menu open was opened for with the
// secondary button: it keeps its hover while the menu shows, as on macOS.
func (a *app) menuHeld(el ui.Element) bool {
	return a.menu.source != 0 && a.menu.source == el.ID() && a.menu.open
}

// menuSearch searches a long list of the menu open, as of the playlists to
// add a song to; a list that finds nothing says so.
func (a *app) menuSearch(ink paneInk) {
	m := &a.menu
	if !m.searchable() {
		return
	}
	ui.Watch(menuQuery.Get, func(v, _ string) { m.query = v })
	field := ui.Row().Key("menu-search-row").Style(style.Height(32), style.Margin(0, 2, 6, 2), style.Padding(0, 10, 0, 10), style.Gap(7), style.Radius(14), style.Align(style.Center), style.Background(ink.hover))
	field.Children(func() {
		ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(ink.muted))
		in := ui.TextInputBase(menuQuery)
		in.Placeholder("搜索")
		in.Key("menu-search")
		in.AutoFocus()
		in.Style(style.Grow(1), style.MinWidth(0), style.FontSize(12.5))
		in.Label("搜索")
		ui.Show(func() bool { return menuQuery.Get() != "" }, func() {
			iconButton(iconX, 11, ink.muted, "清除搜索").Style(style.Width(20), style.Height(20)).OnClick(func() {
				menuQuery.Set("")
				m.query = ""
			})
		})
	})
	ui.Show(func() bool { return len(matching(m.listed(), menuQuery.Get())) == 0 }, func() {
		ui.Text("没有找到").Key("menu-search-none").Style(style.FontSize(12.5), style.TextColor(ink.muted), style.Padding(10, 12))
	})
}

// menuGroups lists groups in the menu, a line between them; slot is the
// room of the icons of its page's rows, as menuSlot finds it.
func (a *app) menuGroups(groups [][]menuAction, slot float32, ink paneInk) {
	// Rows of one label and no key of their own are told apart by how
	// many came before: with one key, they would be one row to the pointer.
	seen := map[string]int{}
	for i, group := range groups {
		if i > 0 {
			// TODO(mygo 1.0): menuLine no longer takes a context: give the key to the element it makes with .Key
			menuLine(ink)
		}
		for _, act := range group {
			if act.key == nil {
				if n := seen[act.label]; n > 0 {
					act.key = menuRepeat{act.label, n}
				}
				seen[act.label]++
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
			row := a.menuRowIn(act, act.sub != nil, slot, ink)
			row.OnClick(func() {
				if act.locked != "" {
					a.toast.Set(act.locked)
					return
				}
				if act.sub != nil {
					a.menu.sub, a.menu.query = &act, ""
					menuQuery.Set("")
					menuSub.Set(&act)
				} else {
					a.closeMenu() // on the page it was chosen on, as it goes
					a.pressedFrom(row, 14)
					act.do()
				}
			})
		}
	}
}

// menuRepeat keys the nth row of a label another row of the menu has.
type menuRepeat struct {
	label string
	n     int
}

// menuPlaylist keys a row that names the listener's playlist of that ID.
type menuPlaylist int64

// How wide the icons of a menu's rows are: icons, and covers. A page of
// covers puts the icons of its other rows in the middle of as wide a room,
// for all the words to start in one line.
const (
	menuIcon  = 16
	menuCover = 26
)

// menuSlot is the room the icons of the rows of groups take: none, that of
// an icon, or that of a cover. Rows with none keep the room then, for all
// the words to start in one line. Give every row of a menu an icon, or
// none (TestMenusHaveIconsOrNone).
func menuSlot(groups [][]menuAction) float32 {
	slot := float32(0)
	for _, g := range groups {
		for _, act := range g {
			switch {
			case act.pictured:
				return menuCover
			case act.icon != nil:
				slot = menuIcon
			}
		}
	}
	return slot
}

// menuRow is a row of a menu, its corners concentric with the pane's,
// lighter under the pointer; opens says that it opens more, icons that rows
// of the menu have icons.
func (a *app) menuRow(act menuAction, opens, icons bool, ink paneInk) ui.Element {
	slot := float32(0)
	if icons {
		slot = menuIcon
	}
	return a.menuRowIn(act, opens, slot, ink)
}

// menuRowIn is menuRow with its icon in a room slot wide.
func (a *app) menuRowIn(act menuAction, opens bool, slot float32, ink paneInk) ui.Element {
	var key any = act.label
	if act.key != nil {
		key = act.key
	}
	b := ui.ButtonBase().Key(key).Role(ui.RoleMenuItem).Label(act.label).Style(
		style.Height(38), style.Padding(0, 10, 0, 10), style.Gap(11), style.Radius(14), style.Align(style.Center), style.Justify(style.Start),
		style.Background(style.Transparent),
		style.Hover(style.Background(ink.hover)),
		style.Pressed(style.Background(ink.press)),
		ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}),
	).FocusRing(false)
	if act.locked != "" {
		// Dimmed, and still: its tooltip says why.
		b.Style(style.Opacity(0.42)).Tooltip(act.locked)
	}
	hovered := ui.NewSignal(false)
	b.OnHover(func(in bool) { hovered.Set(in) })
	markAt := func() style.Color {
		if act.danger && hovered.Get() {
			return dangerColor
		}
		return ink.muted
	}
	wordsAt := func() style.Color {
		if act.danger && hovered.Get() {
			return dangerColor
		}
		return ink.text
	}
	title := act.title
	if title == "" {
		title = act.label
	}
	b.Children(func() {
		switch {
		case act.pictured:
			a.cover(act.cover, 96, menuCover, 8).Style(style.NoShrink(true))
		case act.icon != nil && slot > menuIcon:
			ui.Box().Key("icon-room").Style(style.Width(slot), style.Height(menuIcon), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(act.icon).Style(style.Width(menuIcon), style.Height(menuIcon), style.TextColor(markAt))
			})
		case act.icon != nil:
			ui.Icon(act.icon).Style(style.Width(menuIcon), style.Height(menuIcon), style.NoShrink(true), style.TextColor(markAt))
		case slot > 0:
			ui.Box().Key("no-icon").Style(style.Width(slot), style.Height(menuIcon), style.NoShrink(true))
		}
		ui.Text(title).Style(style.FontSize(13.5), style.FontWeight(500), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.TextColor(wordsAt))
		if act.tag != "" {
			vipTag(act.tag, act.tag == "SVIP")
		}
		if act.note != "" {
			ui.Text(act.note).Style(style.FontSize(12), style.TextColor(ink.faint), style.NoShrink(true))
		}
		if act.checked {
			ui.Icon(iconCheck).Style(style.Width(15), style.Height(15), style.NoShrink(true), style.TextColor(a.pal.accent))
		}
		if opens {
			ui.Icon(iconForward).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.TextColor(ink.faint))
		}
	})
	return b
}

// menuLine parts groups of a menu.
func menuLine(ink paneInk) {
	// TODO(mygo 1.0): .Background(ink.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Height(0.5), style.Margin(4, 10), style.Background(ink.line))
}

// valueSelect is paneSelect as the settings' rows have it: the value and
// its ⌄, with no capsule round it.
func (a *app) valueSelect(label string, selected *string, options []string, family ...func(option string) string) bool {
	a.selectPlain = true
	defer func() { a.selectPlain = false }()
	return a.paneSelect(label, selected, options, family...)
}

// valueSelectDo is valueSelect whose choice runs do with the option chosen.
func (a *app) valueSelectDo(label string, selected *ui.Signal[string], options []string, do func(string), family ...func(option string) string) ui.Element {
	a.selectPlain = true
	defer func() { a.selectPlain = false }()
	return a.paneSelectDo(label, selected, options, do, family...)
}

// selectState is one select popup's own state, kept across the builds
// that remake the page under it: the popup's open signal and the value
// it picked while its owner was remade. A signal made per build (as
// paneSelectDo made it) dies with the build, stranding the popup open
// under a dead owner — and a value signal reseeded per build (as
// paneSelect made it) strands the write-back the way segmentedOf did.
type selectState struct {
	open  *ui.Signal[bool]
	value *ui.Signal[string]
	// seed is what the last build of this control opened with. A caller
	// that reseeds from its still-unwritten value after a choice (the
	// signal already holding the chooser's, past the seed) must not
	// reseed the signal back — see paneSelect.
	seed string
	// picked is a choice made here that the build which follows it has
	// not acted on yet — as a settings revision rebuilds this control
	// with the chooser's value already among its options, the choice
	// would be invisible to the comparison the bool form returns (it
	// compares the signal, already the new value, with the new seed).
	picked bool
}

// selectFor returns the state of the select keyed key, making it if the
// page has none yet. The value is seeded from seed only as it is made:
// a later build's seed is the value the page already holds, and the
// signal follows the page instead (see paneSelect).
func (a *app) selectFor(key any, seed string) *selectState {
	if a.selects == nil {
		a.selects = map[any]*selectState{}
	}
	if st, ok := a.selects[key]; ok {
		return st
	}
	st := &selectState{open: ui.NewSignal(false), value: ui.NewSignal(seed), seed: seed}
	a.selects[key] = st
	return st
}

// paneSelectDo is a select of options, its list a pane. family, if given, is
// the font each option is shown in, and do runs with the option chosen.
func (a *app) paneSelectDo(label string, value *ui.Signal[string], options []string, do func(string), family ...func(option string) string) ui.Element {
	font := func(e ui.Element, option string) {
		if len(family) > 0 {
			e.Style(style.Font(family[0](option)))
		}
	}
	ink := a.inkOn(false)
	// The popup's open lives with the app, keyed by the control: a page
	// remade under it (a settings change does) used to strand the popup
	// open on a dead control's signal. The value is the caller's signal,
	// kept by the caller across its rebuilds (paneSelect keeps its own
	// in selectFor); this control only reads and sets it.
	key := label + "\x00" + strings.Join(options, "\x00")
	st := a.selectFor(key, value.Peek())
	open := st.open
	sel := ui.SelectBaseOpen(value, open)
	const rowH, rowGap, pad = 34, 1, 6
	if a.selectPlain {
		// In the settings, a value and its ⌄, with no capsule round it:
		// the rows there have three controls, not a capsule of each kind.
		sel.Trigger.Style(
			style.MinWidth(0), style.MaxWidth(320), style.Height(32), style.PaddingX(10), style.Gap(6), style.Radius(8), style.Align(style.Center),
			style.Background(style.Transparent), style.Hover(style.Background(ink.hover)),
			ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}),
		).FocusRing(false).Label(label).Tooltip(value.Get)
		sel.Trigger.Children(func() {
			font(ui.Text(value).Style(style.FontSize(14), style.SingleLine(true), style.Shrink(1), style.MinWidth(0), style.TextColor(ink.muted)), value.Peek())
			ui.Dynamic(func() { needsTag(value.Get()) })
			ui.Icon(iconDown).Style(style.Width(12), style.Height(12), style.NoShrink(true), style.TextColor(ink.faint))
		})
	} else {
		sel.Trigger.Style(
			style.MinWidth(112), style.MaxWidth(220), style.Height(32), style.PaddingX(14), style.Gap(8), style.Radius(999),
			style.BorderWidth(0.5), style.BorderColor(ink.line), style.Align(style.Center),
			style.Background(ink.hover), style.Hover(style.Background(ink.press)),
			ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}),
		).FocusRing(false).Label(label)
		sel.Trigger.Children(func() {
			font(ui.Text(value).Style(style.FontSize(13), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.TextColor(ink.text)), value.Peek())
			ui.Dynamic(func() { needsTag(value.Get()) })
			ui.Icon(iconUpDown).Style(style.Width(13), style.Height(13), style.NoShrink(true), style.TextColor(ink.faint))
		})
	}
	sel.Popup(func(panel ui.Element) {
		// The pane's material, as the menus have it: without it the
		// popup is clear glass over whatever shows through, its rows
		// floating with no ground.
		a.pane(panel, 20, false)
		panel.Style(
			style.Width(190), style.Margin(6, 0, 0, 0), style.TextColor(ink.text), style.Padding(pad), style.Gap(rowGap),
			style.Enter(style.Opacity(0), style.Y(-8)),
			style.Exit(style.Opacity(0), style.Y(-8)),
			ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: growOpen}),
		)
		liquid := a.liquidOK()
		// At rest, the highlight is on the option chosen.
		hovered := ui.NewSignal(slices.Index(options, value.Get()))
		held := ui.NewSignal(false)
		var pos *ui.Animated
		if liquid {
			pos = ui.AnimateTo(func() float32 { return float32(hovered.Get()) }, lensSlide)
		}
		lift := func() float32 {
			if pos == nil {
				return 0
			}
			return lensLift(panel, pos.Get(), float32(hovered.Get()), held.Get())
		}
		panel.Children(func() {
			if liquid {
				// The highlight slides from row to row under the pointer,
				// rising into a lens of liquid glass on its way, or as its
				// row is held, and landing as it gets there.
				ui.Box().Key("hl").PassThrough(true).Style(
					style.Position(style.Absolute), style.Left(pad), style.Width(190-2*pad), style.Height(rowH), style.Radius(14),
					style.Top(func() float32 { return pad + pos.Get()*(rowH+rowGap) }),
					style.Background(func() style.Color {
						l := lift()
						if l > 0.3 {
							// Lifted, it shows as the lens it is.
							a.mk.lens = a.mk.frame
						}
						return ink.hover.Alpha(1 - l)
					}),
				)
			}
			for i, o := range options {
				item := sel.Item(o)
				item.Label(o)
				item.Style(style.Height(rowH), style.PaddingX(10), style.Gap(8), style.Radius(14), style.Align(style.Center), style.Hover(style.Background(ink.hover)))
				item.OnHover(func(in bool) {
					if !in {
						return
					}
					hovered.Set(i)
					held.Set(false)
				})
				item.OnPress(func(down bool) { held.Set(down) })
				if do != nil {
					item.OnClick(func() { do(o) })
				}
				item.Children(func() {
					font(ui.Text(o).Style(style.FontSize(13), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0)), o)
					needsTag(o)
					ui.Show(func() bool { return o == value.Get() }, func() {
						ui.Icon(iconCheck).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.TextColor(a.pal.accent))
					})
				})
			}
			if liquid && hovered.Peek() >= 0 && lift() > 0.01 {
				n := float32(hovered.Peek())
				a.liquidLens("hl-lens", ui.Rect{X: pad, Y: pad + n*(rowH+rowGap), W: 190 - 2*pad, H: rowH}, lift(), 0.04, 0.2)
			}
		})
	})
	return sel.Trigger
}

// paneSelect keeps the old shape of paneSelectDo, which reported a change as the
// view was made: a choice runs after it, so callers act in paneSelectDo's callback.
func (a *app) paneSelect(label string, selected *string, options []string, family ...func(option string) string) bool {
	// The value signal lives with the app, keyed by the control, so a
	// choice made here survives the rebuild the caller acts on — as it
	// must, since the rebuild remakes this control with the chooser's
	// value already seeding it. A signal made per build stranded that
	// write-back (the first pick's effect died with its build), and the
	// caller's plain *string kept whatever the first build seeded. The
	// signal is reseeded from the caller's value only while it still
	// holds what the previous build opened with (st.seed): a caller that
	// reseeds from its still-unwritten value after a choice — the
	// signal already past the seed — must not pull it back, or the
	// choice is erased before the build that acts on it reads it. A
	// choice made here is noted (picked) until that build, since the
	// rebuild opens with the chosen value already seeded; the note is
	// what makes the return true there, and the chosen value is handed
	// back in *selected ahead of the caller's own.
	key := label + "\x00" + strings.Join(options, "\x00")
	st := a.selectFor(key, *selected)
	value := st.value
	seed := *selected
	if seed != st.seed && value.Peek() == st.seed {
		value.Set(seed)
		st.seed = seed
		st.picked = false
	}
	// The watch that writes a choice back to *selected is made by the
	// build that made the control, and goes with it, so it is registered
	// per build here (a stale one would write to a dead variable). Its
	// first apply runs at registration; the seed already holds there.
	ui.Watch(value.Get, func(v, _ string) {
		if v != *selected {
			st.picked = true
		}
		*selected = v
	})
	a.paneSelectDo(label, value, options, nil, family...)
	if picked := st.picked; picked {
		st.picked = false
		*selected = value.Peek()
		st.seed = value.Peek()
		return true
	}
	return false
}

// paneToasts builds the window's toasts as panes, above the player.
func (a *app) paneToasts() {
	ink := a.inkOn(a.nowPlaying.Get())
	ui.ToastViewportBase(func(viewport ui.Element) {
		// At the foot, over the player bar: a strip at the top would take
		// every press there.
		viewport.Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(playerBarHeight+10), style.Align(style.Center), style.Gap(8))
	}, func(t ui.ToastParts) {
		a.pane(t.Root, 20, a.nowPlaying.Get())
		t.Root.Style(
			style.Direction(style.Horizontal), style.Padding(10, 16), style.TextColor(ink.text),
			style.Enter(style.Opacity(0), style.Y(8)),
			style.Exit(style.Opacity(0)),
			ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Snappy}),
		)
		t.Root.Children(func() { ui.Text(t.Title).Style(style.FontSize(13), style.FontWeight(500)) })
	})
}

// plainPane paints e as a pane with no glass: solid, with a hairline.
func (a *app) plainPane(e ui.Element, onDark bool) ui.Element {
	if onDark || a.pal.dark {
		return e.Style(style.Background(style.Hex("#232327"))).Style(style.BorderWidth(0.5), style.BorderColor(white.Alpha(0.12)))
	}
	return e.Style(style.Background(style.Hex("#f6f6f8"))).Style(style.BorderWidth(0.5), style.BorderColor(style.RGBA(0, 0, 0, 0.12)))
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// menuPage is how a page of a menu comes and goes: the menu itself from
// and to the left (side -1), a list of it from and to the right (side 1),
// sliding a little as it fades, over the pane's own time.
func menuPage(side float32) []style.Attr {
	return appear(motionPane, false, &motion{X: 36 * side, Opacity: 1}, &motion{X: 36 * side})
}

// menuPageIn is how the page coming in fades: once the one going has mostly
// gone, so that the two are not read through each other.
var menuPageIn = ui.Animation{Duration: 200 * time.Millisecond, Delay: 90 * time.Millisecond, Ease: motionEase}

// pageIn fades page, named name, in as it takes the place of another page;
// the menu's first page comes with the pane, as it grows.
func (m *paneMenu) pageIn(page ui.Element, name string) {
	f := ui.NewAnimated(1, menuPageIn)
	if name != m.page {
		m.page = name
		f.Jump(0)
		f.Set(1)
	}
	page.Style(ui.LiveOpacity(f))
}

// measure notes how tall page, the page of m showing, was laid out, with
// the pane's padding round it.
func (m *paneMenu) measure(page ui.Element) {
	if b := page.LayoutBounds(); b.H > 0 {
		m.natural = b.H + 12
	}
}

// selectOpensUp reports whether a select's list, h tall under trigger,
// opens above it: as package ui places a popup, where it overflows the
// window less than below.
func selectOpensUp(trigger ui.Rect, h int) bool {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	_, win := sz.Width, sz.Height
	const margin = 4
	over := func(y float32) float32 { return max(0, margin-y) + max(0, y+float32(h)-(win-margin)) }
	below, above := over(trigger.Y+trigger.H), over(trigger.Y-float32(h))
	return below > 0 && above < below
}
