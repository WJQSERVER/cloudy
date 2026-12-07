package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// 听歌周报: the listener's weeks, Monday to Sunday by NetEase's (Beijing's)
// clock, from the ledger Cloudy keeps (listen_log.go): this week, the weeks
// before it, and all of it with NetEase's own figures. The calendar has a
// page of the week, which opens it.

// weekState is what the page shows: which of its tabs, and in 往期 which
// week.
type weekState struct {
	tab  int
	pick int64 // the week 往期 shows, by its start; 0 for last week
}

const (
	weekTabNow = iota
	weekTabPast
	weekTabAll
)

// weekLength says seconds heard as "2 小时 47 分" or "35 分钟".
func weekLength(secs int) string {
	m := secs / 60
	switch {
	case m < 60:
		return fmt.Sprintf("%d 分钟", m)
	case m%60 == 0:
		return fmt.Sprintf("%d 小时", m/60)
	}
	return fmt.Sprintf("%d 小时 %d 分", m/60, m%60)
}

// weekRange names the week starting at start, as "11.23 – 11.29".
func weekRange(start time.Time) string {
	s := start.In(beijing)
	e := s.AddDate(0, 0, 6)
	return fmt.Sprintf("%d.%02d – %d.%02d", s.Month(), s.Day(), e.Month(), e.Day())
}

// weekNumber is the ISO week of the year start is in.
func weekNumber(start time.Time) int {
	_, n := start.In(beijing).ISOWeek()
	return n
}

var weekdays = [7]string{"一", "二", "三", "四", "五", "六", "日"}

// weekdayOf is t's day of the week, 0 for Monday, by Beijing's clock.
func weekdayOf(t time.Time) int {
	return (int(t.In(beijing).Weekday()) + 6) % 7
}

// topArtists names the singers of r, the most played first, n of them at
// most.
func topArtists(r *weekReport, n int) string {
	var names []string
	for i := range r.artists[:min(n, len(r.artists))] {
		names = append(names, r.artists[i].Name)
	}
	return strings.Join(names, "、")
}

// deckWeekReport is the week the calendar's page shows: this one, or last
// week while this one has nothing yet.
func (a *app) deckWeekReport(now time.Time) (*weekReport, bool) {
	start := weekStartOf(now)
	if r := a.report(start); len(r.songs) > 0 {
		return r, true
	}
	return a.report(start.AddDate(0, 0, -7)), false
}

// percentChange says how secs compares with before, as "+18%", or "" when
// there is nothing to compare with.
func percentChange(secs, before int) string {
	if before <= 0 {
		return ""
	}
	p := (secs - before) * 100 / before
	if p >= 0 {
		return fmt.Sprintf("+%d%%", p)
	}
	return fmt.Sprintf("%d%%", p)
}

// devicesLine says how a week's plays split between phones and computers.
func devicesLine(r *weekReport) string {
	n := r.phone + r.computer
	switch {
	case n == 0:
		return ""
	case r.phone == 0:
		return "全在电脑上听"
	case r.computer == 0:
		return "全在手机上听"
	}
	p := (r.phone*100 + n/2) / n
	return fmt.Sprintf("手机 %d%% · 电脑 %d%%", p, 100-p)
}

// The calendar's page.

// weekSheet is 听歌周报's page of the calendar: how long the listener
// listened this week, how many songs and whose most, how they split
// between phones and computers, a button that plays the week's songs; the
// first three, their covers numbered; and each day, as bars. It opens the
// 听歌周报 page.
func (a *app) weekSheet(back bool) {
	now := time.Now()
	r, current := a.deckWeekReport(now)
	if len(r.songs) == 0 {
		return
	}
	tracks := r.tracks()
	a.knownPrivileges(tracks)
	inner := a.deckInner()
	ours := a.queueIs(tracks)
	playing := a.pl.Playing()
	label := "听歌周报 · " + weekRange(r.start)
	if !current {
		label = "上周听歌 · " + weekRange(r.start)
	}
	a.deckSheet(deckWeek, back, r.songs[0].Track.Album.PicURL, func() {
		a.week = weekState{tab: weekTabNow}
		if !current {
			a.week = weekState{tab: weekTabPast, pick: r.start.Unix()}
		}
		a.open(route{page: pageWeek})
	}, func() {
		deckLabel(iconHistory, label)
		deckTitle(weekLength(r.secs))
		line := fmt.Sprintf("听了 %d 首", len(r.songs))
		if who := topArtists(r, 2); who != "" {
			line += " · 最常听 " + who
		}
		ui.Text(line).Style(style.FontSize(13), style.TextColor(white.Alpha(0.8)), style.MaxLines(1))
		ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Margin(12, 0, 0, 0)).Children(func() {
			// TODO(mygo 1.0): dailyPlayButton no longer takes a context: give the key to the element it makes with .Key
			a.dailyPlayButton(tracks, ours, ours && playing)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if d := devicesLine(r); d != "" {
				ui.Row().Style(style.Gap(5), style.Align(style.Center), style.TextColor(white.Alpha(0.72))).Children(func() {
					ui.Icon(iconMiniWin).Style(style.Width(13), style.Height(13))
					ui.Text(d).Style(style.FontSize(12), style.FontWeight(600), style.FontFeatures("tnum"), style.SingleLine(true))
				})
			}
		})
	}, func(hovered bool) {
		if inner >= 860 {
			a.weekTop(r, tracks, ours)
		}
		switch {
		case inner >= 620:
			today := -1
			if current {
				today = weekdayOf(now)
			}
			weekBars(r.days, today)
		case inner >= deckSmallMin:
			a.weekMosaic(tracks, hovered, deckSmallCover)
		}
	})
}

// weekTop is the week's first three songs, their covers numbered, each
// playing the week's songs from it.
func (a *app) weekTop(r *weekReport, tracks []netease.Track, ours bool) {
	cur := a.pl.Current()
	playing := a.pl.Playing()
	ui.Row().Key("top").Style(style.Gap(14), style.NoShrink(true), style.Align(style.Start)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := range min(3, len(r.songs)) {
			s := &r.songs[i]
			current := ours && cur != nil && cur.ID == s.Track.ID
			label := "播放 " + s.Track.Name
			if current && playing {
				label = "暂停 " + s.Track.Name
			}
			b := ui.ButtonBase().Key(playKey(&s.Track)).Style(style.Direction(style.Vertical), style.Width(84), style.Gap(6)).FocusRing(false).Label(label)
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			up := ui.NewAnimated(b2f(b.Hovered()), ui.Snappy)
			b.Children(func() {
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				ui.Box().Style(style.Width(84), style.Height(84), style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 18, Spread: -6, Color: style.RGBA(0, 0, 0, 0.45)})).Style(style.Translate(0, -3*up)).Children(func() {
					a.coverFill(s.Track.Album.PicURL, 200, 14)
					ui.Box().Style(style.Position(style.Absolute), style.Top(6), style.Left(6), style.Width(22), style.Height(22), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGBA(0, 0, 0, 0.55))).Children(func() {
						ui.Text(fmt.Sprint(i+1)).Style(style.FontSize(11.5), style.FontWeight(800), style.TextColor(white))
					})
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					weekPlayMark(b.Hovered(), current, current && playing)
				})
				ui.Text(s.Track.Name).Style(style.FontSize(12), style.FontWeight(600), style.SingleLine(true))
				ui.Textf("%d 次", s.Plays).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.6)), style.SingleLine(true))
			})
			b.OnClick(func() {
				if current {
					a.pl.TogglePlay()
				} else {
					a.playPicked(tracks, i)
				}
			})
		}
	})
}

// weekBars is how long each day of the week was listened to, as bars, the
// day now is in (today, or -1) lit and the days after it flat.
func weekBars(days [7]int, today int) {
	most := 1
	for _, n := range days {
		most = max(most, n)
	}
	ui.Column().Key("bars").Style(style.Gap(6), style.NoShrink(true), style.Margin(0, 6, 0, 0)).Children(func() {
		ui.Text("每天听了多久").Style(style.FontSize(11), style.FontWeight(600), style.TextColor(white.Alpha(0.6)))
		ui.Row().Style(style.Height(96), style.Gap(8), style.Align(style.End)).Children(func() {
			for i, n := range days {
				share := float32(n) / float32(most)
				ui.Column().Style(style.Width(16), style.Height(96), style.Justify(style.End)).Tooltip("周" + weekdays[i] + " · " + weekLength(n)).Children(func() {
					if today >= 0 && i > today {
						ui.Box().Style(style.Height(3), style.Radius(4), style.Background(white.Alpha(0.2)))
						return
					}
					fill := white.Alpha(0.5)
					if i == today {
						fill = white.Alpha(0.95)
					}
					// TODO(mygo 1.0): .Height(max(3, 96*share)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Height(max(3, 96*share)), style.Radius(4), style.Background(fill))
				})
			}
		})
		ui.Row().Style(style.Gap(8)).Children(func() {
			for i := range 7 {
				ui.Text(weekdays[i]).Style(style.Width(16), style.FontSize(10.5), style.TextColor(white.Alpha(0.6)), style.TextAlign(style.Center))
			}
		})
	})
}

// weekMosaic is the week's first four covers, two by two, where the page
// is narrow.
func (a *app) weekMosaic(tracks []netease.Track, hovered bool, size float32) {
	box := ui.Box().Key("mosaic").Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(14), style.Overflow(style.ClipY), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: -6, Color: style.RGBA(0, 0, 0, 0.45)}), style.Margin(0, 12, 0, 0))
	pose := style.Transform{}
	if hovered {
		pose = style.Transform{Y: -3, Scale: 1.03}
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	box.AnimatePose(pose, ui.Snappy)
	box.Children(func() {
		for i := range min(4, len(tracks)) {
			// TODO(mygo 1.0): .Left(float32(i%2) * size / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(float32(i/2) * size / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Position(style.Absolute), style.Left(float32(i%2)*size/2), style.Top(float32(i/2)*size/2), style.Width(size/2), style.Height(size/2)).Children(func() {
				a.coverFill(tracks[i].Album.PicURL, 200, 0)
			})
		}
	})
}

// weekPlayMark is the small round button at the foot of one of the week's
// first covers, its tile's click being its own: play, under the pointer;
// on the song playing, pause, or play while it is paused.
func weekPlayMark(hovered, current, playing bool) {
	const size = 26
	shown := ui.Box().Key("mark").Style(style.Position(style.Absolute), style.Right(6), style.Bottom(6), style.Width(size), style.Height(size), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Background(white), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 10, Spread: -2, Color: style.RGBA(0, 0, 0, 0.35)})).PassThrough(true)

	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	on := ui.NewAnimated(b2f(hovered || current), ui.Snappy)
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	shown.Style(ui.LiveOpacity(on)).AnimatePose(style.Transform{Scale: 0.7 + 0.3*on}, ui.Snappy)
	icon := iconPlay
	if playing {
		icon = iconPause
	}
	// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
	shown.Style(style.TextColor(style.Hex("#1d1d1f"))).Children(func() {
		// A play icon sits a little right of its middle, as it looks.
		m := ui.Icon(icon).Style(style.Width(11), style.Height(11))
		if !playing {
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			m.Style(style.Margin(0, 0, 0, 1))
		}
	})
}

// The page.

// weekPage is 听歌周报: this week, the weeks before, or all of it, each
// over its songs.
func (a *app) weekPage() {
	if a.profile == nil {
		a.centered("登录后才能查看听歌报告", nil)
		return
	}
	now := time.Now()
	switch a.week.tab {
	case weekTabPast:
		a.pastWeekPage(now)
	case weekTabAll:
		a.allListenPage(now)
	default:
		a.thisWeekPage(now)
	}
}

// weekInner is how wide the page's content is.
func (a *app) weekInner() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, _ := sz.Width, sz.Height
	return w - a.sideWidth(w) - 2*pagePad
}

// weekHead is the page's title, the line over it, and the tabs at its
// right.
func (a *app) weekHead(title, sub string) {
	ui.Row().Key("head").Style(style.Gap(20), style.Align(style.End), style.Justify(style.SpaceBetween), style.Margin(0, 0, 18, 0)).Children(func() {
		ui.Column().Style(style.Gap(4), style.Shrink(1), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(a.pal.muted), style.LetterSpacing(0.4), style.MaxLines(1))
			ui.Text(title).Style(style.FontSize(30), style.FontWeight(700), style.LetterSpacing(-0.6), style.MaxLines(1))
		})
		tab := a.week.tab
		// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
		if a.segmented(&tab, "本周", "往期", "全部") && tab != a.week.tab {
			a.week.tab = tab
			if tab == weekTabAll {
				a.loadAllListening()
			}
		}
	})
}

// weekCard is a panel of the page.
func (a *app) weekCard() ui.Element {
	bg := style.RGBA(255, 255, 255, 0.55)
	if a.pal.dark {
		bg = style.RGBA(255, 255, 255, 0.05)
	}
	// TODO(mygo 1.0): .Border(a.pal.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
	return ui.Column().Style(style.Padding(18, 20), style.Radius(20), style.Background(bg), style.BorderWidth(1), style.BorderColor(a.pal.hairline), style.Gap(12), style.MinWidth(0))
}

// weekCardTitle is a panel's title, with words at its right if any.
func (a *app) weekCardTitle(title, aside string) {
	ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
		ui.Text(title).Style(style.FontSize(16), style.FontWeight(700), style.MaxLines(1))
		if aside != "" {
			// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(aside).Style(style.FontSize(12), style.TextColor(a.pal.muted), style.MaxLines(1))
		}
	})
}

// weekTile is a figure of the page: what it is, the figure, and a line
// under it, with more under that if any.
func (a *app) weekTile(key, label, value, note string, more func()) {
	// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
	a.weekCard().Style(style.Gap(6)).Children(func() {
		// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(a.pal.muted), style.MaxLines(1))
		ui.Text(value).Style(style.FontSize(26), style.FontWeight(700), style.LetterSpacing(-0.5), style.FontFeatures("tnum"), style.MaxLines(1))
		if more != nil {
			more()
		}
		if note != "" {
			// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(style.FontSize(12.5), style.TextColor(a.pal.muted), style.MaxLines(2))
		}
	})
}

// weekGrid lays out cells in as many columns as fit cells minW wide, most
// at most.
func (a *app) weekGrid(key string, minW float32, most int, cells func()) {
	n := max(1, min(most, int((a.weekInner()+14)/(minW+14))))
	// TODO(mygo 1.0): .Columns(n) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key(key).Style(style.Columns(style.Repeat(n, style.Fr(1))), style.GapX(14), style.GapY(14), style.Margin(0, 0, 14, 0)).Children(cells)
}

// weekSection is a title over part of the page.
func (a *app) weekSection(title, aside string) {
	ui.Row().Style(style.Gap(10), style.Align(style.End), style.Justify(style.SpaceBetween), style.Margin(16, 0, 12, 0)).Children(func() {
		ui.Text(title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3))
		if aside != "" {
			// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(aside).Style(style.FontSize(12), style.TextColor(a.pal.muted))
		}
	})
}

// weekNote is a line saying where the page's figures come from.
func (a *app) weekNote(text string) {
	// TODO(mygo 1.0): .Background(a.pal.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("note").Style(style.Gap(8), style.Align(style.Start), style.Padding(12, 16), style.Radius(14), style.Background(a.pal.hover), style.Margin(4, 0, 22, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconInfo).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.TextColor(a.pal.muted), style.Margin(2, 0, 0, 0))
		// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(12.5), style.LineHeight(1.5), style.TextColor(a.pal.muted), style.Grow(1), style.Shrink(1), style.MinWidth(0))
	})
}

// weekPlayButtons are the buttons that play the week's songs, in order or
// shuffled.
func (a *app) weekPlayButtons(tracks []netease.Track) {
	p := a.pal
	ui.Row().Key("buttons").Style(style.Gap(10), style.Wrap(true), style.Margin(0, 0, 18, 0)).Children(func() {
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
			a.playList(tracks, false)
		})
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
			a.playList(tracks, true)
		})
	})
}

// thisWeekPage is the week now is in.
func (a *app) thisWeekPage(now time.Time) {
	start := weekStartOf(now)
	r := a.report(start)
	tracks := r.tracks()
	a.knownPrivileges(tracks)
	today := weekdayOf(now)
	header := func() {
		sub := fmt.Sprintf("%s · 第 %d 周", weekRange(start), weekNumber(start))
		if left := 6 - today; left > 0 {
			sub += fmt.Sprintf(" · 还剩 %d 天", left)
		} else {
			sub += " · 今天是最后一天"
		}
		a.weekHead("本周听歌", sub)
		if len(r.songs) == 0 {
			a.empty("这周还没有听歌记录")
			return
		}
		a.weekPlayButtons(tracks)
		last := a.report(start.AddDate(0, 0, -7))
		a.weekFigures(r, last.secsUntil(now.AddDate(0, 0, -7)), "比上周同期")
		a.weekTime(r, &last.days, today)
		a.weekRanks(r, tracks)
		a.weekFacts(r, now)
		a.weekNote("按北京时间算一周（周一到周日），和网易云的日子一致。在 Cloudy 里听的逐次记录，时长按实际听的秒数；手机等其他设备从网易云「最近播放」补记，同一首歌在两次补记之间重复听只算一次。")
		a.weekSection("这周听过的歌", fmt.Sprintf("共 %d 首 · 按播放次数", len(r.songs)))
	}
	a.toolRows(tracks, true, header)
}

// pastWeekPage is one of the weeks before this one, chosen from a strip of
// them.
func (a *app) pastWeekPage(now time.Time) {
	l := a.ledger()
	weeks := listenWeeks(l.plays, now)
	weeks = weeks[:len(weeks)-1] // not this one
	header := func() {
		sub := "还没有往期记录"
		if len(weeks) > 0 {
			sub = fmt.Sprintf("记录了 %d 周 · 从 %s 开始", len(weeks), weeks[0].Format("2006.01.02"))
		}
		a.weekHead("往期", sub)
	}
	if len(weeks) == 0 {
		a.toolRows(nil, true, func() {
			header()
			a.empty("上周及以前还没有听歌记录，过完这周就有了")
		})
		return
	}
	pick := weeks[len(weeks)-1]
	for _, w := range weeks {
		if w.Unix() == a.week.pick {
			pick = w
		}
	}
	r := a.report(pick)
	tracks := r.tracks()
	a.knownPrivileges(tracks)
	before := a.report(pick.AddDate(0, 0, -7))
	a.toolRows(tracks, true, func() {
		header()
		a.weekStrip(weeks, pick)
		a.weekPicker(weeks, pick, r, tracks)
		if len(r.songs) == 0 {
			a.empty("这一周没有听歌记录")
			return
		}
		a.weekFigures(r, before.secs, "比前一周")
		a.weekTime(r, &before.days, -1)
		a.weekRanks(r, tracks)
		a.weekFacts(r, now)
		a.weekSection("这周听过的歌", fmt.Sprintf("共 %d 首 · 按播放次数", len(r.songs)))
	})
}

// weekStrip is the last weeks, each a bar as long as it was listened to:
// one clicked shows it.
func (a *app) weekStrip(weeks []time.Time, pick time.Time) {
	shown := weeks[max(0, len(weeks)-12):]
	most := 1
	for _, w := range shown {
		most = max(most, a.report(w).secs)
	}
	p := a.pal
	// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
	a.weekCard().Style(style.Margin(0, 0, 16, 0)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.End), style.Height(118)).Children(func() {
			for _, w := range shown {
				r := a.report(w)
				on := w.Equal(pick)
				b := ui.ButtonBase().Key(w.Unix()).Style(style.Direction(style.Vertical), style.Grow(1), style.Basis(0), style.MinWidth(0), style.MaxWidth(64), style.Height(118), style.Justify(style.End), style.Align(style.Stretch), style.Gap(5)).
					Label(weekRange(w) + " · " + weekLength(r.secs))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				hovered := b.Hovered()
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%.1f", float32(r.secs)/3600).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.muted), style.TextAlign(style.Center), style.SingleLine(true))
					fill := p.accent.Alpha(0.45)
					if on {
						fill = p.accent
					} else if hovered {
						fill = p.accent.Alpha(0.65)
					}
					// TODO(mygo 1.0): .Height(max(4, 80*float32(r.secs)/float32(most))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					bar := ui.Box().Style(style.Width(style.Fill), style.Height(max(4, 80*float32(r.secs)/float32(most))), style.Radius(8), style.Background(fill))
					if r.partial {
						// TODO(mygo 1.0): .BorderStyle is an attribute now: put s.BorderStyle(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						bar.Style(style.Background(fill.Alpha(0.25))).Style(style.BorderWidth(1), style.BorderColor(fill)).BorderStyle(style.Dashed)
					}
					label := ui.Textf("%d.%02d", w.Month(), w.Day()).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextAlign(style.Center), style.SingleLine(true))
					if on {
						// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
						label.Style(style.FontWeight(700))
					} else {
						// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
						label.Style(style.TextColor(p.muted))
					}
				})
				// TODO(mygo 1.0): this handler changes a.week.pick, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				b.OnClick(func() {
					a.week.pick = w.Unix()
				})
			}
		})
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("柱子显示每周的收听时长。虚线表示该周的播放记录可能不完整。").Style(style.FontSize(12), style.TextColor(p.muted))
	})
}

// weekPicker is the week shown, the buttons to the ones beside it, and
// what can be done with it.
func (a *app) weekPicker(weeks []time.Time, pick time.Time, r *weekReport, tracks []netease.Track) {
	at := 0
	for i, w := range weeks {
		if w.Equal(pick) {
			at = i
		}
	}
	p := a.pal
	ui.Row().Key("picker").Style(style.Gap(12), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Margin(0, 0, 16, 0)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			prev := iconButton(iconBack, 16, p.text, "上一周").Disabled(at == 0)
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			prev.OnClick(func() {
				if at > 0 {
					a.week.pick = weeks[at-1].Unix()
				}
			})
			ui.Column().Style(style.Gap(2)).Children(func() {
				ui.Text(weekRange(pick)).Style(style.FontSize(22), style.FontWeight(700), style.FontFeatures("tnum"))
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("第 %d 周", weekNumber(pick)).Style(style.FontSize(12), style.TextColor(p.muted))
			})
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			next := iconButton(iconForward, 16, p.text, "下一周").Disabled(at == len(weeks)-1)
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			next.OnClick(func() {
				if at < len(weeks)-1 {
					a.week.pick = weeks[at+1].Unix()
				}
			})
			chip := "已结束"
			if r.partial {
				chip = "记录可能不完整"
			}
			// TODO(mygo 1.0): .Background(p.accent.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(chip).Style(style.FontSize(12), style.FontWeight(600), style.Padding(5, 10), style.Radius(999), style.Background(p.accent.Alpha(0.14)))
		})
		if len(tracks) == 0 {
			return
		}
		ui.Row().Style(style.Gap(10)).Children(func() {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconPlay, "播放这一周", p.accent, p.onAccent).OnClick(func() {
				a.playList(tracks, false)
			})
			// TODO(mygo 1.0): this handler changes a.naming.name, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconListPlus, "存为歌单", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.newPlaylistOf(tracks)
				if a.naming.open {
					a.naming.name = "听歌周报 " + weekRange(pick)
				}
			})
		})
	})
}

// weekFigures is the week's four figures: how long, how many songs, how
// many new and where they were played. before is how long was listened to
// to compare with, said as compared.
func (a *app) weekFigures(r *weekReport, before int, compared string) {
	p := a.pal
	a.weekGrid("figures", 200, 4, func() {
		note := "按实际听的秒数"
		if d := percentChange(r.secs, before); d != "" {
			note += " · " + compared + " " + d
		}
		a.weekTile("time", "听歌时长", weekLength(r.secs), note, nil)
		a.weekTile("songs", "听过的歌", fmt.Sprintf("%d 首", len(r.songs)), fmt.Sprintf("%d 位歌手 · 共播放 %d 次", len(r.artists), r.count), nil)
		if r.freshKnown {
			a.weekTile("fresh", "新发现", fmt.Sprintf("%d 首", r.fresh), "这周第一次听到的歌", nil)
		} else {
			liked := 0
			for i := range r.songs {
				if a.liked[r.songs[i].Track.ID] {
					liked++
				}
			}
			a.weekTile("liked", "红心的歌", fmt.Sprintf("%d 首", liked), fmt.Sprintf("占这周听过的 %d%%", liked*100/max(1, len(r.songs))), nil)
		}
		n := r.phone + r.computer
		value, note := "—", ""
		if n > 0 {
			pc := (r.computer*100 + n/2) / n
			value, note = fmt.Sprintf("电脑 %d%%", pc), fmt.Sprintf("手机 %d%%", 100-pc)
		}
		a.weekTile("devices", "在哪听", value, note, func() {
			if n == 0 {
				return
			}
			// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Height(8), style.Radius(999), style.Overflow(style.ClipY), style.Background(p.hover)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if r.computer > 0 {
					// TODO(mygo 1.0): .Grow(float32(r.computer)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Grow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Grow(float32(r.computer)), style.Basis(0), style.Height(8), style.Background(p.accent))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if r.phone > 0 {
					// TODO(mygo 1.0): .Grow(float32(r.phone)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Grow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.accent.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Grow(float32(r.phone)), style.Basis(0), style.Height(8), style.Background(p.accent.Alpha(0.35)))
				}
			})
		})
	})
}

// weekTime is how long each day was listened to, beside the week before's
// and, today being in the week (not -1), with the days to come flat; and
// the hours of the day the plays started at.
func (a *app) weekTime(r *weekReport, last *[7]int, today int) {
	p := a.pal
	a.weekGrid("when", 380, 2, func() {
		// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
		a.weekCard().Children(func() {
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Text("每天听了多久").Style(style.FontSize(16), style.FontWeight(700))
				ui.Row().Style(style.Gap(12)).Children(func() {
					weekLegend(p.accent, "这周", p.muted)
					weekLegend(p.text.Alpha(0.14), "前一周", p.muted)
				})
			})
			most := 1
			for i := range 7 {
				most = max(most, r.days[i], last[i])
			}
			const tall = 120
			ui.Row().Style(style.Height(tall+18), style.Gap(6), style.Align(style.End)).Children(func() {
				for i := range 7 {
					ui.Column().Key(i).Style(style.Grow(1), style.Basis(0), style.Height(tall+18), style.Justify(style.End), style.Align(style.Center), style.Gap(4)).
						Tooltip(fmt.Sprintf("周%s · %s", weekdays[i], weekLength(r.days[i]))).Children(func() {
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if r.days[i] > 0 {
							// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(fmt.Sprint(r.days[i]/60)).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.muted))
						}
						ui.Row().Style(style.Gap(3), style.Align(style.End), style.Height(tall)).Children(func() {
							// TODO(mygo 1.0): .Height(max(2, tall*float32(last[i])/float32(most))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(p.text.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(8), style.Height(max(2, tall*float32(last[i])/float32(most))), style.Radius(3), style.Background(p.text.Alpha(0.14)))
							if today >= 0 && i > today {
								// TODO(mygo 1.0): .Border(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(14), style.Height(8), style.Radius(4), style.BorderWidth(1), style.BorderColor(p.faint), style.BorderStyle(style.Dashed))
								return
							}
							fill := p.accent.Alpha(0.6)
							if i == today {
								fill = p.accent
							}
							// TODO(mygo 1.0): .Height(max(2, tall*float32(r.days[i])/float32(most))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(14), style.Height(max(2, tall*float32(r.days[i])/float32(most))), style.Radius(4), style.Background(fill))
						})
					})
				}
			})
			ui.Row().Style(style.Gap(6)).Children(func() {
				for i := range 7 {
					t := ui.Text(weekdays[i]).Style(style.Grow(1), style.Basis(0), style.FontSize(12), style.TextAlign(style.Center))
					if i == today {
						// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
						t.Style(style.FontWeight(700))
					} else {
						// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
						t.Style(style.TextColor(p.muted))
					}
				}
			})
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("柱子上的数字是分钟").Style(style.FontSize(11.5), style.TextColor(p.muted))
		})
		// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
		a.weekCard().Children(func() {
			ui.Text("一天里什么时候听").Style(style.FontSize(16), style.FontWeight(700))
			most := 1
			for _, n := range r.hours {
				most = max(most, n)
			}
			ui.Row().Style(style.Height(64), style.Gap(3)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for h, n := range r.hours {
					fill := p.hover
					if n > 0 {
						fill = p.accent.Alpha(0.15 + 0.85*float32(n)/float32(most))
					}
					// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key(h).Style(style.Grow(1), style.Basis(0), style.Height(64), style.Radius(4), style.Background(fill)).Tooltip(fmt.Sprintf("%d 点 · %d 首", h, n))
				}
			})
			ui.Row().Style(style.Justify(style.SpaceBetween)).Children(func() {
				for _, h := range []int{0, 6, 12, 18, 24} {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%d 点", h).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(p.muted))
				}
			})
			peak, night := 0, 0
			for h, n := range r.hours {
				if n > r.hours[peak] {
					peak = h
				}
				if h >= 22 || h < 5 {
					night += n
				}
			}
			ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
				weekChip(p, fmt.Sprintf("最常在 %d 点前后听", peak))
				if r.count > 0 {
					weekChip(p, fmt.Sprintf("夜里（22 点到 5 点）听的占 %d%%", night*100/r.count))
				}
			})
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("按这台电脑的时间").Style(style.FontSize(11.5), style.TextColor(p.muted))
		})
	})
}

func weekLegend(fill style.Color, label string, color style.Color) {
	ui.Row().Style(style.Gap(5), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(10), style.Height(10), style.Radius(3), style.Background(fill))
		ui.Text(label).Style(style.FontSize(12), style.TextColor(color))
	})
}

func weekChip(p palette, text string) {
	// TODO(mygo 1.0): .Background(p.accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(style.FontSize(12.5), style.Padding(5, 11), style.Radius(999), style.Background(p.accent.Alpha(0.12)))
}

// weekRanks is the week's first ten songs as bars as long as they were
// played, each playing the week from it; its singers and its albums.
func (a *app) weekRanks(r *weekReport, tracks []netease.Track) {
	p := a.pal
	a.weekSection("最常听的歌", "次数 · 听了多久")
	top := max(1, r.songs[0].Plays)
	cols := 1
	if a.weekInner() >= 760 {
		cols = 2
	}
	ui.Box().Key("top-ten").Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(32), style.GapY(6), style.Margin(0, 0, 18, 0)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := range min(10, len(r.songs)) {
			s := &r.songs[i]
			b := ui.ButtonBase().Key(playKey(&s.Track)).Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Center), style.Padding(4), style.Radius(8), style.MinWidth(0)).Label("播放 " + s.Track.Name)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Style(style.Background(p.hover))
			}
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(fmt.Sprint(i+1)).Style(style.Width(20), style.FontSize(13), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(p.muted))
				ui.Box().Style(style.Width(40), style.Height(40), style.Radius(8), style.NoShrink(true), style.Overflow(style.ClipY)).Children(func() {
					a.coverFill(s.Track.Album.PicURL, 100, 8)
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
					ui.Row().Style(style.Gap(8), style.Justify(style.SpaceBetween)).Children(func() {
						ui.Text(s.Track.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d 次 · %s", s.Plays, weekLength(s.Secs)).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(p.muted), style.SingleLine(true), style.NoShrink(true))
					})
					// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Height(4), style.Radius(999), style.Background(p.hover)).Children(func() {
						// TODO(mygo 1.0): .WidthPercent(100 * float32(s.Plays) / float32(top)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.WidthPercent(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Bottom(0), style.Width(style.Percent(100*float32(style.Plays)/float32(top))), style.Radius(999), style.Background(p.accent))
					})
				})
			})
			b.OnClick(func() {
				a.playPicked(tracks, i)
			})
		}
	})
	a.weekGrid("people", 380, 2, func() {
		// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
		a.weekCard().Children(func() {
			a.weekCardTitle("最常听的歌手", "")
			for i := range min(5, len(r.artists)) {
				ar := r.artists[i]
				a.weekNameRow(&ar, func() {
					if ar.ID > 0 {
						a.open(route{page: pageArtist, id: ar.ID})
					}
				})
			}
		})
		// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
		a.weekCard().Children(func() {
			a.weekCardTitle("最常听的专辑", "")
			ui.Box().Style(style.Columns(style.Repeat(4, style.Fr(1))), style.GapX(12), style.GapY(12)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i := range min(4, len(r.albums)) {
					al := r.albums[i]
					b := ui.ButtonBase().Key(i).Style(style.Direction(style.Vertical), style.Gap(6), style.MinWidth(0)).Label(al.Name)
					// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					up := ui.NewAnimated(b2f(b.Hovered()), ui.Snappy)
					b.Children(func() {
						// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
						ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1), style.Radius(14), style.Overflow(style.ClipY), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 14, Spread: -6, Color: p.cardShade})).Style(style.Translate(0, -2*up)).Children(func() {
							a.coverFill(al.Cover, 200, 12)
						})
						ui.Text(al.Name).Style(style.FontSize(12.5), style.FontWeight(600), style.SingleLine(true))
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d 次 · %d 首", al.Plays, al.Songs).Style(style.FontSize(11.5), style.TextColor(p.muted), style.SingleLine(true))
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					b.OnClick(func() {
						if al.ID > 0 {
							a.open(route{page: pageAlbum, id: al.ID})
						}
					})
				}
			})
		})
	})
}

// nameStatKey keys a row of nameStat.
type nameStatKey struct {
	id   int64
	name string
}

// weekNameRow is a singer: a cover of theirs, round, their name, their
// songs, and their plays; clicked, open.
func (a *app) weekNameRow(n *nameStat, open func()) {
	p := a.pal
	// By ID and name: two singers may share a name, or have no ID.
	b := ui.ButtonBase().Key(nameStatKey{n.ID, n.Name}).Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Center), style.Padding(3), style.Radius(8)).Label(n.Name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(p.hover))
	}
	b.Children(func() {
		ui.Box().Style(style.Width(36), style.Height(36), style.Radius(999), style.NoShrink(true), style.Overflow(style.ClipY)).Children(func() {
			a.coverFill(n.Cover, 100, 18)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(n.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d 首", n.Songs).Style(style.FontSize(12), style.TextColor(p.muted))
		})
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%d 次", n.Plays).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(p.muted))
	})
	b.OnClick(func() {
		open()
	})
}

// weekFacts are the small things of the week: the latest play at night,
// the song played most in one day, where Cloudy's plays came from, and the
// days in a row.
func (a *app) weekFacts(r *weekReport, now time.Time) {
	p := a.pal
	days := listenDays(a.ledger().plays)
	streak, from := streakTo(days, now)
	if r.late == nil && r.loop.Plays < 2 && len(r.sources) == 0 && streak < 2 {
		return
	}
	a.weekSection("这周的小事", "")
	a.weekGrid("facts", 220, 4, func() {
		if r.late != nil {
			t := r.late.at().In(time.Local)
			a.weekFact("late", iconMoonStar, "最晚的一次", fmt.Sprintf("周%s %02d:%02d", weekdays[(int(t.Weekday())+6)%7], t.Hour(), t.Minute()), "还在听《"+r.late.Track.Name+"》")
		}
		if r.loop.Plays >= 2 {
			a.weekFact("loop", iconRepeat, "一天里循环最多", r.loop.Track.Name, fmt.Sprintf("周%s听了 %d 次", weekdays[weekdayOf(r.loopDay)], r.loop.Plays))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(r.sources) > 0 {
			// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
			a.weekCard().Style(style.Gap(10)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("从哪儿点开的").Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.muted))
				total := 0
				for _, s := range r.sources {
					total += s.Plays
				}
				shown := r.sources[:min(4, len(r.sources))]
				rest := total
				for _, s := range shown {
					rest -= s.Plays
				}
				alphas := []float32{1, 0.66, 0.4, 0.22}
				ui.Row().Style(style.Height(10), style.Radius(999), style.Overflow(style.ClipY), style.Gap(2)).Children(func() {
					for i, s := range shown {
						// TODO(mygo 1.0): .Grow(float32(s.Plays)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Grow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(p.accent.Alpha(alphas[i])) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Grow(float32(style.Plays)), style.Basis(0), style.Height(10), style.Background(p.accent.Alpha(alphas[i])))
					}
					if rest > 0 {
						// TODO(mygo 1.0): .Background(p.text.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Grow(float32(rest)), style.Basis(0), style.Height(10), style.Background(p.text.Alpha(0.12)))
					}
				})
				ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(10), style.GapY(6)).Children(func() {
					for i, s := range shown {
						weekLegend(p.accent.Alpha(alphas[i]), fmt.Sprintf("%s %d%%", s.Name, s.Plays*100/total), p.text)
					}
					if rest > 0 {
						weekLegend(p.text.Alpha(0.12), fmt.Sprintf("其他 %d%%", rest*100/total), p.text)
					}
				})
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("只算在 Cloudy 里听的").Style(style.FontSize(11.5), style.TextColor(p.muted))
			})
		}
		if streak >= 2 {
			a.weekFact("streak", iconFlame, "连续听歌", fmt.Sprintf("%d 天", streak), fmt.Sprintf("从 %d.%02d 起每天都听", from.Month(), from.Day()))
		}
	})
}

// weekFact is one of the week's small things.
func (a *app) weekFact(key string, icon *ui.SVG, label, value, note string) {
	p := a.pal
	// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
	a.weekCard().Style(style.Gap(6)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon).Style(style.Width(18), style.Height(18), style.TextColor(p.accent))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.muted))
		ui.Text(value).Style(style.FontSize(20), style.FontWeight(700), style.MaxLines(1))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(note).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2))
	})
}

// allListenPage is all of the listener's listening: NetEase's total and
// all-time ranking, and what Cloudy kept.
func (a *app) allListenPage(now time.Time) {
	l := a.ledger()
	a.loadAllListening()
	tracks := make([]netease.Track, len(l.all))
	for i := range l.all {
		tracks[i] = l.all[i].Track
	}
	a.knownPrivileges(tracks)
	days := listenDays(l.plays)
	a.toolRows(tracks, true, func() {
		a.weekHead("全部听歌记录", "网易云账号的数据 + Cloudy 自己记下的")
		a.allFigures(l, days, now)
		a.allCalendar(days, l.since, now)
		a.allRanks(l, tracks)
		a.weekNote("「累计听过」和「历史最常听」来自网易云账号，含手机上听的；网易云会在第二天剔除 Cloudy 上报的播放，所以这两项基本不含在 Cloudy 里听的。时长、天数和日历是 Cloudy 自己记下的。")
		if len(tracks) > 0 {
			a.weekSection("历史最常听的歌", fmt.Sprintf("网易云「所有时间」排行 · %d 首", len(tracks)))
		}
	})
}

// allFigures is NetEase's total, with the next round number, and the
// ledger's figures.
func (a *app) allFigures(l *listenState, days map[int64]int, now time.Time) {
	p := a.pal
	secs, songs := 0, map[string]bool{}
	for i := range l.plays {
		secs += l.plays[i].Secs
		songs[playKey(&l.plays[i].Track)] = true
	}
	var best time.Time
	bestSecs := 0
	for _, w := range listenWeeks(l.plays, now) {
		if s := a.report(w).secs; s > bestSecs {
			best, bestSecs = w, s
		}
	}
	first := now
	if len(l.plays) > 0 {
		first = l.plays[0].at()
	}
	span := int(dayStartOf(now).Sub(dayStartOf(first))/(24*time.Hour)) + 1
	a.weekGrid("all", 300, 2, func() {
		// TODO(mygo 1.0): .Background(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.onAccent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("hero").Style(style.Padding(22, 24), style.Radius(20), style.Gap(10), style.Background(p.accent), style.TextColor(p.onAccent), style.Justify(style.Center)).Children(func() {
			ui.Text("这个账号在网易云累计听过").Style(style.FontSize(13), style.Opacity(0.85))
			total := l.total.Songs
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if total == 0 {
				ui.Text("正在读取…").Style(style.FontSize(28), style.FontWeight(700))
				return
			}
			ui.Row().Style(style.Gap(6), style.Align(style.End)).Children(func() {
				ui.Text(groupDigits(total)).Style(style.FontSize(48), style.FontWeight(800), style.LetterSpacing(-1), style.FontFeatures("tnum"))
				ui.Text("首").Style(style.FontSize(18), style.Margin(0, 0, 8, 0))
			})
			next := (total/1000 + 1) * 1000
			// TODO(mygo 1.0): .Background(p.onAccent.Alpha(0.22)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Height(8), style.Radius(999), style.Background(p.onAccent.Alpha(0.22))).Children(func() {
				// TODO(mygo 1.0): .WidthPercent(float32(total%1000) / 10) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.WidthPercent(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.onAccent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Bottom(0), style.Width(style.Percent(float32(total%1000)/10)), style.Radius(999), style.Background(p.onAccent))
			})
			line := fmt.Sprintf("再听 %d 首就到 %s 首", next-total, groupDigits(next))
			if l.total.Days > 0 {
				line += fmt.Sprintf(" · 注册第 %s 天", groupDigits(l.total.Days))
			}
			ui.Text(line).Style(style.FontSize(13), style.Opacity(0.9))
		})
		ui.Box().Key("mine").Style(style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(14), style.GapY(14)).Children(func() {
			since := time.UnixMilli(l.since).In(beijing)
			a.weekTile("secs", "Cloudy 记下的时长", weekLength(secs), fmt.Sprintf("逐次记录起算日 %d.%02d.%02d", since.Year(), since.Month(), since.Day()), nil)
			a.weekTile("count", "播放次数", groupDigits(len(l.plays))+" 次", groupDigits(len(songs))+" 首不同的歌", nil)
			a.weekTile("days", "听歌的天数", fmt.Sprintf("%d / %d 天", len(days), span), fmt.Sprintf("最长连续 %d 天", longestStreak(days)), nil)
			if bestSecs > 0 {
				a.weekTile("best", "听得最多的一周", fmt.Sprintf("%d.%02d 那周", best.Month(), best.Day()), weekLength(bestSecs), nil)
			} else {
				a.weekTile("best", "听得最多的一周", "—", "", nil)
			}
		})
	})
}

// groupDigits writes n with commas, as 10,016.
func groupDigits(n int) string {
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// allCalendar is the last 26 weeks, a column each, a square a day as dark
// as it was listened to; the days before the ledger began are outlined.
func (a *app) allCalendar(days map[int64]int, since int64, now time.Time) {
	p := a.pal
	const weeks = 26
	first := weekStartOf(now).AddDate(0, 0, -7*(weeks-1))
	today := dayStartOf(now)
	sinceDay := dayStartOf(time.UnixMilli(since))
	most := 1
	for _, s := range days {
		most = max(most, s)
	}
	// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
	a.weekCard().Style(style.Margin(0, 0, 14, 0)).Children(func() {
		ui.Row().Style(style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
			ui.Text("每天听了多少").Style(style.FontSize(16), style.FontWeight(700))
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("少").Style(style.FontSize(11.5), style.TextColor(p.muted))
				for _, k := range []float32{0, 0.25, 0.5, 0.75, 1} {
					fill := p.hover
					if k > 0 {
						fill = p.accent.Alpha(0.15 + 0.85*k)
					}
					// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(11), style.Height(11), style.Radius(3), style.Background(fill))
				}
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("多").Style(style.FontSize(11.5), style.TextColor(p.muted))
			})
		})
		ui.Row().Style(style.Gap(4)).Children(func() {
			for w := range weeks {
				ui.Column().Key(w).Style(style.Grow(1), style.Basis(0), style.Gap(4), style.MaxWidth(20)).Children(func() {
					for d := range 7 {
						day := first.AddDate(0, 0, 7*w+d)
						cell := ui.Box().Key(d).Style(style.Width(style.Fill), style.AspectRatio(1), style.Radius(3))
						s := days[day.Unix()]
						tip := fmt.Sprintf("%d.%02d · %s", day.Month(), day.Day(), weekLength(s))
						switch {
						case day.After(today):
						case day.Before(sinceDay) && s == 0:
							// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
							cell.Style(style.BorderWidth(1), style.BorderColor(p.hairline))
							tip = fmt.Sprintf("%d.%02d · 还没开始记录", day.Month(), day.Day())
						case s == 0:
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							cell.Style(style.Background(p.hover))
						default:
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							cell.Style(style.Background(p.accent.Alpha(0.15 + 0.85*float32(s)/float32(most))))
						}
						cell.Tooltip(tip)
					}
				})
			}
		})
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("最近 26 周，一列一周，从上到下是周一到周日（北京时间）。").Style(style.FontSize(11.5), style.TextColor(p.muted))
	})
}

// allRanks is NetEase's all-time first eight as bars, and the singers its
// hundred add up to.
func (a *app) allRanks(l *listenState, tracks []netease.Track) {
	p := a.pal
	if len(l.all) == 0 {
		if l.allLoading {
			a.empty("正在读取网易云的历史排行…")
		}
		return
	}
	a.weekGrid("ranks", 380, 2, func() {
		// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
		a.weekCard().Children(func() {
			a.weekCardTitle("历史最常听", "网易云「所有时间」排行")
			top := max(1, l.all[0].Plays)
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := range min(8, len(l.all)) {
				s := &l.all[i]
				b := ui.ButtonBase().Key(s.Track.ID).Style(style.Direction(style.Horizontal), style.Gap(12), style.Align(style.Center), style.Padding(3), style.Radius(8)).Label("播放 " + s.Track.Name)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if b.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Style(style.Background(p.hover))
				}
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(fmt.Sprint(i+1)).Style(style.Width(18), style.FontSize(13), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(p.muted))
					ui.Box().Style(style.Width(36), style.Height(36), style.Radius(8), style.NoShrink(true), style.Overflow(style.ClipY)).Children(func() {
						a.coverFill(s.Track.Album.PicURL, 100, 8)
					})
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(5)).Children(func() {
						ui.Row().Style(style.Gap(8), style.Justify(style.SpaceBetween)).Children(func() {
							ui.Text(s.Track.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
							// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("%d 次", s.Plays).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(p.muted), style.NoShrink(true))
						})
						// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Height(4), style.Radius(999), style.Background(p.hover)).Children(func() {
							// TODO(mygo 1.0): .WidthPercent(100 * float32(s.Plays) / float32(top)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.WidthPercent(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Bottom(0), style.Width(style.Percent(100*float32(style.Plays)/float32(top))), style.Radius(999), style.Background(p.accent))
						})
					})
				})
				b.OnClick(func() {
					a.playPicked(tracks, i)
				})
			}
		})
		// TODO(mygo 1.0): weekCard no longer takes a context: give the key to the element it makes with .Key
		a.weekCard().Children(func() {
			a.weekCardTitle("一直在听的歌手", "按历史排行加起来")
			artists := rankedArtists(l.all)
			for i := range min(8, len(artists)) {
				ar := artists[i]
				a.weekNameRow(&ar, func() {
					if ar.ID > 0 {
						a.open(route{page: pageArtist, id: ar.ID})
					}
				})
			}
		})
	})
}

// weekdayShort names t's day of the week in one character, 一 to 日.
func weekdayShort(t time.Time) string {
	return [...]string{"日", "一", "二", "三", "四", "五", "六"}[t.Weekday()]
}
