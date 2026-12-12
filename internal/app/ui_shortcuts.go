package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// shortcutEditor is the global shortcuts' dialog: whether it shows, the
// action recording a key, the element that takes the keys, why the last one
// was refused, and how far its list is scrolled.
type shortcutEditor struct {
	open      *ui.Signal[bool]
	recording *ui.Signal[string]
	capture   ui.Element
	err       *ui.Signal[string]
	scroll    *ui.ScrollState
}

// shortcutsGen changes as the shortcuts are set: what shows them follows it.
var shortcutsGen = ui.NewSignal(0)

func (a *app) openShortcutEditor() {
	s := &a.keys.setup
	if s.recording == nil {
		s.recording = ui.NewSignal("")
		s.err = ui.NewSignal("")
	}
	s.open.Set(true)
	s.recording.Set("")
	s.err.Set("")
	// Opening afresh ends any recording a previous opening left paused:
	// the watch in shortcutEditorDialog unpauses as the recording clears
	// (above), but a dialog closed mid-recording and reopened must not
	// stay paused if that watch was disposed with its build.
	a.pauseKeys(false)
	s.scroll = ui.NewScrollState()
	a.redraw()
}

// shortcutOff is the key of an action the listener turned off, one by one
// (a viewer, 1.3.1): it then has none, not even its default.
const shortcutOff = "off"

func (a *app) shortcutDisplay(act shortcutAction) string {
	shortcutsGen.Get()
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
	if s.recording == nil {
		s.recording = ui.NewSignal("")
		s.err = ui.NewSignal("")
		s.scroll = ui.NewScrollState()
	}
	// The globals are paused only while a key is being recorded, and they
	// come back the moment the recording ends — including leaving this
	// dialog mid-recording (its close button, Escape through the layer,
	// a row's cancel): a pause held here is keyed to the recording, not
	// to this build, so closing the dialog while recording would
	// otherwise leave every global key unregistered until the next
	// applyGlobalKeys from elsewhere. Driven as the recording changes,
	// not once at build: the build runs once, the recording does not.
	ui.Watch(s.recording.Get, func(rec, _ string) {
		a.pauseKeys(rec != "")
	})
	ink := a.inkOn(false)
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	if s.open == nil {
		s.open = ui.NewSignal(false)
	}
	a.dialog("shortcut-editor", 0.35, s.open, func(panel ui.Element) {
		panel.Style(style.Width(min(640, w-80))).Style(style.MaxHeight(min(720, h-56))).Style(style.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			capture := ui.Box().Key("shortcut-capture").Style(style.Width(1), style.Height(1)).Focusable().Ref(&s.capture).AutoFocus()
			capture.OnKey(func(ev ui.KeyEvent) bool { return a.recordShortcut(ev) })
			hint := "选择一个功能录制组合键；按 Esc 取消本次录制"
			if !a.settings.GlobalKeys {
				hint = "全局快捷键已关闭；可以先保存组合键，开启后生效"
			}
			dialogHeader(ink, "自定义全局快捷键", hint, func() { s.open.Set(false) })
			k := &settingsKit{a: a, c: c, ink: ink}
			ui.ScrollView().Key("shortcut-list").Style(style.Grow(1), style.Shrink(1), style.Padding(0, 28, 4, 28)).TrackScroll(s.scroll).Children(func() {
				k.card(func() {
					for _, act := range shortcutActions {
						act := act
						k.row(act.label, shortcutDefaults(act), func() {
							ui.Show(func() bool { return s.recording.Get() == act.id }, func() {
								ui.Text("按下组合键…").Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(a.pal.accent))
							}, func() {
								keycaps(func() string { return a.shortcutDisplay(act) }, ink)
							})
							record := k.button("record-"+act.id, "录制", nil, false, false).Style(style.Width(72), style.Justify(style.Center))
							record.Label(func() string {
								if s.recording.Get() == act.id {
									return "取消"
								}
								return "录制"
							})
							record.OnClick(func() {
								a.pressedFrom(record, 14)
								if s.recording.Peek() == act.id {
									s.recording.Set("")
									s.err.Set("")
									a.pauseKeys(false)
								} else {
									s.recording.Set(act.id)
									s.err.Set("")
									a.pauseKeys(true)
									s.capture.Focus()
								}
								a.redraw()
							})
							// Off, one by one: a key the listener needs in
							// another app, say. On again, it has its
							// default.
							off := func() bool {
								shortcutsGen.Get()
								return strings.TrimSpace(a.settings.Shortcuts[act.id]) == shortcutOff
							}
							toggle := k.button("off-"+act.id, "禁用", nil, false, false).Style(style.Width(60), style.Justify(style.Center))
							toggle.Label(func() string {
								if off() {
									return "启用"
								}
								return "禁用"
							})
							toggle.OnClick(func() {
								a.pressedFrom(toggle, 14)
								if s.recording.Peek() != act.id {
									a.setShortcutOff(act, !off())
								}
							})
						})
					}
				})
				ui.Show(func() bool { return s.err.Get() != "" }, func() {
					ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Margin(10, 0, 0, 18)).Children(func() {
						ui.Icon(iconWarn).Style(style.Width(13), style.Height(13), style.TextColor(warnColor))
						ui.Text(func() string { return s.err.Get() }).Style(style.FontSize(12.5), style.TextColor(warnColor))
					})
				})
			})
			dialogFooter(func() {
				settingButton(ink, "恢复默认", iconReload, false, false).OnClick(func() {
					a.settings.Shortcuts = nil
					a.settings.save()
					a.applyGlobalKeys()
					s.recording.Set("")
					s.err.Set("")
					shortcutsGen.Set(shortcutsGen.Peek() + 1)
					a.toast.Set("已恢复默认全局快捷键")
					a.redraw()
				})
				ui.Spacer()
				primaryButton("完成", iconCheck, a.pal, false).OnClick(func() {
					s.open.Set(false)
				})
			})
		})
	})
}

// keycaps shows a combination as keys, each on a cap of its own: Ctrl,
// Alt, then the key, as the combination reads now.
func keycaps(keys func() string, ink paneInk) {
	ui.Dynamic(func() {
		k := strings.TrimSpace(keys())
		if k == "" || k == "未设置" || k == "已禁用" {
			if k == "" {
				k = "未设置"
			}
			ui.Text(k).Style(style.FontSize(12.5), style.TextColor(ink.faint))
			return
		}
		// What is said of it, as that it is not registered, after the caps.
		note := ""
		if i := strings.Index(k, "（"); i > 0 {
			k, note = k[:i], k[i:]
		}
		ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			if note != "" {
				ui.Text(note).Style(style.FontSize(11.5), style.TextColor(warnColor), style.Margin(0, 0, 0, 2))
			}
			for i, key := range strings.Split(k, "+") {
				ui.Box().Key(i).Style(style.Height(24), style.MinWidth(24), style.Padding(0, 7, 0, 7), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.Background(ink.hover), style.BorderWidth(0.5), style.BorderColor(ink.line), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: ink.line})).Children(func() {
					ui.Text(strings.TrimSpace(key)).Style(style.FontSize(11.5), style.FontWeight(600), style.FontFeatures("tnum"), style.SingleLine(true))
				})
			}
		})
	})
}

// recordShortcut takes the keys pressed while a row is recording.
func (a *app) recordShortcut(ev ui.KeyEvent) bool {
	s := &a.keys.setup
	if s.recording.Peek() == "" {
		return false
	}
	if ev.Repeat {
		return true
	}
	if ev.Key == ui.KeyEscape {
		s.recording.Set("")
		s.err.Set("")
		a.pauseKeys(false)
		a.redraw()
		return true
	}
	keys, ok := shortcutFromEvent(ev)
	if !ok {
		s.err.Set("请按 Ctrl/Alt/Super 加一个键，或直接按 F1–F12")
		a.redraw()
		return true
	}
	var act shortcutAction
	for _, candidate := range shortcutActions {
		if candidate.id == s.recording.Peek() {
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
			s.err.Set("这个组合键已经用于「" + other.label + "」")
			a.redraw()
			return true
		}
	}
	// Held by another app (NetEase's own player holds Ctrl+Alt+M), it would
	// not work: the listener learns it now, not after saving.
	if a.settings.GlobalKeys && !strings.EqualFold(a.keys.bound[act.id], keys) {
		if err := registerShortcut(keys, func() {}); err != nil {
			s.err.Set("「" + keyLabel(keys) + "」已被其他软件占用，请换一个组合键")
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
	s.recording.Set("")
	s.err.Set("")
	a.pauseKeys(false)
	shortcutsGen.Set(shortcutsGen.Peek() + 1)
	switch {
	case !a.settings.GlobalKeys:
		a.toast.Set("已保存；打开全局快捷键后生效")
	case a.keys.bound[act.id] == "":
		a.toast.Set("已保存，但组合键被其他软件占用")
	default:
		a.toast.Set("已设置 " + act.label + "：" + keyLabel(keys))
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

func shortcutFromEvent(ev ui.KeyEvent) (string, bool) {
	name := shortcutKeyNames[ev.Key]
	if n := keypadKeyNames[ev.Key]; numpadCode(ev.Code) && n != "" {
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

// numpadCode says a key came from the keypad, whose keys type the same as
// the main ones.
func numpadCode(code ui.KeyCode) bool {
	switch code {
	case ui.CodeNumpad0, ui.CodeNumpad1, ui.CodeNumpad2, ui.CodeNumpad3, ui.CodeNumpad4,
		ui.CodeNumpad5, ui.CodeNumpad6, ui.CodeNumpad7, ui.CodeNumpad8, ui.CodeNumpad9,
		ui.CodeNumpadAdd, ui.CodeNumpadSubtract, ui.CodeNumpadMultiply, ui.CodeNumpadDivide,
		ui.CodeNumpadDecimal, ui.CodeNumpadEqual:
		return true
	}
	return false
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
		a.toast.Set("已禁用「" + act.label + "」的快捷键")
	} else {
		delete(a.settings.Shortcuts, act.id)
		a.toast.Set("已启用「" + act.label + "」的快捷键")
	}
	a.settings.save()
	a.applyGlobalKeys()
	shortcutsGen.Set(shortcutsGen.Peek() + 1)
	a.keys.setup.err.Set("")
	a.redraw()
}
