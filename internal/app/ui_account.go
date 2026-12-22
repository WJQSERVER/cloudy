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
	open     *ui.Signal[bool]
	rev      *ui.Signal[int] // counts the poll's answers, which the dialog body follows
	gen      int             // counts logins, to stop the polls of closed ones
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
	cookieUI   *ui.Signal[bool] // the face shown, which the dialog follows
	cookieText string
	cookieSig  *ui.Signal[string] // the field's text, which it follows
	cookieBusy *ui.Signal[bool]
	cookieErr  *ui.Signal[string]
}

// bump counts one more answer of the poll, or the code arriving, which
// the dialog body follows: the fields it reads are plain, made once.
func (l *loginState) bump() {
	if l.rev == nil {
		l.rev = ui.NewSignal(0)
	}
	l.rev.Set(l.rev.Peek() + 1)
}

// cookieFace is whether the cookie way in shows, as the dialog follows it:
// cookie is kept in step for the code reading it as a value.
func (l *loginState) cookieFace() *ui.Signal[bool] {
	if l.cookieUI == nil {
		l.cookieUI = ui.NewSignal(l.cookie)
	}
	return l.cookieUI
}

// showCookie turns the dialog to the cookie way in, or back to the QR code.
func (l *loginState) showCookie(on bool) {
	l.cookie = on
	l.cookieFace().Set(on)
}

// cookieInput is the cookie field's text as a signal, the field following
// it; cookieText keeps it too, for what reads it outside the view.
func (l *loginState) cookieInput() *ui.Signal[string] {
	if l.cookieSig == nil {
		l.cookieSig = ui.NewSignal(l.cookieText)
		ui.Watch(l.cookieSig.Get, func(text, _ string) { l.cookieText = text })
	}
	return l.cookieSig
}

// cookieAsking is whether the cookie is being verified, and what went wrong
// with the last one: signals, as the dialog follows them.
func (l *loginState) cookieAsking() (*ui.Signal[bool], *ui.Signal[string]) {
	if l.cookieBusy == nil {
		l.cookieBusy = ui.NewSignal(false)
	}
	if l.cookieErr == nil {
		l.cookieErr = ui.NewSignal("")
	}
	return l.cookieBusy, l.cookieErr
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
	// Who listens changed: the sidebar's account row follows it, as
	// it was made again each frame before 1.0.
	if a.profileRev == nil {
		a.profileRev = ui.NewSignal(0)
	}
	a.profileRev.Set(a.profileRev.Peek() + 1)
	a.togetherSignedIn(prof)
	// The state structs reset below keep their revision signals: views
	// subscribed to the ones a reset replaced followed nothing, as
	// radar's open is kept for this reason.
	a.mineSidebar = mineSidebar{rev: a.mineSidebar.rev}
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
	a.listRev.Set(a.listRev.Get() + 1)
	a.likeBatches = 0
	a.librarySync = librarySync{}
	a.style = styleState{rev: a.style.rev}
	a.radar = radarState{open: a.radar.open}
	a.myAlbums, a.myAlbumsErr, a.myAlbumsBusy = nil, "", false
	a.cloud = cloudState{pageData: pageData{rev: a.cloud.rev}}
	a.likedPrograms, a.askedPrograms = nil, nil
	a.privAsked = nil
	// The hearts show the account's state from now, not the one before
	// it seeded them with.
	a.syncLikeSignals()
	// What the listener may play, and follows, changed: load the pages
	// again.
	a.playlists = map[int64]*netease.Playlist{}
	a.loadingPl = map[int64]bool{}
	a.plErr = map[int64]string{}
	// Held covers and their bookkeeping were keyed by the account
	// before: left, they would only ever be orphaned entries
	// pinning their artworks past the cache's eviction.
	a.heldArt, a.heldArtURL, a.heldArtAt, a.shownOnce, a.artFadeOnce = nil, nil, nil, nil, nil
	a.artists, a.albums, a.users, a.podcasts = map[int64]*artistData{}, map[int64]*albumData{}, map[int64]*userData{}, map[int64]*podcastData{}
	a.podcastTab = &podcastTab{pageData: pageData{rev: a.podcastTab.rev}}
	a.searches = map[route]*searchData{}
	a.load(a.route.Get())
	a.loadHome()
	if prof == nil {
		return
	}
	a.refreshLibrary(time.Now())
	a.loadMyAlbums()
}

func (a *app) openLogin() {
	a.closePrivateMessages()
	// The dialog subscribed to this signal when it was made: keep
	// it, and open it, rather than replacing it with a fresh one.
	open := a.login.open
	if open == nil {
		open = ui.NewSignal(true)
	} else {
		open.Set(true)
	}
	rev := a.login.rev
	if rev == nil {
		rev = ui.NewSignal(0)
	}
	a.login = loginState{open: open, rev: rev, gen: a.login.gen + 1}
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
				a.login.bump()
				return
			}
			a.login.key, a.login.code, a.login.status = key, code, netease.QRWaiting
			a.login.bump()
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
				if gen != l.gen || !l.open.Get() {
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
				l.bump()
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
				a.login.open.Set(false)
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
	a.signingOut.Set(true)
	a.redraw()
}

// signOutDialog asks whether to sign out.
func (a *app) signOutDialog() {
	if a.signingOut == nil {
		a.signingOut = ui.NewSignal(false)
	}
	a.dialog("sign-out", 0.35, a.signingOut, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(mygostyle.Width(400)).Style(mygostyle.TextColor(ink.text))
		name := ""
		if a.profile != nil {
			name = "“" + a.profile.Nickname + "”"
		}
		dialogHeader(ink, "退出登录", "确定退出网易云账号"+name+"吗？之后需要重新扫码或登录才能使用账号功能。", func() { a.signingOut.Set(false) })
		dialogFooter(func() {
			// TODO(mygo 1.0): this handler changes a.signingOut, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
			settingButton(ink, "取消", nil, false, false).AutoFocus().OnClick(func() {
				a.signingOut.Set(false)
			})
			// TODO(mygo 1.0): dangerButton no longer takes a context: give the key to the element it makes with .Key
			dangerButton("退出登录", iconSignOut, false).OnClick(func() {
				a.signingOut.Set(false)
				a.signOut()
			})
		})
	})
}

// loginDialog shows the QR code to scan with the NetEase app on a phone.
func (a *app) loginDialog() {
	l := &a.login
	if l.open == nil {
		l.open = ui.NewSignal(false)
	}
	a.dialog("login", 0.35, l.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Style(mygostyle.Width(340), mygostyle.Padding(28, 28, 26, 28), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center))
		ui.Show(func() bool { return l.cookieFace().Get() && !l.finished }, func() {
			a.cookieLogin(panel)
		}, func() {
			// Made again on each answer of the poll: what follows
			// is read fresh then, where the branch alone repainted
			// the first answer forever (scanned never showed, an
			// expired code never offered to refresh). The scanner's
			// avatar key is in the key, so only its arrival remakes
			// the face, not every picture anywhere.
			if l.rev == nil {
				l.rev = ui.NewSignal(0)
			}
			ui.DynamicOn(func() loginKey {
				art := 0
				if l.avatar != "" {
					art = a.art.keyAt(netease.Sized(l.avatar, 160)).Get()
				}
				return loginKey{l.rev.Get(), art}
			}, func(loginKey) { a.loginQR(panel) })
		})
	})
}

// loginKey is what the QR login dialog is made of: the poll's answers
// and the pictures arrived.
type loginKey struct {
	rev, art int
}

// loginQR is the QR code face of the login dialog, made again on each
// answer of the poll (loginDialog).
func (a *app) loginQR(panel ui.Element) {
	p := a.pal
	l := &a.login
	{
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
						pic.Children(func() { artImage(bmp, 36) })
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
		if !l.finished {
			textLink("没有手机 App？使用 Cookie 登录", p.muted).OnClick(func() {
				l.showCookie(true)
			})
		}
	}
}

// cookieLogin is the other face of the login dialog: a field for the
// MUSIC_U cookie of a browser signed in at music.163.com.
func (a *app) cookieLogin(panel ui.Element) {
	p := a.pal
	l := &a.login
	busy, cookieErr := l.cookieAsking()
	panel.Style(mygostyle.Align(mygostyle.Stretch))
	ui.Text("Cookie 登录").Style(mygostyle.FontSize(20), mygostyle.FontWeight(700), mygostyle.TextAlign(mygostyle.Center))
	// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("在浏览器登录 music.163.com，从开发者工具复制 Cookie 里的 MUSIC_U，粘贴到下面").
		Style(mygostyle.FontSize(12.5), mygostyle.TextColor(p.muted), mygostyle.LineHeight(1.45), mygostyle.TextAlign(mygostyle.Center), mygostyle.Margin(0, 0, 12, 0))
	ui.TextInput(l.cookieInput()).Placeholder("MUSIC_U=… 或整段 Cookie").
		Password(true).OnSubmit(func() {
		a.importCookie()
	}).Key("cookie").Label("Cookie").
		Style(mygostyle.FontSize(13)).AutoFocus().Disabled(busy.Get)
	ui.Show(func() bool { return cookieErr.Get() != "" }, func() {
		ui.Text(cookieErr).Style(mygostyle.FontSize(12), mygostyle.TextColor(dangerColor), mygostyle.LineHeight(1.4), mygostyle.Margin(4, 0, 0, 0))
	})
	// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("Cookie 等同于账号密码，不要发给任何人。Cloudy 只把它存在本机的系统凭据里").
		Style(mygostyle.FontSize(11.5), mygostyle.TextColor(p.faint), mygostyle.LineHeight(1.45), mygostyle.Margin(8, 0, 0, 0))
	ui.Row().Style(mygostyle.Gap(10), mygostyle.Align(mygostyle.Center), mygostyle.Margin(16, 0, 0, 0)).Children(func() {
		textLink("返回扫码登录", p.muted).OnClick(func() {
			l.showCookie(false)
		})
		ui.Box().Style(mygostyle.Grow(1))
		primaryButton("登录", nil, p, busy.Peek() || strings.TrimSpace(l.cookieText) == "").Disabled(func() bool {
			return busy.Get() || strings.TrimSpace(l.cookieText) == ""
		}).OnClick(func() {
			a.importCookie()
		})
	})
}

// importCookie signs in with the cookie in the login dialog, off the frame.
func (a *app) importCookie() {
	l := &a.login
	busy, cookieErr := l.cookieAsking()
	if busy.Peek() || strings.TrimSpace(l.cookieText) == "" {
		return
	}
	busy.Set(true)
	cookieErr.Set("")
	gen, text := l.gen, l.cookieText
	go func() {
		prof, err := netease.ImportCookie(text)
		a.post(func() {
			l := &a.login
			if gen != l.gen {
				return
			}
			busy, cookieErr := l.cookieAsking()
			busy.Set(false)
			switch {
			case errors.Is(err, netease.ErrBadCookie):
				cookieErr.Set("Cookie 无效或已过期，请重新复制 MUSIC_U")
			case prof == nil:
				cookieErr.Set("无法验证 Cookie，请检查网络")
			default:
				// Signed in, even if the keychain would not keep the session:
				// then it lasts until the app quits.
				l.cookieText, l.finished = "", true
				if l.cookieSig != nil {
					l.cookieSig.Set("")
				}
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
	b.Children(func() {
		ui.Text(label).Style(mygostyle.FontSize(12), mygostyle.TextColor(fg), mygostyle.Hover(mygostyle.Underline(true)))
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
		b.Style(mygostyle.Hover(mygostyle.Background(p.hover)))
		a.accountOpen.Set(false)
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
	b.Style(mygostyle.Dynamic(func() mygostyle.Attr {
		if k.Get() > accountGone {
			return mygostyle.Attr{}
		}
		return mygostyle.Hover(mygostyle.Background(p.hover))
	}))
	b.Label(prof.Nickname).Expanded(a.accountOpen.Get()).Children(func() { a.accountRowContent(prof) })
	b.OnClick(func() {
		a.accountOpen.Set(!a.accountOpen.Get())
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
	a.menuItem(iconUser, "我的主页", "").AutoFocus().OnClick(func() {
		if !open {
			return
		}
		a.accountOpen.Set(false)
		a.open(route{page: pageUser, id: a.profile.UserID})
	})
	row := a.menuItem(iconComment, "私信", "")
	row.OnClick(func() {
		if !open {
			return
		}
		a.growFrom("private-messages", row, 14)
		a.openPrivateMessages(nil)
	})
	set := a.menuItem(iconSettings, "设置…", shortcut)
	set.OnClick(func() {
		if !open {
			return
		}
		a.growFrom("settings", set, 14)
		a.accountOpen.Set(false)
		a.openSettings()
	})
	ui.Box().Key("account-line").Style(mygostyle.Height(0.5), mygostyle.Margin(4, 8), mygostyle.Background(pop.edge))
	out := a.menuItem(iconSignOut, "退出登录…", "")
	out.OnClick(func() {
		if !open {
			return
		}
		a.growFrom("sign-out", out, 14)
		a.accountOpen.Set(false)
		a.askSignOut()
	})
}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).Style(mygostyle.Height(30), mygostyle.Padding(0, 8, 0, 8), mygostyle.Gap(9), mygostyle.Radius(14), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Start),
		mygostyle.Hover(mygostyle.Background(p.press)), mygostyle.FocusVisible(mygostyle.Background(p.press))).FocusRing(false)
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
	// Whether the lists are folded, followed as a signal; collapsed keeps
	// it for what reads it outside.
	folded := ui.NewSignal(*collapsed)
	ui.Watch(folded.Get, func(v, _ bool) { *collapsed = v })
	ui.Watch(folded.Get, func(v, _ bool) {
		if v && mine {
			a.mineSidebar.drag = 0
		}
	})
	turn := ui.AnimateTo(func() float32 {
		if folded.Get() {
			return -90
		}
		return 0
	}, motionFast)
	ui.Row().Key(title).Style(mygostyle.Align(mygostyle.Center), mygostyle.Margin(18, 0, 6, 0)).Children(func() {
		b := ui.ButtonBase().Key("toggle").Style(mygostyle.Grow(1), mygostyle.Height(28), mygostyle.Padding(0, 10, 0, 10), mygostyle.Gap(6), mygostyle.Radius(8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Start),
			mygostyle.Hover(mygostyle.Background(p.hover))).Role(ui.RoleDisclosure).Label(title)
		b.OnClick(func() {
			folded.Set(!folded.Get())
		})
		a.contextMenu(b, false, func() [][]menuAction { return a.sideMenu(title) }, nil)
		b.Expanded(func() bool { return !folded.Get() })
		b.Children(func() {
			ui.Text(title).Style(mygostyle.FontSize(a.side().title), mygostyle.FontWeight(600), mygostyle.TextColor(p.faint), mygostyle.Grow(1))
			ui.Icon(iconDown).Style(mygostyle.Width(12), mygostyle.Height(12), mygostyle.TextColor(p.faint)).Style(mygostyle.Rotate(turn.Get))
		})
		if mine {
			iconButton(iconPlus, 13, p.faint, "新建歌单").Style(mygostyle.Width(26), mygostyle.Height(26), mygostyle.Radius(8)).OnClick(func() {
				a.newPlaylist(nil)
			})
		}
	})
	ui.Show(func() bool { return !folded.Get() }, func() {
		rows := ui.Column().Key(title + "-rows").Style(mygostyle.Gap(sidePlaylistGap))
		if a.motion > motionOff {
			rows.Style(appear(motionPane, false, &motion{Collapse: true}, &motion{Collapse: true})...)
		}
		rows.Children(func() {
			// Made again as the names or the order change, and as the
			// section itself changes (expanding, dragging).
			ui.DynamicOn(a.settingsRevision().Get, func(int) {
				ui.DynamicOn(a.mineSidebar.revSignal().Get, func(int) {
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
			})
		})
	})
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
	selected := func() bool {
		return a.route.Get().page == pagePlaylist && a.route.Get().id == pl.ID && !a.nowPlaying.Get()
	}
	d := a.side()
	// TODO(mygo 1.0): .Height(d.row) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(pl.ID).Style(mygostyle.Height(d.row), mygostyle.Radius(8)).FocusRing(false).Label(pl.Name)
	b.Style(mygostyle.When(func() bool { return !selected() }, mygostyle.Hover(mygostyle.Background(p.hover))))
	b.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
	a.navRowContent(b, selected, 8, func() {
		a.cover(pl.Cover(), 96, d.cover, d.coverRadius)
		// TODO(mygo 1.0): .FontSize(d.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		label := ui.Text(pl.Name).Style(mygostyle.FontSize(d.text), mygostyle.TextColor(p.text), mygostyle.SingleLine(true), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.FontWeight(func() mygostyle.Weight {
			if selected() {
				return 600
			}
			return 500
		}))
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
