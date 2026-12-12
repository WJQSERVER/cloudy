package app

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
)

// The stage sets its lyrics in one of the styles of Folia's visualizers
// (github.com/chthollyphile/folia-major), named as Folia names them: 流光,
// its classic (ui_stage.go); 云阶, which stacks a line in staggered rows,
// each springing in as it is sung; and 倾诉, which breaks a line into a
// few large lines, one of them leaning, its characters swelling as they
// are sung.
var stageStyles = []struct{ id, label string }{
	{"", "流光"},
	{"partita", "云阶"},
	{"tilt", "倾诉"},
}

// stageStyleButton names the stage's style, and opens the menu of the
// others.
func (a *app) stageStyleButton() {
	b := ui.ButtonBase().Key("stage-style").Style(mygostyle.Padding(6, 10, 6, 14), mygostyle.Radius(999), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).
		FocusRing(false).Label("律动效果").Tooltip("律动效果")
	fg := white.Alpha(0.55)

	b.Style(mygostyle.Background(mygostyle.Transparent), mygostyle.Hover(mygostyle.Background(white.Alpha(0.06)), mygostyle.TextColor(white.Alpha(0.8))),
		ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
	b.Children(func() {
		// The name follows the style chosen, in the menu or the
		// settings alike, where the build's capture stood still.
		ui.Text(func() string {
			for _, s := range stageStyles {
				if s.id == a.settings.StageStyle {
					return s.label
				}
			}
			return stageStyles[0].label
		}).Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.TextColor(fg))
		ui.Icon(iconDown).Style(mygostyle.Width(12), mygostyle.Height(12), mygostyle.TextColor(fg))
	})
	b.OnClick(func() {
		var styles []menuAction
		for _, s := range stageStyles {
			styles = append(styles, menuAction{label: s.label, checked: a.settings.StageStyle == s.id, do: func() {
				a.settings.StageStyle = s.id
				a.settings.save()
				a.bumpSettingsRev()
			}})
		}
		a.menuBelow(b, false, [][]menuAction{styles, {{label: "火花", checked: a.settings.StageSparks, do: func() {
			a.settings.StageSparks = !a.settings.StageSparks
			a.settings.save()
			a.bumpSettingsRev()
		}}, {label: "更多歌词设置…", do: func() { a.openSettingsAt(settingsLyrics) }}}}, nil)
	})
}

// sparkTime is how long a word's sparks fly.
const sparkTime = 0.6

// stageSparks throws sparks off e as a word lands, since seconds after it
// is sung, seed telling one word's from another's: short streaks of the
// accent, white-hot at first, fly out from its edge, slowing, shortening
// and fading; more and farther off a line's last word. They are drawn only
// while they fly, reading the time as they paint, in frames the stage draws
// for the word anyway.
func stageSparks(e ui.Element, pos *ui.Signal[time.Duration], word lyrics.Word, last bool, accent mygostyle.Color) {
	since := func() float32 { return float32((pos.Get() - word.Start).Seconds()) }
	seed := float64(word.Start / time.Millisecond)
	e.DrawOver(func(p *ui.Painter, r ui.Rect) {
		s := since()
		if s < 0 || s >= sparkTime {
			return
		}
		t := s / sparkTime
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		n, reach := 9, max(r.W, r.H)*0.75
		if last {
			n, reach = 16, reach*1.6
		}
		out := 1 - (1-t)*(1-t)*(1-t)
		fade := (1 - t) * (1 - t)
		color := accent.Mix(white, 0.6*(1-t))
		for i := range n {
			angle := 2 * math.Pi * (float64(i) + float64(lineRandom(seed, float64(i)))*0.7) / float64(n)
			dx, dy := float32(math.Cos(angle)), float32(math.Sin(angle))
			// From the word's edge, each at its own speed.
			edge := r.W/2*0.7*abs32(dx) + r.H/2*0.7*abs32(dy)
			head := edge + reach*(0.55+0.45*lineRandom(seed, float64(i)+50))*out
			tail := max(edge, head-reach*0.3*(1-t))
			p.Line(cx+dx*tail, cy+dy*tail, cx+dx*head, cy+dy*head, 0.8+1.6*(1-t), color.Alpha(0.9*fade))
		}
	})
	// What it draws is read as it paints: paint it again as the time moves.
	ui.Effect(func() { pos.Get(); e.Repaint() })
}

func abs32(v float32) float32 { return max(v, -v) }

// stageUnits splits words into the units 云阶 and 倾诉 break a line
// between, as spans [from, to) of its words: a word of a language spaced
// into words, or a phrase of Chinese or Japanese up to its space or
// punctuation, cut in fours when long. Punctuation stays with the word
// before it, and a contraction is one word.
func stageUnits(words []lyrics.Word) [][2]int {
	var units [][2]int
	phrase := func(from, to int) {
		// A long run of characters, in pieces of about four.
		n := (to - from + 3) / 4
		if to-from <= 6 {
			n = 1
		}
		for k := range n {
			units = append(units, [2]int{from + (to-from)*k/n, from + (to-from)*(k+1)/n})
		}
	}
	from := 0
	for i, w := range words {
		if i == from && len(units) > 0 && strings.TrimFunc(w.Text, isMark) == "" {
			// Punctuation alone, after a break: onto the unit before.
			units[len(units)-1][1] = i + 1
			from = i + 1
			continue
		}
		// An apostrophe or hyphen joins the word to the next, as in It’s.
		last, _ := utf8.DecodeLastRuneInString(w.Text)
		if i+1 == len(words) || isMark(last) && !strings.ContainsRune("'’-", last) {
			phrase(from, i+1)
			from = i + 1
		}
	}
	return units
}

// isMark says r breaks a line: a space or punctuation.
func isMark(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) }

// wordsLength is how many characters words have, not counting spaces.
func wordsLength(words []lyrics.Word) int {
	n := 0
	for _, w := range words {
		n += utf8.RuneCountInString(strings.TrimSpace(w.Text))
	}
	return n
}

// partitaRow is a row of a line on 云阶: its words, [from, to), and where
// it sits, its guide on its left or right.
type partitaRow struct {
	from, to    int
	x, y, scale float32
	left        bool
}

// partitaRows breaks l into rows as 云阶 does, unevenly, as a hand would:
// as many as the units of its words, up to as many as fit in h.
func partitaRows(l *lyrics.Line, h float32) []partitaRow {
	units := stageUnits(l.Words)
	if len(units) == 0 {
		return nil
	}
	seed, k := float64(l.At/time.Millisecond)/1000, 0.0
	random := func() float32 { k++; return lineRandom(seed, k) }
	count := min(len(units), max(1, int(h*0.65/100)))
	rows := make([]partitaRow, 0, count)
	left, unit := len(units), 0
	for i := range count {
		n := left
		if i < count-1 {
			avg := float32(left) / float32(count-i)
			n = min(int(math.Ceil(float64(avg*1.5))), max(1, int(math.Round(float64(avg+(random()-0.5)*avg)))))
		}
		n = max(1, min(n, left-(count-i-1)))
		stagger := 20 + random()*80
		r := partitaRow{
			from:  units[unit][0],
			to:    units[unit+n-1][1],
			x:     stagger,
			y:     (float32(i) - float32(count-1)/2) * 2.5,
			scale: 0.8 + random()*0.9,
			left:  i%2 == 0,
		}
		if r.left {
			r.x = -stagger
		}
		rows = append(rows, r)
		unit += n
		left -= n
	}
	return rows
}

// partitaShapes lays out the words of a row on 云阶 at size f: where each
// rests, turned and scaled, and how wide each is.
func partitaShapes(words []lyrics.Word, row partitaRow, f float32) ([]wordShape, []float32) {
	shapes := make([]wordShape, len(words))
	widths := make([]float32, len(words))
	seed := float64(words[0].Start/time.Millisecond) / 1000
	for i, w := range words {
		widths[i] = ui.ShapeText(w.Text, mygostyle.Of(mygostyle.FontSize(f), mygostyle.FontWeight(800)), 0).Width
		ws := seed + float64(i)*7.13
		shapes[i] = wordShape{
			x:      (lineRandom(ws, 1) - 0.5) * 12,
			y:      (lineRandom(ws, 2) - 0.5) * 12,
			rotate: (lineRandom(ws, 3) - 0.5) * 6,
			scale:  row.scale,
			drift:  (lineRandom(ws, 8) - 0.5) * 20,
		}
	}
	spaceWords(shapes, widths, f*0.1)
	shapes[len(shapes)-1].margin = 0
	return shapes, widths
}

// partitaFit is the size of the words of l's rows: f if their stack fits
// in room, else smaller till it does, for a long line in many rows ran down
// over the translation under it, and a long row off the sides (#118).
//
// Down, a row takes its line of words, padded 3 about, and as much again
// as its words swell when sung (pad, in partitaLine), 10 more under it for
// its guide, which reaches 6 further. Across, it takes its words and the
// room between them (spaceWords), half of each end word's swell, its
// guide past its end, and its turn off the middle.
func partitaFit(l *lyrics.Line, rows []partitaRow, f float32, room ui.Rect) float32 {
	if len(rows) == 0 || f <= 0 {
		return f
	}
	line := ui.ShapeText("云", mygostyle.Of(mygostyle.FontSize(f), mygostyle.FontWeight(800)), 0).Height
	var down, downFixed float32
	for _, r := range rows {
		down += line + f*max(0, r.scale*1.4-1)
		downFixed += 14 + 10
	}
	// The guide under the last row, the line's swell as it goes, the words'
	// own lift and turn, and air.
	downFixed += 6 + 84
	k := float32(1)
	if need := down + downFixed; need > room.H && down > 0 {
		k = min(k, (room.H-downFixed)/down)
	}
	for _, r := range rows {
		words := l.Words[r.from:r.to]
		shapes, widths := partitaShapes(words, r, f)
		var across float32
		for i := range words {
			across += widths[i] + shapes[i].margin
		}
		swell := r.scale*1.4 - 1
		across += (widths[0] + widths[len(widths)-1]) * max(0, swell) / 2
		fixed := 16 + 2*(abs32(r.x)+36) + 48
		if need := across + fixed; need > room.W && across > 0 {
			k = min(k, (room.W-fixed)/across)
		}
	}
	return max(12, f*k)
}

// partitaLine shows l on 云阶 as it is at pos: its rows stacked in the
// middle, each sliding in from the side of its guide as its first word is
// due, the words in it springing in as classic's do. The whole line is at
// opacity fade, swelling a little as it goes.
func (a *app) partitaLine(l *lyrics.Line, pos *ui.Signal[time.Duration], f, h float32, room ui.Rect, fade func() float32, accent mygostyle.Color, still func() bool) {
	const lookahead = 80 * time.Millisecond
	rows := partitaRows(l, h)
	if wordsLength(l.Words) > 40 {
		f *= 0.8
	}
	f *= 0.8
	f = partitaFit(l, rows, f, room)
	ui.Column().Key(l.At).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Opacity(fade)).
		Style(mygostyle.Dynamic(func() mygostyle.Attr {
			g := 1 + 0.05*(1-fade())
			return mygostyle.Of(mygostyle.ScaleX(g), mygostyle.ScaleY(g))
		})).PassThrough(true).Children(func() {
		for ri, row := range rows {
			words := l.Words[row.from:row.to]
			first := words[0].Start - lookahead
			lastWord := words[len(words)-1]
			lastEnd := max(lastWord.End, lastWord.Start+150*time.Millisecond)
			side := float32(40)
			if row.left {
				side = -40
			}
			// Where the row is at pos, as a row of a line: it slides in
			// from the side of its guide as its first word is due.
			at := func() (x, scale, opacity float32) {
				since := float32((pos.Get() - first).Seconds())
				x, scale, opacity = row.x+side, float32(0.85), float32(0)
				if since > 0 {
					e := springStep(since)
					if still() {
						e = 1
					}
					x, scale, opacity = lerp(row.x+side, row.x, e), lerp(0.85, 1, e), clamp01(since/0.1)
					if still() {
						opacity = 1
					}
				}
				return
			}
			shapes, _ := partitaShapes(words, row, f)
			shapes[len(shapes)-1].last = ri == len(rows)-1

			pad := f * (row.scale*1.4 - 1) / 2
			ui.Row().Key(ri).Style(mygostyle.Align(mygostyle.Center), mygostyle.Padding(3, 8), mygostyle.Margin(max(0, pad), 0, max(0, pad)+10, 0),
				mygostyle.Dynamic(func() mygostyle.Attr {
					x, sc, o := at()
					return mygostyle.Of(mygostyle.Opacity(o), mygostyle.Translate(x, row.y), mygostyle.ScaleX(sc), mygostyle.ScaleY(sc))
				})).
				Draw(func(p *ui.Painter, r ui.Rect) {
					// The guide, a corner under the row's end, drawn in as
					// it comes, lit while it is sung: read as it paints.
					since := float32((pos.Peek() - first).Seconds())
					end := float32((pos.Peek() - lastEnd).Seconds())
					guide := easeOutCubic(since / 0.4)
					if still() {
						guide = 0
						if since > 0 {
							guide = 1
						}
					}
					if guide <= 0 {
						return
					}
					color, alpha := white, float32(0.14)
					switch {
					case end > 0:
						alpha = 0.22
					case since > 0:
						color, alpha = accent, 1
					}
					c := color.Alpha(alpha * guide)
					bottom := r.Y + r.H
					if row.left {
						p.Line(r.X-8, bottom+16, r.X-8, bottom+16-32*guide, 1, c)
						p.Line(r.X-16, bottom+8, r.X-16+(r.W+36)*guide, bottom+8, 1, c)
					} else {
						p.Line(r.X+r.W+8, bottom+16, r.X+r.W+8, bottom+16-32*guide, 1, c)
						p.Line(r.X+r.W+16, bottom+8, r.X+r.W+16-(r.W+36)*guide, bottom+8, 1, c)
					}
				}).
				Children(func() {
					for i, w := range words {
						a.stageWord(w, shapes[i], pos, f, accent, still)
					}
				})
		}
	})
}

// tiltLead is how long before its first word 倾诉 shows a part of a line.
const tiltLead = 250 * time.Millisecond

// tiltPart is a part of a line on 倾诉, its words [from, to): set
// upright, or leaning, larger when it is a short end of a line.
type tiltPart struct {
	from, to   int
	lean, tail bool
}

// tiltParts breaks l into the parts 倾诉 sets it in: from one to four,
// more the longer it is, splitting it where its words break nearest an
// even share of its characters, and one part in about three leaning.
// fits says whether the widest of some parts is as wide as can show:
// while it is not, the line breaks into more, up to four.
func tiltParts(l *lyrics.Line, fits func([]tiltPart) bool) []tiltPart {
	units := stageUnits(l.Words)
	if len(units) == 0 {
		return nil
	}
	seed := float64(l.At/time.Millisecond) / 1000
	chars := wordsLength(l.Words)
	score := math.Log(float64(chars)+4) / math.Log(24) * float64(lineRandom(seed, 1)*0.6+0.7) * 0.75
	n := 4
	for i, at := range []float64{0.45, 1.05, 1.7} {
		if score < at {
			n = i + 1
			break
		}
	}
	var parts []tiltPart
	for {
		parts = splitParts(l.Words, units, min(n, len(units)))
		var lean []int
		for i := range parts {
			if lineRandom(seed, 100+float64(i)) < 0.35 {
				lean = append(lean, i)
			}
		}
		if len(lean) > 0 {
			parts[lean[int(lineRandom(seed, 200)*float32(len(lean)))]].lean = true
		}
		if n >= 4 || n >= len(units) || fits(parts) {
			break
		}
		n++
	}
	if k := len(parts); k > 1 && !parts[k-1].lean {
		last, before := wordsLength(l.Words[parts[k-1].from:parts[k-1].to]), wordsLength(l.Words[parts[k-2].from:parts[k-2].to])
		parts[k-1].tail = last <= 2 && last*2 <= before
	}
	return parts
}

// splitParts splits words into n parts at the ends of units, each break
// where the share of characters before it is nearest k/n, rather after
// punctuation than a space.
func splitParts(words []lyrics.Word, units [][2]int, n int) []tiltPart {
	total := float32(wordsLength(words))
	before := make([]float32, len(units)+1) // characters before each unit
	for i, u := range units {
		before[i+1] = before[i] + float32(wordsLength(words[u[0]:u[1]]))
	}
	parts := make([]tiltPart, 0, n)
	from := 0 // the unit the next part starts at
	for k := 1; k < n; k++ {
		at, best := -1, float32(0)
		for cut := from + 1; cut <= len(units)-(n-k); cut++ {
			d := float32(math.Abs(float64(before[cut] - total*float32(k)/float32(n))))
			if last, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(words[units[cut-1][1]-1].Text)); unicode.IsPunct(last) {
				d -= total * 0.15
			}
			if at < 0 || d < best {
				at, best = cut, d
			}
		}
		parts = append(parts, tiltPart{from: units[from][0], to: units[at-1][1]})
		from = at
	}
	return append(parts, tiltPart{from: units[from][0], to: units[len(units)-1][1]})
}

func tiltLine(l *lyrics.Line, pos *ui.Signal[time.Duration], w float32, fade func() float32, accent mygostyle.Color, sparks bool, still func() bool) {
	size := min(w*0.06875, 90)
	avail := w * 0.85
	style := func(p tiltPart) (weight int, spacing float32) {
		if p.lean {
			return 300, 0.15
		}
		return 400, 0.08
	}
	width := func(p tiltPart) float32 {
		weight, spacing := style(p)
		text := ""
		for _, w := range l.Words[p.from:p.to] {
			text += w.Text
		}
		text = strings.TrimSpace(text)
		tw := ui.ShapeText(text, mygostyle.Of(mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(weight))), 0).Width
		return tw + float32(utf8.RuneCountInString(text))*size*spacing
	}
	widest := func(parts []tiltPart) float32 {
		m := float32(0)
		for _, p := range parts {
			m = max(m, width(p))
		}
		return m
	}
	parts := tiltParts(l, func(parts []tiltPart) bool { return widest(parts) <= avail })
	if m := widest(parts); m > avail {
		size *= max(0.5, avail/m)
	}

	ui.Column().Key(l.At).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(14), mygostyle.Opacity(fade),
		mygostyle.Dynamic(func() mygostyle.Attr { return mygostyle.Translate(0, -12*(1-fade())) })).PassThrough(true).Children(func() {
		for pi, part := range parts {
			tiltPartView(l.Words[part.from:part.to], part, pos, size, accent, sparks, pi == len(parts)-1, still)
		}
	})
}

// tiltPartView shows a part of a line on 倾诉, its words, as they are at
// pos, last when the part ends the line.
func tiltPartView(words []lyrics.Word, part tiltPart, pos *ui.Signal[time.Duration], size float32, accent mygostyle.Color, sparks, last bool, still func() bool) {
	ease := func(t float32) float32 { t = clamp01(t); return 1 - (1-t)*(1-t) }
	// comeIn holds a part where it lands when the stage shows no motion.
	comeIn := func(t float32, due bool) float32 {
		if !due {
			return 0
		}
		if still() {
			return 1
		}
		return ease(t)
	}
	since := func() float32 { return float32((pos.Get() - (words[0].Start - tiltLead)).Seconds()) }
	weight, spacing, gap, color, pulse := 400, float32(0.08), float32(0.25), white, float32(0.15)
	if part.lean {
		weight, spacing, gap, color, pulse = 300, 0.15, 0.35, accent, 0.18
	} else if part.tail {
		size *= 1.18
	}
	stagger := float32(0.04)
	if part.lean {
		stagger = 0.05
	}
	row := ui.Row().Style(mygostyle.Align(mygostyle.Center), mygostyle.Dynamic(func() mygostyle.Attr {
		rise, scale := float32(0), float32(1)
		if part.lean {
			in := comeIn(since()/0.6, since() > 0)
			rise, scale = 24*(1-in), 0.92+0.08*in
		} else {
			in := comeIn(since()/0.55, since() > 0)
			rise = 20 * (1 - in)
		}
		return mygostyle.Of(mygostyle.Opacity(comeIn(since()/0.55, since() > 0)), mygostyle.Translate(0, rise), mygostyle.ScaleX(scale), mygostyle.ScaleY(scale))
	}))
	row.Children(func() {
		k := 0 // characters so far, not counting spaces
		for wi, word := range words {
			text := strings.TrimRightFunc(word.Text, unicode.IsSpace)
			n := utf8.RuneCountInString(text)
			each := (word.End - word.Start) / time.Duration(max(n, 1))
			i := 0
			for _, r := range text {
				if unicode.IsSpace(r) {
					ui.Box().Key([2]int{wi, i}).Style(mygostyle.Width(size * gap))
					i++
					continue
				}
				// Swelling as it is sung, for at least a fifth of a second
				// and at most nine tenths, then settling a little larger.
				start := word.Start + time.Duration(i)*each
				d := float32(min(max(each.Seconds(), 0.2), 0.9))
				kk := k
				look := func() (swell, shown float32) {
					t := float32((pos.Get() - start).Seconds())
					switch {
					case t < 0:
					case t <= d:
						swell = float32(math.Sin(float64(t / d * math.Pi)))
					default:
						swell = 0.25 * clamp01((t-d)/(d*1.2))
					}
					if still() && t >= 0 {
						// Swollen as it settles, holding there.
						swell = 0.25
					}
					shown = ease((since() - float32(kk)*stagger) / 0.5)
					if still() {
						// Each as it is due, no stagger between them.
						shown = 0
						if since()-float32(kk)*stagger >= 0 {
							shown = 1
						}
					}
					return
				}
				ch := ui.Text(string(r)).Key([2]int{wi, i}).Style(mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(weight)), mygostyle.NoWrap(true), mygostyle.TextColor(color), mygostyle.MarginEnd(size*spacing), mygostyle.Opacity(func() float32 { _, shown := look(); return shown })).
					Style(mygostyle.Dynamic(func() mygostyle.Attr {
						swell, shown := look()
						ss := 1 + swell*pulse
						attrs := mygostyle.Of(mygostyle.ScaleX(ss), mygostyle.ScaleY(ss))
						if part.lean {
							// Up and down by turns, from twice as far.
							y := size / 6 * (2 - shown)
							if kk%2 == 0 {
								y = -y
							}
							attrs = mygostyle.Of(attrs, mygostyle.Translate(0, y))
						}
						return attrs
					}))
				if part.lean {
					ch.Style(mygostyle.Italic(true), mygostyle.LineHeight(1.25))
				} else {
					ch.Style(mygostyle.LineHeight(1.35))
				}
				if sparks && i == 0 {
					stageSparks(ch, pos, word, last && wi == len(words)-1, accent)
				}
				i++
				k++
			}
			if text != word.Text && wi < len(words)-1 {
				ui.Box().Key([2]int{wi, -1}).Style(mygostyle.Width(size * gap))
			}
		}
	})
}
