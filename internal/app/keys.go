package app

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type shortcutAction struct {
	id, label string
	keys      []string
	do        func(a *app)
}

// shortcutActions are the keys that work from any app. The first key of
// each that no other app holds is used, for no one key is free on every
// computer. A custom key in the settings replaces the defaults.
var shortcutActions = []shortcutAction{
	{"play", "播放/暂停", []string{"Ctrl+Alt+P", "Ctrl+Alt+Space", "Ctrl+Alt+Home"}, func(a *app) { a.pl.TogglePlay() }},
	{"next", "下一首", []string{"Ctrl+Alt+Right"}, func(a *app) { a.pl.Next() }},
	{"prev", "上一首", []string{"Ctrl+Alt+Left"}, func(a *app) { a.pl.Prev() }},
	{"volume-up", "音量 +", []string{"Ctrl+Alt+Up"}, func(a *app) { a.nudgeVolume(0.05) }},
	{"volume-down", "音量 -", []string{"Ctrl+Alt+Down"}, func(a *app) { a.nudgeVolume(-0.05) }},
	{"mute", "静音/取消静音", []string{"Ctrl+Alt+Shift+M"}, func(a *app) { a.toggleMute() }},
	{"like", "喜欢当前歌曲", []string{"Ctrl+Alt+V", "Ctrl+Alt+L"}, func(a *app) { a.likeCurrent() }},
	{"show", "显示/隐藏窗口", []string{"Ctrl+Alt+M"}, func(a *app) { a.toggleWindow() }},
	{"desk", "桌面歌词 开/关", []string{"Ctrl+Alt+D", "Ctrl+Alt+Shift+D"}, func(a *app) { a.toggleDeskLyrics() }},
	{"desk-lock", "桌面歌词 锁定/解锁", []string{"Ctrl+Alt+Shift+K"}, func(a *app) { a.toggleDeskLock() }},
}

// These are the system's shortcut registry; tests replace them.
var (
	registerShortcut   = mygo.GlobalShortcut.Register
	unregisterShortcut = mygo.GlobalShortcut.Unregister
)

// applyGlobalKeys registers the keys that work from any app, or lets them go.
// Other apps may hold all of those of something, which keys.taken counts.
func (a *app) applyGlobalKeys() {
	for _, key := range a.keys.held {
		unregisterShortcut(key)
	}
	a.keys.held, a.keys.taken = nil, 0
	a.keys.bound = map[string]string{}
	if isolatedProfile || !a.settings.GlobalKeys {
		return
	}
	for _, k := range shortcutActions {
		keys := k.keys
		custom := strings.TrimSpace(a.settings.Shortcuts[k.id])
		if custom == shortcutOff {
			continue // turned off by the listener: no key, none taken
		}
		if custom != "" {
			keys = []string{custom}
		}
		do, taken := k.do, true
		for _, key := range keys {
			err := registerShortcut(key, func() {
				do(a)
				a.syncThumbs()
				a.redraw()
			})
			if err == nil {
				taken = false
				a.keys.held = append(a.keys.held, key)
				a.keys.bound[k.id] = key
				break
			}
			log.Printf("shortcut %s: %v", key, err)
		}
		if taken {
			a.keys.taken++
		}
	}
}

// pauseKeys lets go of the global shortcuts and turns off the menu items
// with keys while a shortcut is recorded, and takes them back after: the
// system runs a registered hot key, and the window a menu item's key,
// before the recording sees the keys, so that Ctrl+← skipped back a song
// instead of being recorded.
func (a *app) pauseKeys(on bool) {
	if a.keys.paused == on {
		return
	}
	a.keys.paused = on
	for _, it := range a.keys.items {
		it.SetEnabled(!on)
	}
	if !on {
		a.applyGlobalKeys()
		return
	}
	for _, key := range a.keys.held {
		unregisterShortcut(key)
	}
	a.keys.held = nil
}

// toggleWindow shows the window when it is hidden, and hides it when it is
// showing, for the global shortcut.
func (a *app) toggleWindow() {
	if a.win == nil {
		return
	}
	if a.win.IsVisible() {
		a.hideMain()
		return
	}
	a.showMain()
}

func (a *app) nudgeVolume(by float64) {
	a.volume = math.Max(0, math.Min(a.volume+by, 1))
	a.volumeSignal().Set(a.volume)
	a.pl.SetVolume(a.volume)
	a.keepVolume()
}

// sleepChoices are how long music can play on for.
var sleepChoices = []struct {
	label   string
	minutes int
}{
	{"不定时", 0},
	{"15 分钟后", 15},
	{"30 分钟后", 30},
	{"45 分钟后", 45},
	{"60 分钟后", 60},
	{"90 分钟后", 90},
	{"播完当前歌曲", sleepAfterSong},
}

// sleepAfterSong is the choice that pauses as the song playing ends.
const sleepAfterSong = -1

// setSleep pauses the music after so many minutes, none to not, or as the
// song playing ends for sleepAfterSong.
func (a *app) setSleep(minutes int) {
	if a.sleep.timer != nil {
		a.sleep.timer.Stop()
		a.sleep.timer = nil
	}
	a.sleep.minutes, a.sleep.at = minutes, time.Time{}
	a.pl.StopAfterSong = minutes == sleepAfterSong
	if minutes <= 0 {
		return
	}
	d := time.Duration(minutes) * time.Minute
	a.sleep.at = time.Now().Add(d)
	a.sleep.timer = time.AfterFunc(d, func() { a.post(a.sleepNow) })
}

// sleepNow is the time up: the music fades out as it pauses.
func (a *app) sleepNow() {
	a.setSleep(0)
	if a.pl.Playing() {
		a.pl.TogglePlay()
		a.toast.Set("定时结束，已暂停播放")
	}
}

// sleepRow lets the listener choose when the music stops, and says when.
func (a *app) sleepRow(row func(string, string, func())) {
	desc := "到时间后暂停播放，声音会慢慢淡出；重新打开软件后需要再设置"
	if a.sleep.minutes == sleepAfterSong {
		desc = "当前这首播完后暂停播放"
	}
	if !a.sleep.at.IsZero() {
		left := time.Until(a.sleep.at)
		desc = "还有 " + longTime(left.Round(time.Minute)) + "后暂停播放"
	}
	row("定时关闭", desc, func() {
		labels := make([]string, len(sleepChoices))
		chosen := ui.NewSignal(sleepChoices[0].label)
		for i, s := range sleepChoices {
			labels[i] = s.label
			if s.minutes == a.sleep.minutes {
				chosen.Set(s.label)
			}
		}
		// Chosen as it is picked (valueSelectDo): a bool read off a
		// build made once could never be true on a later one. The
		// row's own text follows the choice: settingsRev, which the
		// settings page rebuilds on, where a redraw alone kept the
		// old words standing there.
		a.valueSelectDo("定时关闭", chosen, labels, func(o string) {
			for _, s := range sleepChoices {
				if s.label == o {
					a.setSleep(s.minutes)
				}
			}
			if a.settingsRev != nil {
				a.settingsRev.Set(a.settingsRev.Get() + 1)
			}
		})
	})
}

// lyricShift is how far the lyrics of a song are moved on from what plays,
// as the listener set them.
func (a *app) lyricShift(id int64) time.Duration {
	return time.Duration(a.settings.LyricShift[id]) * time.Millisecond
}

// lyricPos is where in the lyrics of the song playing the music is.
func (a *app) lyricPos() time.Duration {
	pos := a.pl.Position()
	if tr := a.pl.Current(); tr != nil {
		pos += a.lyricShift(tr.ID)
	}
	return pos
}

// lyricScale is how much larger than as designed the lyrics are.
func (a *app) lyricScale() float32 {
	if s := a.settings.LyricScale; s > 0 {
		return float32(s)
	}
	return 1
}

// lyricTools are under the volume while the pointer is over the window, in
// at, a box in the row of the cover and the lyrics: their size, and how early
// or late they run, kept for each song. They are of the view rather than over
// it, as the tabs are: two capsules in a hairline, their words as faint as
// the tabs' until the pointer is on them, and a value set brighter than one
// left as it was. set says which of them the lyrics showing have use for.
func (a *app) lyricTools(id int64, at ui.Rect, set lyricToolSet) {
	s := &a.settings
	// Hidden till the pointer comes over them: most of the time no one
	// needs them, and they are in the way of the cover's calm.
	// TODO(mygo 1.0): .Left(at.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Top(at.Y - 8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Width(at.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Key("lyric-tools").Style(style.Position(style.Absolute), style.Left(at.X), style.Top(at.Y-8), style.Width(at.W), style.Padding(8, 0, 8, 0), style.Justify(style.Center), style.Gap(10), style.Align(style.Center), style.Opacity(0), style.Hover(style.Opacity(1)), ui.Animate(&ui.Transition{Opacity: true, Animation: motionHover})).Label("歌词调整")
	reveal(bar, true).Children(func() {
		group := func(key string, chips func()) {
			ui.Row().Key(key).Style(style.Height(32), style.Padding(2), style.Radius(999), style.Align(style.Center), style.Background(white.Alpha(0.04))).Children(chips)
		}
		// Every button keeps its width, whatever it says: one that changed
		// would move the ones beside it from under the pointer, between two
		// clicks. Its lit colour and its number follow the settings in
		// bindings (settingsRev), where built with the build's values
		// they never moved however often the chip was clicked — the
		// lyrics moved, their numbers and highlights did not.
		chip := func(key, says string, wide float32, lit func() bool, do func(), label func() ui.Element) ui.Element {
			b := ui.ButtonBase().Key(key).Style(
				style.Width(wide), style.Height(26), style.Radius(999), style.Align(style.Center), style.Justify(style.Center),
				style.Background(style.Transparent), style.TextColor(func() style.Color {
					_ = a.settingsRev.Get()
					if lit != nil && lit() {
						return white.Alpha(0.85)
					}
					return white.Alpha(0.55)
				}),
				style.Hover(style.Background(white.Alpha(0.1)), style.TextColor(white)),
				ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
			).FocusRing(false).Label(says)
			if lit != nil {
				b.Style(style.Dynamic(func() style.Attr {
					_ = a.settingsRev.Get()
					if lit() {
						return style.Background(white.Alpha(0.14))
					}
					return style.Background(style.Transparent)
				}))
			}
			b.Children(func() { label().Style(style.FontWeight(600), style.SingleLine(true)) })
			b.OnClick(func() {
				a.pressedFrom(b, 13)
				do()
				a.changed()
			})
			return b
		}
		move := func(by int) {
			if s.LyricShift == nil {
				s.LyricShift = map[int64]int{}
			}
			shift := s.LyricShift[id] + by
			if shift == 0 {
				delete(s.LyricShift, id)
			} else {
				s.LyricShift[id] = shift
			}
		}
		size := func(by float64) {
			s.LyricScale = math.Max(0.7, math.Min(float64(a.lyricScale())+by, 1.6))
		}
		word := func(text string, size float32) func() ui.Element {
			return func() ui.Element { return ui.Text(text).Style(style.FontSize(size)) }
		}
		number := func(now func() string) func() ui.Element {
			return func() ui.Element {
				return ui.Text(func() string {
					_ = a.settingsRev.Get()
					return now()
				}).Style(style.FontSize(12), style.FontFeatures("tnum"))
			}
		}
		// The size, between a small A and a large one.
		if set >= lyricToolsPlain {
			group("size", func() {
				chip("smaller", "歌词字号减小", 30, nil, func() { size(-0.1) }, word("A", 11))
				value := chip("scale", "恢复歌词字号", 48, func() bool { return a.lyricScale() != 1 }, func() { s.LyricScale = 1 }, number(func() string {
					return fmt.Sprintf("%d%%", int(math.Round(float64(a.lyricScale())*100)))
				}))
				a.lyricWheelOn(value, "滚动滚轮微调字号，点击恢复 100%", func(n int) { size(float64(n) / 100) })
				chip("larger", "歌词字号增大", 30, nil, func() { size(0.1) }, word("A", 16))
			})
		}
		// How early or late they run, and what shows under each line (1.4.0):
		// of lyrics with times.
		if set >= lyricToolsAll {
			group("time", func() {
				chip("earlier", "歌词提前 0.1 秒", 44, nil, func() { move(100) }, word("提前", 13))
				value := chip("reset", "恢复歌词时间", 52, func() bool { return s.LyricShift[id] != 0 }, func() { move(-s.LyricShift[id]) }, number(func() string {
					shift := s.LyricShift[id]
					precision := 1
					if shift%100 != 0 {
						precision = 2
					}
					return fmt.Sprintf("%+.*fs", precision, float64(shift)/1000)
				}))
				a.lyricWheelOn(value, "滚动滚轮微调歌词时间，点击复位", func(n int) { move(n * 10) })
				chip("later", "歌词延后 0.1 秒", 44, nil, func() { move(-100) }, word("延后", 13))
			})
			// What shows under each line: the one or the other (1.4.0).
			group("under", func() {
				for i, l := range lyricUnderLabels {
					i := i
					chip("under-"+l, "原文下方显示"+l, 44, func() bool { return a.lyricUnder() == i }, func() { a.setLyricUnder(i) }, word(l, 13))
				}
			})
		}
	})
}

// lyricWheelRest is how long the wheel rests before what it set is kept.
const lyricWheelRest = 600 * time.Millisecond

// lyricWheelOn makes the wheel over b adjust a value in fine steps: one a
// notch, up for more, a touchpad's finer deltas adding up to one.
func (a *app) lyricWheelOn(b ui.Element, hint string, step func(int)) {
	b.Tooltip(hint)
	b.OnScroll(func(ev ui.ScrollEvent) bool {
		a.lyricWheel -= ev.DY / 100
		if n := int(a.lyricWheel); n != 0 {
			a.lyricWheel -= float32(n)
			step(n)
		}
		// What the wheel set is kept once it rests, not at each notch: a
		// timer of its own, the last notch's replacing the one before.
		if a.lyricWheelCancel != nil {
			a.lyricWheelCancel()
		}
		a.lyricWheelCancel = ui.Current().After(lyricWheelRest, func() {
			a.lyricWheelCancel, a.lyricWheel = nil, 0
			a.settings.save()
		})
		a.redraw()
		return true
	})
}

// lyricToolSet is which of the lyrics' tools the lyrics showing have use
// for, each set holding those before it.
type lyricToolSet int

const (
	// lyricToolsNone: none, while the lyrics load or for a song without words.
	lyricToolsNone lyricToolSet = iota
	// lyricToolsPlain: their size, for lyrics without times.
	lyricToolsPlain
	// lyricToolsAll: their times and what shows under each line too.
	lyricToolsAll
)

// seekStep is how far ← and → move.
const seekStep = 5 * time.Second

// seekKeys has ← and → go back and on seekStep, held down again and again,
// anywhere in the window (#118; the owner, 2026-12-01): on the window, not
// its root, which takes keys only while the focus is in it, so that they
// worked on Now Playing until a click on nothing took the focus away.
// Where the arrows mean something else they are left to it: typing (the
// caller leaves them out then), a menu, a dialog, the settings, the volume
// open, and a row of choices, as a segmented control, which takes them
// before the window does.
func (a *app) seekKeys() {
	// Registered always, and checked as they are pressed: what is open changes
	// without the view running again. A text input keeps its arrows (the
	// caret moves), and so does a segmented control with a segment focused
	// (its group's arrows choose there): the engine asks the focused
	// element before the window's shortcuts, and a segmented base's group
	// handler is on an ancestor of the focused segment, so the choice is
	// taken before this shortcut is reached — the guard here is for the
	// cases that reach it anyway (a segment focused but its group not
	// taking the key, as a disabled segment), where seeking would move
	// the playhead instead of the choice.
	seek := func(d time.Duration) {
		if a.pl.Current() == nil || a.menu.open || a.dialogsUp > 0 || a.volumeOpen {
			return
		}
		if ui.Current() != nil && ui.Current().FocusTakesText() {
			return
		}
		if a.focusedInSegmented() {
			return
		}
		a.seekBy(d)
	}
	ui.Shortcut(0, ui.KeyLeft, func() { seek(-seekStep) })
	ui.Shortcut(0, ui.KeyRight, func() { seek(seekStep) })
}

// focusedInSegmented reports whether one of the segmented controls'
// segments holds the focus now, as the segments themselves report it
// (Focused). The controls keep their segment elements in segEls as they
// are made; a rebuild replaces them, and a stale record is not asked.
func (a *app) focusedInSegmented() bool {
	for _, el := range a.segElsNow {
		if el.Valid() && el.Focused() {
			return true
		}
	}
	return false
}

// seekBy moves playback by d, within the song: back before its start is
// its start, and on past its end stops short of it, which would end the
// song as the keys are held.
func (a *app) seekBy(d time.Duration) {
	if a.pl.Current() == nil {
		return
	}
	dur := a.pl.Duration()
	to := max(a.pl.Position()+d, 0)
	if dur > 0 {
		to = min(to, max(dur-time.Second, 0))
	}
	a.pl.Seek(to)
}
