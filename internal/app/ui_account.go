package app

import (
	"errors"
	"runtime"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"netease-music-mygo/internal/netease"
)

// loginState is a QR code login under way.
type loginState struct {
	open     bool
	gen      int // counts logins, to stop the polls of closed ones
	key      string
	code     *qr.Code
	status   int // a QR state, or 0 while the code loads
	scanner  string
	avatar   string
	err      string
	finished bool

	// cookie is the other way in, for those with no phone app to scan
	// with: a session cookie pasted from a browser.
	cookie     bool
	cookieText string
	cookieBusy bool
	cookieErr  string
}

// boot signs in with the session in the keychain, if any, then loads the
// home page for whoever is listening.
func (a *app) boot() {
	a.homeLoading = true
	go func() {
		var prof *netease.Profile
		if netease.RestoreSession() {
			prof = accountAtBoot()
		}
		a.post(func() {
			a.signedIn(prof)
		})
	}()
}

// nextLogin ends the login so far: what was asked for it comes to nothing,
// and what it still sends stops.
func (a *app) nextLogin() {
	a.accountGen++
	if a.loginDone != nil {
		close(a.loginDone)
		a.loginDone = nil
	}
}

// loginEnds is closed once another login takes the place of this one.
func (a *app) loginEnds() <-chan struct{} {
	if a.loginDone == nil {
		a.loginDone = make(chan struct{})
	}
	return a.loginDone
}

// signedIn shows what is personal to prof, or to nobody.
func (a *app) signedIn(prof *netease.Profile) {
	a.nextLogin()
	a.privKnown = nil
	a.resetPrivateMessages()
	for _, e := range a.likeEdits {
		if e.timer != nil {
			e.timer.Stop()
		}
	}
	a.likeNext = time.Time{}
	a.trackLayout = trackRowLayout{}
	a.cancelRadioStart()
	a.profile = prof
	a.togetherSignedIn(prof)
	a.mineSidebar = mineSidebar{}
	a.loadMemberships(prof)
	// Playback picks up where it was left, once the session that lets
	// the listener play their songs is back.
	a.restoreSession()
	a.restoreDownloadQueue()
	a.uploadsFor(prof)
	a.mine, a.saved, a.recPlaylists, a.daily, a.liked = nil, nil, nil, nil, nil
	a.likeEdits, a.redCounts, a.playlistAt = nil, nil, nil
	a.orderEdits = nil
	a.likeRevision++
	a.likeBatches = 0
	a.librarySync = librarySync{}
	a.style = styleState{}
	a.radar = radarState{open: a.radar.open}
	a.myAlbums, a.myAlbumsErr, a.myAlbumsBusy = nil, "", false
	a.cloud = cloudState{}
	a.likedPrograms, a.askedPrograms = nil, nil
	// What the listener may play, and follows, changed: load the pages
	// again.
	a.playlists = map[int64]*netease.Playlist{}
	a.loadingPl = map[int64]bool{}
	a.plErr = map[int64]string{}
	a.artists, a.albums, a.users, a.podcasts = map[int64]*artistData{}, map[int64]*albumData{}, map[int64]*userData{}, map[int64]*podcastData{}
	a.podcastTab = &podcastTab{}
	a.searches = map[route]*searchData{}
	a.load(a.route)
	a.loadHome()
	if prof == nil {
		return
	}
	a.refreshLibrary(time.Now())
	a.loadMyAlbums()
}

func (a *app) openLogin() {
	a.closePrivateMessages()
	a.login = loginState{open: true, gen: a.login.gen + 1}
	gen := a.login.gen
	go func() {
		key, err := netease.QRKey()
		var code *qr.Code
		if err == nil {
			code, err = qr.Encode(netease.LoginURL(key), qr.M)
		}
		a.post(func() {
			if gen != a.login.gen {
				return
			}
			if err != nil {
				a.login.err = "无法获取二维码，请检查网络"
				return
			}
			a.login.key, a.login.code, a.login.status = key, code, netease.QRWaiting
			a.pollLogin(gen, key)
		})
	}()
}

// pollLogin asks every two seconds whether the code was scanned, until the
// login ends or the dialog closes.
func (a *app) pollLogin(gen int, key string) {
	go func() {
		for {
			time.Sleep(2 * time.Second)
			code, msg, name, avatar, err := netease.QRCheck(key)
			var prof *netease.Profile
			if code == netease.QRConfirmed {
				netease.SaveSession()
				prof, _ = netease.Account()
			}
			done := make(chan bool, 1)
			a.post(func() {
				l := &a.login
				if gen != l.gen || !l.open {
					done <- true
					return
				}
				switch {
				case err != nil:
					// Try again: the network may come back.
				case code == netease.QRConfirmed:
					l.status, l.finished = code, true
					a.signedIn(prof)
					if prof != nil {
						a.pickUp(prof.UserID)
					}
					a.closeLoginSoon(gen)
				case code == netease.QRExpired || code == netease.QRWaiting || code == netease.QRScanned:
					l.status = code
					if name != "" {
						l.scanner, l.avatar = name, avatar
					}
				default:
					l.err = msg
					if l.err == "" {
						l.err = "登录失败，请稍后再试"
					}
				}
				done <- l.status == netease.QRExpired || l.finished || l.err != ""
			})
			if <-done {
				return
			}
		}
	}()
}

// closeLoginSoon closes the dialog a moment after it showed the welcome.
func (a *app) closeLoginSoon(gen int) {
	go func() {
		time.Sleep(1200 * time.Millisecond)
		a.post(func() {
			if gen == a.login.gen {
				a.login.open = false
			}
		})
	}()
}

func (a *app) signOut() {
	a.login.gen++
	// First, so that what signedIn(nil) loads is nobody's.
	netease.Logout()
	a.signedIn(nil)
}

// askSignOut asks before signing out: next to the listener's own page in the
// account menu, it was easy to press by mistake.
func (a *app) askSignOut() {
	a.signingOut = true
	a.redraw()
}

// signOutDialog asks whether to sign out.
func (a *app) signOutDialog() {
	a.dialog("sign-out", 0.35, &a.signingOut, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(mygostyle.Width(400)).Style(mygostyle.TextColor(ink.text))
		name := ""
		if a.profile != nil {
			name = "“" + a.profile.Nickname + "”"
		}
		dialogHeader(ink, "退出登录", "确定退出网易云账号"+name+"吗？之后需要重新扫码或登录才能使用账号功能。", func() { a.signingOut = false })
		dialogFooter(func() {
			// TODO(mygo 1.0): this handler changes a.signingOut, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
			settingButton(ink, "取消", nil, false, false).AutoFocus().OnClick(func() {
				a.signingOut = false
			})
			// TODO(mygo 1.0): dangerButton no longer takes a context: give the key to the element it makes with .Key
			dangerButton("退出登录", iconSignOut, false).OnClick(func() {
				a.signingOut = false
				a.signOut()
			})
		})
	})
}

// loginDialog shows the QR code to scan with the NetEase app on a phone.
func (a *app) loginDialog() {
	p := a.pal
	l := &a.login
	a.dialog("login", 0.35, &l.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Style(mygostyle.Width(340)).Style(mygostyle.Padding(28, 28, 26, 28)).Style(mygostyle.Gap(6)).AlignItems(mygostyle.Center)
		if l.cookie && !l.finished {
			a.cookieLogin(panel)
			return
		}
		title, sub := "扫码登录", "打开网易云音乐 App，扫一扫登录"
		switch {
		case l.finished:
			title, sub = "登录成功", "欢迎回来，"+a.profileName()
		case l.err != "":
			sub = l.err
		case l.status == netease.QRScanned:
			title, sub = "扫描成功", "请在手机上确认登录"
		case l.status == netease.QRExpired:
			sub = "二维码已失效"
		}
		ui.Text(title).Style(mygostyle.FontSize(20), mygostyle.FontWeight(700))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(sub).Style(mygostyle.FontSize(13), mygostyle.TextColor(p.muted), mygostyle.TextAlign(mygostyle.Center), mygostyle.Margin(0, 0, 14, 0))

		// TODO(mygo 1.0): .Border(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(mygostyle.Width(212), mygostyle.Height(212), mygostyle.Radius(14), mygostyle.Background(mygostyle.RGB(255, 255, 255)), mygostyle.BorderWidth(1), mygostyle.BorderColor(p.hairline)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if l.code != nil {
				code := l.code
				opacity := float32(1)
				if l.status == netease.QRScanned || l.status == netease.QRExpired || l.finished || l.err != "" {
					opacity = 0.12
				}
				ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Opacity(opacity)).
					Draw(func(pt *ui.Painter, r ui.Rect) { drawQR(pt, r, code, 14) })
			} else if l.err == "" {
				// On white whatever the appearance, as the code is.
				s := shimmer{base: mygostyle.RGBA(0, 0, 0, 0.08), sheen: mygostyle.RGBA(0, 0, 0, 0.03)}.in()
				qrSkeleton(s, 14).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0))
			}
			ui.Column().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(10)).Children(func() {
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case l.finished || l.status == netease.QRScanned:
					if bmp := bitmap(a.art.get(netease.Sized(l.avatar, 160), false)); bmp != nil {
						pic := ui.Box().Style(mygostyle.Width(72), mygostyle.Height(72), mygostyle.Radius(36), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: -4, Color: mygostyle.RGBA(0, 0, 0, 0.3)}))
						in := artIn(pic, bmp)
						pic.Children(func() { artImage(bmp, 36, in) })
					}
					if l.scanner != "" {
						ui.Text(l.scanner).Style(mygostyle.FontSize(14), mygostyle.FontWeight(600), mygostyle.TextColor(mygostyle.Hex("#1d1d1f")))
					}
				case l.status == netease.QRExpired || l.err != "":
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					pillButton(iconRefresh, "刷新二维码", p.accent, p.onAccent).OnClick(func() {
						a.openLogin()
					})
				}
			})
		})
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("登录后，每日推荐与歌单将根据你的口味生成").Style(mygostyle.FontSize(11.5), mygostyle.TextColor(p.faint), mygostyle.Margin(16, 0, 0, 0))
		// TODO(mygo 1.0): textLink no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if !l.finished && textLink("没有手机 App？使用 Cookie 登录", p.muted).Clicked() {
			l.cookie, l.cookieErr = true, ""
		}
	})
}

// cookieLogin is the other face of the login dialog: a field for the
// MUSIC_U cookie of a browser signed in at music.163.com.
func (a *app) cookieLogin(panel ui.Element) {
	p := a.pal
	l := &a.login
	panel.AlignItems(mygostyle.Stretch)
	ui.Text("Cookie 登录").Style(mygostyle.FontSize(20), mygostyle.FontWeight(700), mygostyle.TextAlign(mygostyle.Center))
	// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("在浏览器登录 music.163.com，从开发者工具复制 Cookie 里的 MUSIC_U，粘贴到下面").
		Style(mygostyle.FontSize(12.5), mygostyle.TextColor(p.muted), mygostyle.LineHeight(1.45), mygostyle.TextAlign(mygostyle.Center), mygostyle.Margin(0, 0, 12, 0))
	// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep l.cookieText in a *ui.Signal and pass it
	in := ui.TextInput(&l.cookieText).Placeholder("MUSIC_U=… 或整段 Cookie").
		Password(true).Key("cookie").Label("Cookie").
		Style(mygostyle.FontSize(13)).AutoFocus().Disabled(l.cookieBusy)
	in.OnSubmit(func() {
		a.importCookie()
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if l.cookieErr != "" {
		ui.Text(l.cookieErr).Style(mygostyle.FontSize(12), mygostyle.TextColor(dangerColor), mygostyle.LineHeight(1.4), mygostyle.Margin(4, 0, 0, 0))
	}
	// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("Cookie 等同于账号密码，不要发给任何人。Cloudy 只把它存在本机的系统凭据里").
		Style(mygostyle.FontSize(11.5), mygostyle.TextColor(p.faint), mygostyle.LineHeight(1.45), mygostyle.Margin(8, 0, 0, 0))
	ui.Row().Style(mygostyle.Gap(10), mygostyle.Align(mygostyle.Center), mygostyle.Margin(16, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): this handler changes l.cookie, l.cookieErr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		// TODO(mygo 1.0): textLink no longer takes a context: give the key to the element it makes with .Key
		textLink("返回扫码登录", p.muted).OnClick(func() {
			l.cookie, l.cookieErr = false, ""
		})
		ui.Box().Style(mygostyle.Grow(1))
		label := "登录"
		if l.cookieBusy {
			label = "正在验证…"
		}
		// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
		primaryButton(label, nil, p, l.cookieBusy || strings.TrimSpace(l.cookieText) == "").OnClick(func() {
			a.importCookie()
		})
	})
}

// importCookie signs in with the cookie in the login dialog, off the frame.
func (a *app) importCookie() {
	l := &a.login
	if l.cookieBusy || strings.TrimSpace(l.cookieText) == "" {
		return
	}
	l.cookieBusy, l.cookieErr = true, ""
	gen, text := l.gen, l.cookieText
	go func() {
		prof, err := netease.ImportCookie(text)
		a.post(func() {
			l := &a.login
			if gen != l.gen {
				return
			}
			l.cookieBusy = false
			switch {
			case errors.Is(err, netease.ErrBadCookie):
				l.cookieErr = "Cookie 无效或已过期，请重新复制 MUSIC_U"
			case prof == nil:
				l.cookieErr = "无法验证 Cookie，请检查网络"
			default:
				// Signed in, even if the keychain would not keep the session:
				// then it lasts until the app quits.
				l.cookieText, l.finished = "", true
				l.scanner, l.avatar = prof.Nickname, prof.AvatarURL
				a.signedIn(prof)
				a.pickUp(prof.UserID)
				a.closeLoginSoon(gen)
			}
		})
	}()
}

// textLink is a line of small words that does something when clicked,
// underlined under the pointer.
func textLink(label string, fg mygostyle.Color) ui.Element {
	b := ui.ButtonBase().Style(mygostyle.Padding(4, 2)).FocusRing(false).Label(label)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	underline := b.Hovered()
	b.Children(func() {
		t := ui.Text(label).Style(mygostyle.FontSize(12), mygostyle.TextColor(fg))
		if underline {
			// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(…) in the element's Style, given a signal or a function of the state
			t.Underline()
		}
	})
	return b
}

// drawQR draws a QR code in r, as crisp squares on white, inside a quiet
// zone of pad.
func drawQR(p *ui.Painter, r ui.Rect, code *qr.Code, pad float32) {
	n := code.Size
	cell := (min(r.W, r.H) - 2*pad) / float32(n)
	x0 := r.X + (r.W-cell*float32(n))/2
	y0 := r.Y + (r.H-cell*float32(n))/2
	ink := mygostyle.Hex("#141416")
	for y := range n {
		for x := range n {
			if code.Black(x, y) {
				// A hair larger, so neighbors join without seams.
				p.Fill(ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: cell + 0.3, H: cell + 0.3}, ink, 0)
			}
		}
	}
}

func (a *app) profileName() string {
	if a.profile == nil {
		return ""
	}
	return a.profile.Nickname
}

// accountRow sits at the foot of the sidebar: who is signed in, with a
// dropdown to open their page or the settings or sign out, or a way to
// sign in.
func (a *app) accountRow() {
	p := a.pal
	b := ui.ButtonBase().Key("account").Style(mygostyle.Height(40), mygostyle.Padding(0, 8, 0, 8), mygostyle.Gap(10), mygostyle.Radius(8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Start)).FocusRing(false)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.profile == nil {
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Style(mygostyle.Background(p.hover))
		}
		a.accountOpen = false
		b.Label("登录").Children(func() {
			// TODO(mygo 1.0): .Background(p.press) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(mygostyle.Width(26), mygostyle.Height(26), mygostyle.Radius(13), mygostyle.Background(p.press), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconUser).Style(mygostyle.Width(14), mygostyle.Height(14), mygostyle.TextColor(p.muted))
			})
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("登录网易云音乐").Style(mygostyle.FontSize(13), mygostyle.FontWeight(500), mygostyle.TextColor(p.muted))
		})
		b.OnClick(func() {
			a.openLogin()
		})
		return
	}
	prof := a.profile
	k := a.accountMenuK(b)
	// While the menu shows, it has taken the row in as its last row, drawn
	// over it: the row itself keeps no hover under the glass.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && k <= accountGone {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(mygostyle.Background(p.hover))
	}
	b.Label(prof.Nickname).Expanded(a.accountOpen).Children(func() { a.accountRowContent(prof) })
	// TODO(mygo 1.0): this handler changes a.accountOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.accountOpen = !a.accountOpen
	})
	a.accountMenu(b, k)
}

// accountRowContent is what the account row shows: the listener's avatar
// and name, and that it opens a menu.
func (a *app) accountRowContent(prof *netease.Profile) {
	p := a.pal
	a.avatar(prof.AvatarURL, 26, p.press)
	ui.Text(prof.Nickname).Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.SingleLine(true), mygostyle.Shrink(1), mygostyle.MinWidth(0))
	if len(a.vip) > 0 {
		memberTag(a.vip[0], true)
	}
	ui.Box().Style(mygostyle.Grow(1))
	// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Icon(iconUpDown).Style(mygostyle.Width(13), mygostyle.Height(13), mygostyle.TextColor(p.faint))
}

// accountItems are the rows of the account menu: the listener's own page,
// their messages and the settings, then signing out. Only an open menu
// takes clicks, not one going away.
func (a *app) accountItems(open bool) {
	pop := popoverColors(a.pal.dark)
	shortcut := "Ctrl+,"
	if runtime.GOOS == "darwin" {
		shortcut = "⌘,"
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if a.menuItem(iconUser, "我的主页", "").AutoFocus().Clicked() && open {
		a.accountOpen = false
		a.open(route{page: pageUser, id: a.profile.UserID})
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if row := a.menuItem(iconComment, "私信", ""); row.Clicked() && open {
		a.growFrom("private-messages", row, 14)
		a.openPrivateMessages(nil)
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if row := a.menuItem(iconSettings, "设置…", shortcut); row.Clicked() && open {
		a.growFrom("settings", row, 14)
		a.accountOpen = false
		a.openSettings()
	}
	// TODO(mygo 1.0): .Background(pop.edge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key("account-line").Style(mygostyle.Height(0.5), mygostyle.Margin(4, 8), mygostyle.Background(pop.edge))
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if row := a.menuItem(iconSignOut, "退出登录…", ""); row.Clicked() && open {
		a.growFrom("sign-out", row, 14)
		a.accountOpen = false
		a.askSignOut()
	}
}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).Style(mygostyle.Height(30), mygostyle.Padding(0, 8, 0, 8), mygostyle.Gap(9), mygostyle.Radius(14), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Start)).FocusRing(false)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() || b.FocusVisible() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(mygostyle.Background(p.press))
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon).Style(mygostyle.Width(15), mygostyle.Height(15), mygostyle.TextColor(p.muted))
		ui.Text(label).Style(mygostyle.FontSize(13), mygostyle.Grow(1))
		if shortcut != "" {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(shortcut).Style(mygostyle.FontSize(12), mygostyle.TextColor(p.faint))
		}
	})
	return b
}

// myPlaylists lists the listener's playlists under a header that opens
// and closes them: those they made, if mine, with a button to make one
// and a menu to rename them, or else with a menu to unsave them.
func (a *app) myPlaylists(title string, lists []netease.Playlist, mine bool, collapsed *bool) {
	if len(lists) == 0 {
		if mine {
			a.mineSidebar.drag = 0
		}
		return
	}
	p := a.pal
	ui.Row().Key(title).Style(mygostyle.Align(mygostyle.Center), mygostyle.Margin(18, 0, 6, 0)).Children(func() {
		b := ui.ButtonBase().Key("toggle").Style(mygostyle.Grow(1), mygostyle.Height(28), mygostyle.Padding(0, 10, 0, 10), mygostyle.Gap(6), mygostyle.Radius(8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Start)).Role(ui.RoleDisclosure).Label(title)
		// TODO(mygo 1.0): this handler changes *collapsed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			*collapsed = !*collapsed
		})
		a.contextMenu(b, false, func() [][]menuAction { return a.sideMenu(title) }, nil)
		b.Expanded(!*collapsed)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Style(mygostyle.Background(p.hover))
		}
		b.Children(func() {
			// TODO(mygo 1.0): .FontSize(a.side().title) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(mygostyle.FontSize(a.side().title), mygostyle.FontWeight(600), mygostyle.TextColor(p.faint), mygostyle.Grow(1))
			turn := float32(0)
			if *collapsed {
				turn = -90
			}
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			ui.Icon(iconDown).Style(mygostyle.Width(12), mygostyle.Height(12), mygostyle.TextColor(p.faint)).Style(mygostyle.Rotate(b.AnimateTo("turn", turn, motionFast)))
		})
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if mine && iconButton(iconPlus, 13, p.faint, "新建歌单").Style(mygostyle.Width(26), mygostyle.Height(26), mygostyle.Radius(8)).Clicked() {
			a.newPlaylist(nil)
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if *collapsed {
		if mine {
			a.mineSidebar.drag = 0
		}
	} else {
		rows := ui.Column().Key(title + "-rows").Style(mygostyle.Gap(sidePlaylistGap))
		if a.motion > motionOff {
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
			// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
			rows.Style(appear(motionPane, false, &motion{Collapse: true}, &motion{Collapse: true})...)
		}
		rows.Children(func() {
			if mine {
				a.minePlaylistRows(rows, lists)
				return
			}
			shown := a.sideShown(len(lists))
			a.playlistRows(lists[:shown], false)
			if shown < len(lists) {
				a.sideMore(len(lists), mineSaved)
			}
		})
	}
}

// playlistRows lists playlists in the sidebar.
func (a *app) playlistRows(lists []netease.Playlist, mine bool) {
	for i := range lists {
		a.playlistRow(&lists[i], mine, false)
	}
}

func (a *app) playlistRow(pl *netease.Playlist, mine, sortable bool) {
	if !sortable {
		a.playlistButton(pl, mine, false)
		return
	}
	// TODO(mygo 1.0): .Height(a.side().row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key(pl.ID).Style(mygostyle.Height(a.side().row)).Children(func() {
		a.minePlaylistGrip(pl, a.playlistButton(pl, mine, true))
	})
}

// playlistButton is a playlist's row in the sidebar, room kept at its end
// for the grip of one that can be dragged (sortable).
func (a *app) playlistButton(pl *netease.Playlist, mine, sortable bool) ui.Element {
	p := a.pal
	selected := a.route.page == pagePlaylist && a.route.id == pl.ID && !a.nowPlaying
	d := a.side()
	// TODO(mygo 1.0): .Height(d.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(pl.ID).Style(mygostyle.Height(d.row), mygostyle.Radius(8)).FocusRing(false).Label(pl.Name)
	bg := mygostyle.Transparent
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if (b.Hovered() || a.menuHeld(b)) && !selected {
		bg = p.hover
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(mygostyle.Background(b.AnimateColor("bg", bg, motionHover)))
	a.navRowContent(b, selected, 8, func() {
		a.cover(pl.Cover(), 96, d.cover, d.coverRadius)
		// TODO(mygo 1.0): .FontSize(d.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		label := ui.Text(pl.Name).Style(mygostyle.FontSize(d.text), mygostyle.TextColor(p.text), mygostyle.SingleLine(true), mygostyle.Shrink(1), mygostyle.MinWidth(0))
		if selected {
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			label.Style(mygostyle.FontWeight(600))
		}
		if sortable {
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			label.Style(mygostyle.Margin(0, 12, 0, 0))
		}
	})
	switch {
	case mine && pl.SpecialType != 5:
		a.contextMenu(b, false, func() [][]menuAction { return a.playlistMenu(pl) }, a.playlistDetailsHead(pl))
	case !mine:
		a.contextMenu(b, false, func() [][]menuAction {
			return [][]menuAction{{{label: "取消收藏", icon: iconX, do: func() { a.toggleSaved(*pl) }}, a.shareAction(pl)}}
		}, a.playlistDetailsHead(pl))
	}
	b.OnClick(func() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	})
	return b
}

// bootRetries is how long, and how often, the session in the keychain is
// tried again while NetEase cannot be reached: started at login, the app
// opens before the network is up, and a first failed try showed the
// listener signed out at every boot. Tests shorten it.
var bootRetries = struct {
	every time.Duration
	tries int
}{3 * time.Second, 40}

// accountAtBoot returns who the session restored belongs to, asking again
// while the network is not up yet, or nil once NetEase says the session
// has expired (forgetting it then) or still cannot be reached after
// bootRetries. Only an answer from NetEase signs the listener out.
func accountAtBoot() *netease.Profile {
	for try := 0; ; try++ {
		p, err := accountOf()
		switch {
		case err == nil && p == nil:
			netease.ClearSession() // expired
			return nil
		case err == nil:
			return p
		case try+1 >= bootRetries.tries:
			return nil
		}
		time.Sleep(bootRetries.every)
	}
}

// accountOf is netease.Account; tests replace it.
var accountOf = netease.Account
