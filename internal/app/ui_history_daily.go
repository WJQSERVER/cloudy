package app

import (
	"fmt"
	"time"

	"netease-music-mygo/internal/netease"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The listener's past daily recommendations: the days NetEase still keeps,
// and the songs of the day picked among them.

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// historyDaily is what the page has of them: the days, the one picked, and
// the songs of the days fetched while the page was open.
type historyDaily struct {
	pageData       // the revision its page follows
	forUser  int64 // the account the days are of
	asked    bool  // the days were asked for

	days    []string // newest first, YYYY-MM-DD
	note    string   // NetEase's words: how many it keeps, or why there are none
	daysErr string

	date    string // the day picked
	songs   []netease.Track
	cache   map[string][]netease.Track // the days answered this time
	err     string
	loading bool
	gen     int // bumped as another day is picked, to drop that day's answer
	scroll  *ui.ScrollState
}

// The API, through variables so tests answer without the network.
var (
	historyDates = netease.HistoryRecommendDates
	historySongs = netease.HistoryRecommendSongs
)

// loadHistoryDays asks for the days NetEase keeps of the listener's daily
// recommendations, and then for the newest of them, once per account.
func (a *app) loadHistoryDays() {
	if a.profile == nil {
		a.hist = historyDaily{}
		return
	}
	if a.hist.asked && a.hist.forUser == a.profile.UserID {
		return
	}
	h := &a.hist
	// The revision signal is kept across the reset, as commentsFor
	// keeps it: the page subscribed to it, and a fresh state would
	// strand it (the retry after a failed load then did nothing).
	rev := h.rev
	*h = historyDaily{forUser: a.profile.UserID, asked: true}
	h.rev = rev
	gen := a.accountGen
	go func() {
		days, err := historyDates()
		a.post(func() {
			defer a.hist.moved()
			if gen != a.accountGen || h.forUser == 0 {
				return
			}
			if err != nil {
				h.daysErr = "历史日推加载失败"
				return
			}
			h.days = days.Dates
			h.note = days.Note
			if h.date == "" && len(h.days) > 0 {
				a.pickHistoryDay(h.days[0])
			}
		})
	}()
}

// pickHistoryDay shows the songs NetEase recommended on date, from the cache
// if the page has them, or asks for them. The songs of the day before stay
// until these come.
func (a *app) pickHistoryDay(date string) {
	h := &a.hist
	h.date, h.err = date, ""
	h.gen++
	defer h.moved()
	gen := h.gen
	if songs, ok := h.cache[date]; ok {
		h.songs, h.loading = songs, false
		return
	}
	h.loading = true
	accountGen := a.accountGen
	go func() {
		songs, err := historySongs(date)
		a.post(func() {
			defer a.hist.moved()
			if gen != h.gen || accountGen != a.accountGen {
				return
			}
			h.loading = false
			if err != nil {
				h.err = "历史日推加载失败"
				return
			}
			h.cacheOf(date, songs)
		})
	}()
}

// cacheOf shows the songs of day, keeping them for the page.
func (h *historyDaily) cacheOf(day string, songs []netease.Track) {
	if h.cache == nil {
		h.cache = make(map[string][]netease.Track, len(h.days))
	}
	h.cache[day] = songs
	h.songs, h.loading = songs, false
}

// playHistory plays the songs of the day that can play, saying how many it
// left out.
func (a *app) playHistory(songs []netease.Track, shuffled bool) {
	playable := make([]netease.Track, 0, len(songs))
	for _, t := range songs {
		if t.Playable() {
			playable = append(playable, t)
		}
	}
	if len(playable) == 0 {
		a.say("history", "这些歌暂时都不能播放")
		return
	}
	if left := len(songs) - len(playable); left > 0 {
		a.say("history", fmt.Sprintf("有 %d 首暂时不能播放，已跳过", left))
	}
	a.playList(playable, shuffled)
}

// historyPage shows the days NetEase keeps of the past daily
// recommendations, and the songs of the one picked.
func (a *app) historyPage() {
	// Made again as the day picked, what it brings, or the song
	// playing changes (which row is lit).
	ui.DynamicOn(func() i2key2 { return i2key2{a.hist.at().Get(), a.trackRev.Get()} }, func(i2key2) {
		a.historyPageNow()
	})
}

// historyPageNow shows the daily history, as it is now.
func (a *app) historyPageNow() {
	if a.profile == nil {
		a.centered("登录后才能查看历史日推", nil)
		return
	}
	h := &a.hist
	s := a.pageShimmer()
	if h.daysErr != "" && len(h.days) == 0 {
		a.centered(h.daysErr, func() {
			h.asked = false
			a.loadHistoryDays()
		})
		return
	}
	if len(h.days) == 0 {
		if !h.asked {
			a.centered("", nil)
			return
		}
		note := h.note
		if note == "" {
			note = "还没有可以回看的每日推荐"
		}
		a.centered(note, func() {
			h.asked = false
			a.loadHistoryDays()
		})
		return
	}
	header := func() {
		p := a.pal
		ui.Column().Style(style.Gap(10), style.Padding(0, 0, 24, 0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("每日推荐").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
			ui.Text("历史日推").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%s · %s · %d 首", a.hist.date, dayWord(a.hist.date), len(h.songs)).Style(style.FontSize(13), style.TextColor(p.muted))
			ui.Row().Style(style.Gap(10), style.Margin(8, 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
					a.playHistory(h.songs, false)
				})
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
					a.playHistory(h.songs, true)
				})
				a.batchEntry()
			})
			if h.scroll == nil {
				h.scroll = ui.NewScrollState()
			}
			ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Height(44), style.Gap(8)).Key("history-days").TrackScroll(h.scroll).Children(func() {
				for _, day := range h.days {
					bg, fg := p.hover.Over(p.bg), p.text
					if day == h.date {
						bg, fg = p.accent, p.onAccent
					}
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					pillButton(nil, dayWord(day), bg, fg).OnClick(func() {
						a.pickHistoryDay(day)
					})
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if h.note != "" {
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(h.note).Style(style.FontSize(12), style.TextColor(p.faint))
			}
		})
	}
	if h.loading && len(h.songs) == 0 {
		a.trackSkeleton(s, true, header)
		return
	}
	if h.err != "" && len(h.songs) == 0 {
		a.trackRows(nil, true, header, func() {
			a.historyNothing(h.err, func() { a.pickHistoryDay(h.date) })
		})
		return
	}
	if len(h.songs) == 0 {
		a.trackRows(nil, true, header, func() {
			a.historyNothing("这一天没有记录", func() { a.pickHistoryDay(h.date) })
		})
		return
	}
	a.trackRows(h.songs, true, header)
}

// historyNothing says why the day picked shows no songs, with a retry if it
// can be asked for again.
func (a *app) historyNothing(msg string, retry func()) {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, _ := sz.Width, sz.Height
	ui.Column().Style(style.Padding(0, 0, 40, 0), style.Gap(10)).Children(func() {
		// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(w - 2*pagePad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(msg).Style(style.FontSize(13), style.TextColor(a.pal.muted), style.TextAlign(style.Center), style.Width(w-2*pagePad))
		if retry != nil {
			ui.Button("重试").OnClick(retry)
		}
	})
}

// dayWord names a day as the page shows it: 11/18, and its weekday.
func dayWord(day string) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	return fmt.Sprintf("%d/%d %s", int(t.Month()), t.Day(), weekdayShort(t))
}
