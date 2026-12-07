package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// userDetail and userPlaylists load a user and their playlists from
// NetEase, and followedArtists and subscribedPodcasts what the listener
// follows; tests replace them.
var (
	userDetail         = netease.UserDetail
	userPlaylists      = netease.UserPlaylists
	followedArtists    = netease.FollowedArtists
	subscribedPodcasts = netease.SubscribedPodcasts
)

// userData is what the app has of a user: who they are, and the playlists
// they made that anyone may see. Of the listener's own page, it has the
// artists they follow and the podcasts they subscribe to too, which
// NetEase shows no one else.
type userData struct {
	user      *netease.User
	playlists []netease.Playlist
	loading   int // how many of the two are on their way
	err       string

	artists       []netease.ArtistProfile
	podcasts      []netease.Podcast
	artistsShown  bool // whether artists has loaded once
	podcastsShown bool
	subsLoading   int
}

func (a *app) loadUser(id int64) {
	d := a.users[id]
	if d == nil {
		d = &userData{}
		a.users[id] = d
	}
	if a.profile != nil && a.profile.UserID == id {
		a.loadSubscriptions(d)
	}
	if d.user != nil || d.loading > 0 {
		return
	}
	d.loading, d.err = 2, ""
	go func() {
		u, err := userDetail(id)
		a.post(func() {
			d.loading--
			if err != nil {
				d.err = "用户加载失败"
				return
			}
			d.user = u
		})
	}()
	go func() {
		made, saved, err := userPlaylists(id)
		a.post(func() {
			d.loading--
			if err == nil {
				d.playlists = publicPlaylists(made, id)
				// The listener's own, where the sidebar's did not come.
				if a.profile != nil && a.profile.UserID == id && a.mine == nil && a.saved == nil {
					a.mine, a.saved = made, saved
				}
			}
		})
	}()
}

// loadSubscriptions loads the artists the listener follows and the
// podcasts they subscribe to, each time their page shows: they follow and
// subscribe on other pages, and these keep up. What they had shows while
// the lists are on their way.
func (a *app) loadSubscriptions(d *userData) {
	if d.subsLoading > 0 {
		return
	}
	d.subsLoading = 2
	go func() {
		ars, err := followedArtists()
		a.post(func() {
			d.subsLoading--
			if err == nil {
				d.artists, d.artistsShown = ars, true
			}
		})
	}()
	go func() {
		pods, err := subscribedPodcasts()
		a.post(func() {
			d.subsLoading--
			if err == nil {
				d.podcasts, d.podcastsShown = pods, true
			}
		})
	}()
}

// publicPlaylists are the playlists of lists a user made that anyone may
// see: their own, as made lists those they saved too, but not their
// private ones.
func publicPlaylists(lists []netease.Playlist, uid int64) []netease.Playlist {
	var out []netease.Playlist
	for _, pl := range lists {
		if pl.Creator.UserID == uid && pl.Privacy != 10 {
			out = append(out, pl)
		}
	}
	return out
}

func (a *app) userPage() {
	p := a.pal
	id := a.route.id
	d := a.users[id]
	if d.user == nil {
		if d.loading == 0 {
			a.centered(d.err, func() { a.loadUser(id) })
			return
		}
		s := a.pageShimmer()
		a.scrollPage(func() {
			a.playlistHeaderSkeleton(s)
			a.playlistCardsSkeleton(s, a.columns(168), 168, false)
		})
		return
	}
	u := d.user
	own := a.profile != nil && a.profile.UserID == id
	a.scrollPage(func() {
		ui.Row().Style(style.Gap(28), style.Align(style.End)).Children(func() {
			// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(artistPhotoSize), style.Height(artistPhotoSize), style.Radius(artistPhotoSize/2), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
				a.coverFill(u.AvatarURL, 600, artistPhotoSize/2)
			})
			info := ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8))
			a.loadedIn(info, 0)
			info.Children(func() {
				// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("用户").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
				ui.Text(u.Nickname).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%s 关注 · %s 粉丝", count(u.Follows), count(u.Followeds)).Style(style.FontSize(13), style.TextColor(p.muted))
				if a.profile != nil && !own {
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					if b := pillButton(iconComment, "发私信", p.hover, p.text); b.Clicked() {
						a.growFrom("private-messages", b, 14)
						a.openPrivateMessages(&netease.MessageUser{UserID: id, Nickname: u.Nickname, AvatarURL: u.AvatarURL})
					}
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if u.Signature != "" {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(u.Signature).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45), style.Margin(2, 0, 0, 0))
				}
			})
		})
		if own {
			a.minePage(d)
			return
		}
		a.section("创建的歌单")
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case d.loading > 0:
			a.playlistCardsSkeleton(a.pageShimmer(), a.columns(168), 168, false)
		case len(d.playlists) == 0:
			a.empty("暂无公开歌单")
		default:
			// TODO(mygo 1.0): .Columns(a.columns(168)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(168), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range d.playlists {
					// TODO(mygo 1.0): playlistCard no longer takes a context: give the key to the element it makes with .Key
					a.playlistCard(&d.playlists[i])
				}
			})
		}
	})
}

// userRow is a user in a list, opening their page.
func (a *app) userRow(u *netease.User) {
	p := a.pal
	row := ui.ButtonBase().Style(style.Padding(10, 12), style.Gap(14), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(u.Nickname)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(p.hover))
	}
	row.Children(func() {
		a.cover(u.AvatarURL, 120, 48, 24)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(u.Nickname).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if u.Signature != "" {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(u.Signature).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true))
			}
		})
	})
	row.OnClick(func() {
		a.open(route{page: pageUser, id: u.UserID})
	})
}
