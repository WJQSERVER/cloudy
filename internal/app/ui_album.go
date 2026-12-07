package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// albumDetail loads an album from NetEase; tests replace it.
var albumDetail = netease.AlbumDetail

// albumData is what the app has of an album.
type albumData struct {
	album   *netease.AlbumProfile
	loading bool
	err     string
	// counts are how many saved it and the like; countsRev counts the
	// listener saving it or not since, for numbers from before to go.
	counts    netease.Counts
	counting  bool
	countsRev int
}

func (a *app) loadAlbum(id int64) {
	d := a.albums[id]
	if d == nil {
		d = &albumData{}
		a.albums[id] = d
	}
	if d.album != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		al, err := albumDetail(id)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = "专辑加载失败"
				return
			}
			d.album = al
		})
	}()
}

func (a *app) albumPage() {
	id := a.route.id
	d := a.albums[id]
	if d.album == nil {
		if !d.loading {
			a.centered(d.err, func() { a.loadAlbum(id) })
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, false, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	a.toolRows(d.album.Songs, false, func() { a.albumHeader(d) })
}

func (a *app) albumHeader(d *albumData) {
	p, al := a.pal, d.album
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
		a.headCover(al.PicURL)
		info := ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8))
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("专辑").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
				if al.Explicit() {
					explicitBadge(p.muted, p.bg, 15)
				}
			})
			ui.Text(al.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.RichText(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(", ")
					}
					// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
					a.link(ar.Name, p.muted, p.text, route{page: pageArtist, id: ar.ID})
				}
				meta := fmt.Sprintf(" · %d 首", len(al.Songs))
				if al.PublishTime > 0 {
					meta = " · " + time.UnixMilli(al.PublishTime).Format("2006-01-02") + meta
				}
				ui.Text(meta)
			}).Style(style.FontSize(13), style.TextColor(p.muted))
			a.introLine("专辑介绍", al.Description, 0)
			buttons, fit := a.headRow(a.pageWidth(), a.pageWidth() < socialWide)
			buttons.Children(func() {
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
					a.playList(al.Songs, false)
				})
				a.savePill(a.albumSaved(al.ID), d.counts.Saved, fit).OnClick(func() {
					a.toggleAlbum(*al)
				})
				a.commentPill(d.counts.Comments, fit)
				a.sharePill("专辑", al.Name, al.URL(), d.counts.Shares, fit)
				// The whole album at once (#86). It says 已下载 once every
				// song it may download is on the disk, and still downloads
				// again one deleted by hand since.
				label, icon, color := "下载", iconDownload, p.text
				switch a.albumDownloadState(al) {
				case albumDownloaded:
					label, icon, color = "已下载", iconCheck, p.muted
				case albumDownloading:
					label = "下载中"
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
				// TODO(mygo 1.0): pillIcon no longer takes a context: give the key to the element it makes with .Key
				b := pillIcon(icon, label, p.hover.Over(p.bg), color)
				b.OnClick(func() {
					a.growFrom("download-confirm", b, 18)
					a.confirmAlbumDownload(al)
				})
			})
		})
	})
}

// albumGrid shows albums as cards, each opening its page.
func (a *app) albumGrid(albums []netease.AlbumProfile) {
	// TODO(mygo 1.0): .Columns(a.columns(156)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Columns(style.Repeat(a.columns(156), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
		for i := range albums {
			// TODO(mygo 1.0): albumCard no longer takes a context: give the key to the element it makes with .Key
			a.albumCard(&albums[i])
		}
	})
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out. It returns the card, for a menu of its own.
func (a *app) albumCard(al *netease.AlbumProfile) ui.Element {
	p := a.pal
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch)).FocusRing(false).Label(al.Name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered()
	var artAt ui.Rect
	card.Children(func() {
		art := ui.Box().Style(style.AspectRatio(1), style.Radius(14))
		artAt = art.Bounds()
		a.landBack(art, al.PicURL)
		lift := style.Transform{}
		if hovered {
			lift = style.Transform{Y: -3}
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			art.Style(style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}))
		} else {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			art.Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}))
		}
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		art.AnimatePose(a.pressedLift(card, lift), motionPress)
		art.Children(func() { a.coverFill(al.PicURL, 400, 14) })
		ui.Text(al.Name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		var meta []string
		if a.route.page != pageArtist {
			meta = append(meta, al.ArtistNames())
		}
		if al.PublishTime > 0 {
			meta = append(meta, time.UnixMilli(al.PublishTime).Format("2006"))
		}
		ui.Row().Style(style.Gap(5), style.Align(style.Center), style.Margin(-6, 0, 0, 0)).Children(func() {
			if al.Explicit() {
				explicitBadge(p.muted, p.bg, 12)
			}
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		})
	})
	card.OnClick(func() {
		a.flyFrom(al.PicURL, artAt, 14)
		a.open(route{page: pageAlbum, id: al.ID})
	})
	return card
}

// How far an album's songs are downloaded, for its 下载 button.
const (
	albumNotDownloaded = iota
	albumDownloading   // the rest wait in the download queue
	albumDownloaded    // every song that may download is on the disk
)

// albumDownloadState says how far the album's songs are downloaded, by the
// index the player keeps (no disk read each frame).
func (a *app) albumDownloadState(al *netease.AlbumProfile) int {
	files, _ := a.dl.files.Load().(map[int64]string)
	may, have, pending := 0, 0, 0
	for i := range al.Songs {
		tr := &al.Songs[i]
		if tr.ProgramID != 0 || !tr.Playable() {
			continue
		}
		may++
		switch {
		case files[tr.ID] != "":
			have++
		case a.downloadPending(tr.ID):
			pending++
		}
	}
	switch {
	case may == 0 || have+pending < may:
		return albumNotDownloaded
	case pending > 0:
		return albumDownloading
	}
	return albumDownloaded
}

// confirmAlbumDownload asks before queueing the album's songs not
// downloaded yet. The album's own cover and name go with songs the album's
// answer left without them, for their tags.
func (a *app) confirmAlbumDownload(al *netease.AlbumProfile) {
	tracks := make([]netease.Track, len(al.Songs))
	copy(tracks, al.Songs)
	for i := range tracks {
		if tracks[i].Album.PicURL == "" {
			tracks[i].Album.PicURL = al.PicURL
		}
		if tracks[i].Album.Name == "" {
			tracks[i].Album.Name = al.Name
		}
		if tracks[i].Album.ID == 0 {
			tracks[i].Album.ID = al.ID
		}
	}
	a.confirmDownload(tracks, al.Name)
}
