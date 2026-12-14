package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// sidebarWidth is the sidebar's width until the listener drags its edge.
const sidebarWidth = 232

func (a *app) view() {
	// Kept of the window itself, not of a part made again: Now Playing's
	// opening goes on across the parts remade as it changes.
	if a.npAnim == nil {
		a.npAnim = ui.NewAnimated(0, npOpening)
	}
	if a.calmAnim == nil {
		a.calmAnim = ui.NewAnimated(0, ui.Animation{Duration: time.Second})
	}
	// Now Playing opening or closing, and the theme turning light or
	// dark, change the whole window: made again as they do (the palette
	// is read into a.pal as the window is made, so a theme that only
	// repainted bindings would leave it in the old theme's colors).
	// Kept for the key below: a key recomputes on the signal's own
	// flush, which may run with no window context current.
	a.mainC = ui.Current()
	type viewKey struct{ np, dark bool }
	ui.DynamicOn(func() viewKey {
		return viewKey{a.nowPlaying.Get(), a.mainC != nil && a.mainC.Theme().Dark}
	}, func(viewKey) { a.viewNow() })
}

// viewNow makes the window, as Now Playing is now.
func (a *app) viewNow() {
	c := ui.Current()
	a.mainC = c
	c.SetWheelMode(a.settings.wheelModeOf())
	a.mk.frame++
	a.mk.cards = 0
	// Poll quietly while the real window is open. Testers do not start
	// background account requests just by drawing a frame. One poller
	// only: viewNow runs again on every Now Playing open/close and
	// theme flip, and each run used to arm another permanent chain.
	if a.win != nil && a.profile != nil && !a.pollLive {
		a.pollLive = true
		var poll func()
		poll = func() {
			if !a.pollLive {
				return
			}
			a.pollPersonal(ui.Current().Now())
			a.redraw()
			c.After(30*time.Second, poll)
		}
		c.After(30*time.Second, poll)
	}
	// The desktop asking for opaque surfaces makes the app's own glass solid.
	a.settings.opaque = a.sysOpaque && !a.settings.IgnoreSystemTransparency
	t := *c.Theme()
	a.pal = paletteFor(&t)
	if accent := a.chosenAccent(); accent != "" {
		// The color the listener chose: the buttons take it, and the window
		// and the sidebar a breath of it.
		a.pal = themeAccent(a.pal, accent)
	}
	a.motion = a.motionLevel()
	a.followCover()
	if accent, ok := a.coverAccent(); ok && a.settings.AccentCover {
		a.pal.accent = accent
	}
	p := a.pal
	// The accent before any cover colour is taken into the theme:
	// later builds read the theme back, colours included.
	if !a.baseAccentSet {
		a.baseAccent, a.baseAccentSet = p.accent, true
	}
	t.Accent, t.AccentText = p.accent, p.onAccent
	if accent, ok := a.coverAccent(); ok && (a.settingsView.open.Get() || a.settingsView.drawn) {
		// The settings' switches take the color of what plays, a little
		// quieter, not to outshine the rest of the pane: as the pane goes
		// too, whose switches showed the listener's own color for its
		// exit (#97).
		t.Accent = accent.Mix(s.RGB(128, 128, 128), 0.22)
	}
	t.Selection = p.accent.Alpha(0.3)
	t.Font = a.fontFamily()
	c.SetTheme(&t)
	// The settings' switches take the cover's color while the pane
	// shows, exit included: the theme above is made at build, and
	// opening or closing the pane (or the cover changing) is not a
	// build, so the accent is reapplied as those change.
	ui.Effect(func() {
		open := a.settingsView.open.Get()
		_ = a.trackRev.Get()
		// Only the playing cover's arrival matters here (its tint
		// is the accent), not every picture anywhere.
		if tr := a.pl.Current(); tr != nil && tr.Album.PicURL != "" {
			_ = a.art.keyAt(netease.Sized(tr.Album.PicURL, 600)).Get()
		}
		// While the pane shows or is still going out, its switches
		// keep the cover's color (its growth is the showing).
		showing := open
		if sig := a.growKeep("settings").shownSig; sig != nil && sig.Get() {
			showing = true
		}
		accent, ok := a.coverAccent()
		t := ui.Untrack(func() ui.Theme { return *c.Theme() })
		switch {
		case ok && a.settings.AccentCover:
			t.Accent = accent
		case ok && showing:
			t.Accent = accent.Mix(s.RGB(128, 128, 128), 0.22)
		default:
			t.Accent = a.baseAccent
		}
		c.SetTheme(&t)
	})
	a.zoom()
	// The reveal is armed from its own revision: its start and end
	// land long after this build, on frames it does not rerun for.
	ui.Effect(func() {
		_ = a.revealRevSig().Get()
		// The reveal starts when the theme actually changes, which
		// lands in the post after this arming: follow the theme so
		// that change reruns this check.
		_ = ui.Current().Theme()
		a.revealFrame()
	})

	a.shortcuts()
	a.syncThumbs()
	// The bar says where its button is, if it shows it this frame.
	a.deskBtn = ui.Rect{}

	if c.Vibrancy().Peek() {
		c.Root().Style(s.Background(s.Transparent))
	}
	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
	npOpen, npSettled := a.npState()
	a.npK = a.npProgress(root, npOpen)
	if a.motion == motionOff || a.pl.Current() == nil {
		// Nothing moves: npProgress is at its end, and the layer's bindings,
		// which follow the animation itself, with it.
		a.npAnim.Jump(b2f(npOpen))
	}
	// As the opening or closing goes, not as it was made: the page fades
	// back as Now Playing folds away.
	at := func() float32 {
		if a.npAnim == nil {
			return a.npK
		}
		return a.npAnim.Get()
	}
	backgroundNow := func() float32 {
		if !a.settings.GlobalGlass {
			return 1
		}
		return npPageBackground(at())
	}
	foregroundNow := func() float32 {
		if !a.settings.GlobalGlass {
			return 1
		}
		// Give the two layers of text separate halves of the transition.
		return 1 - easeRange(at(), 0, npTextStart)
	}
	root.Children(func() {
		page := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Opacity(backgroundNow))
		page.Children(func() {
			if npOpen {
				// Covered by Now Playing: not built, which would cost each
				// of its frames as much again as the stage itself. Where
				// it is scrolled is the app's (pageScroll, navScroll,
				// trackList), so it shows again as it was.
				return
			}
			// The sidebar's width follows the window: narrowed in a narrow
			// one, to leave the page its room (sideWidth).
			side := ui.Column().Style(s.Width(func() float32 {
				// A width the listener dragged follows the setting
				// as it is saved, not only the next resize.
				a.settingsRevision().Get()
				return a.sideWidth(c.Size().Get().Width)
			}))
			// Keyed, so that a popover of the sidebar opening or closing
			// keeps what the page and its bars hold, their edges' fades.
			main := ui.Box().Key("main").Style(s.Grow(1))
			// The backdrop and the panes' backgrounds are the glass
			// settings': made again as the branch they take flips, not
			// at every change (the picture's fade lives in its branch).
			ui.DynamicOn(func() int {
				a.settingsRevision().Get()
				bits := 0
				if a.pageImageOn() {
					bits |= 1
				}
				if a.settings.sidebarGlass() {
					bits |= 2
				}
				if a.settings.mainGlass() {
					bits |= 4
				}
				if a.settings.PowerSaver {
					bits |= 8
				}
				if a.chosenAccent() != "" {
					bits |= 16
				}
				if !c.Vibrancy().Get() {
					bits |= 32
				}
				// The desktop asking for opaque surfaces (or the listener
				// ignoring it) turns the app's own glass solid: the
				// prefetcher reads it at build (changed), but a live
				// Windows transparency toggle arrives here only, so the
				// branch re-keys on it.
				if a.settings.opaque {
					bits |= 64
				}
				// The accent's value, not only whether there is one: the
				// sidebar takes a breath of it, and the glass backdrop
				// tints from it, so a change from one chosen color to
				// another (red to blue) took the same branch and kept
				// the old tint until the window was remade.
				bits |= hashAccent(a.chosenAccent()) << 7
				return bits
			}, func(int) {
				sideGlass, mainGlass := a.settings.sidebarGlass(), a.settings.mainGlass()
				sharedGlass := sideGlass && mainGlass
				// The listener's own picture takes the place of the cover's
				// colors behind both (#222).
				image := a.pageImageOn()
				switch {
				case image:
					a.imagePageBackdrop(page)
				case mainGlass || sideGlass:
					a.glassPageBackdrop(page)
				}
				// The palette as it is now, not p as viewNow captured it:
				// an accent chosen in the settings remaps a.pal in
				// changed, and this branch rebuilds on that revision —
				// reading the captured copy would keep the old tint.
				p := a.pal
				side.Style(s.Background(s.Transparent))
				switch {
				case image:
					// A heavier veil than the page's, which tells it apart.
					side.Style(s.Background(p.bg.Alpha(0.34)))
				case sideGlass:
					if !sharedGlass {
						side.Style(s.Background(p.bg.Alpha(0.16)))
					}
				case a.settings.PowerSaver || !c.Vibrancy().Peek() || mainGlass:
					a.sideColor = a.sidebarColor()
					side.Style(s.Background(a.sideColor), ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 700 * time.Millisecond}}))
				case a.chosenAccent() != "":
					// The window's material shows through the sidebar, which has
					// no color of its own: lay the color over it, thin enough
					// that the material still shows, so the color covers the
					// sidebar too.
					a.sideColor = a.sidebarColor()
					side.Style(s.Background(a.sideColor.Alpha(0.55)), ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 700 * time.Millisecond}}))
				}
				main.Style(s.Background(s.Transparent))
				switch {
				case image:
				case mainGlass && !sharedGlass:
					main.Style(s.Background(p.bg.Alpha(0.16)))
				case !mainGlass:
					main.Style(s.Background(p.bg))
				}
			})
			side.Children(func() {
				a.sidebar(foregroundNow)
				a.sidebarResizer()
			})
			a.pageDrawerStep()
			main.Children(func() {
				// A new page is made as the route changes, as it was each
				// frame before 1.0; the bars under it stay as they are.
				// And as the window's size changes: what a page makes of
				// its size, pageWidth and all, is read as it is made.
				ui.DynamicOn(a.route.Get, func(route) {
					ui.DynamicOn(func() contentKey {
						sz := c.Size().Get()
						if frozen, ok := a.frozenSize(); ok {
							sz = frozen
						}
						return contentKey{size: sz, batch: a.batchRevSig().Get(), radio: a.radioRevSig().Get()}
					}, func(contentKey) {
						a.content(foregroundNow)
					})
				})
				// The bars float over the page, which scrolls under them:
				// positioned, they paint over it.
				a.pageTop(foregroundNow)
				ui.DynamicOn(a.more.social.cs.at().Get, func(int) { a.pageDrawer(foregroundNow) })
				a.playerBar(foregroundNow)
				ui.DynamicOn(a.batchRevSig().Get, func(int) { a.batchBar(foregroundNow) })
			})
		})
		a.coverFlightView()
		a.nowPlayingLayer(npOpen, npSettled)
		a.splash()
	})
	if searchFocus && a.searchBox.Valid() {
		// Asked by the search shortcut while Now Playing covered the page:
		// the field, made again with the page as it goes, takes the focus
		// once it is there.
		searchFocus = false
		a.searchBox.Focus()
	}
	// Counted as their layers stand (dialogProgressAt), reset as the
	// view is made again, for the keys after (seekKeys): the grows'
	// counted go with it, so a standing dialog counts again below.
	a.dialogsUp = 0
	for _, g := range a.mk.grows {
		g.counted = false
	}
	// Under the dialogs its songs' menus open. The layers stack in the
	// order they open, so a view made again (a theme turn, Now Playing)
	// re-registers up-dialogs in this order: the dialogs over the
	// settings and the private pane's, the login last of them, so it
	// stays over both as it opened from them.
	a.songRecognitionDialog()
	a.playlistNameDialog()
	a.stylePickerDialog()
	a.deletePlaylistDialog()
	a.downloadDeleteDialog()
	a.downloadConfirmDialog()
	a.cloudDeleteDialog()
	a.settingsPanel()
	a.privateMessagesPanel()
	a.globalGlassDialog()
	a.loginDialog()
	a.automixDownloadDialog()
	a.signOutDialog()
	a.introDialog()
	a.accentDialog()
	a.updateDialog()
	a.channelDialog()
	a.whatsNewDialog()
	a.shortcutEditorDialog()
	a.fontPickerDialog()
	a.effectsDialog()
	a.lyricDownloadDialog()
	a.togetherDialog()
	a.menuOverlay()
	a.downloadQueueDialog()
	a.uploadQueueDialog()
	a.paneToasts()
	// A retained Handle may stay focused after its input is omitted. Check
	// this build, after the page and foreground panels have bound their inputs.
	// Space plays and pauses wherever the focus is, as in Music, unless
	// something there takes typing - checked as it is pressed, for the focus
	// changes without the view running again. On the container around
	// everything, it comes before a button the pointer focused, which would
	// take Space as a click; on the window, it would come after.
	playSpace := func() {
		if ui.Current().FocusTakesText() || a.keys.setup.recording.Peek() != "" {
			return
		}
		a.pl.TogglePlay()
	}
	root.OnShortcut(0, ui.KeySpace, playSpace)
	// And where nothing has the focus, as once Now Playing covers the
	// button that had it.
	ui.Shortcut(0, ui.KeySpace, playSpace)
	a.seekKeys()
	// As it is set: the view runs once, so it cannot read it later.
	ui.Watch(a.toast.Get, func(t, _ string) {
		if t == "" {
			return
		}
		if a.toastAs != "" {
			// What it says replaces what the last of its kind said, in
			// its place, rather than stacking over it.
			c.AddToast(ui.Toast{ID: a.toastAs, Title: t})
		} else {
			c.Toast(t)
		}
		a.toast.Set("")
		a.toastAs = ""
	})
	a.settleQueueTakeOut()
	a.syncWindows()
}

// hashAccent is a small hash of an accent hex, for a DynamicOn key: the
// key carries whether an accent is chosen, and this carries which one, so
// a change from one chosen color to another rebuilds what tints from it.
func hashAccent(hex string) int {
	h := 0
	for i := 0; i < len(hex); i++ {
		h = h*31 + int(hex[i])
	}
	return h & 0x3ff
}

// glassPageBackdrop shares the cached, blurred cover across both panes.
// Only the image and a tint are painted; no full-window refraction runs.
func (a *app) glassPageBackdrop(page ui.Element) {
	g := &a.pageGlass
	// Followed as the song and its cover arrive: the view runs once, so
	// this runs again from an effect reading them.
	ui.Effect(func() {
		url := ""
		if tr := a.pl.Current(); tr != nil {
			url = tr.Album.PicURL
		}
		if a.trackRev != nil {
			a.trackRev.Get()
		}
		// Only this cover's arrival (and its backdrop's), not any.
		if url != "" {
			_ = a.art.keyAt(netease.Sized(url, 600)).Get()
			_ = a.art.keyAt(netease.Sized(url, 600) + "#backdrop").Get()
		}
		// The cover of the next song shows once it is ready, faded over the
		// one before, which stays till then: a cover on its way has neither
		// colors nor a backdrop, and would show the plain page between them.
		switch {
		case url == "":
			g.to(nil)
		default:
			if cover := a.art.get(netease.Sized(url, 600), true); cover != nil && cover.failed {
				g.to(nil)
			} else if cover != nil && cover.backdrop != nil {
				g.to(cover)
			}
		}
	})
	// The tint is read as it paints, not here: the cover (and so the
	// tint) arrives after this build, and an accent chosen in the
	// settings tints the page at once. Read once, the backdrop kept the
	// build's tint — the page color, or the accent of then — forever.
	light := !a.pal.dark
	liveTint := func() s.Color {
		t := a.pal.bg
		if g.shown != nil {
			t = g.shown.tint
		} else if a.chosenAccent() != "" {
			t = a.pal.accent
		}
		if light {
			t = liftTint(t)
		}
		return t
	}
	tintAnim := ui.NewAnimatedColor(liveTint(), ui.Animation{Duration: backdropFade})
	at, still := g.at, a.motion == motionOff
	if still || ui.Current().Now().Sub(at) >= backdropFade {
		g.before = nil
	}
	shown, before := backdrop(g.shown), backdrop(g.before)
	page.Draw(func(p *ui.Painter, r ui.Rect) {
		// How far the cover has come, in each frame painted.
		k := float32(1)
		if !still {
			if k = min(float32(time.Since(at))/float32(backdropFade), 1); k < 1 {
				k = 1 - (1-k)*(1-k)*(1-k) // eased out, as Now Playing's backdrop fades
			}
		}
		if want := liveTint(); tintAnim.Peek() != want {
			tintAnim.Set(want)
		}
		tint := tintAnim.Peek()
		p.FillGradient(r, ui.LinearGradient{Angle: 180, From: tint.Alpha(0.28), To: tint.Alpha(0.04)}, 0)
		// Cover-cropped, as drawBackdrop does: the empty source
		// stretched the 48px blur to the page's aspect.
		if before != nil {
			p.ImageRegion(before, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.32 * (1 - k))})
		}
		if shown != nil {
			p.ImageRegion(shown, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.32 * k)})
		}
		if light {
			// A dark cover would darken the light page as a whole: as
			// dark as it is, a white veil lifts it back to a pastel of
			// itself, keeping its colors.
			if v := coverVeil(g.shown)*k + coverVeil(g.before)*(1-k); v > 0.005 {
				p.Fill(r, white.Alpha(v), 0)
			}
		}
		if k < 1 {
			p.AnimationFrame()
		}
	})
}

// coverLiftFrom is how light a cover may be, on the whole, before the light
// page lifts it; coverVeilMost is the most white it lays over the darkest.
const (
	coverLiftFrom = 0.6
	coverVeilMost = 0.5
)

// coverVeil is how much white lifts art, a cover the light page shows.
func coverVeil(art *artwork) float32 {
	if art == nil || art.backdrop == nil {
		return 0
	}
	d := clamp01((coverLiftFrom - art.light) / coverLiftFrom)
	return coverVeilMost * d
}

// liftTint is c, a cover's color laid over the light page, mixed with white
// until it is at least as light as a pastel: a black cover's grey would
// make the whole page dim.
func liftTint(c s.Color) s.Color {
	const least = 0.72
	l := luminance(c)
	if l >= least {
		return c
	}
	t := (least - l) / (1 - l)
	mix := func(v uint8) uint8 { return uint8(float64(v) + (255-float64(v))*t + 0.5) }
	return s.RGBA(mix(c.R), mix(c.G), mix(c.B), float32(c.A)/255)
}

// pageGlass is the cover the cover backgrounds show, and the one it fades
// from, as the song changes.
type pageGlass struct {
	shown, before *artwork
	at            time.Time // when shown came
}

// to shows art from now, fading over what showed.
func (g *pageGlass) to(art *artwork) {
	if art == g.shown {
		return
	}
	g.before, g.shown, g.at = g.shown, art, ui.Current().Now()
}

// searchFocus is set by the search shortcut when the field is not made,
// Now Playing covering the page: the view takes it as it is made again.
var searchFocus bool

func (a *app) shortcuts() {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	ui.Shortcut(0, ui.KeyBack, a.back)
	ui.Shortcut(0, ui.KeyForward, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	// As the global key, for when those are off.
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyV, a.likeCurrent)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if a.nowPlaying.Get() && a.npPane == paneWall && a.pl.Current() != nil {
			a.openWallFind()
			return
		}
		was := a.nowPlaying.Get()
		a.nowPlaying.Set(false)
		if !was {
			// Nothing to remake: the field takes the focus now.
			a.searchBox.Focus()
			return
		}
		// The field is not made while Now Playing covers the page: it takes
		// the focus as the view is made again, without it.
		searchFocus = true
	})
	if !a.nowPlaying.Get() {
		a.setNpFull(false)
	}
	// The keys are registered once, for the life of the view, and what they
	// do is decided as they are pressed: what they are for changes without
	// the view running again.
	ui.Shortcut(0, ui.KeyEscape, func() {
		switch {
		case a.nowPlaying.Get() && a.wallState.find.open:
			a.closeWallFind()
		case a.nowPlaying.Get() && a.npFull:
			a.setNpFull(false)
		case a.nowPlaying.Get():
			a.nowPlaying.Set(false)
		case a.batch.order && !a.menu.open && !a.songDrag.moving():
			a.cancelBatch()
		}
	})
	ui.Shortcut(0, ui.KeyF11, func() {
		if a.nowPlaying.Get() {
			a.setNpFull(!a.npFull)
		}
	})
	// ⌘ and a number choose Now Playing's tab of that place.
	if a.pl.Current() != nil {
		for i, t := range a.npTabs() {
			ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() {
				if a.nowPlaying.Get() {
					a.choosePane(t.pane)
				}
			})
		}
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying.Set(false)
	// A link in the dialog opens the page it covers.
	a.closeSongRecognition()
	if r == a.route.Get() {
		return
	}
	a.pushHistory(a.route.Get())
	a.forward = nil
	a.keepPage()
	a.keepRow = 0
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	if a.batch.on {
		keep := false
		switch {
		case a.batch.songs:
			keep = r == a.batch.at
		case a.batch.downloads:
			keep = r.page == pageDownloads
		default:
			keep = r.page == pagePlaylist && r.id == a.batch.playlist
		}
		if !keep {
			a.batch = batchSelection{}
			a.batchMoved()
		}
	}
	// Another page does not show the comments, nor this one gone back to.
	if r != a.route.Get() {
		a.more.social.out = false
	}
	if a.pageDirSet {
		a.pageDirSet = false
	} else {
		a.pageDir = pageLevel(r) - pageLevel(a.route.Get())
	}
	// The page left keeps its songs no longer: shownTracks shares the list
	// the page cache holds, which may go before the next page lists one.
	a.shownTracks = nil
	a.route.Set(r)
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.seePage(r)
	a.load(r)
	// Pages shown long ago go, and once browsing stops a while, the
	// memory the pages left took.
	a.trimPageCaches()
	a.releaseAfter(pageDelay, eventWorth)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pagePlaylist:
		a.refreshLibrary(time.Now())
		a.loadPlaylist(r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.id)
	case pageAlbum:
		a.loadAlbum(r.id)
		a.loadAlbumCounts(r.id)
	case pageUser:
		if a.profile != nil && r.id == a.profile.UserID {
			a.refreshLibrary(time.Now())
		}
		a.loadUser(r.id)
	case pagePodcast:
		a.loadPodcast(r.id)
	case pagePodcasts:
		a.loadPodcastTab()
	case pageDownloads:
		a.loadDownloads(false)
	case pageRecent:
		a.recent.sureSignal().Set(false)
	case pageWeek:
		a.syncListening(false)
		if a.week.tab == weekTabAll {
			a.loadAllListening()
		}
	case pageHistoryDaily:
		a.loadHistoryDays()
	case pageCloud:
		a.loadCloud(false)
	case pageLocal:
		a.loadLibrary(false)
	case pageStyle:
		if !a.style.loaded {
			a.loadStyle()
		}
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying.Get() {
		a.nowPlaying.Set(false)
		return
	}
	if _, open := a.albumOpen(); open && a.plView.route == a.route.Get() {
		a.closeAlbum()
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route.Get())
	// Kept while the page gone back to is still in the history, which the
	// keeps of pages no longer to be gone to are dropped by.
	a.keepPage()
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.flyBack(r)
	// Restored before the page is shown: showing it makes it, reading where
	// it was kept.
	a.restorePage(r)
	a.pageDir, a.pageDirSet = -1, true
	a.show(r)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.pushHistory(a.route.Get())
	a.keepPage()
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying.Set(false)
	// Restored before the page is shown: showing it makes it.
	a.restorePage(r)
	a.pageDir, a.pageDirSet = 1, true
	a.show(r)
}

func (a *app) sidebar(foreground func() float32) {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	c := ui.Current()
	top := float32(14)
	if c.TitleBar().Peek().Left > 0 {
		top = topBar() + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(top, 14, 14, 14), s.Gap(4), s.Opacity(foreground)).DragWindow().Children(func() {
		if a.nowPlaying.Get() {
			a.mineSidebar.drag = 0
			// Keep the sidebar's box and window drag region, but not its
			// fully transparent controls. Scroll and collapsed groups live
			// in app state, as when Now Playing covers the entire page.
			return
		}
		a.searchField()

		// The scroll reaches into the sidebar's margin at the right, as far
		// as its bar is wide, the rows where they were: the bar, wider under
		// the pointer, lay over the rows' ends, the section heads' ＋ and
		// their hover.
		nav := ui.Box().Key("nav-box").Style(s.Grow(1), s.MinHeight(0), s.Margin(0, -14, 0, -6))
		nav.Children(func() {
			nav := ui.ScrollView().Key("nav").Label("导航").TrackScroll(a.navScroll)
			a.mineSidebar.navList = nav.Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 14, 0, 6), s.Gap(4))
			top := easeRange(a.navScroll.Y(), 0, 16)
			bottom := easeRange(a.navScroll.MaxY()-a.navScroll.Y(), 0, 16)
			if top > 0 || bottom > 0 {
				nav.Effect(scrollEdgeFade{depth: 34, top: top, bottom: bottom})
			}
			nav.Children(func() {
				a.sideList()
			})
		})
		// A right press where nothing of the sidebar's own takes it: to
		// edit what it shows.
		a.contextMenu(nav, false, func() [][]menuAction { return a.sideMenu("") }, nil)

		// What plays, as a card at the foot of the sidebar, over who listens.
		// Not with the bar of glass, which says as much, and more, beside it.
		// Made again as the song changes, as who listens does, where
		// the made-once sidebar kept the previous song and the
		// signed-out row (a redraw alone rebuilds nothing).
		ui.DynamicOn(a.trackRev.Get, func(int) {
			if tr := a.pl.Current(); tr != nil && !a.settings.barFloats() {
				a.sidebarNowPlaying(tr)
			}
		})
		if a.profileRev == nil {
			a.profileRev = ui.NewSignal(0)
		}
		ui.DynamicOn(a.profileRev.Get, func(int) { a.accountRow() })
	})
}

func (a *app) navItem(icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := func() bool { return a.route.Get().page == r.page && !a.nowPlaying.Get() }
	d := a.side()
	b := ui.ButtonBase().Key(label).Style(s.Height(d.row), s.Radius(8), s.Hover(s.Background(p.hover)),
		ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).FocusRing(false)
	a.navRowContent(b, selected, 10, func() {
		ui.Icon(icon).Style(s.Width(d.icon), s.Height(d.icon), s.TextColor(func() s.Color {
			if selected() {
				return p.accent
			}
			return p.text
		}),
			ui.Animate(&ui.Transition{Colors: true, Animation: navMotion(a.motion)}))
		ui.Text(label).Style(s.FontSize(d.navText), s.FontWeight(500), s.TextColor(p.text))
	})
	b.OnClick(func() {
		a.open(r)
	})
	a.contextMenu(b, false, func() [][]menuAction { return a.sideMenu(label) }, nil)
}

func (a *app) sidebarNowPlaying(tr *netease.Track) {
	p := a.pal
	card := ui.ButtonBase().Key("np-card").Style(s.Gap(10), s.Padding(8), s.Radius(14), s.Align(s.Center),
		s.Background(p.hover), s.Hover(s.Background(p.press)), ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).FocusRing(false).Label("正在播放")
	card.Children(func() {
		a.cover(tr.Album.PicURL, 96, 40, 8).Style(s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: p.cardShade}))
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(tr.Name).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true))
			a.artistLinks(tr, p.muted, p.text).Style(s.FontSize(11.5), s.SingleLine(true))
		})
	})
	// TODO(mygo 1.0): this handler changes a.nowPlaying.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	card.OnClick(func() {
		a.nowPlaying.Set(true)
	})
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets() (top, bottom float32) {
	top = topBar()
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar() float32 {
	c := ui.Current()
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Peek().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark() {
	b := ui.Box().Key("start-mark").Style(s.Height(0))
	// Its own size too: the effect first runs before the frame has laid it
	// out, and runs again once it has.
	sz := b.Size()
	ui.Effect(func() {
		// Follow the page's scroll: the mark's place is the frame's, read
		// after it lays out. A list scrolls itself, not the page.
		_ = sz.Get()
		if a.pageScroll != nil {
			a.pageScroll.Y()
		}
		if a.listScroll != nil {
			a.listScroll.Y()
		}
		if a.listMade != nil {
			a.listMade.Get()
		}
		r := b.Bounds()
		if r.W <= 0 {
			return
		}
		top, _ := a.insets()
		a.underTop = r.Y < top+pageGap-0.5
		a.headGone = top + pageGap - r.Y
	})
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark() {
	c := ui.Current()
	b := ui.Box().Key("end-mark").Style(s.Height(0))
	sz := b.Size()
	ui.Effect(func() {
		_ = sz.Get()
		if a.pageScroll != nil {
			a.pageScroll.Y()
		}
		if a.listScroll != nil {
			a.listScroll.Y()
		}
		if a.listMade != nil {
			a.listMade.Get()
		}
		r := b.Bounds()
		if r.W <= 0 {
			return
		}
		h := c.Size().Get().Height
		_, bottom := a.insets()
		a.underBottom = r.Y > h-bottom+0.5
	})
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if under {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 180 * time.Millisecond})
}

// topVeilIdle is how much of the edge over the top shows at rest with
// TopVeil, over a page with a cover behind the strip (PR #40, mengzi0771).
const topVeilIdle = 0.5

// topShade returns how much of the scroll edge over el shows: all of it once
// content is under the bar; at rest, with TopVeil, a veil of it over a page
// whose cover's colors are behind the strip, where the window's own buttons
// would read against them otherwise (#35); none over a page of the plain
// color. Without TopVeil it is edgeShown.
func (a *app) topShade(el ui.Element) *ui.Animated {
	target := float32(0)
	switch {
	case a.underTop:
		target = 1
	case a.settings.TopVeil && a.pageArt() != "":
		target = topVeilIdle
	}
	return ui.AnimateTo(func() float32 { return target }, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, what scrolls under it frosted
// as macOS 26's hard scroll edge does, or, beside a bar of glass that floats,
// fading away from it, as the soft one does, with no line across the window:
// it drags the window, and holds the back button once there is a page to go
// back to.
func (a *app) pageTop(foreground func() float32) {
	c := ui.Current()
	top, _ := a.insets()
	// Which edge the top has is the glass settings': made again as the
	// branch it takes flips, not at every change.
	ui.DynamicOn(func() int {
		a.settingsRevision().Get()
		switch {
		case a.settings.mainGlass() && !a.settings.TopVeil:
			return 1
		case a.settings.mainGlass() || a.settings.barFloats():
			return 2
		default:
			return 3
		}
	}, func(int) {
		if a.settings.mainGlass() && !a.settings.TopVeil {
			// The fade lays the page's plain color over what scrolls under the
			// top, which over the cover's colors shows as a pale band: none,
			// unless the listener asked for the veil (TopVeil, PR #40).
			ui.Box().Key("top-drag").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top)).DragWindow()
		} else if a.settings.mainGlass() || a.settings.barFloats() {
			edge := ui.Box().Key("top-edge").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top+24)).PassThrough(true)
			edge.Material(glass.ScrollEdge{Background: a.pal.bg})
			edge.Style(ui.LiveOpacity(a.topShade(edge)))
			ui.Box().Key("top-drag").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top)).DragWindow()
		} else {
			edge := ui.Box().Key("top-edge").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top)).DragWindow().
				Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
			edge.Style(ui.LiveOpacity(a.topShade(edge)))
		}
	})
	// The settings, left of the window's own buttons, where apps keep them;
	// the mini window beside them, at any width (PR #11, kept in 1.3.2).
	ui.Row().Key("top-settings").Style(s.Position(s.Absolute), s.Top(0), s.Right(c.TitleBar().Peek().Right+10), s.Height(topBar()), s.Gap(4), s.Align(s.Center), s.Opacity(foreground)).Children(func() {
		iconButton(iconMiniWin, 17, a.pal.muted, "迷你窗口").OnClick(func() {
			a.showMini()
		})
		gear := iconButton(iconSettings, 17, a.pal.muted, "设置")
		gear.OnClick(func() {
			a.mk.gear = gear.Bounds()
			a.growFrom("settings", gear, 14)
			a.openSettings()
		})
	})
	// The back button, and the playlist over the page once its header has
	// scrolled away, are made again as the route changes: what is behind
	// them is, and Now Playing covering the page keeps them as they were.
	ui.DynamicOn(a.route.Get, func(route) {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.history) > 0 || len(a.forward) > 0 {
			ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(20), s.Height(topBar()), s.Align(s.Center), s.Opacity(foreground)).Children(func() {
				back := iconButton(iconBack, 18, a.pal.muted, "返回").Disabled(len(a.history) == 0)
				if len(a.history) == 0 {
					back.Style(ui.LiveOpacity(0.35))
				}
				back.OnClick(func() {
					a.back()
				})
				if len(a.forward) > 0 {
					iconButton(iconForward, 18, a.pal.muted, "前进").OnClick(func() {
						a.goForward()
					})
				}
				a.playlistTop()
			})
		}
	})
}

// contentKey is what a page is made again for: the window's size
// (or the size frozen under a menu), a batch selection change, or
// a radio mode change.
type contentKey struct {
	size  ui.Size
	batch int
	radio int
}

func (a *app) content(foreground func() float32) {
	// A new page starts at its top. Not as it is opened: a control in a
	// list, as a page's tabs in its header, opens it as the list builds.
	c := ui.Current()
	if a.scrolled != a.route.Get() {
		a.trackList, a.pageScroll, a.scrolled = nil, ui.NewScrollState(), a.route.Get()
		a.listScroll, a.listLocate = ui.NewScrollState(), -1
		a.pageScroll.ScrollTo(0, a.restoreY)
		a.restoreY = 0
	}
	a.headAt = ui.Rect{}
	a.mk.cards = 0
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	// Far away, unless its start is built, as it isn't scrolled out of view.
	a.headGone = 1 << 20
	// Keyed by its route, the page before leaves as this one comes.
	// The room the drawer takes from the page's right follows the window.
	page := ui.Box().Key(a.route.Get()).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(func() float32 {
		w := c.Size().Get().Width
		return a.pageRoomNow(w - a.sideWidth(w))
	}), s.Bottom(0), s.Opacity(foreground))
	a.pageMotion(page)
	if url := a.pageArt(); url != "" && !a.settings.mainGlass() {
		a.pageAura(page, url)
	}
	page.Children(func() {
		switch a.route.Get().page {
		case pageHome:
			a.homePage()
		case pageDaily:
			a.dailyPage()
		case pageCharts:
			a.chartsPage()
		case pagePlaylist:
			a.playlistPage()
		case pageSearch:
			a.searchPage()
		case pageFM:
			a.fmPage()
		case pageArtist:
			a.artistPage()
		case pageAlbum:
			a.albumPage()
		case pageUser:
			a.userPage()
		case pagePodcast:
			a.podcastPage()
		case pagePodcasts:
			a.podcastsPage()
		case pageDownloads:
			a.downloadsPage()
		case pageRecent:
			a.recentPage()
		case pageCloud:
			a.cloudPage()
		case pageLocal:
			a.localPage()
		case pageStyle:
			a.stylePage()
		case pageWeek:
			a.weekPage()
		case pageHistoryDaily:
			a.historyPage()
		}
	})
	// The marks of the page and what floats over its list are made before
	// the list is laid out: once the page has its size, they are told to
	// look again, rather than keep what they read of an empty frame.
	size := page.Size()
	ui.Watch(func() ui.Size { return size.Get() }, func(sz, _ ui.Size) {
		if sz.Width > 0 && a.listMade != nil {
			a.listMade.Set(a.listMade.Get() + 1)
		}
	})
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(err string, retry func()) {
	top, bottom := a.insets()
	ui.Column().Style(s.Grow(1), s.Padding(top, 0, bottom, 0), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		mascotView(96)
		ui.Text(err).Style(s.TextColor(a.pal.muted), s.FontSize(13))
		if retry != nil {
			ui.Button("重试").OnClick(retry)
		}
	})
}

// Loading what the pages show.

func (a *app) loadHome() {
	a.homeLoading, a.homeErr = true, ""
	// What the pages show now (a skeleton while it loads): they
	// follow homeRevision (ui_pages.go).
	defer homeRevision.Set(homeRevision.Peek() + 1)
	a.style.loaded = false
	a.loadStyle()
	a.radar.lists = nil
	a.loadRadars()
	a.syncListening(false)
	a.filteredPlaylists = [len(playlistFilters)]*playlistBrowseData{}
	signedIn := a.profile != nil
	at := time.Now()
	a.homeGen++
	gen := a.homeGen
	go func() {
		r := fetchHome(signedIn)
		a.post(func() { a.homeAnswered(gen, at, r) })
	}()
}

// homeReply is what the home page shows, as NetEase answered, and err if
// none of it came.
type homeReply struct {
	featured, charts, rec []netease.Playlist
	daily                 []netease.Track
	err                   error
}

// fetchHome asks NetEase for the home page; tests replace it.
var fetchHome = func(signedIn bool) homeReply {
	var r homeReply
	var err1, err2 error
	r.featured, err1 = netease.FeaturedPlaylists(30)
	r.charts, err2 = netease.Charts()
	r.daily, _ = netease.DailySongs()
	if signedIn {
		r.rec, _ = netease.RecommendedPlaylists()
	}
	if err1 != nil && err2 != nil {
		r.err = err1
	}
	return r
}

// homeAnswered shows the home page asked for at at, unless it was asked for
// again since, as another listener signed in or out.
func (a *app) homeAnswered(gen int, at time.Time, r homeReply) {
	if gen != a.homeGen {
		return
	}
	a.homeLoading = false
	// What the home, daily and charts pages show changed with this
	// answer (or failed): they follow homeRevision (ui_pages.go).
	defer homeRevision.Set(homeRevision.Peek() + 1)
	if r.err != nil {
		// Loading the new day's again, what shows stays, to try
		// once more.
		if len(a.featured) == 0 && len(a.charts) == 0 {
			a.homeErr = "无法连接网易云音乐，请检查网络"
		}
		return
	}
	a.featured, a.charts, a.daily, a.recPlaylists = r.featured, r.charts, r.daily, r.rec
	a.homeAt = at
}

// freshenHome loads the home page again once NetEase has picked the day's
// songs anew since it last did: the app may stay open overnight.
func (a *app) freshenHome() {
	if !a.homeLoading && !a.homeAt.IsZero() && dailyRenewed(a.homeAt, time.Now()) {
		a.loadHome()
	}
}

// beijing is NetEase's time, without daylight saving.
var beijing = time.FixedZone("CST", 8*60*60)

// dailyRenewed reports whether NetEase has picked new daily songs between
// loaded and now. It does at 6:00, Beijing time.
func dailyRenewed(loaded, now time.Time) bool {
	b := now.In(beijing)
	six := time.Date(b.Year(), b.Month(), b.Day(), 6, 0, 0, 0, beijing)
	if b.Before(six) {
		six = six.AddDate(0, 0, -1)
	}
	return loaded.Before(six)
}

func (a *app) loadPlaylist(id int64, thenPlay bool) {
	if thenPlay {
		a.playlistPlay = &playlistPlay{id, a.requestPlay()}
		if a.playlists[id] != nil {
			a.playWanted(id)
			return
		}
	}
	a.askPlaylist(id)
}

// askPlaylist asks for playlist id, unless it is on its way or came a moment
// ago.
func (a *app) askPlaylist(id int64) {
	if a.isLikedPlaylist(id) && (len(a.likeEdits) != 0 || a.likeBatches != 0) && !a.wantsPlaylist(id) {
		return
	}
	if a.playlists[id] != nil && time.Since(a.playlistAt[id]) < personalRefreshGap {
		return
	}
	if a.loadingPl[id] {
		return
	}
	a.loadingPl[id] = true
	a.playlistRev().Set(a.playlistRev().Get() + 1)
	delete(a.plErr, id)
	gen := a.accountGen
	revision, order := a.likeRevision, a.orderRevision
	go func() {
		pl, err := fetchPlaylist(id)
		a.post(func() {
			if gen == a.accountGen && a.playlists[id] != nil && (order != a.orderRevision || a.orderEdits[id] != nil) {
				// Songs moved meanwhile: what came may be from before.
				delete(a.loadingPl, id)
				a.playWanted(id)
				return
			}
			if gen == a.accountGen && revision != a.likeRevision && a.isLikedPlaylist(id) {
				delete(a.loadingPl, id)
				// Keep a local edit on screen; an initial load can ask again.
				if a.playlists[id] == nil {
					a.askPlaylist(id)
				} else {
					a.playWanted(id)
				}
				return
			}
			a.playlistAnswered(gen, id, pl, err)
		})
	}()
}

// say shows msg as a toast saying the state of what, a switch turned or a
// mode chosen: turned again, the next toast takes the place of the last
// one about it, rather than stacking over it.
func (a *app) say(what, msg string) {
	a.toast.Set(msg)
	a.toastAs = "state:" + what
}

func firstPlayable(tracks []netease.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}

// playlistAnswered applies a reply only to the login that requested it.
// playlistRev counts playlist loads and answers, which the playlist
// page follows (its data is the plain map the page reads).
func (a *app) playlistRev() *ui.Signal[int] {
	if a.plRev == nil {
		a.plRev = ui.NewSignal(0)
	}
	return a.plRev
}

func (a *app) playlistAnswered(gen int, id int64, pl *netease.Playlist, err error) {
	if gen != a.accountGen {
		return
	}
	delete(a.loadingPl, id)
	if err != nil {
		if a.wantsPlaylist(id) {
			a.playlistPlay = nil
		}
		a.plErr[id] = "歌单加载失败"
		a.playlistRev().Set(a.playlistRev().Get() + 1)
		return
	}
	a.playlists[id] = pl
	a.playlistRev().Set(a.playlistRev().Get() + 1)
	if a.playlistAt == nil {
		a.playlistAt = map[int64]time.Time{}
	}
	a.playlistAt[id] = time.Now()
	a.playWanted(id)
}
