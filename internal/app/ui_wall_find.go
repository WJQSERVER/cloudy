package app

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The wall is searched from a field beside Now Playing's tabs, which grows
// out of its icon. What matches glows a little, each cover in its own color,
// and the rest dim where they are: the wall keeps its layout and the queue
// its songs. The wall goes to the first that matches, the arrows to the
// others, and Enter plays the one it is at (#214).

// TODO(mygo 1.0): ui.Element is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// wallFind is the search of the wall.
type wallFind struct {
	open  bool
	used  bool // opened since the wall showed: the covers have their glow
	query string
	box   ui.Element
	focus bool // the field is to take the focus as it is built
	at    int  // which of found the wall is at
	shown int  // the song the wall last went to, or -1
	// found are the songs of the queue that match, worked out again as what
	// they were found from changes.
	found []int
	hit   map[int]bool
	asked string
	first *netease.Track
	n     int
}

const (
	wallFindWidth = 248
	wallDim       = 0.24 // how much of a cover that doesn't match shows
)

// finding reports whether covers are told apart by a search.
func (f *wallFind) finding() bool { return f.open && strings.TrimSpace(f.query) != "" }

// search works out which songs of queue match. A song the wall is at stays
// so as the query changes, while it matches.
func (f *wallFind) search(queue []netease.Track) {
	q := strings.ToLower(strings.TrimSpace(f.query))
	var first *netease.Track
	if len(queue) > 0 {
		first = &queue[0]
	}
	if q == f.asked && first == f.first && len(queue) == f.n {
		return
	}
	was := f.current()
	f.asked, f.first, f.n = q, first, len(queue)
	f.found, f.hit, f.at = nil, map[int]bool{}, 0
	if q == "" {
		return
	}
	for i := range queue {
		if strings.Contains(trackWords(&queue[i]), q) {
			if i == was {
				f.at = len(f.found)
			}
			f.found = append(f.found, i)
			f.hit[i] = true
		}
	}
}

// current is the song of the queue the wall is at, or -1.
func (f *wallFind) current() int {
	if f.at >= len(f.found) {
		return -1
	}
	return f.found[f.at]
}

// step goes to the next song that matches, or the one before, around.
func (f *wallFind) step(by int) {
	if n := len(f.found); n > 0 {
		f.at = (f.at + by + n) % n
	}
}

// openWallFind opens the search of the wall, or goes back to its field.
func (a *app) openWallFind() {
	f := &a.wallState.find
	if !f.open {
		*f = wallFind{box: f.box}
	}
	f.open, f.used, f.focus, f.shown = true, true, true, -1
	a.redraw()
}

// closeWallFind ends the search: the covers show as ever, where they are.
// What was searched for fades with the field as it goes.
func (a *app) closeWallFind() {
	f := &a.wallState.find
	f.open, f.focus, f.shown = false, false, -1
	a.redraw()
}

// playWallFound plays the song the wall is at, which ends the search.
func (a *app) playWallFound() {
	f := &a.wallState.find
	queue := a.pl.Queue()
	i := f.current()
	if i < 0 || i >= len(queue) {
		return
	}
	id := queue[i].ID
	play := func() {
		if q := a.pl.Queue(); i < len(q) && q[i].ID == id {
			a.closeWallFind()
			a.pl.Jump(i)
		}
	}
	if !queue[i].Playable() {
		a.playGrey(queue, i, play)
		return
	}
	play()
}

// wallFindField is the search of the wall, beside the tabs: an icon, out of
// which its field grows to the right.
func (a *app) wallFindField() {
	f := &a.wallState.find
	f.search(a.pl.Queue())
	field := ui.Row().Key("wall-find").Style(s.Height(npTabsHeight), s.Radius(999), s.Align(s.Center), s.Overflow(s.Clip), s.NoShrink(true))
	k := b2f(f.open)
	if a.motion != motionOff {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		k = clamp01(field.AnimateTo("open", k, motionPane))
	}
	// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
	field.Style(s.Width(lerp(npTabsHeight, wallFindWidth, k)))
	bg, fg := s.Transparent, white.Alpha(0.55)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case f.open:
		bg, fg = white.Alpha(0.14), white.Alpha(0.8)
	case field.Hovered():
		bg, fg = white.Alpha(0.06), white.Alpha(0.8)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	field.Style(s.Background(field.AnimateColor("bg", bg, motionHover)))
	field.Children(func() {
		// What the field shows keeps its place as the field grows over it.
		ui.Row().Style(s.Width(wallFindWidth), s.NoShrink(true), s.Height(npTabsHeight), s.Padding(0, 6, 0, 0), s.Align(s.Center)).Children(func() {
			icon := ui.ButtonBase().Key("wall-find-icon").Style(s.Width(npTabsHeight), s.Height(npTabsHeight), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).
				FocusRing(false).Label("搜索队列").Tooltip("搜索队列 (Ctrl+F)")
			icon.Children(func() { ui.Icon(iconSearch).Style(s.Width(14), s.Height(14), s.TextColor(fg)) })
			icon.OnClick(func() {
				a.openWallFind()
			})
			if !f.open && k < 0.01 {
				return
			}
			// TODO(mygo 1.0): .Opacity(easeRange(k, 0.3, 1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			rest := ui.Row().Key("rest").Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center), s.Opacity(easeRange(k, 0.3, 1)))
			if !f.open {
				rest.PassThrough(true)
			}
			rest.OnShortcut(0, ui.KeyDown, func() { f.step(1) })
			rest.OnShortcut(0, ui.KeyUp, func() { f.step(-1) })
			rest.Children(func() {
				input := ui.Row().Key("input").Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center))
				var in ui.Element
				input.Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if !f.open {
						// Going, it has no field, which would keep the keyboard.
						ui.Text(f.query).Style(s.FontSize(13), s.SingleLine(true))
						return
					}
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep f.query in a *ui.Signal and pass it
					// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
					in = ui.TextInputBase(&f.query).Key("wall-query").Ref(&f.box).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(white)).Label("搜索这里的歌")
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if f.query == "" && !in.Composing() {
						// Not a placeholder of its own, which takes the
						// theme's ink, dark over a dark view in a light theme.
						ui.Text("搜索歌名、歌手、专辑").Style(s.Position(s.Absolute), s.Left(0), s.FontSize(13), s.TextColor(white.Alpha(0.42)), s.SingleLine(true)).PassThrough(true)
					}
				})
				if f.focus {
					f.box.Focus()
					f.focus = false
				}
				if f.open && in.Submitted() {
					a.playWallFound()
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if strings.TrimSpace(f.query) != "" {
					text := "没有找到"
					if n := len(f.found); n > 0 {
						text = fmt.Sprintf("%d / %d", f.at+1, n)
					}
					ui.Text(text).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)), s.SingleLine(true), s.NoShrink(true)).
						Tooltip("↑ ↓ 换一首，回车播放")
				}
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if iconButton(iconX, 11, white.Alpha(0.6), "关闭搜索").Style(s.Width(20), s.Height(20), s.NoShrink(true)).Clicked() && f.open {
					a.closeWallFind()
				}
			})
		})
	})
}

// wallGlow is the light behind the cover of tr, in its own color: there
// while the cover matches the search, brighter for the one the wall is at.
// It only fades, in frames that only paint.
func (a *app) wallGlow(tr *netease.Track, match, at bool) {
	tint := white
	if art := a.art.peek(netease.Sized(tr.Album.PicURL, 240)); art != nil && !art.failed {
		tint = art.tint.Mix(white, 0.45)
	}
	glow := func(key string, blur, spread, alpha float32, on bool) {
		fade := float32(1)
		if on {
			fade = 0
		}
		// TODO(mygo 1.0): .Shadow(tint.Alpha(alpha)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade fade was left out)
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ui.Box().Key(key).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(14), s.Shadow(s.BoxShadow{X: 0, Y: 0, Blur: blur, Spread: spread, Color: tint.Alpha(alpha)})).PassThrough(true).
			AnimatePose(s.Transform{}, a.wallFade())
	}
	glow("glow", 18, 0, 0.5, match)
	glow("glow-at", 34, 3, 0.65, at)
}

// wallFade is how covers dim, and light up.
func (a *app) wallFade() ui.Animation {
	if a.motion == motionOff {
		return ui.Animation{}
	}
	return ui.Animation{Duration: 280 * time.Millisecond, Ease: motionEase}
}
