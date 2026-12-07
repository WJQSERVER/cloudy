package app

import (
	"errors"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Roaming a style plays on through songs of one kind, as the app's radios do,
// as "style:<label>". NetEase's own scene modes aren't open beyond a few, and
// need the listener signed in: this goes by the public playlists of the style,
// best played first, which works for anyone, though not to their taste.

// A roamStyle is a style to roam: what it is called, what shows on its tile,
// and what finds its playlists.
type roamStyle struct {
	label string
	icon  *ui.SVG
	glyph string // in place of an icon, for a language
	words string
}

var roamGroups = []struct {
	title  string
	styles []roamStyle
}{
	// Languages lead: they are the one group that pairs with every other,
	// so the style chosen below can be read against them at once.
	{"语种", []roamStyle{
		{label: "华语", glyph: "中", words: "华语"},
		{label: "欧美", glyph: "En", words: "欧美"},
		{label: "粤语", glyph: "粤", words: "粤语"},
		{label: "日语", glyph: "あ", words: "日语"},
		{label: "K-Pop", glyph: "한", words: "K-Pop"},
		{label: "法语", glyph: "Fr", words: "法语"},
		{label: "全球", icon: iconGlobe, words: "世界音乐"},
	}},
	{"心情", []roamStyle{
		{label: "伤感", icon: iconHeartCrack, words: "伤感"},
		{label: "放松", icon: iconFlower, words: "放松"},
		{label: "欢快", icon: iconParty, words: "欢快"},
		{label: "抒情", icon: iconFeather2, words: "抒情"},
		{label: "治愈", icon: iconSprout, words: "治愈"},
		{label: "情歌", icon: iconHeart2, words: "情歌"},
		{label: "励志", icon: iconFlame, words: "励志"},
		{label: "经典", icon: iconTape, words: "经典 老歌"},
	}},
	{"场景", []roamStyle{
		{label: "运动", icon: iconDumbbell, words: "运动 跑步"},
		{label: "助眠", icon: iconMoonStar, words: "助眠"},
		{label: "专注", icon: iconBook, words: "专注 学习"},
		{label: "下雨天", icon: iconUmbrella, words: "下雨天"},
		{label: "打游戏", icon: iconGamepad, words: "打游戏"},
		{label: "出行", icon: iconCar, words: "出行 自驾"},
		{label: "洗澡", icon: iconBath, words: "洗澡"},
		{label: "咖啡馆", icon: iconCoffee, words: "咖啡馆"},
		{label: "舞蹈", icon: iconSteps, words: "舞蹈"},
		{label: "影视", icon: iconClapper, words: "影视金曲"},
	}},
	{"曲风", []roamStyle{
		{label: "R&B", icon: iconMicVocal, words: "R&B"},
		{label: "说唱", icon: iconMic, words: "说唱"},
		{label: "电音", icon: iconWave, words: "电音"},
		{label: "摇滚", icon: iconZap, words: "摇滚"},
		{label: "民谣", icon: iconGuitar, words: "民谣"},
		{label: "国风", icon: iconFan, words: "国风"},
		{label: "轻音乐", icon: iconLeaf, words: "轻音乐"},
		{label: "古典", icon: iconPiano, words: "古典"},
		{label: "爵士", icon: iconWine, words: "爵士"},
		{label: "蓝调", icon: iconCloudMoon, words: "蓝调"},
		{label: "慢摇 DJ", icon: iconDisc, words: "慢摇 DJ"},
		{label: "二次元", icon: iconWand, words: "二次元"},
		{label: "拉丁", icon: iconSun, words: "拉丁"},
		{label: "放克", icon: iconRadioOld, words: "放克 Funk"},
		{label: "乡村乐", icon: iconWheat, words: "乡村"},
		{label: "音乐剧", icon: iconDrama, words: "音乐剧"},
		{label: "宝藏原创", icon: iconGem, words: "宝藏 原创"},
	}},
}

const stylePrefix = "style:"

func styleRadio(label string) string { return stylePrefix + label }

// isRoam reports whether a radio plays a style, not the FM.
func isRoam(name string) bool { return strings.HasPrefix(name, stylePrefix) }

// styleWords returns what finds the playlists of the style of a radio.
func styleWords(label string) string {
	if parts := strings.Split(label, "|"); len(parts) > 1 {
		words := make([]string, len(parts))
		for i, part := range parts {
			words[i] = styleWords(part)
		}
		return strings.Join(words, " ")
	}
	for _, g := range roamGroups {
		for _, s := range g.styles {
			if s.label == label {
				return s.words
			}
		}
	}
	return label
}

// How a style goes on: from one playlist at a time, a few songs at a time, of
// the best played it finds.
const (
	roamPlaylists = 12
	roamBatch     = 8
)

// roamer deals the songs of styles out of their playlists, on the goroutines
// radios load on.
type roamer struct {
	mu      sync.Mutex
	pools   map[string][]netease.Playlist // the playlists found for a style
	dealing map[string][]netease.Track    // what is left of the one it is on
	played  map[int64]bool                // songs dealt, none twice
}

// next returns a few songs of a style that haven't played.
func (r *roamer) next(label string) ([]netease.Track, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pools == nil {
		r.pools, r.dealing, r.played = map[string][]netease.Playlist{}, map[string][]netease.Track{}, map[int64]bool{}
	}
	for tries := 0; tries < 4; tries++ {
		var out []netease.Track
		left := r.dealing[label]
		for len(left) > 0 && len(out) < roamBatch {
			tr := left[0]
			left = left[1:]
			if !r.played[tr.ID] && tr.Playable() {
				r.played[tr.ID] = true
				out = append(out, tr)
			}
		}
		r.dealing[label] = left
		if len(out) > 0 {
			return out, nil
		}
		if err := r.refill(label); err != nil {
			return nil, err
		}
	}
	return nil, errors.New("style: no songs left")
}

// refill opens another of the style's playlists, shuffled: more often one of
// the best played.
func (r *roamer) refill(label string) error {
	pool := r.pools[label]
	if len(pool) == 0 {
		res, err := netease.SearchPage(styleWords(label), netease.SearchPlaylists, roamPlaylists, 0)
		if err != nil {
			return err
		}
		if pool = res.Playlists; len(pool) == 0 {
			return errors.New("style: no playlists")
		}
	}
	at := min(rand.IntN(len(pool)), rand.IntN(len(pool)))
	pl := pool[at]
	r.pools[label] = append(pool[:at:at], pool[at+1:]...)
	detail, err := netease.PlaylistDetail(pl.ID)
	if err != nil {
		return err
	}
	songs := append([]netease.Track(nil), detail.Tracks...)
	rand.Shuffle(len(songs), func(i, j int) { songs[i], songs[j] = songs[j], songs[i] })
	r.dealing[label] = songs
	return nil
}

// roamChoice returns the selected style and language, including one loading.
func (a *app) roamChoice() (style, language string) {
	name := a.radioStarting
	if name == "" {
		name = a.pl.Radio()
	}
	if !isRoam(name) {
		return
	}
	for _, label := range strings.Split(strings.TrimPrefix(name, stylePrefix), "|") {
		if isRoamLanguage(label) {
			language = label
		} else {
			style = label
		}
	}
	return
}

func isRoamLanguage(label string) bool {
	for _, g := range roamGroups {
		if g.title != "语种" {
			continue
		}
		for _, s := range g.styles {
			if s.label == label {
				return true
			}
		}
	}
	return false
}

// playStyle toggles one style or one language; the two combine in a search.
func (a *app) playStyle(label string) {
	style, language := a.roamChoice()
	chosen := &style
	if isRoamLanguage(label) {
		chosen = &language
	}
	if *chosen == label {
		*chosen = ""
	} else {
		*chosen = label
	}
	label = strings.Trim(strings.Join([]string{style, language}, "|"), "|")
	name := styleRadio(label)
	if label == "" {
		a.exitRadio()
		return
	}
	a.startRadio(name, "这个风格暂时无法播放，请稍后再试")
}

// How the styles lay out: every card shares one grid of columns, so a column
// runs straight down from one card to the next.
const (
	roamPad     = 14 // inside a card
	roamGap     = 10 // between tiles
	roamTileMin = 76 // the narrowest a tile gets
	roamWide    = 9  // columns when mood and scene sit side by side
)

// roamSection lists the styles, each a tile that starts it: the languages as
// a row of capsules on top, as they go with any style, and the styles below
// in cards. Wide enough, mood and scene share a card of nine columns, four
// and five, and the genres fill two rows of the same nine under it.
func (a *app) roamSection() {
	c := ui.Current()
	p := a.pal
	style, language := a.roamChoice()
	ui.Row().Style(mygostyle.Align(mygostyle.End), mygostyle.Gap(16)).Children(func() {
		ui.Box().Style(mygostyle.Grow(1)).Children(func() { a.sectionLarge("风格漫游") })
		hint := "选一个风格开始，无需登录"
		if picked := strings.Trim(strings.Join([]string{language, style}, " · "), " · "); picked != "" {
			hint = "当前：" + picked
		}
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(hint).Style(mygostyle.FontSize(13), mygostyle.TextColor(p.muted), mygostyle.SingleLine(true), mygostyle.Margin(0, 0, 20, 0))
	})
	var languages, moods, scenes, genres *[]roamStyle
	for i := range roamGroups {
		switch roamGroups[i].title {
		case "语种":
			languages = &roamGroups[i].styles
		case "心情":
			moods = &roamGroups[i].styles
		case "场景":
			scenes = &roamGroups[i].styles
		case "曲风":
			genres = &roamGroups[i].styles
		}
	}
	ui.Row().Style(mygostyle.Wrap(true), mygostyle.GapX(8), mygostyle.GapY(8), mygostyle.Align(mygostyle.Center), mygostyle.Margin(0, 0, 16, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("语种").Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.TextColor(p.muted), mygostyle.Margin(0, 6, 0, 2))
		for i := range *languages {
			// TODO(mygo 1.0): languagePill no longer takes a context: give the key to the element it makes with .Key
			a.languagePill(&(*languages)[i])
		}
	})
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, _ := sz.Width, sz.Height
	inner := w - a.sideWidth(w) - 2*pagePad
	cols := int((inner - 2*roamPad + roamGap) / (roamTileMin + roamGap))
	ui.Column().Style(mygostyle.Gap(12)).Children(func() {
		if cols >= roamWide {
			// TODO(mygo 1.0): roamPairCard no longer takes a context: give the key to the element it makes with .Key
			a.roamPairCard(inner, "心情", *moods, "场景", *scenes)
			// TODO(mygo 1.0): roamCard no longer takes a context: give the key to the element it makes with .Key
			a.roamCard("曲风", *genres, roamWide)
			return
		}
		cols = min(max(cols, 3), 8)
		// TODO(mygo 1.0): roamCard no longer takes a context: give the key to the element it makes with .Key
		a.roamCard("心情", *moods, cols)
		// TODO(mygo 1.0): roamCard no longer takes a context: give the key to the element it makes with .Key
		a.roamCard("场景", *scenes, cols)
		// TODO(mygo 1.0): roamCard no longer takes a context: give the key to the element it makes with .Key
		a.roamCard("曲风", *genres, cols)
	})
}

// roamCardBox is the card a group of styles sits in. Light, over the cover's
// colors, the settings' milky white would cover them: a thin pane of glass
// lets them through. The settings' cards keep theirs, over their own window.
func (a *app) roamCardBox() ui.Element {
	fill, edge := a.cardColors()
	if !a.pal.dark && a.settings.mainGlass() {
		fill, edge = white.Alpha(0.25), white.Alpha(0.5)
	}
	// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(edge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
	return ui.Column().Style(mygostyle.Padding(roamPad-2, roamPad, roamPad, roamPad), mygostyle.Radius(20), mygostyle.Background(fill), mygostyle.BorderWidth(0.5), mygostyle.BorderColor(edge))
}

// roamTitle heads a group: its name and how many styles it holds.
func (a *app) roamTitle(title string, n int) ui.Element {
	p := a.pal
	return ui.Row().Style(mygostyle.Gap(6), mygostyle.Align(mygostyle.Baseline), mygostyle.Padding(0, 2)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(mygostyle.FontSize(14), mygostyle.FontWeight(600), mygostyle.TextColor(p.text))
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(strconv.Itoa(n)).Style(mygostyle.FontSize(12.5), mygostyle.TextColor(p.faint))
	})
}

// roamCard is one group in a card, in cols columns. The genres end on a tile
// that roams a style picked at random, which fills the last cell of nine.
func (a *app) roamCard(title string, styles []roamStyle, cols int) {
	a.roamCardBox().Style(mygostyle.Gap(10)).Children(func() {
		a.roamTitle(title, len(styles))
		ui.Box().Key("grid").Style(mygostyle.Columns(mygostyle.Repeat(cols, mygostyle.Fr(1))), mygostyle.GapX(roamGap), mygostyle.GapY(roamGap)).Children(func() {
			for i := range styles {
				// TODO(mygo 1.0): styleTile no longer takes a context: give the key to the element it makes with .Key
				a.styleTile(&styles[i])
			}
			if title == "曲风" {
				// TODO(mygo 1.0): shuffleTile no longer takes a context: give the key to the element it makes with .Key
				a.shuffleTile()
			}
		})
	})
}

// roamPairCard puts two groups side by side in one card of nine columns, four
// for the first and five for the second, with a hairline between. inner is
// the width the card spans, which places the hairline in the gap.
func (a *app) roamPairCard(inner float32, leftTitle string, left []roamStyle, rightTitle string, right []roamStyle) {
	const split = 4
	tile := (inner - 2*roamPad - (roamWide-1)*roamGap) / roamWide
	a.roamCardBox().Children(func() {
		ui.Box().Key("grid").Style(mygostyle.Columns(mygostyle.Repeat(roamWide, mygostyle.Fr(1))), mygostyle.GapX(roamGap), mygostyle.GapY(roamGap)).Children(func() {
			// TODO(mygo 1.0): roamTitle no longer takes a context: give the key to the element it makes with .Key
			a.roamTitle(leftTitle, len(left)).Style(mygostyle.ColumnStart(1), mygostyle.RowStart(1), mygostyle.ColumnSpan(int16(split)))
			// TODO(mygo 1.0): roamTitle no longer takes a context: give the key to the element it makes with .Key
			a.roamTitle(rightTitle, len(right)).Style(mygostyle.ColumnStart(int16(split+1)), mygostyle.RowStart(1), mygostyle.ColumnSpan(int16(roamWide-split)))
			for i := range left {
				// TODO(mygo 1.0): styleTile no longer takes a context: give the key to the element it makes with .Key
				a.styleTile(&left[i]).Style(mygostyle.ColumnStart(int16(1+i%split)), mygostyle.RowStart(int16(2+i/split)))
			}
			for i := range right {
				// TODO(mygo 1.0): styleTile no longer takes a context: give the key to the element it makes with .Key
				a.styleTile(&right[i]).Style(mygostyle.ColumnStart(int16(split+1+i%(roamWide-split))), mygostyle.RowStart(int16(2+i/(roamWide-split))))
			}
		})
		x := roamPad + split*(tile+roamGap) - roamGap/2 - 0.5
		// TODO(mygo 1.0): .Left(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(a.pal.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("rule").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(x), mygostyle.Top(roamPad+28), mygostyle.Bottom(roamPad), mygostyle.Width(1), mygostyle.Background(a.pal.hairline))
	})
}

// languagePill is a language: a capsule that lit stays lit under any style
// chosen below, and goes out on a second click.
func (a *app) languagePill(s *roamStyle) {
	p := a.pal
	_, language := a.roamChoice()
	on := language == s.label
	pill := ui.ButtonBase().Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Height(34), mygostyle.Padding(0, 14), mygostyle.Gap(7), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center)).FocusRing(false).Label(s.label)
	bg, edge, ink := p.hover, p.hairline, p.text
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		bg, edge, ink = p.accent.Alpha(0.16), p.accent, p.accent
	case pill.Hovered():
		bg = p.press
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	pill.Style(mygostyle.Background(pill.AnimateColor("bg", bg, motionHover)))
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	pill.Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(pill.AnimateColor("edge", edge, motionHover)))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if pill.Pressed() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		pill.AnimatePose(mygostyle.Transform{Scale: 0.96}, ui.Snappy)
	} else {
		pill.AnimatePose(mygostyle.Transform{}, ui.Snappy)
	}
	pill.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.icon != nil {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(s.icon).Style(mygostyle.Width(16), mygostyle.Height(16), mygostyle.TextColor(ink))
		} else {
			// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(s.glyph).Style(mygostyle.FontSize(15), mygostyle.FontWeight(800), mygostyle.TextColor(ink))
		}
		label := s.label
		if on && isRoam(a.radioStarting) {
			label = "正在调频…"
		}
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(mygostyle.FontSize(13.5), mygostyle.FontWeight(500), mygostyle.TextColor(p.text), mygostyle.SingleLine(true))
	})
	pill.OnClick(func() {
		a.playStyle(s.label)
	})
}

// shuffleTile roams a style picked at random, other than the one playing,
// keeping the language chosen.
func (a *app) shuffleTile() {
	p := a.pal
	tile := ui.ButtonBase().Style(mygostyle.Direction(mygostyle.Vertical), mygostyle.Height(72), mygostyle.Gap(6), mygostyle.Radius(14), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).FocusRing(false).Label("随机漫游")
	bg, edge := mygostyle.Transparent, p.faint
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })


	tile.Style(mygostyle.Hover(mygostyle.Background(p.hover), mygostyle.BorderColor(p.muted)))
	tile.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	tile.Style(mygostyle.Background(mygostyle.Transparent))
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	tile.Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(p.faint))
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if tile.Pressed() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		tile.AnimatePose(mygostyle.Transform{Scale: 0.97}, ui.Snappy)
	} else {
		tile.AnimatePose(mygostyle.Transform{}, ui.Snappy)
	}
	tile.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconShuffle).Style(mygostyle.Width(22), mygostyle.Height(22), mygostyle.TextColor(p.muted))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("随机漫游").Style(mygostyle.FontSize(13.5), mygostyle.FontWeight(500), mygostyle.TextColor(p.muted), mygostyle.SingleLine(true))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
	tile.OnClick(func() {
		style, _ := a.roamChoice()
		var pick []string
		for _, g := range roamGroups {
			if g.title == "语种" {
				continue
			}
			for _, s := range g.styles {
				if s.label != style {
					pick = append(pick, s.label)
				}
			}
		}
		if len(pick) > 0 {
			a.playStyle(pick[rand.IntN(len(pick))])
		}
	})
}

// styleTile is a style: lit while it plays, and framed in the accent under
// the pointer. The colors follow the cover playing when the settings say so,
// through the palette's accent.
func (a *app) styleTile(s *roamStyle) ui.Element {
	p := a.pal
	style, language := a.roamChoice()
	on := style == s.label || language == s.label
	starting := on && isRoam(a.radioStarting)
	tile := ui.ButtonBase().Style(mygostyle.Direction(mygostyle.Vertical), mygostyle.Height(72), mygostyle.Gap(6), mygostyle.Radius(14), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.BorderWidth(1.5), mygostyle.BorderColor(mygostyle.Transparent)).FocusRing(false).Label(s.label)

	bg, edge, ink := p.hover, mygostyle.Transparent, p.text
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		bg, edge, ink = p.accent.Alpha(0.16), p.accent, p.accent
	case tile.Hovered():
		bg = p.press
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	tile.Style(mygostyle.Background(mygostyle.Transparent))
	// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
	tile.BorderColor(tile.AnimateColor("edge", edge, motionHover))
	lift := mygostyle.Transform{}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if tile.Hovered() {
		lift.Y = -2
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if tile.Pressed() {
		lift = mygostyle.Transform{Scale: 0.97}
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	tile.AnimatePose(lift, ui.Snappy)
	tile.Children(func() {
		// Under the pointer the icon lights up: a blurred copy of it in the
		// accent shows through behind the sharp one. The copy is a normal
		// child and the sharp one absolute, as absolute children paint last.
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		glow := tile.Hovered()
		ui.Box().Style(mygostyle.Width(22), mygostyle.Height(22)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if glow {
				ui.Box().Style(mygostyle.Width(22), mygostyle.Height(22), mygostyle.Opacity(0.8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Blur(6).Children(func() {
					if s.icon != nil {
						// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(s.icon).Style(mygostyle.Width(22), mygostyle.Height(22), mygostyle.TextColor(p.accent))
					} else {
						// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(s.glyph).Style(mygostyle.FontSize(21), mygostyle.FontWeight(800), mygostyle.TextColor(p.accent), mygostyle.LineHeight(1.15))
					}
				})
			}
			ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Width(22), mygostyle.Height(22), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if s.icon != nil {
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(s.icon).Style(mygostyle.Width(22), mygostyle.Height(22), mygostyle.TextColor(ink))
				} else {
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(s.glyph).Style(mygostyle.FontSize(21), mygostyle.FontWeight(800), mygostyle.TextColor(ink), mygostyle.LineHeight(1.15))
				}
			})
		})
		label := s.label
		if starting {
			label = "正在调频…"
		}
		// The label stays in the text color: the icon alone takes the
		// accent, so a row of chosen tiles still reads as words.
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(mygostyle.FontSize(13.5), mygostyle.FontWeight(500), mygostyle.TextColor(p.text), mygostyle.SingleLine(true))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if on {
			// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconCheck).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(8), mygostyle.Right(9), mygostyle.Width(11), mygostyle.Height(11), mygostyle.TextColor(p.accent))
		}
	})
	tile.OnClick(func() {
		a.playStyle(s.label)
	})
	return tile
}
