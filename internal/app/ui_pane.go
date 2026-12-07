package app

import (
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
func (a *app) paneSurfaceAt(e ui.Element, radius float32, onDark bool, basis float32, scene glassScene) ui.Element {
	e.Style(style.Radius(radius))
	dark := onDark || a.pal.dark
	switch {
	case !a.settings.glassIn(scene):
		return a.plainPane(e, onDark)
	case !a.settings.frosted(scene):
		return e.Material(a.paneGlass(dark, basis, scene))
	}
	return a.frostPane(e, onDark, basis)
}

// frostPane glazes e in frosted glass, the glass plugin's, tinted for the
// words on it to read over anything.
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

// openMenu opens a menu at x, y, rising from up where there is no room below.
func (a *app) openMenu(x, y, up float32, onDark bool, groups [][]menuAction, head func(ink paneInk)) {
	a.menu = paneMenu{open: true, x: x, y: y, up: up, onDark: onDark, groups: groups, head: head}
	a.redraw()
}

// menuBelow opens a menu under b, a button, unless the press on b just closed
// it: a click on a button of an open menu closes it, as a press outside it.
func (a *app) menuBelow(b ui.Element, onDark bool, groups [][]menuAction, head func(ink paneInk)) {
	if time.Since(a.menu.closedAt) < 300*time.Millisecond {
		return
	}
	r := b.Bounds()
	a.openMenu(r.X, r.Y+r.H+8, r.Y-8, onDark, groups, head)
	b.Ref(&a.menu.anchor)
	a.menu.anchored = true
}

// contextMenu opens a menu where the secondary button presses el.
func (a *app) contextMenu(el ui.Element, onDark bool, groups func() [][]menuAction, head func(ink paneInk)) {
	if a.menu.open && a.menu.source != 0 && a.menu.source == el.ID() {
		el.Ref(&a.menu.src) // each frame, to find it where it is now
	}
	if !el.RightClicked() {
		return
	}
	// A second right click closes the menu open, wherever it lands, rather
	// than open another (1.3.12, the user's ask): the press closed it as a
	// press outside, just now, or it is still open, its overlay built later.
	if a.menu.open || time.Since(a.menu.closedAt) < 300*time.Millisecond {
		a.menu.open, a.menu.closedAt = false, time.Now()
		return
	}
	// Asked only now: an element asking for the pointer is built each time
	// it moves over it, which over the rows of a list adds up.
	x, y, _ := el.PointerPosition()
	r := el.Bounds()
	a.openMenu(r.X+x, r.Y+y, r.Y+y, onDark, groups(), head)
	a.menu.source = el.ID()
	el.Ref(&a.menu.src)
}

// menuOverlay builds the menu open, if one is: grown out of the button that
// opened it, or out of the pointer, and going back into it as it closes.
func (a *app) menuOverlay() {
	c := ui.Current()
	m := &a.menu
	k := a.growK("menu", m.open, growOpen)
	if !m.open && k <= growGone {
		m.source = 0
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	ink := a.inkOn(m.onDark)
	x, y := m.at.X, m.at.Y
	if m.open && m.source != 0 {
		// What it was opened on moved, or left: its list scrolled, under
		// the wheel. The menu goes, as a context menu does (1.3.12).
		// Laid out, not as posed: a row easing in as its page does moves
		// by its pose, which is no scroll.
		// TODO(mygo 1.0): c.Resolve(h) is gone: keep the ui.Element itself (.Ref(&el))
		e := c.Resolve(m.src)
		// Gone is not moved: the bar's cover is another as the song
		// changes, its menu still for the song it opened on. A row
		// scrolled out of its list moved on its way out.
		if b := e.LayoutBounds(); e.Valid() && b.H > 0 {
			if m.srcAt.H == 0 {
				m.srcAt = b
			} else if abs32(b.Y-m.srcAt.Y) > 2 || abs32(b.X-m.srcAt.X) > 2 {
				m.open, m.closedAt = false, time.Now()
			}
		}
	}
	if m.open {
		var button ui.Rect
		if m.anchored {
			r := m.anchor.Bounds()
			if e := c.Resolve(m.anchor); e.Valid() {
				r = e.LayoutBounds()
			}
			if r.W <= 0 || r.H <= 0 {
				m.open, m.sub = false, nil
				return
			}
			m.x, m.y, m.up = r.X, r.Y+r.H+8, r.Y-8
			button = r
		}
		x, y = min(max(m.x, 8), w-menuWidth-8), m.y
		tall := m.height(h)
		if m.at.W == 0 {
			// Up or down is chosen once, as it opens: a page of it
			// taller or shorter keeps the side it opened to.
			m.rise = y+tall > h-8
		}
		if m.rise {
			y = max(m.up-tall, 8)
		}
		if g := a.growKeep("menu"); g.h > 0 && m.at.W > 0 {
			tall = g.h // as laid out, once it has been
		}
		m.at = ui.Rect{X: x, Y: y, W: menuWidth, H: tall}
		if button.W > 0 {
			m.from, m.fromR = button, min(min(button.W, button.H)/2, 14)
		} else {
			// Out of the pointer: a little of itself round it, as the
			// menus grew. Risen, it grows up out of where it rose from,
			// pushed down from the window's top or not.
			ox, oy := m.x, m.y
			if m.rise {
				oy = m.up
			}
			const s = 0.86
			m.from = ui.Rect{X: ox + (x-ox)*s, Y: oy + (y-oy)*s, W: menuWidth * s, H: tall * s}
			m.fromR = 20
		}
	}
	ui.Overlay(func() {
		// Its height eases to the page showing, once it is open: a list in
		// it is taller or shorter than the menu.
		fullH := float32(0)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if m.natural > 0 {
			hv := ui.Box().Key("menu-height").Style(style.Position(style.Absolute), style.Width(0), style.Height(0))
			if k < 1 || !m.open {
				// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
				hv.Jump("h", m.natural)
			}
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			fullH = ui.NewAnimated(m.natural, motionPane)
			if m.open {
				// Placed by the height on its way, not the page's: risen
				// from its button, its top would jump to where a page
				// shorter or taller ends while its height still eased.
				if m.rise {
					y = max(m.up-fullH, 8)
				} else {
					y = max(min(m.y, h-8-fullH), 8)
				}
				m.at.Y, m.at.H = y, fullH
			}
		}
		spec := growSpec{key: "menu", k: k, open: m.open, from: m.from, fromRadius: m.fromR, full: ui.Rect{X: x, Y: y, W: menuWidth, H: fullH}, guess: m.at.H, radius: 20, onDark: m.onDark}
		if m.rise && fullH > 0 {
			spec.rest = h // its pages rest on its bottom, by its button
		}
		shape, _ := a.growPane(spec, func(panel ui.Element) {
			panel.Style(style.Padding(6)).Style(style.Gap(1)).Style(style.TextColor(ink.text)).Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("菜单")
			panel.Children(func() {
				// The menu and a list of it are pages: the list comes in from the
				// right as the menu goes out to the left, and back the other way.
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if sub := m.sub; sub != nil {
					// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
					page := ui.Column().Key("menu-page-"+sub.label).Style(style.Gap(1), style.NoShrink(true)).Style(menuPage(1)...)
					m.measure(page)
					m.pageIn(page, "sub:"+sub.label)
					page.Children(func() {
						slot := menuSlot(sub.sub)
						// TODO(mygo 1.0): this handler changes m.sub, m.query, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						// TODO(mygo 1.0): menuRowIn no longer takes a context: give the key to the element it makes with .Key
						a.menuRowIn(menuAction{label: "返回", title: sub.label, icon: iconBack}, false, max(slot, menuIcon), ink).OnClick(func() {
							m.sub, m.query = nil, ""
						})
						// TODO(mygo 1.0): menuLine no longer takes a context: give the key to the element it makes with .Key
						menuLine(ink)
						a.menuSearch(ink)
						ui.ScrollView().Key("menu-list").Style(style.MaxHeight(menuListHeight), style.Gap(1)).Children(func() { a.menuGroups(matching(sub.sub, m.query), max(slot, menuIcon), ink) })
					})
					return
				}
				page := ui.Column().Key("menu-page").Style(style.Gap(1), style.NoShrink(true)).Style(menuPage(-1)...)
				m.measure(page)
				m.pageIn(page, "")
				page.Children(func() {
					if m.head != nil {
						m.head(ink)
						// TODO(mygo 1.0): menuLine no longer takes a context: give the key to the element it makes with .Key
						menuLine(ink)
					}
					a.menuSearch(ink)
					groups, slot := matching(m.groups, m.query), menuSlot(m.groups)
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if room := m.room(h); menuRows(m.groups) > room {
						// TODO(mygo 1.0): .MaxHeight(room) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.ScrollView().Key("menu-groups").Style(style.MaxHeight(room), style.Gap(1)).Children(func() { a.menuGroups(groups, slot, ink) })
					} else {
						a.menuGroups(groups, slot, ink)
					}
				})
			})
		})
		if m.open && (shape.PressedOutside() || shape.OverlayShortcut(0, ui.KeyEscape)) {
			// The page showing stays as it goes: put back to the menu's first
			// page now, it would change pages and height while it shrank.
			// It opens next at its first page (openMenu).
			m.open, m.closedAt = false, time.Now()
		}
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
	// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	field := ui.Row().Key("menu-search-row").Style(style.Height(32), style.Margin(0, 2, 6, 2), style.Padding(0, 10, 0, 10), style.Gap(7), style.Radius(14), style.Align(style.Center), style.Background(ink.hover))
	field.Children(func() {
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(ink.muted))
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep m.query in a *ui.Signal and pass it
		ui.TextInputBase(&m.query).
			Placeholder("搜索").Key("menu-search").AutoFocus().Style(style.Grow(1), style.MinWidth(0), style.FontSize(12.5)).Label("搜索")
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if m.query != "" && iconButton(iconX, 11, ink.muted, "清除搜索").Style(style.Width(20), style.Height(20)).Clicked() {
			m.query = ""
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(matching(m.listed(), m.query)) == 0 {
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("没有找到").Key("menu-search-none").Style(style.FontSize(12.5), style.TextColor(ink.muted), style.Padding(10, 12))
	}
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
					a.toast = act.locked
					continue
				}
				if act.sub != nil {
					a.menu.sub, a.menu.query = &act, ""
				} else {
					a.menu.open = false // on the page it was chosen on, as it goes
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
	b := ui.ButtonBase().Key(key).Role(ui.RoleMenuItem).Label(act.label).Style(style.Height(38), style.Padding(0, 10, 0, 10), style.Gap(11), style.Radius(14), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false)
	bg := style.Transparent
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case act.locked != "":
		// Dimmed, and still: its tooltip says why.
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		b.Style(ui.LiveOpacity(0.42)).Tooltip(act.locked)
	case b.Pressed():
		bg = ink.press
	case b.Hovered() || b.FocusVisible():
		bg = ink.hover
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(style.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond})))
	title := act.title
	if title == "" {
		title = act.label
	}
	mark, words := ink.muted, ink.text
	if act.danger {
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() || b.FocusVisible() {
			mark, words = dangerColor, dangerColor
		}
		mark, words = b.AnimateColor("mark", mark, motionHover), b.AnimateColor("words", words, motionHover)
	}
	b.Children(func() {
		switch {
		case act.pictured:
			// TODO(mygo 1.0): cover no longer takes a context: give the key to the element it makes with .Key
			a.cover(act.cover, 96, menuCover, 8).Style(style.NoShrink(true))
		case act.icon != nil && slot > menuIcon:
			ui.Box().Key("icon-room").Style(style.Width(slot), style.Height(menuIcon), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(mark) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(act.icon).Style(style.Width(menuIcon), style.Height(menuIcon), style.TextColor(mark))
			})
		case act.icon != nil:
			// TODO(mygo 1.0): .TextColor(mark) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(act.icon).Style(style.Width(menuIcon), style.Height(menuIcon), style.NoShrink(true), style.TextColor(mark))
		case slot > 0:
			ui.Box().Key("no-icon").Style(style.Width(slot), style.Height(menuIcon), style.NoShrink(true))
		}
		// TODO(mygo 1.0): .TextColor(words) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(style.FontSize(13.5), style.FontWeight(500), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.TextColor(words))
		if act.tag != "" {
			vipTag(act.tag, act.tag == "SVIP")
		}
		if act.note != "" {
			// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(act.note).Style(style.FontSize(12), style.TextColor(ink.faint), style.NoShrink(true))
		}
		if act.checked {
			// TODO(mygo 1.0): .TextColor(a.pal.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconCheck).Style(style.Width(15), style.Height(15), style.NoShrink(true), style.TextColor(a.pal.accent))
		}
		if opens {
			// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

// paneSelect is a select of options, its list a pane, reporting a change.
// family, if given, is the font each option is shown in.
func (a *app) paneSelect(label string, selected *string, options []string, family ...func(option string) string) bool {
	before := *selected
	font := func(e ui.Element, option string) {
		if len(family) > 0 {
			e.Font(family[0](option))
		}
	}
	ink := a.inkOn(false)
	sel := ui.SelectBase(selected)
	const rowH, rowGap, pad = 34, 1, 6
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.selectPlain {
		// Its ⌄ points where the list opens: up where there is no room
		// for it below, as the popup is placed (ui's alongTarget).
		turn := float32(0)
		if selectOpensUp(sel.Trigger.Bounds(), len(options)*(rowH+rowGap)-rowGap+2*pad+6) {
			turn = 180
		}
		// In the settings, a value and its ⌄, with no capsule round it:
		// the rows there have three controls, not a capsule of each kind.
		bg := style.Transparent
		if sel.Trigger.Hovered() {
			bg = ink.hover
		}
		sel.Trigger.MinWidth(0).MaxWidth(320).Height(32).PaddingX(10).Gap(6).Radius(8).AlignItems(style.Center).FocusRing(false).Label(label).Tooltip(*selected).
			Background(sel.Trigger.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond})).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			font(ui.Text(*selected).Style(style.FontSize(14), style.SingleLine(true), style.Shrink(1), style.MinWidth(0), style.TextColor(ink.muted)), *selected)
			needsTag(*selected)
			// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			ui.Icon(iconDown).Style(style.Width(12), style.Height(12), style.NoShrink(true), style.TextColor(ink.faint)).Style(style.Rotate(sel.Trigger.AnimateTo("turn", turn, motionHover)))
		})
	} else {
		bg := ink.hover
		if sel.Trigger.Hovered() {
			bg = ink.press
		}
		sel.Trigger.MinWidth(112).MaxWidth(220).Height(32).PaddingX(14).Gap(8).Radius(999).Border(0.5, ink.line).AlignItems(style.Center).FocusRing(false).Label(label).
			Background(sel.Trigger.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond})).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			font(ui.Text(*selected).Style(style.FontSize(13), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.TextColor(ink.text)), *selected)
			needsTag(*selected)
			// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconUpDown).Style(style.Width(13), style.Height(13), style.NoShrink(true), style.TextColor(ink.faint))
		})
	}
	// The list grows out of the button, and goes back into it: the select
	// builds it no more once it closes, so it goes as rows built where it
	// was (growGhost).
	key := "select:" + label
	open := sel.Open()
	grown := a.growK(key, open, growOpen)
	from := sel.Trigger.Bounds()
	list := func(item func(o string) ui.Element, after func()) func(body ui.Element) {
		return func(body ui.Element) {
			body.Style(style.Padding(pad)).Style(style.Gap(rowGap))
			body.Children(func() {
				for _, o := range options {
					row := item(o).Style(style.Height(rowH)).PaddingX(10).Gap(8).Radius(14).AlignItems(style.Center)
					row.Children(func() {
						font(ui.Text(o).Style(style.FontSize(13), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0)), o)
						needsTag(o)
						if o == *selected {
							// TODO(mygo 1.0): .TextColor(a.pal.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(iconCheck).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.TextColor(a.pal.accent))
						}
					})
				}
				if after != nil {
					after()
				}
			})
		}
	}
	sel.Popup(func(panel ui.Element) {
		panel.Style(style.Width(190)).Style(style.Margin(6, 0, 0, 0)).Style(style.TextColor(ink.text))
		a.growInside(panel, key, grown, true, from, 16, 20, 190, 0, func(body ui.Element) {
			// The highlight slides from row to row under the pointer,
			// rising into a lens of liquid glass on its way, or as its row
			// is held, and landing as it gets there.
			liquid := a.liquidOK()
			hl, held, i := -1, false, 0
			var pos, lift float32
			if liquid {
				body.Draw(func(p *ui.Painter, b ui.Rect) {
					if hl < 0 || lift >= 0.999 {
						return
					}
					f := ink.hover
					p.Fill(ui.Rect{X: b.X + pad, Y: b.Y + pad + pos*(rowH+rowGap), W: b.W - 2*pad, H: rowH}, f.Alpha(1-lift), 14)
				})
			}
			list(func(o string) ui.Element {
				item := sel.Item(o)
				if item.Highlighted() {
					hl, held = i, item.Pressed()
					if !liquid {
						item.Background(ink.hover)
					}
				}
				i++
				return item
			}, func() {
				if !liquid || hl < 0 {
					return
				}
				pos = ui.NewAnimated(float32(hl), lensSlide)
				lift = lensLift(body, pos, float32(hl), held)
				if lift > 0.01 {
					a.liquidLens("hl-lens", ui.Rect{X: pad, Y: pad + pos*(rowH+rowGap), W: 190 - 2*pad, H: rowH}, lift, 0.04, 0.2)
				}
			})(body)
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !open {
		a.growGhost(key, grown, from, 16, 20, 190, 0, func(body ui.Element) {
			body.Style(style.TextColor(ink.text))
			list(func(o string) ui.Element { return ui.Row().Key(o) }, nil)(body)
		})
	}
	return *selected != before
}

// paneToasts builds the window's toasts as panes, above the player.
func (a *app) paneToasts() {
	ink := a.inkOn(a.nowPlaying)
	ui.ToastViewportBase(func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Style(style.Padding(0, 0, playerBarHeight+10, 0)).AlignItems(style.Center).Justify(style.End).Gap(8)
		for _, t := range toasts {
			// TODO(mygo 1.0): ui.ToastBase is gone: ToastViewportBase's toast function gets each toast's ToastParts, and c.AddToast adds one
			toast := ui.ToastBase(t)
			a.pane(toast.Root, 20, a.nowPlaying)
			// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
			// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
			toast.Root.Row().Padding(10, 16).TextColor(ink.text).
				Style(appear(ui.Snappy, false, &motion{Y: 8}, &motion{})...)
			toast.Root.Children(func() { ui.Text(t.Title).Style(style.FontSize(13), style.FontWeight(500)) })
		}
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
	if name != m.page {
		m.page = name
		page.Jump("in", 0)
	}
	if f := ui.NewAnimated(1, menuPageIn); f < 1 {
		page.Style(ui.LiveOpacity(f))
	}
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
