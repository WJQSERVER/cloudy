package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/recognition"
)

// The songs recognized (听歌识曲) are kept in recognized.json in the user
// data directory, the latest first, each once. What was heard is not.

// recognizedLimit is how many are kept.
const recognizedLimit = 50

// recognizedSongs is the songs recognized, and how the dialog shows them.
type recognizedSongs struct {
	loaded bool
	songs  []playedSong
	// openUI is whether the records show in the dialog, in place of
	// listening; open is kept in step for code reading it as a value.
	openUI *ui.Signal[bool]
	open   bool
	// sureUI is the 清空记录 button asked again, its next click clearing.
	sureUI *ui.Signal[bool]
	sure   bool
}

func (r *recognizedSongs) openSignal() *ui.Signal[bool] {
	if r.openUI == nil {
		r.openUI = ui.NewSignal(r.open)
	}
	return r.openUI
}

func (r *recognizedSongs) sureSignal() *ui.Signal[bool] {
	if r.sureUI == nil {
		r.sureUI = ui.NewSignal(r.sure)
	}
	return r.sureUI
}

// recognizedPath is where the songs recognized are kept; tests replace it.
var recognizedPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "recognized.json"), nil
}

// loadRecognized reads the songs recognized, once.
func (a *app) loadRecognized() {
	r := &a.recognized
	if r.loaded {
		return
	}
	r.loaded = true
	path, err := recognizedPath()
	if err != nil {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var songs []playedSong
	if json.Unmarshal(b, &songs) == nil {
		r.songs = songs
	}
}

// rememberRecognized adds a song recognized at at.
func (a *app) rememberRecognized(t netease.Track, at time.Time) {
	a.loadRecognized()
	songs := addPlayed(a.recognized.songs, t, at)
	a.recognized.songs = songs[:min(len(songs), recognizedLimit)]
	a.saveRecognized()
}

// clearRecognized forgets the songs recognized.
func (a *app) clearRecognized() {
	a.recognized.songs, a.recognized.loaded = nil, true
	a.saveRecognized()
}

// recognizedWrites keeps the file to the latest list written, as
// historyWrites does.
var (
	recognizedWrites struct {
		sync.Mutex
		last int64
	}
	recognizedGen atomic.Int64
)

// saveRecognized writes the songs recognized, off the main thread.
func (a *app) saveRecognized() {
	b, err := json.Marshal(a.recognized.songs)
	if err != nil {
		return
	}
	path, err := recognizedPath()
	if err != nil {
		return
	}
	gen := recognizedGen.Add(1)
	go func() {
		w := &recognizedWrites
		w.Lock()
		defer w.Unlock()
		if gen <= w.last {
			return
		}
		if writeFileAtomic(path, b, 0o600) == nil {
			w.last = gen
		}
	}()
}

// recognizedList is the songs recognized, in the dialog.
func (a *app) recognizedList(ink paneInk) {
	c := ui.Current()
	a.loadRecognized()
	songs := a.recognized.songs
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(songs) == 0 {
		ui.Column().Key("no-records").Style(s.Padding(4, 28, 4, 28), s.MinHeight(72), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("还没有识曲记录：认出来的歌会出现在这里").Style(s.FontSize(13), s.TextColor(ink.muted))
		})
		return
	}
	tracks := make([]netease.Track, len(songs))
	for i := range songs {
		tracks[i] = songs[i].Track
	}
	// What was kept may have become playable since, or not.
	a.knownPrivileges(tracks)
	// TODO(mygo 1.0): .MaxHeight(max(a.winHeight()-300, 150)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key("records").Style(s.MaxHeight(max(a.winHeight()-300, 150)), s.Padding(4, 28, 4, 28), s.Gap(8)).Children(func() {
		for i := range tracks {
			when := commentTime(time.UnixMilli(songs[i].At), c.Now())
			a.recognizedRow(i, recognition.Result{Track: tracks[i]}, when, ink)
		}
	})
}

// recognizedFooter is the foot of the dialog as it shows the songs recognized.
func (a *app) recognizedFooter(ink paneInk) {
	r := &a.recognized
	if len(r.songs) > 0 {
		// The 清空 button asks again once, its second click clearing:
		// a signal says which, and the button follows it.
		sure := r.sureSignal()
		ui.Effect(func() { r.sure = sure.Get() })
		ui.Dynamic(func() {
			label, color := "清空记录", ink.muted
			if sure.Get() {
				label, color = "再点一次清空", dangerColor
			}
			clear := a.footText(label, color, ink)
			clear.OnClick(func() {
				if sure.Get() {
					a.clearRecognized()
				}
				sure.Set(!sure.Get())
			})
			clear.OnHover(func(in bool) {
				if !in && sure.Get() {
					// Moved away from, it asks again from the start.
					sure.Set(false)
				}
			})
		})
	}
	ui.Spacer()
	// TODO(mygo 1.0): fillButton no longer takes a context: give the key to the element it makes with .Key
	fillButton("返回", nil, ink.hover, ink.text, !a.songRecognition.open.Get()).OnClick(func() {
		r.openSignal().Set(false)
		r.sureSignal().Set(false)
	})
}

// footText is a word in a dialog's foot that is pressed, with no capsule.
func (a *app) footText(label string, color s.Color, ink paneInk) ui.Element {
	b := ui.ButtonBase().Style(s.Height(32), s.Padding(0, 2, 0, 2), s.Align(s.Center), s.Justify(s.Center), s.TextColor(color),
		ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).FocusRing(false).Label(label)
	if color == ink.muted {
		b.Style(s.Hover(s.TextColor(ink.text)))
	}
	b.Children(func() { ui.Text(label).Style(s.FontSize(13), s.FontWeight(600)) })
	return b
}
