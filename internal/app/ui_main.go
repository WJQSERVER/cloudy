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
	c := ui.Current()
	a.mk.frame++
	a.mk.cards = 0
	// Poll quietly while the real window is open. Testers do not start
	// background account requests just by drawing a frame.
	if a.win != nil && a.profile != nil {
		a.pollPersonal(c.Now())
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(30 * time.Second)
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
	t.Accent, t.AccentText = p.accent, p.onAccent
	if accent, ok := a.coverAccent(); ok && (a.settingsView.open || a.settingsView.drawn) {
		// The settings' switches take the color of what plays, a little
		// quieter, not to outshine the rest of the pane: as the pane goes
		// too, whose switches showed the listener's own color for its
		// exit (#97).
		t.Accent = accent.Mix(s.RGB(128, 128, 128), 0.22)
	}
	t.Selection = p.accent.Alpha(0.3)
	t.Font = a.fontFamily()
	c.SetTheme(&t)
	a.zoom()
	a.revealFrame()

	a.shortcuts()
	a.syncThumbs()
	// The bar says where its button is, if it shows it this frame.
	a.deskBtn = ui.Rect{}

	// TODO(mygo 1.0): c.Vibrancy().Get() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if c.Vibrancy().Get() {
		c.Root().Style(s.Background(s.Transparent))
	}
	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
	npOpen, npSettled := a.npState()
	a.npK = a.npProgress(root, npOpen)
	foreground := float32(1)
	background := float32(1)
	if a.settings.GlobalGlass {
		// Give the two layers of text separate halves of the transition.
		foreground = 1 - easeRange(a.npK, 0, npTextStart)
		background = npPageBackground(a.npK)
	}
	root.Children(func() {
		page := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Opacity(background))
		page.Children(func() {
			if npOpen && (npSettled || a.npK == 1) {
				// Covered by Now Playing: not built, which would cost each
				// of its frames as much again as the stage itself. Where
				// it is scrolled is the app's (pageScroll, navScroll,
				// trackList), so it shows again as it was.
				return
			}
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
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			sz := c.Size().Get()
			winW, _ := sz.Width, sz.Height
			// TODO(mygo 1.0): .Width(a.sideWidth(winW)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			side := ui.Column().Style(s.Width(a.sideWidth(winW)))
			// TODO(mygo 1.0): c.Vibrancy().Get() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
			switch {
			case image:
				// A heavier veil than the page's, which tells it apart.
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				side.Style(s.Background(p.bg.Alpha(0.34)))
			case sideGlass:
				if !sharedGlass {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					side.Style(s.Background(p.bg.Alpha(0.16)))
				}
			case a.settings.PowerSaver || !c.Vibrancy().Get() || mainGlass:
				// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
				a.sideColor = ui.NewAnimatedColor(a.sidebarColor(), ui.Animation{Duration: 700 * time.Millisecond})
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				side.Style(s.Background(a.sideColor))
			case a.chosenAccent() != "":
				// The window's material shows through the sidebar, which has
				// no color of its own: lay the color over it, thin enough
				// that the material still shows, so the color covers the
				// sidebar too.
				a.sideColor = ui.NewAnimatedColor(a.sidebarColor(), ui.Animation{Duration: 700 * time.Millisecond})
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				side.Style(s.Background(a.sideColor.Alpha(0.55)))
			}
			side.Children(func() {
				a.sidebar(foreground)
				a.sidebarResizer(winW)
			})
			// Keyed, so that a popover of the sidebar opening or closing
			// keeps what the page and its bars hold, their edges' fades.
			main := ui.Box().Key("main").Style(s.Grow(1))
			switch {
			case image:
			case mainGlass && !sharedGlass:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				main.Style(s.Background(p.bg.Alpha(0.16)))
			case !mainGlass:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				main.Style(s.Background(p.bg))
			}
			a.pageDrawerStep(main)
			main.Children(func() {
				a.content(foreground)
				// The bars float over the page, which scrolls under them:
				// positioned, they paint over it.
				a.pageTop(foreground)
				a.pageDrawer(foreground)
				a.playerBar(foreground)
				a.batchBar(foreground)
			})
		})
		a.coverFlightView()
		a.nowPlayingLayer(npOpen, npSettled)
		a.splash()
	})
	a.dialogsUp = 0 // counted as they are built, for the keys after (seekKeys)
	// Under the dialogs its songs' menus open.
	a.songRecognitionDialog()
	a.loginDialog()
	a.playlistNameDialog()
	a.stylePickerDialog()
	a.deletePlaylistDialog()
	a.downloadDeleteDialog()
	a.downloadConfirmDialog()
	a.cloudDeleteDialog()
	a.settingsPanel()
	a.privateMessagesPanel()
	a.globalGlassDialog()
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
	editing := false
	// TODO(mygo 1.0): ui.Element is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
	for _, field := range []ui.Element{a.searchBox, a.filterBox, a.dl.box, a.mineView.box, a.settingsView.searchBox, a.dm.searchBox, a.dm.composer, a.comments.draft.box, a.more.social.cs.draft.box, a.wallState.find.box} {
		// TODO(mygo 1.0): c.Focused(h) is gone: el.Focused() in a binding, or .OnFocus(fn), on the ui.Element itself
		// TODO(mygo 1.0): c.Resolve(h) is gone: keep the ui.Element itself (.Ref(&el))
		if c.Focused(field) && c.Resolve(field).Valid() {
			editing = true
		}
	}
	if !editing && a.keys.setup.recording == "" {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
		c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		a.seekKeys()
	}
	if a.toast != "" {
		if a.toastAs != "" {
			// What it says replaces what the last of its kind said, in
			// its place, rather than stacking over it.
			c.AddToast(ui.Toast{ID: a.toastAs, Title: a.toast})
		} else {
			c.Toast(a.toast)
		}
		a.toast, a.toastAs = "", ""
	}
	a.settleQueueTakeOut()
	a.syncWindows()
}

// glassPageBackdrop shares the cached, blurred cover across both panes.
// Only the image and a tint are painted; no full-window refraction runs.
func (a *app) glassPageBackdrop(page ui.Element) {
	g := &a.pageGlass
	url := ""
	if tr := a.pl.Current(); tr != nil {
		url = tr.Album.PicURL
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
	tint := a.pal.bg
	if g.shown != nil {
		tint = g.shown.tint
	} else if a.chosenAccent() != "" {
		tint = a.pal.accent
	}
	light := !a.pal.dark
	if light {
		tint = liftTint(tint)
	}
	tint = ui.NewAnimatedColor(tint, ui.Animation{Duration: backdropFade})
	at, still := g.at, a.motion == motionOff
	if still || time.Since(at) >= backdropFade {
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
		p.FillGradient(r, ui.LinearGradient{Angle: 180, From: tint.Alpha(0.28), To: tint.Alpha(0.04)}, 0)
		if before != nil {
			p.ImageRegion(before, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(0.32 * (1 - k))})
		}
		if shown != nil {
			p.ImageRegion(shown, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(0.32 * k)})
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
	g.before, g.shown, g.at = g.shown, art, time.Now()
}

func (a *app) shortcuts() {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	c := ui.Current()
	// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	// As the global key, for when those are off.
	c.OnShortcut(ui.Cmd|ui.Alt, ui.KeyV, a.likeCurrent)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() {
		if a.nowPlaying && a.npPane == paneWall && a.pl.Current() != nil {
			a.openWallFind()
			return
		}
		a.nowPlaying = false
		a.searchBox.Focus()
	})
	if !a.nowPlaying {
		a.setNpFull(false)
	}
	if !a.nowPlaying && a.batch.order && !a.menu.open && !a.songDrag.moving() {
		c.OnShortcut(0, ui.KeyEscape, a.cancelBatch)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.nowPlaying {
		c.OnShortcut(0, ui.KeyF11, func() { a.setNpFull(!a.npFull) })
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.wallState.find.open {
				a.closeWallFind()
			} else if a.npFull {
				a.setNpFull(false)
			} else {
				a.nowPlaying = false
			}
		})
		// ⌘ and a number choose Now Playing's tab of that place.
		if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying = false
	// A link in the dialog opens the page it covers.
	a.closeSongRecognition()
	if r == a.route {
		return
	}
	a.pushHistory(a.route)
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
		}
	}
	// Another page does not show the comments, nor this one gone back to.
	if r != a.route {
		a.more.social.out = false
	}
	a.pageDir = pageLevel(r) - pageLevel(a.route)
	// The page left keeps its songs no longer: shownTracks shares the list
	// the page cache holds, which may go before the next page lists one.
	a.shownTracks = nil
	a.route = r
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
		a.recent.sure = false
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
	if a.nowPlaying {
		a.nowPlaying = false
		return
	}
	if _, open := a.albumOpen(); open && a.plView.route == a.route {
		a.closeAlbum()
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	// Kept while the page gone back to is still in the history, which the
	// keeps of pages no longer to be gone to are dropped by.
	a.keepPage()
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.flyBack(r)
	a.show(r)
	a.restorePage(r)
	a.pageDir = -1
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.pushHistory(a.route)
	a.keepPage()
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.show(r)
	a.restorePage(r)
	a.pageDir = 1
}

func (a *app) sidebar(foreground float32) {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	c := ui.Current()
	top := float32(14)
	if c.TitleBar().Left > 0 {
		top = topBar() + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(top, 14, 14, 14), s.Gap(4), s.Opacity(foreground)).DragWindow().Children(func() {
		if foreground == 0 {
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
			nav := ui.ScrollView().Key("nav").TrackScroll(&a.navScroll).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 14, 0, 6), s.Gap(4))
			top := easeRange(a.navScroll.Y, 0, 16)
			bottom := easeRange(a.navScroll.MaxY-a.navScroll.Y, 0, 16)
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
		if tr := a.pl.Current(); tr != nil && !a.settings.barFloats() {
			a.sidebarNowPlaying(tr)
		}
		a.accountRow()
	})
}

func (a *app) navItem(icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying
	d := a.side()
	// TODO(mygo 1.0): .Height(d.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(label).Style(s.Height(d.row), s.Radius(8)).FocusRing(false)
	bg := s.Transparent
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && !selected {
		bg = p.hover
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(s.Background(b.AnimateColor("bg", bg, motionHover)))
	color := p.text
	if selected {
		color = p.accent
	}
	// The icon takes its color as the pill slides to it, in step, rather
	// than before it gets there.
	color = ui.NewAnimatedColor(color, navMotion(a.motion))
	a.navRowContent(b, selected, 10, func() {
		// TODO(mygo 1.0): .Size(d.icon) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(…), s.Height(…), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon).Style(s.Width(d.icon), s.Height(d.icon), s.TextColor(color))
		// TODO(mygo 1.0): .FontSize(d.navText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(d.navText), s.FontWeight(500), s.TextColor(p.text))
	})
	b.OnClick(func() {
		a.open(r)
	})
	a.contextMenu(b, false, func() [][]menuAction { return a.sideMenu(label) }, nil)
}

func (a *app) sidebarNowPlaying(tr *netease.Track) {
	p := a.pal
	card := ui.ButtonBase().Key("np-card").Style(s.Gap(10), s.Padding(8), s.Radius(14), s.Align(s.Center)).FocusRing(false).Label("正在播放")
	bg := p.hover
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })


	card.Style(s.Hover(s.Background(p.press)))
	card.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	card.Style(s.Background(p.hover))
	card.Children(func() {
		// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		a.cover(tr.Album.PicURL, 96, 40, 8).Style(s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: p.cardShade}))
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(tr.Name).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true))
			a.artistLinks(tr, p.muted, p.text).Style(s.FontSize(11.5), s.SingleLine(true))
		})
	})
	// TODO(mygo 1.0): this handler changes a.nowPlaying, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	card.OnClick(func() {
		a.nowPlaying = true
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
	return max(c.TitleBar().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark() {
	b := ui.Box().Key("start-mark").Style(s.Height(0)).Bounds()
	a.headGone = 0
	if b.W > 0 {
		top, _ := a.insets()
		a.underTop = b.Y < top+pageGap-0.5
		a.headGone = top + pageGap - b.Y
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark() {
	c := ui.Current()
	b := ui.Box().Key("end-mark").Style(s.Height(0)).Bounds()
	if b.W > 0 {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		sz := c.Size().Get()
		_, h := sz.Width, sz.Height
		_, bottom := a.insets()
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// topVeilIdle is how much of the edge over the top shows at rest with
// TopVeil, over a page with a cover behind the strip (PR #40, mengzi0771).
const topVeilIdle = 0.5

// topShade returns how much of the scroll edge over el shows: all of it once
// content is under the bar; at rest, with TopVeil, a veil of it over a page
// whose cover's colors are behind the strip, where the window's own buttons
// would read against them otherwise (#35); none over a page of the plain
// color. Without TopVeil it is edgeShown.
func (a *app) topShade(el ui.Element) float32 {
	target := float32(0)
	switch {
	case a.underTop:
		target = 1
	case a.settings.TopVeil && a.pageArt() != "":
		target = topVeilIdle
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, what scrolls under it frosted
// as macOS 26's hard scroll edge does, or, beside a bar of glass that floats,
// fading away from it, as the soft one does, with no line across the window:
// it drags the window, and holds the back button once there is a page to go
// back to.
func (a *app) pageTop(foreground float32) {
	c := ui.Current()
	top, _ := a.insets()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.settings.mainGlass() && !a.settings.TopVeil {
		// The fade lays the page's plain color over what scrolls under the
		// top, which over the cover's colors shows as a pale band: none,
		// unless the listener asked for the veil (TopVeil, PR #40).
		// TODO(mygo 1.0): .Height(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("top-drag").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top)).DragWindow()
	} else if a.settings.mainGlass() || a.settings.barFloats() {
		// TODO(mygo 1.0): .Height(top + 24) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		edge := ui.Box().Key("top-edge").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top+24)).PassThrough(true)
		edge.Material(glass.ScrollEdge{Background: a.pal.bg})
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		edge.Style(ui.LiveOpacity(a.topShade(edge)))
		// TODO(mygo 1.0): .Height(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("top-drag").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top)).DragWindow()
	} else {
		// TODO(mygo 1.0): .Height(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		edge := ui.Box().Key("top-edge").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top)).DragWindow().
			Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		edge.Style(ui.LiveOpacity(a.topShade(edge)))
	}
	// The settings, left of the window's own buttons, where apps keep them;
	// the mini window beside them, at any width (PR #11, kept in 1.3.2).
	// TODO(mygo 1.0): .Right(c.TitleBar().Right + 10) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(topBar()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("top-settings").Style(s.Position(s.Absolute), s.Top(0), s.Right(c.TitleBar().Right+10), s.Height(topBar()), s.Gap(4), s.Align(s.Center), s.Opacity(foreground)).Children(func() {
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(iconMiniWin, 17, a.pal.muted, "迷你窗口").OnClick(func() {
			a.showMini()
		})
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		gear := iconButton(iconSettings, 17, a.pal.muted, "设置")
		a.mk.gear = gear.Bounds()
		gear.OnClick(func() {
			a.growFrom("settings", gear, 14)
			a.openSettings()
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(a.history) > 0 || len(a.forward) > 0 {
		// TODO(mygo 1.0): .Height(topBar()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(20), s.Height(topBar()), s.Align(s.Center), s.Opacity(foreground)).Children(func() {
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			back := iconButton(iconBack, 18, a.pal.muted, "返回").Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				back.Style(ui.LiveOpacity(0.35))
			}
			back.OnClick(func() {
				a.back()
			})
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if len(a.forward) > 0 && iconButton(iconForward, 18, a.pal.muted, "前进").Clicked() {
				a.goForward()
			}
			a.playlistTop()
		})
	}
}

func (a *app) content(foreground float32) {
	// A new page starts at its top. Not as it is opened: a control in a
	// list, as a page's tabs in its header, opens it as the list builds.
	c := ui.Current()
	if a.scrolled != a.route {
		// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
		// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
		a.trackList, a.pageScroll, a.scrolled = ui.ListState{}, ui.ScrollState{}, a.route
		a.listScroll, a.listLocate = ui.ScrollState{}, -1
		a.pageScroll.Y, a.restoreY = a.restoreY, 0
	}
	a.headAt = ui.Rect{}
	a.mk.cards = 0
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	// Far away, unless its start is built, as it isn't scrolled out of view.
	a.headGone = 1 << 20
	// Keyed by its route, the page before leaves as this one comes.
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, _ := sz.Width, sz.Height
	// TODO(mygo 1.0): .Right(a.pageRoomNow(w - a.sideWidth(w))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	page := ui.Box().Key(a.route).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(a.pageRoomNow(w-a.sideWidth(w))), s.Bottom(0), s.Opacity(foreground))
	a.pageMotion(page)
	if foreground == 0 {
		// Global glass has already faded this page out. Keep its keyed
		// shell and transition, but do not build invisible rows and text
		// on every frame of Now Playing's reveal. The app owns scrolling
		// and selection, just as when the settled playback view covers it.
		return
	}
	if url := a.pageArt(); url != "" && !a.settings.mainGlass() {
		a.pageAura(page, url)
	}
	page.Children(func() {
		switch a.route.page {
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
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(err string, retry func()) {
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Grow(1), s.Padding(top, 0, bottom, 0), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		mascotView(96)
		// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(err).Style(s.TextColor(a.pal.muted), s.FontSize(13))
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if retry != nil && ui.Button("重试").Clicked() {
			retry()
		}
	})
}

// Loading what the pages show.

func (a *app) loadHome() {
	a.homeLoading, a.homeErr = true, ""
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
	a.toast, a.toastAs = msg, "state:"+what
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
		return
	}
	a.playlists[id] = pl
	if a.playlistAt == nil {
		a.playlistAt = map[int64]time.Time{}
	}
	a.playlistAt[id] = time.Now()
	a.playWanted(id)
}
