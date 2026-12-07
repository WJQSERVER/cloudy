package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TODO(mygo 1.0): ui.Element is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type shortcutEditor struct {
	open      bool
	recording string
	capture   ui.Element
	err       string
	scroll    ui.ScrollState
}

func (a *app) openShortcutEditor() {
	a.keys.setup.open = true
	a.keys.setup.recording, a.keys.setup.err = "", ""
	// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
	a.keys.setup.scroll = ui.ScrollState{}
	a.redraw()
}

// shortcutOff is the key of an action the listener turned off, one by one
// (a viewer, 1.3.1): it then has none, not even its default.
const shortcutOff = "off"

func (a *app) shortcutDisplay(act shortcutAction) string {
	custom := strings.TrimSpace(a.settings.Shortcuts[act.id])
	if custom == shortcutOff {
		return "已禁用"
	}
	if !a.settings.GlobalKeys {
		if custom != "" {
			return keyLabel(custom)
		}
		if len(act.keys) > 0 {
			return keyLabel(act.keys[0])
		}
		return "未设置"
	}
	if custom != "" {
		if a.keys.bound[act.id] == "" {
			return keyLabel(custom) + "（未注册）"
		}
		return keyLabel(custom)
	}
	if key := a.keys.bound[act.id]; key != "" {
		return keyLabel(key)
	}
	if len(act.keys) > 0 {
		return keyLabel(act.keys[0]) + "（默认，未注册）"
	}
	return "未设置"
}

func shortcutDefaults(act shortcutAction) string {
	if len(act.keys) == 0 {
		return "默认未设置"
	}
	// Each default, in the order tried: the next where another app holds
	// the one before.
	labels := make([]string, len(act.keys))
	for i, k := range act.keys {
		labels[i] = keyLabel(k)
	}
	return "默认 " + strings.Join(labels, " / ")
}

// shortcutEditorDialog lists the global actions and records a new key for
// one of them, in the settings' card and rows, the keys drawn as keycaps.
// Escape cancels the recording, not the dialog.
func (a *app) shortcutEditorDialog() {
	c := ui.Current()
	s := &a.keys.setup
	if !s.open {
		s.recording = ""
	}
	a.pauseKeys(s.recording != "")
	ink := a.inkOn(false)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	a.dialog("shortcut-editor", 0.35, &s.open, func(panel ui.Element) {
		panel.Style(s.Width(min(640, w-80))).Style(s.MaxHeight(min(720, h-56))).Style(s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			capture := ui.Box().Key("shortcut-capture").Style(style.Width(1), style.Height(1)).Focusable().Ref(&s.capture).AutoFocus()
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			capture.HandleInput(func(ev ui.InputEvent) bool { return a.recordShortcut(ev) })
			hint := "选择一个功能录制组合键；按 Esc 取消本次录制"
			if !a.settings.GlobalKeys {
				hint = "全局快捷键已关闭；可以先保存组合键，开启后生效"
			}
			dialogHeader(ink, "自定义全局快捷键", hint, func() { s.open = false })
			k := &settingsKit{a: a, c: c, ink: ink}
			ui.ScrollView().Key("shortcut-list").Style(style.Grow(1), style.Shrink(1), style.Padding(0, 28, 4, 28)).TrackScroll(&s.scroll).Children(func() {
				k.card(func() {
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, act := range shortcutActions {
						recording := s.recording == act.id
						k.row(act.label, shortcutDefaults(act), func() {
							if recording {
								// TODO(mygo 1.0): .TextColor(a.pal.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("按下组合键…").Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(a.pal.accent))
							} else {
								keycaps(a.shortcutDisplay(act), ink)
							}
							label := "录制"
							if recording {
								label = "取消"
							}
							// TODO(mygo 1.0): this handler changes s.recording, s.err, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							k.button("record-"+act.id, label, nil, false, false).Style(style.Width(72), style.Justify(style.Center)).OnClick(func() {
								if recording {
									s.recording, s.err = "", ""
								} else {
									s.recording, s.err = act.id, ""
									s.capture.Focus()
								}
								a.redraw()
							})
							// Off, one by one: a key the listener needs in
							// another app, say. On again, it has its
							// default.
							off := strings.TrimSpace(a.settings.Shortcuts[act.id]) == shortcutOff
							toggle := "禁用"
							if off {
								toggle = "启用"
							}
							// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
							k.button("off-"+act.id, toggle, nil, false, false).Style(style.Width(60), style.Justify(style.Center)).OnClick(func() {
								if !recording {
									a.setShortcutOff(act, !off)
								}
							})
						})
					}
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if s.err != "" {
					ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Margin(10, 0, 0, 18)).Children(func() {
						ui.Icon(iconWarn).Style(style.Width(13), style.Height(13), style.TextColor(warnColor))
						ui.Text(s.err).Style(style.FontSize(12.5), style.TextColor(warnColor))
					})
				}
			})
			dialogFooter(func() {
				// TODO(mygo 1.0): this handler changes a.settings.Shortcuts, a.toast, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
				settingButton(ink, "恢复默认", iconReload, false, false).OnClick(func() {
					a.settings.Shortcuts = nil
					a.settings.save()
					a.applyGlobalKeys()
					s.recording, s.err = "", ""
					a.toast = "已恢复默认全局快捷键"
					a.redraw()
				})
				ui.Spacer()
				// TODO(mygo 1.0): this handler changes s.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
				primaryButton("完成", iconCheck, a.pal, false).OnClick(func() {
					s.open = false
				})
			})
		})
	})
}

// keycaps shows a combination as keys, each on a cap of its own: Ctrl,
// Alt, then the key.
func keycaps(keys string, ink paneInk) {
	if keys = strings.TrimSpace(keys); keys == "" || keys == "未设置" || keys == "已禁用" {
		if keys == "" {
			keys = "未设置"
		}
		// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(keys).Style(style.FontSize(12.5), style.TextColor(ink.faint))
		return
	}
	// What is said of it, as that it is not registered, after the caps.
	note := ""
	if i := strings.Index(keys, "（"); i > 0 {
		keys, note = keys[:i], keys[i:]
	}
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		defer func() {
			if note != "" {
				ui.Text(note).Style(style.FontSize(11.5), style.TextColor(warnColor), style.Margin(0, 0, 0, 2))
			}
		}()
		for i, key := range strings.Split(keys, "+") {
			// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(ink.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Shadow(ink.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Key(i).Style(style.Height(24), style.MinWidth(24), style.Padding(0, 7, 0, 7), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.Background(ink.hover), style.BorderWidth(0.5), style.BorderColor(ink.line), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: ink.line})).Children(func() {
				ui.Text(strings.TrimSpace(key)).Style(style.FontSize(11.5), style.FontWeight(600), style.FontFeatures("tnum"), style.SingleLine(true))
			})
		}
	})
}

// recordShortcut takes the keys pressed while a row is recording.
func (a *app) recordShortcut(ev ui.InputEvent) bool {
	s := &a.keys.setup
	if s.recording == "" || ev.Kind != ui.InputKeyDown {
		return false
	}
	if ev.Repeat {
		return true
	}
	if ev.Key == ui.KeyEscape {
		s.recording, s.err = "", ""
		a.redraw()
		return true
	}
	keys, ok := shortcutFromEvent(ev)
	if !ok {
		s.err = "请按 Ctrl/Alt/Super 加一个键，或直接按 F1–F12"
		a.redraw()
		return true
	}
	var act shortcutAction
	for _, candidate := range shortcutActions {
		if candidate.id == s.recording {
			act = candidate
			break
		}
	}
	for _, other := range shortcutActions {
		if other.id == act.id {
			continue
		}
		used := strings.TrimSpace(a.settings.Shortcuts[other.id])
		if used == "" {
			used = a.keys.bound[other.id]
		}
		if used != "" && strings.EqualFold(used, keys) {
			s.err = "这个组合键已经用于「" + other.label + "」"
			a.redraw()
			return true
		}
	}
	// Held by another app (NetEase's own player holds Ctrl+Alt+M), it would
	// not work: the listener learns it now, not after saving.
	if a.settings.GlobalKeys && !strings.EqualFold(a.keys.bound[act.id], keys) {
		if err := registerShortcut(keys, func() {}); err != nil {
			s.err = "「" + keyLabel(keys) + "」已被其他软件占用，请换一个组合键"
			a.redraw()
			return true
		}
		unregisterShortcut(keys)
	}
	if a.settings.Shortcuts == nil {
		a.settings.Shortcuts = map[string]string{}
	}
	a.settings.Shortcuts[act.id] = keys
	a.settings.save()
	a.applyGlobalKeys()
	s.recording, s.err = "", ""
	switch {
	case !a.settings.GlobalKeys:
		a.toast = "已保存；打开全局快捷键后生效"
	case a.keys.bound[act.id] == "":
		a.toast = "已保存，但组合键被其他软件占用"
	default:
		a.toast = "已设置 " + act.label + "：" + keyLabel(keys)
	}
	a.redraw()
	return true
}

var shortcutKeyNames = map[ui.Key]string{
	ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeyBackspace: "Backspace",
	ui.KeyDelete: "Delete", ui.KeyInsert: "Insert", ui.KeyHome: "Home", ui.KeyEnd: "End",
	ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown", ui.KeyLeft: "Left", ui.KeyRight: "Right",
	ui.KeyUp: "Up", ui.KeyDown: "Down",
	ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".",
	ui.KeySlash: "/", ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[",
	ui.KeyBracketRight: "]", ui.KeyBackslash: "\\", ui.KeyBackquote: "`",
	ui.Key0: "0", ui.Key1: "1", ui.Key2: "2", ui.Key3: "3", ui.Key4: "4",
	ui.Key5: "5", ui.Key6: "6", ui.Key7: "7", ui.Key8: "8", ui.Key9: "9",
	ui.KeyA: "A", ui.KeyB: "B", ui.KeyC: "C", ui.KeyD: "D", ui.KeyE: "E",
	ui.KeyF: "F", ui.KeyG: "G", ui.KeyH: "H", ui.KeyI: "I", ui.KeyJ: "J",
	ui.KeyK: "K", ui.KeyL: "L", ui.KeyM: "M", ui.KeyN: "N", ui.KeyO: "O",
	ui.KeyP: "P", ui.KeyQ: "Q", ui.KeyR: "R", ui.KeyS: "S", ui.KeyT: "T",
	ui.KeyU: "U", ui.KeyV: "V", ui.KeyW: "W", ui.KeyX: "X", ui.KeyY: "Y", ui.KeyZ: "Z",
	ui.KeyF1: "F1", ui.KeyF2: "F2", ui.KeyF3: "F3", ui.KeyF4: "F4",
	ui.KeyF5: "F5", ui.KeyF6: "F6", ui.KeyF7: "F7", ui.KeyF8: "F8",
	ui.KeyF9: "F9", ui.KeyF10: "F10", ui.KeyF11: "F11", ui.KeyF12: "F12",
}

// keypadKeyNames name the keypad's keys as accelerators do: the system
// tells them from the keys they type the same as (#93).
var keypadKeyNames = map[ui.Key]string{
	ui.Key0: "Num0", ui.Key1: "Num1", ui.Key2: "Num2", ui.Key3: "Num3", ui.Key4: "Num4",
	ui.Key5: "Num5", ui.Key6: "Num6", ui.Key7: "Num7", ui.Key8: "Num8", ui.Key9: "Num9",
	ui.KeyEqual: "NumAdd", ui.KeyMinus: "NumSub", ui.KeyPeriod: "NumDec", ui.KeySlash: "NumDiv",
}

func shortcutFromEvent(ev ui.InputEvent) (string, bool) {
	name := shortcutKeyNames[ev.Key]
	if n := keypadKeyNames[ev.Key]; ev.Keypad && n != "" {
		name = n
	}
	if name == "" {
		return "", false
	}
	var mods []string
	if ev.Mods&ui.Ctrl != 0 {
		mods = append(mods, "Ctrl")
	}
	if ev.Mods&ui.Alt != 0 {
		mods = append(mods, "Alt")
	}
	if ev.Mods&ui.Shift != 0 {
		mods = append(mods, "Shift")
	}
	if ev.Mods&ui.Super != 0 {
		mods = append(mods, "Super")
	}
	strong := ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0
	function := ev.Key >= ui.KeyF1 && ev.Key <= ui.KeyF12
	if !strong && !function {
		return "", false
	}
	if len(mods) == 0 {
		return name, true
	}
	return strings.Join(mods, "+") + "+" + name, true
}

// keypadLabels show the keypad's keys that are not digits.
// The plus is the full-width one: keycaps splits a combination at "+".
var keypadLabels = map[string]string{"NumAdd": "＋", "NumSub": "-", "NumMult": "*", "NumDiv": "/", "NumDec": "."}

// keyLabel shows a combination as the settings and menus write keys: the
// arrows as arrows, the keypad's keys as 小键盘 and what they type, the
// rest as they are named.
func keyLabel(acc string) string {
	parts := strings.Split(acc, "+")
	for i, p := range parts {
		if l := keypadLabels[p]; l != "" {
			parts[i] = "小键盘" + l
			continue
		}
		if len(p) == 4 && strings.HasPrefix(p, "Num") && p[3] >= '0' && p[3] <= '9' {
			parts[i] = "小键盘" + p[3:]
			continue
		}
		switch p {
		case "Left":
			parts[i] = "←"
		case "Right":
			parts[i] = "→"
		case "Up":
			parts[i] = "↑"
		case "Down":
			parts[i] = "↓"
		}
	}
	return strings.Join(parts, "+")
}

// setShortcutOff turns act's key off, or back on with its default.
func (a *app) setShortcutOff(act shortcutAction, off bool) {
	if off {
		if a.settings.Shortcuts == nil {
			a.settings.Shortcuts = map[string]string{}
		}
		a.settings.Shortcuts[act.id] = shortcutOff
		a.toast = "已禁用「" + act.label + "」的快捷键"
	} else {
		delete(a.settings.Shortcuts, act.id)
		a.toast = "已启用「" + act.label + "」的快捷键"
	}
	a.settings.save()
	a.applyGlobalKeys()
	a.keys.setup.err = ""
	a.redraw()
}
