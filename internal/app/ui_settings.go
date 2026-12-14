package app

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

type settingsCategory int

const (
	settingsAccount settingsCategory = iota
	settingsPlayback
	settingsNowPlaying
	settingsLyrics
	settingsAppearance
	settingsHome
	settingsStorage
	settingsSystem
	settingsAbout
	settingsCategoryCount
)

// settingsCategories are the settings' destinations, in the order the
// sidebar lists them, the account first, as a card of its own: gap sets
// one apart from those above it.
var settingsCategories = [...]struct {
	label string
	gap   bool
	icon  *ui.SVG
}{
	{"账号", false, iconUser},
	{"播放", false, iconHeadset},
	{"播放页", false, iconSparkles},
	{"歌词", false, iconLyrics},
	{"外观", true, iconSun},
	{"首页与侧栏", false, iconHome},
	{"下载与缓存", true, iconDownload},
	{"快捷键与窗口", false, iconKeyboard},
	{"关于", true, iconInfo},
}

var (
	iconSparkles = strokeIcon(`<path d="M12 3l1.8 4.7L18.5 9.5l-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8z"/><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z"/>`)
	iconKeyboard = strokeIcon(`<rect x="2.5" y="6" width="19" height="12" rx="2.5"/><path d="M6.5 10h.01M10 10h.01M14 10h.01M17.5 10h.01M8 14h8"/>`)
	iconExternal = strokeIcon(`<path d="M14 4h6v6"/><path d="M20 4l-9 9"/><path d="M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>`)
	iconWarn     = strokeIcon(`<path d="M12 4 2.5 20h19z"/><path d="M12 10v4.5M12 17.5h.01"/>`)
)

// warnColor is the color of a word of caution under a setting.
var warnColor = style.Hex("#e0a84e")

// dangerColor is the color of a button that deletes what it names.
var dangerColor = style.Hex("#e5484d")

// settingsQuery is what is searched in the settings, and settingsTab the
// category shown: the settings' own signals, which their body follows.
// settingsView holds the same, for the code reading it as a value.
var (
	settingsQuery = ui.NewSignal("")
	settingsTab   = ui.NewSignal(settingsCategory(0))
)

// openSettings shows the settings over the main window, where its glass has
// the app to show through: a window of its own would have nothing under it.
func (a *app) openSettings() {
	a.closePrivateMessages()
	a.measureCache()
	a.measureOtherCache()
	a.dl.pathDraft = a.downloadFolder()
	a.settingsView.query = ""
	settingsQuery.Set("")
	settingsTab.Set(a.settingsView.tab)
	a.settingsView.open.Set(true)
	a.showMain()
	a.redraw()
}

// openSettingsAt shows the settings at a category.
func (a *app) openSettingsAt(category settingsCategory) {
	a.settingsView.tab = category
	settingsTab.Set(category)
	a.openSettings()
}

// changed applies the settings everywhere and keeps them.
// bumpSettingsRev counts one more change of what the settings show,
// for what changed them without saving a setting (a cache clear's
// meter, a model's progress, a check's timestamp): the settings
// page rebuilds on it, where a redraw alone repaints.
func (a *app) bumpSettingsRev() {
	if a.settingsRev != nil {
		a.settingsRev.Set(a.settingsRev.Get() + 1)
	}
}

func (a *app) changed() {
	a.settings.save()
	// Every window, the floating ones too, from their next frame.
	// TODO(mygo 1.0): ui.SetIgnoreReduceMotion is not in 1.0: see docs/ui/migration.md
	ui.SetIgnoreReduceMotion(a.settings.IgnoreSystemMotion)
	if a.mainC != nil {
		a.mainC.SetWheelMode(a.settings.wheelModeOf())
	}
	// The palette is read into a.pal as the window is made (viewNow), so a
	// change made here — an accent, an appearance — must remap it now, or
	// everything built from it (switches, swatches, the page backdrop)
	// keeps the old theme's colors until the whole window is remade.
	a.refreshPalette()
	// The motion the retained tree took at build (a.motion, read by
	// DynamicOn keys, dialog scaling and the stage) follows the setting
	// as it changes, not only at the next whole-window build: turning
	// 界面动画 off here left the settings' own enter/leave and the dialogs
	// still moving until reopened. motionNow reads the kept context,
	// which folds in the system's ReduceMotion as viewNow's level did.
	a.motion = a.motionNow()
	// The desktop asking for opaque surfaces (Windows transparency off)
	// makes the app's own glass solid; the pane/bar materials and the
	// page backdrop's branch (ui_main) read it as they rebuild.
	a.settings.opaque = a.sysOpaque && !a.settings.IgnoreSystemTransparency
	// What shows a setting is made again. Bumped last, after the palette,
	// motion and opaque above are fresh, so a key recomputed in this
	// flush reads them current rather than the previous build's.
	if a.settingsRev != nil {
		a.settingsRev.Set(a.settingsRev.Get() + 1)
	}
	if a.win != nil {
		// The theme source reaches the app's loop, which a view built in a
		// test has none of.
		a.settings.applyAppearance()
		if material := a.settings.mainWindowMaterial(); material != a.windowMaterial {
			a.windowMaterial = material
			a.win.SetVibrancy(material)
		}
	}
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.redraw()
}

// refreshPalette remaps a.pal from the window's theme and the accent
// chosen, as viewNow does at build: settings changes made from inside a
// retained tree (an accent swatch, an appearance pick) call it through
// changed, so what is already built — the dialog pane's switches and
// swatches, the page backdrop's tint — takes the new colors at once
// rather than at the next remaking of the window. The base accent is
// the accent before any cover colour, which the settings' theme
// binding falls back to; it is remapped with the palette.
func (a *app) refreshPalette() {
	c := a.mainC
	if c == nil {
		return
	}
	t := *c.Theme()
	a.pal = paletteFor(&t)
	if accent := a.chosenAccent(); accent != "" {
		a.pal = themeAccent(a.pal, accent)
	}
	t.Accent, t.AccentText = a.pal.accent, a.pal.onAccent
	if accent, ok := a.coverAccent(); ok && a.settings.AccentCover {
		a.pal.accent = accent
		t.Accent = accent
	}
	a.baseAccent, a.baseAccentSet = a.pal.accent, true
	// While the settings show, their switches take the cover's color a
	// little quieter, as in viewNow: the theme binding follows, so the
	// pane does not need remaking for the quieter accent to land.
	if accent, ok := a.coverAccent(); ok && a.settingsView.open != nil && a.settingsView.open.Peek() {
		t.Accent = accent.Mix(style.RGB(128, 128, 128), 0.22)
		a.pal.accent = t.Accent
	}
	t.Selection = a.pal.accent.Alpha(0.3)
	c.SetTheme(&t)
}

// settingsPanel is the settings, a pane over the window while they are open.
func (a *app) settingsPanel() {
	c := ui.Current()
	ink := a.inkOn(false)
	a.settingsView.drawn = a.dialogProgress("settings", 0.3, a.settingsView.open, func(panel ui.Element, _ float32, _ bool) {
		// It grows from the corner of who listens, whose row opens it.
		panel.Style(
			style.Width(func() float32 { return min(940, c.Size().Get().Width-48) }),
			style.Height(func() float32 { return max(c.Size().Get().Height-72, 320) }),
			style.TextColor(ink.text),
		).Label("设置")
		// The pane's material follows the glass settings live: dialogPane
		// binds it to settingsRev (MaterialFunc), so a glass kind picked
		// inside re-glazes this pane at once, over the page backdrop it
		// now sits on, rather than at reopening.
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			a.scalingBody(func() {
				ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
					a.settingsSidebar()
					a.settingsBody()
				})
				ui.Box().Style(style.Position(style.Absolute), style.Top(16), style.Right(16)).Children(func() {
					// TODO(mygo 1.0): this handler changes a.settingsView.open.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
					// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					iconButton(iconX, 14, ink.muted, "关闭").Style(style.Background(ink.hover)).OnClick(func() {
						a.settingsView.open.Set(false)
					})
				})
			})
		})
	})
}

func (a *app) globalGlassDialog() {
	sv := &a.settingsView
	if !sv.open.Get() {
		sv.confirmGlass.Set(false)
	}
	a.dialog("confirm-global-glass", 0.25, sv.confirmGlass, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Style(style.Width(410)).Style(style.TextColor(ink.text)).Label("全局液态玻璃确认")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(ink, "开启全局液态玻璃？", "", func() { sv.confirmGlass.Set(false) })
			ui.Row().Style(style.Padding(0, 28, 0, 28), style.Gap(8), style.Align(style.Start)).Children(func() {
				ui.Icon(iconWarn).Style(style.Width(16), style.Height(16), style.NoShrink(true), style.TextColor(warnColor))
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("实时折射会增加性能开销，部分背景下文字可能略难读。").
					Style(style.FontSize(13), style.LineHeight(1.4), style.TextColor(ink.muted), style.Shrink(1), style.MinWidth(0))
			})
			dialogFooter(func() {
				// TODO(mygo 1.0): this handler changes sv.confirmGlass.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
				settingButton(ink, "取消", nil, false, false).OnClick(func() {
					sv.confirmGlass.Set(false)
					// The switch that asked is made again from the setting,
					// which the cancel left off: its own state still shows
					// the asking click, and the next click would not ask.
					a.changed()
				})
				// TODO(mygo 1.0): this handler changes a.settings.GlobalGlass, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
				primaryButton("确认开启", nil, a.pal, false).OnClick(func() {
					sv.confirmGlass.Set(false)
					a.settings.GlobalGlass = true
					a.leavePowerSaver()
					a.changed()
				})
			})
		})
	})
}

// settingsSidebar keeps the destinations, and the search over all of them,
// visible while their contents scroll.
func (a *app) settingsSidebar() {
	ink := a.inkOn(false)
	searching := func() bool { return strings.TrimSpace(settingsQuery.Get()) != "" }
	line := ink.line
	ui.Column().Key("settings-nav").Style(style.Width(224), style.NoShrink(true), style.Padding(22, 12, 16, 14), style.Gap(2)).Label("设置分类").Draw(func(p *ui.Painter, r ui.Rect) {
		// A hairline between it and what it lists.
		p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 20, W: 1, H: r.H - 40}, line, 0)
	}).Children(func() {
		field := ui.Row().Key("settings-search").Style(style.Height(34), style.Padding(0, 10, 0, 10), style.Gap(8), style.Radius(8), style.Align(style.Center), style.Background(ink.hover), style.Margin(0, 0, 12, 0))
		field.Children(func() {
			ui.Icon(iconSearch).Style(style.Width(15), style.Height(15), style.NoShrink(true), style.TextColor(ink.muted))
			in := ui.TextInputBase(settingsQuery)
			in.Placeholder("搜索")
			in.Key("settings-query")
			in.Ref(&a.settingsView.searchBox)
			in.Style(style.Grow(1), style.MinWidth(0), style.FontSize(13))
			in.Label("搜索设置")
			in.OnChange(func() {
				a.settingsView.query = settingsQuery.Peek()
			})
			ui.Show(func() bool { return settingsQuery.Get() != "" }, func() {
				iconButton(iconX, 11, ink.muted, "清除搜索").Style(style.Width(22), style.Height(22)).OnClick(func() {
					settingsQuery.Set("")
					a.settingsView.query = ""
				})
			})
		})
		ui.ScrollView().Key("settings-nav-list").Style(style.Grow(1), style.MinHeight(0), style.Gap(2), style.Margin(0, -6, 0, -6), style.Padding(0, 6)).Children(func() { a.settingsNavItems(ink, searching) })
	})
}

// settingsNavItems are the categories: who listens first, as a card,
// then the rest, each with its icon on a small square, the accent's
// where it is the one chosen.
func (a *app) settingsNavItems(ink paneInk, searching func() bool) {
	for i, category := range settingsCategories {
		i := i
		selected := func() bool { return settingsTab.Get() == settingsCategory(i) && !searching() }
		account := settingsCategory(i) == settingsAccount
		button := ui.ButtonBase().Key(category.label).Style(
			style.Gap(10), style.Align(style.Center), style.Justify(style.Start),
			style.Background(func() style.Color {
				if selected() {
					return ink.press
				}
				return style.Transparent
			}),
			style.Hover(style.Background(ink.hover.Alpha(0.6))),
			style.TextColor(ink.text),
		).FocusRing(false).Label("设置分类：" + category.label).Selected(selected)
		if account {
			button.Style(style.Padding(8, 10), style.Radius(14), style.Margin(0, 0, 12, 0))
		} else {
			button.Style(style.Height(36), style.PaddingX(8), style.Radius(8))
			if category.gap {
				button.Style(style.Margin(12, 0, 0, 0))
			}
		}
		button.Children(func() {
			if account {
				name, sub := "未登录", "登录网易云账号"
				if a.profile != nil {
					name, sub = a.profile.Nickname, "网易云账号"
					a.avatar(a.profile.AvatarURL, 42, ink.press)
				} else {
					ui.Box().Style(style.Width(42), style.Height(42), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Background(ink.press)).Children(func() {
						ui.Icon(iconUser).Style(style.Width(20), style.Height(20), style.TextColor(ink.muted))
					})
				}
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(name).Style(style.FontSize(15), style.FontWeight(600), style.SingleLine(true))
					ui.Text(sub).Style(style.FontSize(12), style.TextColor(ink.muted), style.SingleLine(true))
				})
				return
			}
			// One color in the whole list: the accent, on the one chosen.
			ui.Box().Style(
				style.Width(24), style.Height(24), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
				style.Background(func() style.Color {
					if selected() {
						return a.pal.accent
					}
					return ink.hover
				}),
			).Children(func() {
				ui.Icon(category.icon).Style(style.Width(15), style.Height(15), style.TextColor(func() style.Color {
					if selected() {
						return white
					}
					return ink.muted
				}))
			})
			ui.Text(category.label).Style(style.FontSize(14))
		})
		button.OnClick(func() {
			a.settingsView.tab = settingsCategory(i)
			a.settingsView.query = ""
			settingsTab.Set(settingsCategory(i))
			settingsQuery.Set("")
		})
	}
}

// A settingsKit builds the rows of the settings: in groups, on cards, with
// hairlines between. While the listener searches, it builds only the rows
// whose words match, and the groups and categories that have one; to know
// which, a category is first run as a probe, which counts rows and builds
// nothing.
type settingsKit struct {
	a     *app
	c     *ui.Context
	ink   paneInk
	query string // what is searched, lowered; empty while not searching
	// searching is whether the listener searches, while a group whose
	// title matched shows all its rows, query emptied.
	searching bool
	probe     bool // counting the rows that match, building nothing
	// plain is the settings' own way with rows: a row is its name and
	// its control, on one line; what more there is to say of it is said
	// under its card (foot), or as the pointer rests on it, unless it
	// is a caution, or says how things stand (settingRow.keep).
	plain bool
	hits  int // rows that matched in a probe
	rows  int // rows on the card being built
}

// A settingRow is a row of a setting, as it says it.
type settingRow struct {
	label, desc string
	tip         string // said in full as the pointer is over the ⓘ
	warn        bool   // its desc is a word of caution
	badge       string // a word on a capsule beside its label, as 未开放
	sub         bool   // it belongs to the row above it
	keep        bool   // its desc says how things stand: shown whatever the kit
	opens       *rowOpens
}

// rowOpens is a row that opens what is under it, all of it a button, as
// a disclosure's row in System Settings: its chevron turns as it opens.
type rowOpens struct {
	key, name string // name is what it is called, as 管理台历内容
	open      bool
	toggle    func()
	hovered   bool        // whether the pointer is over it
	lit       style.Color // its light under the pointer
	at        ui.Rect     // where it is in the window, for what it opens to grow out of
}

func (k *settingsKit) match(texts ...string) bool {
	if k.query == "" {
		return true
	}
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), k.query) {
			return true
		}
	}
	return false
}

// count runs rows as a probe, saying how many match.
func (k *settingsKit) count(rows func()) int {
	probe, hits := k.probe, k.hits
	k.probe, k.hits = true, 0
	rows()
	n := k.hits
	k.probe, k.hits = probe, hits
	return n
}

// group is a titled card of rows. A search matching its title shows all of
// them.
func (k *settingsKit) group(title string, rows func()) {
	q := k.query
	defer func() { k.query = q }()
	if q != "" && k.match(title) {
		k.query = ""
	}
	if k.probe {
		if q != "" && k.query == "" {
			k.hits++
			return
		}
		rows()
		return
	}
	if k.query != "" && k.count(rows) == 0 {
		return
	}
	top := float32(18)
	if k.plain {
		top = 24
	}
	// TODO(mygo 1.0): .TextColor(k.ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(title).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(k.ink.muted), style.Margin(top, 0, 8, 16))
	k.card(rows)
}

// cardColors are the fill and edge of a card on the settings' pane.
func (a *app) cardColors() (fill, edge style.Color) {
	if a.pal.dark {
		return white.Alpha(0.05), white.Alpha(0.09)
	}
	return white.Alpha(0.6), style.RGBA(0, 0, 0, 0.07)
}

func (k *settingsKit) card(rows func()) {
	n := k.rows
	k.rows = 0
	fill, edge := k.a.cardColors()
	// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Style(style.Background(fill))
	if k.plain {
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		card.Style(style.Radius(14))
	} else {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		card.Style(style.Radius(20)).Style(style.BorderWidth(0.5), style.BorderColor(edge))
	}
	card.Children(rows)
	k.rows = n
}

// stateRow is a row whose desc says how things stand, not what it is.
func (k *settingsKit) stateRow(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc, keep: true}, control)
}

// row is a setting and its control.
func (k *settingsKit) row(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc}, control)
}

// sub is a setting of the one above it, shown while that one is on.
func (k *settingsKit) sub(label, desc string, on bool, control func()) {
	if !on && !k.searching {
		return
	}
	k.rowOf(settingRow{label: label, desc: desc, sub: true}, control)
}

func (k *settingsKit) rowOf(r settingRow, control func()) {
	if !k.match(r.label, r.desc, r.tip) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	ink := k.ink
	first := k.rows == 0
	k.rows++
	left := float32(20)
	if r.sub {
		left = 48
	}
	line := ink.line.Alpha(0.75)
	sub := r.sub
	if k.plain {
		k.plainRow(r, first, control)
		return
	}
	row := k.rowOpening(r.opens)
	row.Style(style.Padding(11, 20, 11, left), style.Gap(20), style.Align(style.Center), style.MinHeight(62)).
		Draw(func(p *ui.Painter, b ui.Rect) {
			rowLit(p, b, r.opens)
			if !first {
				p.Fill(ui.Rect{X: b.X + 20, Y: b.Y, W: b.W - 40, H: 1}, line, 0)
			}
			if sub {
				p.Fill(ui.Rect{X: b.X + 30, Y: b.Y + 16, W: 2, H: b.H - 32}, line, 1)
			}
		}).
		Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Text(r.label).Style(style.FontSize(14), style.FontWeight(500), style.Shrink(1), style.MinWidth(0))
					if r.badge != "" {
						// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(ink.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Height(20), style.Padding(0, 8, 0, 8), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Background(ink.hover), style.BorderWidth(0.5), style.BorderColor(ink.line)).Children(func() {
							// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(r.badge).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(ink.muted))
						})
					}
					if r.tip != "" {
						infoTip(r.tip, ink)
					}
				})
				if r.desc != "" {
					if r.warn {
						ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
							ui.Icon(iconWarn).Style(style.Width(13), style.Height(13), style.NoShrink(true), style.TextColor(warnColor))
							ui.Text(r.desc).Style(style.FontSize(12.5), style.TextColor(warnColor), style.LineHeight(1.4), style.Shrink(1), style.MinWidth(0))
						})
					} else {
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(r.desc).Style(style.FontSize(12.5), style.TextColor(ink.muted), style.LineHeight(1.4))
					}
				}
			})
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(control)
		})
}

// plainRow is a row as the settings have them: its name, and its
// control at the end of the line; under its name what it has to say
// only if that is a caution or how things stand, or while searching,
// where it may be what was found.
func (k *settingsKit) plainRow(r settingRow, first bool, control func()) {
	ink := k.ink
	line := ink.line.Alpha(0.75)
	// Under its name only a caution, or anything while searching, where it
	// may be what was found. How things stand is its value, at its end
	// (keep); what it is, said as the pointer rests on its name.
	said := r.desc != "" && (r.warn || k.searching)
	state := r.keep && r.desc != "" && !said
	row := k.rowOpening(r.opens)
	row.Style(style.Padding(4, 12, 4, 16), style.Gap(16), style.Align(style.Center), style.MinHeight(48)).
		Draw(func(p *ui.Painter, b ui.Rect) {
			rowLit(p, b, r.opens)
			if !first {
				p.Fill(ui.Rect{X: b.X + 16, Y: b.Y, W: b.W - 16, H: 1}, line, 0)
			}
		}).
		Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					label := ui.Text(r.label).Style(style.FontSize(14), style.Shrink(1), style.MinWidth(0))
					if r.sub {
						// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
						label.Style(style.TextColor(ink.muted))
					}
					// Said as the pointer rests on its name, not anywhere on
					// the row; its ⓘ's words too, which has no ⓘ any more.
					tip := r.tip
					if r.desc != "" && !said && !state {
						tip = strings.TrimSpace(r.desc + "\n" + r.tip)
					}
					if tip != "" {
						label.Tooltip(tip)
					}
					if r.badge != "" {
						// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Height(20), style.Padding(0, 8, 0, 8), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Background(ink.hover)).Children(func() {
							// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(r.badge).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(ink.muted))
						})
					}
				})
				if said {
					color := ink.muted
					if r.warn {
						color = warnColor
					}
					// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(r.desc).Style(style.FontSize(12), style.TextColor(color), style.LineHeight(1.4))
				}
			})
			ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).Children(func() {
				if state {
					// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(r.desc).Style(style.FontSize(14), style.TextColor(ink.muted), style.SingleLine(true), style.Shrink(1), style.MinWidth(0), style.Margin(0, 6, 0, 0)).Tooltip(r.desc)
				}
				control()
			})
		})
}

// infoTip is an ⓘ that says tip as the pointer is over it.
func infoTip(tip string, ink paneInk) {
	ui.Box().Key("tip").Style(style.Width(16), style.Height(16), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Tooltip(tip).Label(tip).Children(func() {
		// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconInfo).Style(style.Width(14), style.Height(14), style.TextColor(ink.faint))
	})
}

// block is a part of a card that is not a row, found by words.
func (k *settingsKit) block(words string, fn func()) {
	if !k.match(words) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	k.rows++
	fn()
}

// button is an action of the settings: its words, with no capsule round
// them, in the accent; grey, red under the pointer, for one that takes
// something away (danger). A row has one control: a switch, a value with
// its ⌄ (choose, menu) or this.
func (k *settingsKit) button(key any, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := settingAction(k.ink, k.a.pal.accent, label, icon, disabled, danger).Key(key)
	b.OnClick(func() {
		k.a.pressedFrom(b, 14) // what it opens flies out of it
	})
	return b
}

// settingAction is an action of the settings' rows (settingsKit.button).
func settingAction(ink paneInk, accent style.Color, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	fg := accent
	if danger {
		fg = ink.muted
	}
	b := ui.ButtonBase().Style(
		style.Height(32), style.Padding(0, 8, 0, 8), style.Gap(5), style.Radius(8), style.Align(style.Center), style.NoShrink(true),
		style.Background(style.Transparent), style.Hover(style.Background(ink.hover)),
		style.TextColor(fg),
		style.Disabled(style.Opacity(0.4)),
		ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}),
	).FocusRing(false).Label(label).Disabled(disabled)
	if danger {
		b.Style(style.Hover(style.TextColor(dangerColor)))
	}
	b.Children(func() {
		if icon == iconPlus {
			ui.Icon(icon).Style(style.Width(13), style.Height(13))
		}
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(500), style.SingleLine(true))
	})
	return b
}

// pick is a segmented control, for a choice of two or three short words
// (four characters at most, no membership tag): the rest are a value and
// its ⌄ (choose). It reports a change.
//
// The control keeps its choice in a signal of its own, seeded from *i as
// the row is made, and writes back to *i only as that signal moves: the
// bool the old form returned can never be true (it compares the seed with
// itself), so callers that waited on it never wrote the setting the
// switch showed. The pick form below runs do with the choice as it is
// made, like toggle's then, and the bool form is kept for the callers
// that still read it — they go through pickDo instead.
// sigBool/sigStr/sigFloat are a settings control's value signal, kept
// with the app by key: a signal made per build dies with the build, and
// the rebuild a choice causes (changed bumps the revision) would reseed
// the control from the setting it has not written yet — the switch
// springs back, the dropdown snaps back, the slider jumps home. Kept
// across rebuilds, the signal is the control's state. It is reseeded
// from the page's value only as segmentedOf reseeds its choice: when
// the page now opens with a different seed than the last build did
// AND the signal still holds that opening value (the page moved it
// elsewhere). A seed that differs because the caller reseeded from
// its still-unwritten setting after a choice — the signal already
// past the opening value — is not followed: the choice stands.
func (k *settingsKit) sigBool(key string, seed bool) *ui.Signal[bool] {
	if k.a.kitSigBool == nil {
		k.a.kitSigBool = map[string]*ui.Signal[bool]{}
		k.a.kitSeedBool = map[string]bool{}
	}
	sig, ok := k.a.kitSigBool[key]
	if !ok {
		sig = ui.NewSignal(seed)
		k.a.kitSigBool[key] = sig
		k.a.kitSeedBool[key] = seed
		return sig
	}
	if k.a.kitSeedBool[key] != seed && sig.Peek() == k.a.kitSeedBool[key] {
		sig.Set(seed)
		k.a.kitSeedBool[key] = seed
	}
	return sig
}

func (k *settingsKit) sigStr(key, seed string) *ui.Signal[string] {
	if k.a.kitSigStr == nil {
		k.a.kitSigStr = map[string]*ui.Signal[string]{}
		k.a.kitSeedStr = map[string]string{}
	}
	sig, ok := k.a.kitSigStr[key]
	if !ok {
		sig = ui.NewSignal(seed)
		k.a.kitSigStr[key] = sig
		k.a.kitSeedStr[key] = seed
		return sig
	}
	if k.a.kitSeedStr[key] != seed && sig.Peek() == k.a.kitSeedStr[key] {
		sig.Set(seed)
		k.a.kitSeedStr[key] = seed
	}
	return sig
}

func (k *settingsKit) sigFloat(key string, seed float64) *ui.Signal[float64] {
	if k.a.kitSigFloat == nil {
		k.a.kitSigFloat = map[string]*ui.Signal[float64]{}
		k.a.kitSeedFloat = map[string]float64{}
	}
	sig, ok := k.a.kitSigFloat[key]
	if !ok {
		sig = ui.NewSignal(seed)
		k.a.kitSigFloat[key] = sig
		k.a.kitSeedFloat[key] = seed
		return sig
	}
	if k.a.kitSeedFloat[key] != seed && sig.Peek() == k.a.kitSeedFloat[key] {
		sig.Set(seed)
		k.a.kitSeedFloat[key] = seed
	}
	return sig
}

func (k *settingsKit) pick(key, label string, i *int, labels ...string) bool {
	return k.a.segmentedControl(i, labels, true, nil)
}

// pickDo is pick whose choice runs do as it is made.
func (k *settingsKit) pickDo(key, label string, i *int, do func(int), labels ...string) {
	k.a.segmentedNamed(key, i, do, labels...)
}

// pickTips is pick with each of labels explained, as the pointer rests on
// it, by its tip.
func (k *settingsKit) pickTips(key string, i *int, tips []string, labels ...string) bool {
	return k.a.segmentedTips(i, labels, tips)
}

// pickTipsDo is pickTips whose choice runs do as it is made.
func (k *settingsKit) pickTipsDo(key string, i *int, tips []string, do func(int), labels ...string) {
	segs := make([]segment, len(labels))
	for n, l := range labels {
		segs[n] = segment{label: l, tip: tips[n]}
	}
	k.a.segmentedOf(key, i, segs, true, do)
}

// pickIcons is pick of icons, named by labels, as 外观's sun, moon and
// screen.
func (k *settingsKit) pickIcons(key string, i *int, icons []*ui.SVG, labels ...string) bool {
	return k.a.segmentedIcons(i, icons, labels, nil)
}

// pickIconsDo is pickIcons whose choice runs do as it is made.
func (k *settingsKit) pickIconsDo(key string, i *int, icons []*ui.SVG, do func(int), labels ...string) {
	segs := make([]segment, len(labels))
	for n, l := range labels {
		segs[n] = segment{label: l, icon: icons[n]}
	}
	k.a.segmentedOf(key, i, segs, true, do)
}

// menu is a value with what can be done with it, as a folder's path: its
// ⌄ opens the actions, run with the one chosen.
func (k *settingsKit) menu(key, label, value string, actions []string, run func(i int)) {
	shown := k.sigStr(key, value)
	k.a.valueSelectDo(label, shown, actions, func(o string) {
		for i, act := range actions {
			if act == o {
				run(i)
			}
		}
		shown.Set(value)
	}).Key(key)
}

// confirm is an action that takes something away for good, as 清除: asked
// once, it asks again, red, for a few seconds, and does it only then.
func (k *settingsKit) confirm(key, label string, disabled bool, run func()) {
	v := &k.a.settingsView
	asking := ui.NewSignal(v.confirming == key && time.Since(v.confirmAt) < 4*time.Second)
	if asking.Peek() {
		ui.Current().After(time.Until(v.confirmAt.Add(4*time.Second)), func() { asking.Set(false) })
	}
	ui.Show(asking.Get, func() {
		ink := k.ink
		ink.muted = dangerColor
		b := settingAction(ink, k.a.pal.accent, "确认"+label, nil, disabled, true).Key(key)
		b.OnClick(func() {
			asking.Set(false)
			v.confirming = ""
			run()
		})
	}, func() {
		b := settingAction(k.ink, k.a.pal.accent, label, nil, disabled, true).Key(key)
		b.OnClick(func() {
			v.confirming, v.confirmAt = key, time.Now()
			asking.Set(true)
			k.a.pressedFrom(b, 14)
		})
	})
}

// addRow is a row that adds to the list over it, all of it a button: a +
// and its words in the accent, at the start of the line.
func (k *settingsKit) addRow(key, label string, run func()) {
	if !k.match(label) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	ink, accent := k.ink, k.a.pal.accent
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	b := ui.ButtonBase().Key(key).Style(
		style.Padding(4, 12, 4, 16), style.Gap(8), style.MinHeight(48), style.Align(style.Center), style.Justify(style.Start), style.Radius(8),
		style.Hover(style.Background(ink.hover)),
		style.TextColor(accent),
	).FocusRing(false).Label(label)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if !first {
			p.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 16, H: 1}, line, 0)
		}
	}).Children(func() {
		ui.Icon(iconPlus).Style(style.Width(14), style.Height(14), style.NoShrink(true))
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(500))
	})
	b.OnClick(func() {
		run()
	})
}

func settingButton(ink paneInk, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	fg := ink.text
	if danger {
		fg = dangerColor
	}
	b := ui.ButtonBase().Style(
		style.Height(32), style.Padding(0, 16, 0, 16), style.Gap(6), style.Radius(999), style.Align(style.Center), style.NoShrink(true),
		style.Background(ink.hover), style.Hover(style.Background(ink.press)),
		style.BorderWidth(0.5), style.BorderColor(ink.line),
		style.TextColor(fg),
		style.Disabled(style.Opacity(0.45)),
		style.Pressed(style.Scale(0.96)),
		ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: motionHover}),
	).FocusRing(false).Label(label).Disabled(disabled)
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500), style.SingleLine(true))
	})
	return b
}

// choose is a select of a setting among labels, calling pick with the one
// chosen.
func (k *settingsKit) choose(key, label, chosen string, labels []string, pick func(i int)) {
	v := k.sigStr(key, chosen)
	k.a.valueSelectDo(label, v, labels, func(o string) {
		for i, l := range labels {
			if l == o {
				pick(i)
			}
		}
	}).Key(key)
}

// toggle is the switch of a setting, calling then as it changes.
func (k *settingsKit) toggle(key, label string, on *bool, disabled bool, then func()) {
	v := k.sigBool(key, *on)
	b := settingSwitch(v)
	b.Key(key)
	b.Label(label)
	b.Disabled(disabled)
	b.OnChange(func() {
		*on = v.Peek()
		if then != nil {
			then()
		}
		k.a.changed()
	})
}

// settingsBody shows one category, keeping its scroll position between
// visits, or while the listener searches, what matches in all of them.
func (a *app) settingsBody() {
	c := ui.Current()
	// Clear of the pane's round corners, above and below, where its
	// scroll bar would stand out past them.
	viewport := ui.Box().Key("settings-viewport").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Margin(22, 0, 22, 0))
	// Keep settings text on the final target. An edge Effect resamples the
	// entire viewport, softening even the text well outside its fade band.
	viewport.Children(func() {
		// The pane's own background (dialogPane, settingsPanel) is built
		// once, as the settings open: a glass choice made inside it — a
		// glass kind pick, a material preset — takes effect live through
		// a live material binding there, following settingsRev, rather
		// than waiting for the pane to reopen.
		ui.Dynamic(func() {
			a.settingsView.query = settingsQuery.Get()
			a.settingsView.tab = settingsTab.Get()
			k := &settingsKit{a: a, c: c, ink: a.inkOn(false), plain: true, query: strings.ToLower(strings.TrimSpace(a.settingsView.query))}
			k.searching = k.query != ""
			key, scroll, label := any(a.settingsView.tab), a.settingsView.scroll[a.settingsView.tab], settingsCategories[a.settingsView.tab].label
			if k.query != "" {
				key, scroll, label = "search", a.settingsView.searchScroll, "搜索"
			}
			page := ui.ScrollView().Key(key).Label(label+"设置项").TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(4, 30, 12, 26))
			if a.motion != motionOff {
				// The category before goes at once, nearly: the next comes in
				// over where it was.
				page.Style(appear(settingsLeave, false, nil, &motion{})...)
			}
			// Not as the settings open: they come in whole.
			swap := a.motion != motionOff && !a.dialogScaling
			if swap {
				// The scroll only fades, its clip where it is: moved, a clip
				// is drawn on the CPU, and the whole page with it.
				a.enterAfterPaint(page, style.Transform{}, motionSwap)
			}
			page.Children(func() {
				// A setting turned changes what the page shows of it.
				ui.DynamicOn(a.settingsRev.Get, func(int) {
					if k.query == "" {
						cat := settingsCategories[a.settingsView.tab]
						col := ui.Column().Key(a.settingsView.tab)
						if swap {
							// What it holds rises, only moved: a move the renderer
							// folds into where it draws.
							a.enterAfterPaint(col, style.Transform{Y: 8}, motionSwap)
						}
						col.Children(func() {
							ui.Text(cat.label).Style(style.FontSize(26), style.FontWeight(700), style.Margin(0, 40, 0, 4))
							a.settingsPage(k, a.settingsView.tab)
						})
						return
					}
					ui.Text("搜索结果").Style(style.FontSize(26), style.FontWeight(700), style.Margin(0, 40, 0, 4))
					found := false
					for cat := settingsCategory(0); cat < settingsCategoryCount; cat++ {
						if k.count(func() { a.settingsPage(k, cat) }) == 0 {
							continue
						}
						found = true
						ui.Column().Key(cat).Children(func() {
							ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(22, 0, -10, 4)).Children(func() {
								ui.Box().Style(style.Width(22), style.Height(22), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Background(k.ink.hover)).Children(func() {
									ui.Icon(settingsCategories[cat].icon).Style(style.Width(14), style.Height(14), style.TextColor(k.ink.muted))
								})
								ui.Text(settingsCategories[cat].label).Style(style.FontSize(16), style.FontWeight(700))
							})
							a.settingsPage(k, cat)
						})
					}
					if !found {
						ui.Column().Style(style.Padding(80, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Icon(iconSearch).Style(style.Width(28), style.Height(28), style.TextColor(k.ink.faint))
							ui.Text("没有找到「"+strings.TrimSpace(a.settingsView.query)+"」相关的设置").Style(style.FontSize(14), style.TextColor(k.ink.muted))
						})
					}
				})
			})
		})
	})
}

// settingsPage is the groups of a category.
func (a *app) settingsPage(k *settingsKit, category settingsCategory) {
	switch category {
	case settingsAccount:
		a.settingsAccountPage(k)
	case settingsPlayback:
		a.settingsPlaybackPage(k)
	case settingsNowPlaying:
		a.settingsNowPlayingPage(k)
	case settingsLyrics:
		a.settingsLyricsPage(k)
	case settingsAppearance:
		a.settingsAppearancePage(k)
	case settingsHome:
		a.settingsHomePage(k)
	case settingsStorage:
		a.settingsStoragePage(k)
	case settingsSystem:
		a.settingsSystemPage(k)
	case settingsAbout:
		a.settingsAboutPage(k)
	}
}

func (a *app) settingsAccountPage(k *settingsKit) {
	ink := k.ink
	// The account card follows who is signed in: signing out with
	// the settings open used to leave the old profile standing there.
	if a.profileRev == nil {
		a.profileRev = ui.NewSignal(0)
	}
	ui.DynamicOn(a.profileRev.Get, func(int) { a.settingsAccountCard(k, ink) })
}

func (a *app) settingsAccountCard(k *settingsKit, ink paneInk) {
	// The account and what it is told of the plays: one card.
	k.group("网易云账号", func() {
		defer a.scrobbleRow(k)
		if a.profile == nil {
			k.row("未登录", "登录后，每日推荐与歌单将根据你的口味生成", func() {
				// TODO(mygo 1.0): this handler changes a.settingsView.open.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.PrimaryButton("扫码登录").Key("login").OnClick(func() {
					a.settingsView.open.Set(false)
					a.openLogin()
				})
			})
			return
		}
		prof := a.profile
		k.block("账号 登录 头像 昵称 退出登录 "+prof.Nickname, func() {
			ui.Row().Style(style.Padding(16, 20), style.Gap(14), style.Align(style.Center)).Children(func() {
				a.avatar(prof.AvatarURL, 52, ink.press)
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Text(prof.Nickname).Style(style.FontSize(16), style.FontWeight(700), style.SingleLine(true))
					if len(a.vip) == 0 {
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("已登录网易云音乐").Style(style.FontSize(12.5), style.TextColor(ink.muted))
					}
					for i, m := range a.vip {
						ui.Row().Key(i).Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							memberTag(m, false)
							// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(m.Expires.Format("2006.01.02")+" 到期").Style(style.FontSize(12), style.TextColor(ink.muted), style.SingleLine(true))
						})
					}
				})
				b := k.button("logout", "退出登录", iconSignOut, false, true)
				b.OnClick(func() {
					a.growFrom("sign-out", b, 14)
					a.askSignOut()
				})
			})
		})
	})
}

// scrobbleRow is whether the plays count on NetEase, under the account.
func (a *app) scrobbleRow(k *settingsKit) {
	s := &a.settings
	if !scrobbleWorks {
		// Shown, but not to be turned on, while NetEase counts none of
		// the plays told it: off whatever 1.2.0 kept.
		k.rowOf(settingRow{label: "计入网易云听歌记录", badge: "未开放", desc: "网易云目前不会计入第三方客户端发来的听歌记录，修好后再开放",
			tip: "把听完或听满 30 秒的歌计入账号的听歌时长和排行"}, func() {
			settingSwitch(ui.NewSignal(false)).Key("scrobble").Label("计入网易云听歌记录（未开放）").Disabled(true)
		})
		return
	}
	k.rowOf(settingRow{label: "计入网易云听歌记录", desc: "以网易云 Mac 客户端的身份上报，理论上有账号风险，社区暂无封号案例",
		tip: "听完或听满 30 秒的歌会计入最近播放、听歌排行和累计听歌，网易云几分钟后才显示。这是网易云未公开的接口，以官方 Mac 客户端的身份发送：理论上存在账号风险，目前社区里还没有因此被封号的案例；网易云也可能随时不再计入。默认关闭", warn: true}, func() {
		k.toggle("scrobble", "计入网易云听歌记录", &s.Scrobble, a.profile == nil, nil)
	})
}

func (a *app) settingsPlaybackPage(k *settingsKit) {
	s := &a.settings
	k.group("音质与声音", func() {
		k.rowOf(settingRow{label: "播放音质", desc: "无损与 Hi-Res 需要黑胶 VIP，超清母带需要黑胶 SVIP，切换后立即生效",
			tip: "会员不够时，播放所能播放的最高音质"}, func() {
			labels := make([]string, len(qualityLevels))
			chosen := qualityLevels[2].label
			for i, q := range qualityLevels {
				labels[i] = q.label
				if q.level == s.Quality {
					chosen = q.label
				}
			}
			k.choose("quality", "播放音质", chosen, labels, func(i int) {
				if why := a.levelLocked(qualityLevels[i].level); why != "" {
					a.toast.Set(why)
					return
				}
				a.setQuality(qualityLevels[i].level)
			})
		})
		k.row("音量均衡", "按网易云测得的响度调整音量，让每首歌听起来一样响", func() {
			k.toggle("normalize", "音量均衡", &s.Normalize, false, func() { a.pl.SetVolume(a.volume) })
		})
		// Smart, how far it goes is the row's value; otherwise what it is,
		// its tooltip.
		transitionRow, desc := k.row, "一首歌放完、接上下一首的方式，只对歌曲生效；开启后手动切歌也会短暂淡入淡出"
		if s.transition() == transitionSmart && a.smartLevel() != "" {
			transitionRow, desc = k.stateRow, a.smartLevel()
		}
		transitionRow("歌曲过渡", desc, func() {
			i := s.transition()
			k.pickTipsDo("transition", &i, []string{
				"一首放完再放下一首",
				"每首歌快结束时渐渐变轻，下一首渐渐响起",
				"像 DJ 一样接歌：先听两首歌的节奏和结尾，再自动决定是在鼓点上直接切过去，还是慢慢叠过去；两首速度接近时会对齐鼓点。不会盖住最后一句歌词，专辑里连着的歌照原样播放",
			}, func(picked int) {
				s.setTransition(picked)
				a.changed()
				a.useAutomix()
			}, "关闭", "淡入淡出", "智能混音")
		})
		a.automixRow(k, s.transition() == transitionSmart)
		k.sub("使用完全体", "打开后，换歌前后约两分钟，后台会额外占用 400 MB～1 GB 内存", s.transition() == transitionSmart && a.automixReady(), func() {
			k.toggle("automix-use", "使用完全体", &s.AutomixUse, false, a.useAutomix)
		})
		k.sub("鼓点加花", "换歌前，上一首的鼓越敲越密、越来越快，在下一首进来的那一刻落下", a.automixInUse(), func() {
			k.toggle("build-up", "鼓点加花", &s.BuildUp, false, nil)
		})
		if s.transition() == transitionFade {
			k.sub("淡入淡出时长", "两首歌最多重叠的时间；歌很短时会缩短，不超过一首的四分之一", true, func() {
				labels := make([]string, len(crossfadeChoices))
				chosen := ""
				for i, n := range crossfadeChoices {
					labels[i] = fmt.Sprintf("%d 秒", n)
					if n == a.crossfadeSec() {
						chosen = labels[i]
					}
				}
				k.choose("crossfade-sec", "淡入淡出时长", chosen, labels, func(i int) {
					s.CrossfadeSec = crossfadeChoices[i]
					a.changed()
				})
			})
		}
		// On, the preset is the row's value; off, what it is, its tooltip.
		effectsRow, desc := k.row, "均衡器与预设音效，对所有歌曲生效"
		if s.Effects.On {
			effectsRow, desc = k.stateRow, a.presetLabel()
		}
		effectsRow("音效", desc, func() {
			on := k.sigBool("effects-on", s.Effects.On)
			sw := settingSwitch(on)
			sw.Key("effects-on")
			sw.Label("开启音效")
			sw.OnChange(func() {
				s.Effects.On = on.Peek()
				a.effectsChanged()
				// Kept: the row's value follows the switch, and the
				// switch with it after a rebuild — a per-build
				// signal here kept neither (changed() reseeded it
				// from the unwritten setting, and nothing saved
				// until the effects dialog settled).
				a.effectsSettle()
				a.changed()
			})
		})
		k.sub("均衡器与预设", "", s.Effects.On, func() {
			b := k.button("effects-open", "调节…", nil, false, false)
			b.OnClick(func() {
				a.growFrom("effects", b, 14)
				a.openEffects()
			})
		})
		a.outputRow(k.row)
		a.exclusiveRow(k)
	})
	k.group("播放方式", func() {
		k.row("单击歌曲时", "替换列表：播放这首歌所在的整个列表；插播：这首歌插到正在播放的歌后面马上播放，原来的列表不变。搜索结果里的歌总是插播，页头的「播放全部」总是替换列表", func() {
			i := int(b2f(s.ClickAdds))
			k.pickDo("click-adds", "单击歌曲时", &i, func(picked int) {
				s.ClickAdds = picked == 1
				a.changed()
			}, "替换列表", "插播")
		})
		// How long is left is the row's value; set none, what it does is
		// its description.
		sleepRow := k.row
		if a.sleep.minutes != 0 || !a.sleep.at.IsZero() {
			sleepRow = k.stateRow
		}
		a.sleepRow(sleepRow)
		a.podcastSpeedRow(k.row)
		k.row("标出副歌", "在进度条上用浅色标出副歌，鼠标停在上面显示时间。网易云没有标的歌，按歌词里重复的段落推测", func() {
			k.toggle("chorus-marks", "在进度条上标出副歌", &s.ChorusMarks, false, nil)
		})
	})
	if a.captionsShown() {
		k.group("播客字幕", func() { a.captionSettings(k) })
	}
}

// scaleChoices are sizes of lyrics, from small to large, in tenths.
func scaleChoices(from, to int) (labels []string, values []float64) {
	for v := from; v <= to; v += 10 {
		labels = append(labels, fmt.Sprintf("%d%%", v))
		values = append(values, float64(v)/100)
	}
	return labels, values
}

// scaleLabel names a size of scaleChoices, 0 being 1.
func scaleLabel(v float64) string {
	if v <= 0 {
		v = 1
	}
	return fmt.Sprintf("%d%%", int(math.Round(v*10))*10)
}

// settingsThemeGroup chooses the theme and its colors.
func (a *app) settingsThemeGroup(k *settingsKit) {
	c, ink, s := k.c, k.ink, &a.settings
	k.group("主题", func() {
		k.row("外观", "浅色、深色，或跟着系统切换", func() {
			modes := []string{"light", "dark", "system"}
			i := 0
			for k, m := range modes {
				if m == s.Appearance {
					i = k
				}
			}
			k.pickIconsDo("appearance", &i, []*ui.SVG{iconSun, iconMoon, iconMonitor}, func(picked int) {
				// The new theme grows out of the segment chosen: the choice
				// is the setting's at once, the theme the window's once the
				// window as it was is kept (applyAppearance, in changed).
				s.Appearance = modes[picked]
				a.revealTheme(a.mk.segAt, a.changed)
			}, "浅色", "深色", "跟随系统")
		})
		// One row for where the accent comes from: a color of ours, the
		// desktop's, the cover's or one of the listener's own, a swatch
		// each, the one chosen ringed.
		k.row("主题色", "窗口和侧栏的底色、按钮与高亮都跟着它；也可以"+onSystem("跟随", "主题色")+"、当前歌曲的封面，或自己调一个颜色", func() {
			dark := c.Theme().Dark
			base := paletteFor(c.Theme())
			cover := s.AccentCover
			ui.Row().Key("accents").Style(style.Gap(2), style.Align(style.Center)).Children(func() {
				for _, ac := range accentColors {
					fill := base.accent
					if ac.hex != "" {
						fill = accentFor(style.Hex(ac.hex), dark)
					}
					a.accentSwatch("accent-"+ac.id, ink, "主题色："+ac.label, !cover && s.Accent == ac.hex, func(b ui.Element) { b.Style(style.Background(fill)) }, func() {
						s.Accent, s.AccentCover = ac.hex, false
						a.changed()
					})
				}
				// TODO(mygo 1.0): .Background(ink.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("accent-rule").Style(style.Width(1), style.Height(16), style.Margin(0, 6), style.Background(ink.line))
				if a.sysAccent != "" || s.Accent == accentSystem {
					sys := base.accent
					if a.sysAccent != "" {
						sys = accentFor(style.Hex(a.sysAccent), dark)
					}
					a.accentSwatch("accent-system", ink, onSystem("跟随", "主题色"), !cover && s.Accent == accentSystem, func(b ui.Element) {
						b.Style(style.Background(sys), style.Align(style.Center), style.Justify(style.Center)).Children(func() { ui.Icon(iconMonitor).Style(style.Width(11), style.Height(11), style.TextColor(white)) })
					}, func() {
						s.Accent, s.AccentCover = accentSystem, false
						a.changed()
					})
				}
				art := ""
				if tr := a.pl.Current(); tr != nil {
					art = tr.Album.PicURL
				}
				a.accentSwatch("accent-cover", ink, "跟随当前歌曲的封面", cover, func(b ui.Element) {
					if art == "" {
						b.Style(style.Background(ink.hover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Icon(iconDisc).Style(style.Width(12), style.Height(12), style.TextColor(ink.muted))
						})
						return
					}
					b.Children(func() { a.coverFill(art, 60, 11) })
				}, func() {
					s.AccentCover = !cover
					a.changed()
				})
				own := s.Accent != "" && s.Accent != accentSystem
				for _, ac := range accentColors {
					if ac.hex == s.Accent {
						own = false
					}
				}
				var at ui.Rect
				a.accentSwatch("accent-custom", ink, "自定义主题色", !cover && own, func(b ui.Element) {
					at = b.Bounds()
					b.Draw(func(pt *ui.Painter, r ui.Rect) { colorWheel(pt, r) })
				}, func() {
					a.growFromRect("accent", at, at.H/2) // the picker flies out of the wheel
					draft := base.accent
					if hex := a.chosenAccent(); hex != "" {
						draft = style.Hex(hex)
					}
					if a.settingsView.accentDraft.open == nil {
						a.settingsView.accentDraft.open = ui.NewSignal(false)
					}
					a.settingsView.accentDraft.open.Set(true)
					a.settingsView.accentDraft.color = draft
					a.redraw()
				})
			})
		})
	})
}

// accentSwatch is a swatch of the accent row: a round of 22, filled by
// fill, ringed 3 out while it is chosen and lifting a little under the
// pointer. It runs pick as it is clicked.
func (a *app) accentSwatch(key any, ink paneInk, label string, on bool, fill func(dot ui.Element), pick func()) {
	// The ring is the swatch's outline, 2 wide, leaving 2 between it and
	// the round: both laid out in the swatch and moved by its pose, so
	// they stay on one center at any scale.
	const box, dot = 30, 22
	b := ui.ButtonBase().Key(key).Style(
		style.Width(box), style.Height(box), style.Radius(999), style.Align(style.Center), style.Justify(style.Center),
		style.When(!on, style.Hover(style.Scale(1.08))),
		style.Pressed(style.Scale(0.94)),
		ui.Animate(&ui.Transition{Pose: true, Animation: motionHover}),
	).FocusRing(false).Label(label).Tooltip(label)
	b.OnClick(pick)
	b.Children(func() {
		if on {
			ui.Box().Key("ring").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(999), style.BorderWidth(2), style.BorderColor(ink.text)).PassThrough(true)
		}
		d := ui.Box().Key("dot").Style(style.Width(dot), style.Height(dot), style.Radius(999), style.BorderWidth(0.5), style.BorderColor(ink.line))
		fill(d)
	})
}

func (a *app) settingsStoragePage(k *settingsKit) {
	s := &a.settings
	k.group("下载", func() {
		k.row("下载音质", "可以和播放音质不同；无损、Hi-Res 与超清母带占用的空间大得多", func() {
			labels := make([]string, len(downloadLevels))
			chosen := downloadLevels[0].label
			for i, d := range downloadLevels {
				labels[i] = d.label
				if d.level == s.DownloadQuality {
					chosen = d.label
				}
			}
			k.choose("download-quality", "下载音质", chosen, labels, func(i int) {
				s.DownloadQuality = downloadLevels[i].level
				a.changed()
			})
		})
		folder := a.downloadFolder()
		k.row("存放位置", "下载文件夹："+folder+"\n歌曲会写入歌名、歌手、封面和歌词", func() {
			k.menu("download-folder", "下载文件夹", shortPath(folder), []string{"在资源管理器中打开", "更改位置…"}, func(i int) {
				if i == 0 {
					a.openDownloadFolder()
				} else {
					a.pickDownloadFolder()
				}
			})
		})
		a.downloadLayoutRows(k)
	})
	k.group("本地音乐", func() {
		for _, dir := range s.LocalFolders {
			k.row(filepath.Base(dir), dir, func() {
				k.menu("local-"+dir, filepath.Base(dir), shortPath(dir), []string{"在资源管理器中打开", "从本地音乐移除"}, func(i int) {
					if i == 0 {
						mygo.Shell.OpenPath(dir)
					} else {
						a.removeLibraryFolder(dir)
					}
				})
			})
		}
		k.addRow("local-add", "添加文件夹", a.pickLibraryFolder)
		k.row("优先播放本地同名歌曲", "在线歌曲和本地音乐、下载文件夹里的文件歌名、歌手相同且时长相差 2 秒以内时，直接播放本地文件。网易云客户端下载的文件不用打开也能认出", func() {
			k.toggle("prefer-local", "优先播放本地同名歌曲", &s.PreferLocal, false, a.noteLocalFiles)
		})
		if canRegisterOpenWith {
			if a.openWithOn == nil {
				on := openWithRegistered()
				a.openWithOn = &on
			}
			k.row("用 Cloudy 打开音乐文件", "加入 MP3、FLAC 的「打开方式」；要设为默认播放器，请在系统的默认应用设置里选择 Cloudy", func() {
				value, first := "未加入", "加入打开方式"
				if *a.openWithOn {
					value, first = "已加入", "从打开方式移除"
				}
				k.menu("open-with", "用 Cloudy 打开音乐文件", value, []string{first, "系统默认应用设置"}, func(i int) {
					switch {
					case i == 1:
						mygo.Shell.OpenExternal("ms-settings:defaultapps")
						return
					case *a.openWithOn:
						if err := unregisterOpenWith(); err != nil {
							a.toast.Set("移除失败：" + err.Error())
						} else {
							a.toast.Set("已移除；如果 Cloudy 是默认播放器，请在系统的默认应用设置里换一个")
						}
					default:
						if err := registerOpenWith(); err != nil {
							a.toast.Set("添加失败：" + err.Error())
						} else {
							a.toast.Set("已添加：在音乐文件上右键「打开方式」就能选择 Cloudy")
						}
					}
					on := openWithRegistered()
					a.openWithOn = &on
				})
			})
		}
	})
	k.group("缓存", func() {
		k.cacheMeter("song-cache", "歌曲", a.cacheUsed, s.CacheMB, k.a.pal.accent, a.clearCache)
		if a.art.disk != nil {
			k.cacheMeter("other-cache", "图片", a.otherUsed, s.OtherCacheMB, k.ink.muted, a.clearOtherCache)
		}
		k.row("歌曲缓存上限", "听过的歌保存在本机，再听不用等也不耗流量；满了先删最久没听的，下载的歌不算在里面", func() {
			labels := make([]string, len(cacheLimits))
			chosen := cacheLimits[2].label
			for i, l := range cacheLimits {
				labels[i] = l.label
				if l.mb == s.CacheMB {
					chosen = l.label
				}
			}
			k.choose("cache", "歌曲缓存上限", chosen, labels, func(i int) {
				s.CacheMB = cacheLimits[i].mb
				a.changed()
				a.applyCacheLimit()
			})
		})
		if a.art.disk != nil {
			k.row("图片缓存上限", "专辑封面、头像等图片保存在本机，翻页和下次启动时不用重新下载", func() {
				labels := make([]string, len(otherCacheLimits))
				chosen := otherCacheLimits[2].label
				for i, l := range otherCacheLimits {
					labels[i] = l.label
					if l.mb == s.OtherCacheMB {
						chosen = l.label
					}
				}
				k.choose("other-cache", "图片缓存上限", chosen, labels, func(i int) {
					s.OtherCacheMB = otherCacheLimits[i].mb
					a.changed()
					a.applyOtherCacheLimit()
				})
			})
		}
		where := songCacheDir(s.CacheFolder)
		k.row("存放位置", "缓存文件夹："+where+"；换位置时原来的缓存会被清除", func() {
			actions := []string{"在资源管理器中打开", "更改位置…"}
			if s.CacheFolder != "" {
				actions = append(actions, "恢复默认位置")
			}
			k.menu("cache-folder", "缓存文件夹", shortPath(where), actions, func(i int) {
				switch i {
				case 0:
					a.openCacheFolder()
				case 1:
					a.pickCacheFolder()
				case 2:
					a.setCacheFolder("")
				}
			})
		})
	})
}

// shortPath is a folder as a row's value says it: its last two names, the
// whole of it in the row's tooltip and its menu.
func shortPath(dir string) string {
	var parts []string
	for _, p := range strings.FieldsFunc(filepath.Clean(dir), func(r rune) bool { return r == '\\' || r == '/' }) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if n := len(parts); n > 2 {
		parts = parts[n-2:]
	}
	return strings.Join(parts, " › ")
}

// cacheMeter is a cache's row: how much of its room it takes, lit as the
// segments of a level meter, what that comes to, and 清除, which asks again.
func (k *settingsKit) cacheMeter(key, label string, used int64, limitMB int, lit style.Color, clear func()) {
	if !k.match(label+"缓存", "已用", "清除") {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	ink := k.ink
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	words := cacheAmount(used) + " / " + cacheAmount(int64(limitMB)<<20)
	switch {
	case used < 0:
		words = "正在计算…"
	case limitMB == 0:
		words = cacheAmount(used) + "，已关闭"
	}
	ui.Row().Key(key).Style(style.Padding(4, 12, 4, 16), style.Gap(16), style.MinHeight(52), style.Align(style.Center)).
		Draw(func(p *ui.Painter, b ui.Rect) {
			if !first {
				p.Fill(ui.Rect{X: b.X + 16, Y: b.Y, W: b.W - 16, H: 1}, line, 0)
			}
		}).
		Children(func() {
			ui.Text(label).Style(style.FontSize(14), style.Width(44), style.NoShrink(true))
			ui.Box().Key("meter").Style(style.Grow(1), style.Shrink(1), style.MinWidth(96), style.Height(14)).Label(label + "缓存 " + words).
				Draw(func(p *ui.Painter, r ui.Rect) {
					const n, gap = 48, 2
					w := (r.W - gap*(n-1)) / n
					on := 0
					if used > 0 && limitMB > 0 {
						on = int(math.Ceil(float64(used) / float64(int64(limitMB)<<20) * n))
						on = max(1, min(on, n))
					}
					for i := range n {
						col := ink.press
						if i < on {
							col = lit
						}
						p.Fill(ui.Rect{X: r.X + float32(i)*(w+gap), Y: r.Y, W: w, H: r.H}, col, w/2)
					}
				})
			// As wide in each row, for the meters to be as long.
			ui.Row().Style(style.Width(128), style.NoShrink(true), style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(words).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(ink.muted), style.SingleLine(true))
			})
			k.confirm(key+"-clear", "清除", used <= 0, clear)
		})
}

// cacheAmount says n bytes as the cache rows do: 76 MB, 1.2 GB, 2 GB.
func cacheAmount(n int64) string {
	if n >= 1<<30 {
		if g := float64(n) / (1 << 30); g == math.Trunc(g) {
			return fmt.Sprintf("%d GB", int(g))
		} else {
			return fmt.Sprintf("%.1f GB", g)
		}
	}
	return fmt.Sprintf("%d MB", max(n, 0)>>20)
}

func (a *app) settingsSystemPage(k *settingsKit) {
	s := &a.settings
	k.group("快捷键", func() {
		// Some taken by other programs is how it stands: the row's value.
		keysRow, keys := k.row, "在其他软件里也能用"
		if s.GlobalKeys && a.keys.taken > 0 {
			keysRow, keys = k.stateRow, fmt.Sprintf("有 %d 组被其他软件占用", a.keys.taken)
		}
		keysRow("全局快捷键", keys, func() {
			k.toggle("global-keys", "全局快捷键", &s.GlobalKeys, false, a.applyGlobalKeys)
		})
		k.sub("自定义快捷键", "", s.GlobalKeys, func() {
			b := k.button("shortcut-custom", "自定义…", nil, false, false)
			b.OnClick(func() {
				a.growFrom("shortcut-editor", b, 14)
				a.openShortcutEditor()
			})
		})
	})
	k.group("启动", func() {
		login := a.openAtLogin()
		k.row("开机时启动", onSystem("登录", "后自动打开 Cloudy"), func() {
			on := k.sigBool("open-at-login", login)
			sw := settingSwitch(on)
			sw.Key("open-at-login")
			sw.Label("开机时启动")
			sw.OnChange(func() {
				a.setOpenAtLogin(on.Peek())
				// The row and its 隐藏到托盘 sub-row follow the
				// setting's real state (the OS may refuse), where
				// a per-build signal kept its first visual state.
				a.bumpSettingsRev()
			})
		})
		k.row("托盘图标", "在通知栏或菜单栏保留图标；关掉后关闭窗口直接退出。这是行为开关，对性能影响很小", func() {
			on := ui.NewSignal(!s.HideTray)
			sw := settingSwitch(on)
			sw.Key("show-tray")
			sw.Label("托盘图标")
			sw.OnChange(func() {
				s.HideTray = !on.Peek()
				a.changed()
				a.applyTray()
			})
		})
		k.sub("隐藏到托盘", "开机自动打开时不弹出窗口，从托盘图标打开", login && !s.HideTray, func() {
			k.toggle("start-hidden", "开机启动时隐藏到托盘", &s.StartHidden, false, nil)
		})
	})
	k.group("窗口", func() {
		k.row("滚轮跟随", "鼠标滚轮每格滚动的距离如何到达：线性是立刻到位，60ms 与 150ms 是补间；快速连滚时 60ms 更跟手", func() {
			i := 2
			for n, m := range wheelModes {
				if m.id == s.Wheel {
					i = n
				}
			}
			k.pickTipsDo("wheel-follow", &i, []string{
				"每格立刻到位，像触控板",
				"每格用约 60ms 补间到达",
				"每格用约 150ms 补间到达，浏览器式",
			}, func(picked int) {
				s.Wheel = wheelModes[picked].id
				a.changed()
			}, wheelModes[0].label, wheelModes[1].label, wheelModes[2].label)
		})
		k.row("点击关闭按钮时", "隐藏到托盘时音乐继续播放，从托盘图标打开", func() {
			i := int(b2f(s.CloseQuits))
			k.pickDo("close-action", "点击关闭按钮时", &i, func(picked int) {
				s.CloseQuits = picked == 1
				a.changed()
			}, "隐藏到托盘", "退出")
		})
		k.row("迷你窗口", "用一个置顶的小窗口代替主窗口；托盘菜单里也能打开", func() {
			// TODO(mygo 1.0): this handler changes a.settingsView.open.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			k.button("mini", "打开", nil, false, false).OnClick(func() {
				a.settingsView.open.Set(false)
				a.showMini()
			})
		})
		k.row("重置窗口位置", "桌面歌词和迷你窗口回到主屏幕的默认位置，找不到它们时用", func() {
			k.button("reset-spots", "重置", nil, false, false).OnClick(func() {
				a.resetFloatSpots()
				a.say("reset-spots", "桌面歌词和迷你窗口已回到默认位置")
			})
		})
	})
	// Only on macOS, the one with a notch player (#375): its greeting turns
	// it on, and here it is turned off.
	if a.notch != nil {
		k.group("刘海播放器", func() {
			k.row("显示刘海播放器", "像灵动岛一样，指针在屏幕顶部的刘海处停一下，展开迷你播放器", func() {
				k.toggle("notch", "显示刘海播放器", &s.Notch, false, nil)
			})
			k.sub("播放时显示封面和波形", "显示在刘海两侧，可能遮挡刘海旁的菜单栏图标", s.Notch, func() {
				k.toggle("notch-activity", "播放时显示封面和波形", &s.NotchActivity, false, nil)
			})
			k.sub("在没有刘海的屏幕上常驻", "关闭时，把指针推到屏幕顶部中央才会出现，不遮挡菜单栏", s.Notch, func() {
				k.toggle("notch-virtual", "在没有刘海的屏幕上常驻", &s.NotchVirtual, false, nil)
			})
		})
	}
	k.group("任务栏与系统媒体", func() {
		k.row("任务栏播放进度", "在任务栏图标上显示当前歌曲播放到哪里，暂停时显示为黄色", func() {
			k.toggle("taskbar-progress", "任务栏播放进度", &s.TaskbarProgress, false, a.syncProgress)
		})
		choices := []string{"标准", "高清", "原图"}
		sizes := []int{600, 1080, -1}
		chosen := choices[0]
		for i, n := range sizes {
			if s.MediaCover == n {
				chosen = choices[i]
			}
		}
		k.row("系统媒体封面", "系统媒体控件和读取它的壁纸、小组件拿到的封面：标准 600 像素，高清 1080 像素；原图最清晰，但每首歌要多下载几 MB", func() {
			k.choose("media-cover", "系统媒体封面清晰度", chosen, choices, func(i int) {
				s.MediaCover = sizes[i]
				a.changed()
				a.useMediaCover(true)
			})
		})
		k.row("不下载原图封面", "即使上面选了原图也只取 600 像素：原图每首歌要多下几 MB，流量和磁盘都更省；封面略糊", func() {
			k.toggle("no-original-cover", "不下载原图封面", &s.NoOriginalCover, false, func() { a.useMediaCover(true) })
		})
	})
}

func (a *app) settingsAboutPage(k *settingsKit) {
	s := &a.settings
	k.group("软件信息", func() {
		k.block("软件信息 版本 许可证 源码 原项目 开源 "+mygo.App.Version(), func() { a.aboutCard(k) })
	})
	if a.updates {
		k.group("更新", func() {
			// When it last looked is the row's value; what it does, its
			// tooltip.
			checks := settingRow{label: "提醒新版本", desc: "每天检查一次是否有新版本"}
			if s.UpdateChecked > 0 {
				checks = settingRow{label: "提醒新版本", desc: "上次检查：" + commentTime(time.Unix(s.UpdateChecked, 0), time.Now()), keep: true, tip: "每天检查一次是否有新版本"}
			}
			k.rowOf(checks, func() {
				k.toggle("update-checks", "提醒新版本", &s.UpdateChecks, false, nil)
			})
			// Installing in the background goes with the checks,
			// which find what it installs.
			k.sub("自动安装更新", "后台发现新版本时直接装好，下次打开软件时生效；手动检查仍会先问你", s.UpdateChecks, func() {
				k.toggle("update-downloads", "自动安装更新", &s.UpdateInstall, false, nil)
			})
			a.channelRow(k)
			k.row("下载源", "自动：先连 GitHub，连不上再换镜像源；也可以固定用其中一个。无论从哪里下载，都会校验签名", func() {
				sources := updateSources()
				labels := make([]string, len(sources))
				chosen := sources[0].label
				for i, src := range sources {
					labels[i] = src.label
					if src.source == s.UpdateSource {
						chosen = src.label
					}
				}
				k.choose("update-source", "下载源", chosen, labels, func(i int) {
					s.UpdateSource = sources[i].source
					a.applyUpdateSource()
					a.changed()
				})
			})
			k.stateRow("当前版本 "+mygo.App.Version(), "新版本来自 GitHub 的 WJQSERVER/cloudy", func() {
				k.button("check-updates", "检查更新", nil, false, false).OnClick(func() {
					a.checkForUpdates()
				})
			})
		})
	}
	k.group("诊断", func() {
		k.row("诊断日志", "netease.log 记录与网易云之间的请求和登录过程，不含 Cookie 原文；crash.log 记录闪退时的错误。遇到登录失效或闪退时，把这两个文件发给作者", func() {
			k.button("diag-log", "在文件夹中显示", iconFolder, false, false).OnClick(func() {
				if path := netease.DiagLogPath(); path != "" {
					mygo.Shell.ShowItemInFolder(path)
				}
			})
		})
	})
}

// settingSlider is a slider of a setting, from 0 to 1, with how far it is
// said beside it. It keeps the settings as the pointer lets go, rather than
// at each step of a drag.
func (a *app) settingSlider(label string, v *float64, on bool, ink paneInk) {
	a.settingSliderK(nil, label, v, on, ink)
}

// settingSliderK is settingSlider whose signal lives with the app by
// key (a settings row's), seeded from *v: made per build, the signal
// reseeded from the setting on the let-go rebuild and the knob jumped
// home. A caller without a kit (the gallery's page-image slider)
// passes no kit and keeps a per-build signal, whose slider is made
// again with the row never rebuilding mid-drag.
func (a *app) settingSliderK(k *settingsKit, label string, v *float64, on bool, ink paneInk) {
	opacity := float32(1)
	if !on {
		opacity = 0.4
	}
	var value *ui.Signal[float64]
	if k != nil {
		value = k.sigFloat(label, *v)
	} else {
		value = ui.NewSignal(*v)
	}
	ui.Watch(value.Get, func(x, _ float64) { *v = x })
	pct := ui.NewMemo(func() int { return int(value.Get()*100 + 0.5) })
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Opacity(opacity)).Children(func() {
		s := ui.SliderBase(value, 0, 1, ui.SliderOptions{Step: 0.01})
		s.Key("slider")
		s.Style(style.Width(200), style.Height(22), style.Cursor(style.CursorPointer))
		s.FocusRing(false)
		s.Label(label)
		s.Disabled(!on)
		s.OnChange(func() {
			*v = value.Peek()
			a.settingsView.dirty = true
			a.redraw()
		})
		s.OnPress(func(down bool) {
			if down {
				a.settingsView.dirty = true
				return
			}
			if a.settingsView.dirty {
				a.settingsView.dirty = false
				a.settings.save()
				// What shows the setting is made again, at the let-go —
				// never mid-drag, which would remake the slider under
				// the pointer. A nil revision (no view made one) has
				// nothing to remake.
				if a.settingsRev != nil {
					a.settingsRev.Set(a.settingsRev.Get() + 1)
				}
				a.redraw()
			}
		})
		const thick = float32(4)
		accent := a.pal.accent
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			at := float32(value.Peek())
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, ink.press, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*at), H: thick}, accent, thick/2)
			const knob = 18
			k := ui.Rect{X: r.X + (r.W-knob)*at, Y: r.Y + (r.H-knob)/2, W: knob, H: knob}
			p.Shadow(k, knob/2, 0, 1, 4, 0, style.RGBA(0, 0, 0, 0.3))
			p.Fill(k, white, knob/2)
		})
		ui.Textf("%d%%", pct).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(ink.muted), style.Width(36), style.TextAlign(style.End))
	})
}
