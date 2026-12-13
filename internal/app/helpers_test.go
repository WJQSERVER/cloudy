package app

import (
	"os"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

func newTestApp() *app {
	a := &app{
		playlists: map[int64]*netease.Playlist{}, loadingPl: map[int64]bool{}, plErr: map[int64]string{},
		artists: map[int64]*artistData{}, albums: map[int64]*albumData{}, users: map[int64]*userData{},
		podcasts: map[int64]*podcastData{}, podcastTab: &podcastTab{}, searches: map[route]*searchData{},
		lyricAt: -1, queueAt: -1, splashed: true,
		// The scroll states Run makes: a zero one has no place to read.
		pageScroll: ui.NewScrollState(), listScroll: ui.NewScrollState(),
		navScroll: ui.NewScrollState(), lyricScroll: ui.NewScrollState(),
		accountOpen:     ui.NewSignal(false),
		dm:              privateMessagesState{open: ui.NewSignal(false), listScroll: ui.NewScrollState()},
		songRecognition: recognitionView{open: ui.NewSignal(false)},
		settingsView:    settingsView{open: ui.NewSignal(false), confirmGlass: ui.NewSignal(false)},
		radar:           radarState{open: ui.NewSignal(false)},
		plView:          newPlView(),
		route:           ui.NewSignal(route{}),
		toast:           ui.NewSignal(""),
		modeUI:          ui.NewSignal(player.ModeOrder),
		settingsRev:     ui.NewSignal(0),
		listRev:         ui.NewSignal(0),
		listMade:        ui.NewSignal(0),
		queueRev:        ui.NewSignal(0),
		queueAdding:     ui.NewSignal(false),
		trackRev:        ui.NewSignal(0),
		nowPlaying:      ui.NewSignal(false),
		artistTab:       ui.NewSignal(0),
		// The F11 bubble showed long ago, not to count in what tests see.
		fullHintAt: time.Unix(1, 0),
	}
	for i := range a.settingsView.scroll {
		a.settingsView.scroll[i] = ui.NewScrollState()
	}
	a.settingsView.searchScroll = ui.NewScrollState()
	// The package's signals are the app's too, and start clean.
	playlistFilterRevision.Set(0)
	menuOpen.Set(false)
	menuSub.Set(nil)
	menuQuery.Set("")
	playerTick.Set(0)
	rowsClock.Set(0)
	quietCm.Set(nil)
	settingsQuery.Set("")
	settingsTab.Set(settingsCategory(0))
	shortcutsGen.Set(0)
	a.initSignals()
	a.art = newArtCache(func(func()) {})
	albumCounts = func(int64) (netease.Counts, error) { return netease.Counts{}, os.ErrNotExist }
	// No chorus is asked of NetEase.
	songChoruses = func([]int64) (map[int64]netease.Chorus, error) { return nil, os.ErrNotExist }
	// loadHome (signedIn/loadHome in some tests) answers at once, so
	// no goroutine of a finished test is left to post into the next
	// one's Tester: the stack that cross-test panic came from.
	fetchHome = func(bool) homeReply { return homeReply{err: os.ErrNotExist} }
	dailyStyleSongs = func() (netease.StyleSongs, error) { return netease.StyleSongs{}, os.ErrNotExist }
	playlistSummary = func(int64) (*netease.Playlist, error) { return nil, os.ErrNotExist }
	a.pl = player.New(func(func()) {})
	a.pl.SetVolume(0.5)
	tagDownload = func(download.Item) bool { return true }
	a.dl.fixed = true
	// The songs played on this computer are none, not the developer's.
	a.recent.loaded = true
	a.recognized.loaded = true
	recognizedPath = func() (string, error) { return "", os.ErrNotExist }
	// The system is not asked, as no app runs: starting at login is off,
	// and the outputs are none.
	off := false
	a.loginKnown = &off
	a.outputList.at = time.Now().Add(24 * time.Hour)
	return a
}

// chooseItem clicks through the rows of the menu open, each after the last
// has shown what it opens.
// settle lets what is opening grow out of what opened it, as a menu, to
// where its rows take the pointer.
func settle(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
}

func chooseItem(tt *ui.Tester, path ...string) error {
	for _, label := range path {
		// What opened the menu grows before its rows take the pointer:
		// menus now rise from where they were asked, on a right click too.
		settle(tt)
		if err := tt.Click(label); err != nil {
			return err
		}
	}
	tt.Frame()
	return nil
}
