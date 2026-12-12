package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The stage shows lyrics as Folia's classic visualizer does: one line at a
// time, its words scattered a little, each springing in as it is sung,
// lighting up with a glow, then settling and drifting. Everything follows
// from where playback is, so seeking shows the same frame playing would.

// wordShape is where a word sits and leans, the same for a line each time;
// last says it ends its line.
type wordShape struct {
	x, y, rotate, scale, drift float32
	margin                     float32
	last                       bool
}

// lineRandom is a small random number generator seeded by a line and a word,
// so a line is laid out the same way every time it shows.
func lineRandom(seed, offset float64) float32 {
	x := math.Sin(seed+offset) * 10000
	return float32(x - math.Floor(x))
}

// springStep is how far a critically-ish damped spring (stiffness 200,
// damping 20, Folia's) has gone towards its target t seconds after it set
// off: it overshoots a little and settles in about half a second.
func springStep(t float32) float32 {
	if t <= 0 {
		return 0
	}
	e := float32(math.Exp(-10 * float64(t)))
	return 1 - e*(float32(math.Cos(10*float64(t)))+float32(math.Sin(10*float64(t))))
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

// stageShapes lays out the words of a line at font size f.
func stageShapes(l *lyrics.Line, f float32) []wordShape {
	seed := float64(l.At / time.Millisecond)
	shapes := make([]wordShape, len(l.Words))
	widths := make([]float32, len(l.Words))
	for i, w := range l.Words {
		widths[i] = ui.ShapeText(w.Text, style.Of(style.FontSize(f), style.FontWeight(800)), 0).Width
	}
	for i := range l.Words {
		ws := seed + float64(i)
		shapes[i] = wordShape{
			x:      (lineRandom(ws, 1) - 0.5) * 36,
			y:      (lineRandom(ws, 2) - 0.5) * 36,
			rotate: (lineRandom(ws, 3) - 0.5) * 10,
			scale:  1.1 + lineRandom(ws, 4)*0.2,
			drift:  (lineRandom(ws, 5) - 0.5) * 10,
		}
	}
	spaceWords(shapes, widths, f*0.08)
	if len(shapes) > 0 {
		shapes[len(shapes)-1].last = true
	}
	return shapes
}

// spaceWords leaves room after each word, so that a word swelling as it
// is sung does not run into the next: half of each one's growth, and how
// far it is moved towards the next, as Folia spaces them, and gap.
func spaceWords(shapes []wordShape, widths []float32, gap float32) {
	for i := range shapes {
		grow := widths[i] * (shapes[i].scale*1.4 - 1) / 2
		next, toward := float32(0), float32(0)
		if i+1 < len(shapes) {
			next = widths[i+1] * (shapes[i+1].scale*1.4 - 1) / 2
			toward = shapes[i].x - shapes[i+1].x
		}
		shapes[i].margin = max(2*gap, grow+next+toward+gap)
	}
}

// stage shows the lyrics of tr on the whole stage.
func (a *app) stage(tr *netease.Track, accent style.Color) {
	c := ui.Current()
	lines, loaded := a.shownLyrics()
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	f := min(64, max(36, w*0.045))
	box := ui.Box().Key("stage").Style(style.Grow(1))
	a.lyricFace(box)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if lyrics.IsPlain(lines) {
		box.Children(func() {
			ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, max(24, w*0.12), 0, max(24, w*0.12))).Children(func() {
				a.plainLyrics("plain-stage", lines, min(34, f*0.6), true)
			})
		})
		return
	}
	// In a quiet part a hot comment takes the middle, the lyrics nearly
	// gone under it (ui_quiet.go).
	dim, quiet := a.quietShown(box, tr, lines, loaded)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(lines) == 0 {
		box.Children(func() {
			quietUnder(ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center)), dim).Children(func() {
				if !loaded {
					stageSkeleton(npShimmer(), f, w)
					return
				}
				ui.Text("纯音乐，请欣赏").Style(style.FontSize(28), style.FontWeight(800), style.TextColor(white.Alpha(0.4)))
			})
			a.stageQuiet(dim, f, w)
		})
		return
	}
	// Where in the lyrics playback is, followed as it moves: a frame loop
	// keeps it on playback while what shows moves, a timer starting it
	// again at the next change.
	pos := ui.NewSignal(a.lyricPos())
	still := func() bool { return stillStage(c, a) }
	// Under a hot comment there is nothing to move: the quiet asks for
	// the frame where it ends.
	if !quiet || dim <= 0.98 {
		a.stageFollow(pos, lines, still)
	}

	box.Children(func() {
		defer a.stageQuiet(dim, f, w)
		quietUnder(ui.Box().Key("sung").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true), dim).Children(func() {
			// 云阶 stacks a line in rows, tall: they keep above the foot,
			// which is kept for whether a translation may show, not whether
			// this line has one, for the rows not to jump from line to line
			// (#118).
			foot := float32(0)
			if a.settings.StageStyle == "partita" {
				foot = stageFootRoom(a.settings.LyricTrans || a.settings.LyricRoman)
			}
			lb := ui.Box().Key("lines").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(foot)).PassThrough(true)
			// The room the lines have, as laid out last: not the whole of
			// Now Playing that w and h are, with the bar along its foot.
			room := lb.LayoutBounds()
			if room.W <= 0 || room.H <= 0 {
				room = ui.Rect{W: w, H: h - foot}
			}
			lb.Children(func() {
				// The line sung, and the one before it going, made again as
				// the line changes, their words following playback — and
				// as the stage's style changes (the style menu writes it,
				// and the switch in stageLine reads it at build: without
				// the revision the menu changed nothing on screen).
				ui.DynamicOn(func() stageKey {
					return stageKey{now: stageNowAt(lines, pos.Get()), style: a.settingsRev.Get()}
				}, func(k stageKey) {
					now := k.now
					if now.prevShown {
						fade := func() float32 {
							gone := float32((pos.Get() - lines[now.cur].At).Seconds()) / 0.4
							return 1 - easeOutCubic(gone)
						}
						a.stageLine(&lines[now.prev], pos, f, w, h, room, fade, accent, still)
					}
					switch now.mode {
					case stageBefore:
						a.interlude(pos, 0, lines[0].At, still)
					case stageBreak:
						a.interlude(pos, lines[now.cur].End, lines[now.cur+1].At, still)
					default:
						a.stageLine(&lines[now.cur], pos, f, w, h, room, func() float32 { return 1 }, accent, still)
					}
				})
			})

			// The translation, and the line coming next, along the foot.
			ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(24), style.Align(style.Center), style.Gap(8)).PassThrough(true).Children(func() {
				// The line sung, and the settings it is read under:
				// switching what shows under a line in the settings
				// (or the bar's translation button) shows at once,
				// not at the next line.
				ui.DynamicOn(func() i2key {
					return i2key{lyrics.Index(lines, pos.Get()), a.settingsRev.Get()}
				}, func(k i2key) {
					cur := k.a
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if cur >= 0 && lines[cur].Translation != "" && a.settings.LyricTrans {
						ui.Text(lines[cur].Translation).Key("translation").Style(style.FontSize(18), style.FontWeight(600), style.TextColor(white.Alpha(0.72)), style.TextAlign(style.Center))
					} else if cur >= 0 && lines[cur].Roman != "" && a.settings.LyricRoman {
						ui.Text(lines[cur].Roman).Key("roman").Style(style.FontSize(18), style.FontWeight(600), style.TextColor(white.Alpha(0.72)), style.TextAlign(style.Center))
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if cur+1 < len(lines) {
						ui.Text(lines[cur+1].Text).Key("next").Style(style.FontSize(14), style.TextColor(white.Alpha(0.32)), style.TextAlign(style.Center), style.SingleLine(true))
					}
				})
			})
		})
	})
}

// i2key is a line index with the settings revision (ui_stage.go).
type i2key struct {
	a, b int
}

// stageMode is what the stage shows of a moment: a line, the dots of a
// break before a line, or of one before the first.
type stageMode int

const (
	stageLineShown stageMode = iota
	stageBefore
	stageBreak
)

// stageNow is what the stage shows at a moment, as it is keyed: the line
// sung, the one before it while it goes, and the dots of a break.
type stageNow struct {
	cur, prev int
	prevShown bool
	mode      stageMode
}

// stageKey is stageNow with the settings it is drawn under, which the
// stage's DynamicOn is keyed on.
type stageKey struct {
	now   stageNow
	style int
}

// stageNowAt returns what the stage shows at pos.
func stageNowAt(lines []lyrics.Line, pos time.Duration) stageNow {
	cur := lyrics.Index(lines, pos)
	n := stageNow{cur: cur, prev: -1}
	if cur > 0 {
		n.prev = cur - 1
		// It goes in 0.4 s, as the new line comes.
		n.prevShown = pos-lines[cur].At < 400*time.Millisecond
	}
	switch {
	case cur < 0:
		n.mode = stageBefore
	case cur+1 < len(lines) && pos > lines[cur].End+time.Second && lines[cur+1].At-lines[cur].End > 4*time.Second:
		// A long break before the next line.
		n.mode = stageBreak
	}
	return n
}

// stageFollow keeps pos where playback is, asking for frames as what the
// stage shows moves: each frame while a word springs in or its glow fades,
// else a timer at the next change, which starts it again.
func (a *app) stageFollow(pos *ui.Signal[time.Duration], lines []lyrics.Line, still func() bool) {
	c := ui.Current()
	var loop *ui.FrameLoop
	loop = ui.OnFrame(func(ui.Frame) bool {
		if !a.pl.Playing() {
			return false
		}
		pos.Set(a.lyricPos())
		perFrame, after := stageWhen(lines, pos.Peek(), still(), a.settings.StageStyle == "tilt")
		if perFrame {
			return true
		}
		if after > 0 {
			c.After(max(after, time.Millisecond), func() {
				pos.Set(a.lyricPos())
				loop.Start()
			})
		}
		return false
	})
	loop.Start()
}

// stageWhen says how the stage asks for its next frame at pos: whether to
// follow each frame, as a word springs in or its glow fades, or else how
// long until what shows changes. tilt is 倾诉, which shows a line earlier.
func stageWhen(lines []lyrics.Line, pos time.Duration, still, tilt bool) (perFrame bool, after time.Duration) {
	lead := 80 * time.Millisecond
	if tilt {
		lead = tiltLead
	}
	cur := lyrics.Index(lines, pos)
	if cur < 0 {
		if len(lines) > 0 {
			return false, min(100*time.Millisecond, lines[0].At-pos)
		}
		return false, 0
	}
	next, drifting := time.Duration(-1), false
	for i := max(cur-1, 0); i <= min(cur+1, len(lines)-1); i++ {
		for _, w := range lines[i].Words {
			start, end := w.Start-lead, max(w.End, w.Start+150*time.Millisecond)
			switch {
			case pos >= start && pos < max(start+700*time.Millisecond, end+900*time.Millisecond):
				// Springing in, filling, or its glow fading.
				if !still {
					return true, 0
				}
				// Nothing moves while the word holds (stillStage): the
				// next change is the word going past.
				if next < 0 || end-pos < next {
					next = end - pos
				}
			case pos >= end && pos < end+5*time.Second:
				drifting = true
			case pos < start && (next < 0 || start-pos < next):
				next = start - pos
			}
		}
	}
	if still {
		// At rest between words, a frame comes only at a bound: a word
		// going past or coming in, failing that the next line, else the
		// slow pulse that keeps a break's dots filling.
		if next > 0 {
			return false, min(next, 250*time.Millisecond)
		}
		if cur+1 < len(lines) {
			return false, max(time.Millisecond, lines[cur+1].At-pos)
		}
		return false, 100 * time.Millisecond
	}
	wait := 100 * time.Millisecond // the drift, and the breathing of a break
	if !drifting && next > 0 {
		wait = min(next, 250*time.Millisecond)
	}
	return false, wait
}

// stillStage reports whether the stage shows no motion: the desktop asks
// for less motion, or the app's own setting says none. The words then
// hold where they land, the glow on as they are sung, and the blur, the
// sparks and the springs off, and the stage asks for a frame only at a
// word's bounds (stageWhen).
func stillStage(c *ui.Context, a *app) bool {
	return c.Preferences().ReduceMotion || a.motion == motionOff
}

// stageFootRoom is the height along the stage's foot its lines keep clear
// of: the foot's 24, the line coming next at 14, with the translation at 18
// over it if one may show, and air above them.
func stageFootRoom(trans bool) float32 {
	room := float32(24 + 20 + 20)
	if trans {
		room += 26 + 8
	}
	return room
}

// stageWordLook is how a word looks at a moment: where it is, how large and
// turned, how opaque, blurred, lit, and in what color.
type stageWordLook struct {
	x, y, scale, rotate, opacity, blur, glow float32
	color                                    style.Color
}

// stageWordAt returns how word, s where it sits, looks at pos, still when
// the stage shows no motion.
func stageWordAt(word lyrics.Word, s wordShape, pos time.Duration, still bool) stageWordLook {
	const lookahead = 80 * time.Millisecond
	// stillHold is far past every window of the look below: held there, a
	// word is at the end state of each, which is where it stays when the
	// stage shows no motion.
	const stillHold = float32(1 << 30)
	start := word.Start - lookahead
	end := max(word.End, word.Start+150*time.Millisecond)
	since := float32((pos - start).Seconds())
	after := float32((pos - end).Seconds())
	singing := float32(max(0.08, (end - word.Start).Seconds()))
	if still {
		// Sung and lit, or past and at rest: no spring, no blur, no fade.
		if after > 0 {
			after = stillHold
		} else if since > 0 {
			since = stillHold
		}
	}

	// Waiting: small, off to the side, turned and unseen.
	x := s.x + float32(math.Sin(float64(s.y)))*100
	y := s.y + float32(math.Cos(float64(s.x)))*50
	scale, rotate, opacity, blur := float32(0.5), s.rotate+20, float32(0), float32(10)
	color := white.Alpha(0.5)
	glow := float32(0)
	if since > 0 {
		// Sung: springing to its place, larger, sharp, filling with light.
		e := springStep(since)
		x, y = lerp(x, s.x, e), lerp(y, s.y, e)
		scale, rotate = lerp(0.5, s.scale*1.4, e), lerp(s.rotate+20, s.rotate, e)
		opacity = clamp01(since / 0.1)
		blur = 10 * (1 - clamp01(since/0.2))
		color = white.Alpha(lerp(0.5, 1, clamp01(since/singing)))
		glow = clamp01(since / max(0.08, 0.3*singing))
	}
	if after > 0 {
		// Past: back to its size, a little dimmer, drifting as it rests.
		q := easeOutCubic(after / 0.5)
		scale = lerp(s.scale*1.4, s.scale, q)
		opacity = lerp(1, 0.82, q)
		rotate = s.rotate + s.drift*clamp01(after/5)
		color = white.Alpha(lerp(1, 0.5, easeOutCubic(after/0.8)))
		glow = 1 - clamp01(after/0.9)
	}
	return stageWordLook{x: x, y: y, scale: scale, rotate: rotate, opacity: opacity, blur: blur, glow: glow, color: color}
}

// stageLine shows the words of l as they are at pos, the whole line at
// opacity fade; room is where the lines show, for 云阶 to fit in. still is
// the stage showing no motion (stillStage).
func (a *app) stageLine(l *lyrics.Line, pos *ui.Signal[time.Duration], f, w, h float32, room ui.Rect, fade func() float32, accent style.Color, still func() bool) {
	switch a.settings.StageStyle {
	case "partita":
		a.partitaLine(l, pos, f, h, room, fade, accent, still)
		return
	case "tilt":
		tiltLine(l, pos, w, fade, accent, a.settings.StageSparks, still)
		return
	}
	seed := float64(l.At / time.Millisecond)
	shapes := stageShapes(l, f)
	// Where the line sits: to one side or the middle, a little up or down.
	justify := []style.Alignment{style.Start, style.Center, style.End}[int(seed)%3]
	lift := []float32{-0.14, 0, 0.12}[int(seed*2)%3] * h

	ui.Row().Key(l.At).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, w*0.1), style.Wrap(true), style.Justify(justify), style.AlignContent(style.Center), style.Align(style.Center), style.Opacity(fade), style.Translate(0, lift)).
		PassThrough(true).Children(func() {
		for i, word := range l.Words {
			a.stageWord(word, shapes[i], pos, f, accent, still)
		}
	})
}

// stageWord shows a word as it is at pos: waiting to be sung, being sung,
// or sung.
func (a *app) stageWord(word lyrics.Word, s wordShape, pos *ui.Signal[time.Duration], f float32, accent style.Color, still func() bool) {
	look := func() stageWordLook { return stageWordAt(word, s, pos.Get(), still()) }
	box := ui.Box().Style(style.MarginEnd(s.margin), style.Dynamic(func() style.Attr {
		l := look()
		return style.Of(style.Opacity(l.opacity), style.Translate(l.x, l.y), style.Rotate(l.rotate), style.ScaleX(l.scale), style.ScaleY(l.scale))
	}))
	box.Children(func() {
		a.stageWordBody(word.Text, f, s.scale, func() float64 { return float64(look().blur) }, func() style.Color { return look().color })
		// The glow: the word again, in light, blurred around it.
		ui.Show(func() bool { return look().glow > 0.01 }, func() {
			ui.Text(word.Text).Key("glow").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.FontSize(f), style.FontWeight(800), style.NoWrap(true), style.TextColor(func() style.Color { return accent.Alpha(0.85 * look().glow) })).Blur(f * 0.2).PassThrough(true)
		})
	})
	if a.settings.StageSparks {
		stageSparks(box, pos, word, s.last, accent)
	}
}

func (a *app) stageWordBody(word string, size, wordScale float32, blur func() float64, color func() style.Color) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !a.settings.StageHiRes {
		text := ui.Text(word).Style(style.FontSize(size), style.FontWeight(800), style.NoWrap(true), style.TextColor(color))
		text.Blur(blur)
		return
	}

	rasterSize := stageWordRasterSize(size, wordScale)
	body := ui.Box()
	body.Blur(blur)
	body.Children(func() {
		ui.Text(word).Key("layout").Style(style.FontSize(size), style.FontWeight(800), style.NoWrap(true), style.Invisible(true))
		inkScale := size / rasterSize
		ui.Text(word).Key("ink").Style(style.FontSize(rasterSize), style.FontWeight(800), style.NoWrap(true), style.TextColor(color), style.Position(style.Absolute), style.Left(0), style.Top(0), style.Origin(0, 0), style.Scale(inkScale))
	})
}

// stageWordRasterSize keeps the ink size stable through the animation, with
// room for spring overshoot and the enclosing row's swell.
func stageWordRasterSize(size, wordScale float32) float32 {
	rasterSize := float32(128)
	switch {
	case size <= 32:
		rasterSize = 64
	case size <= 48:
		rasterSize = 96
	}
	peak := size * wordScale * 1.4 * 1.1
	switch {
	case peak*1.25 <= rasterSize:
		return rasterSize
	case peak*1.5 <= 128:
		return 128
	case peak*1.5 <= 160:
		return 160
	default:
		return 192
	}
}

// interlude shows three dots breathing through a break, filling as the
// next line nears.
func (a *app) interlude(pos *ui.Signal[time.Duration], from, to time.Duration, still func() bool) {
	c := ui.Current()
	progress := func() float32 {
		return clamp01(float32((pos.Get() - from).Seconds() / max(0.1, (to-from).Seconds())))
	}
	breath := func() float32 {
		if still() {
			return 1
		}
		return 1 + 0.12*float32(math.Sin(float64(c.Now().UnixMilli())/420))
	}
	ui.Row().Key("interlude").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(18)).PassThrough(true).Children(func() {
		for i := range 3 {
			lit := func() float32 { return clamp01(progress()*3 - float32(i)) }
			ui.Box().Key(i).Style(style.Width(16), style.Height(16), style.Radius(8), style.Background(func() style.Color { return white.Alpha(0.2 + 0.7*lit()) }), style.ScaleX(breath), style.ScaleY(breath))
		}
	})
}
