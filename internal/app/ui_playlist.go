package app

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// plView is how a list of songs is looked at: what it is searched for and how
// it is sorted, for as long as its page stays open.
// newPlView is a playlist view with the signals it follows.
func newPlView() plView {
	return plView{query: ui.NewSignal(""), sort: ui.NewSignal(0), album: ui.NewSignal("")}
}

type plView struct {
	route route
	// The search, the order and the album chosen, which the page follows as
	// they change.
	query *ui.Signal[string]
	sort  *ui.Signal[int]
	// What these gave last, sorting and searching a thousand songs being more
	// than a frame should do each time.
	of      *netease.Track
	n       int
	asked   string
	sorted  int
	tracks  []netease.Track
	matched bool
	whole   []netease.Track    // the list searched, whose songs tracks are
	album   *ui.Signal[string] // the album chosen in the album index, by albumKey: only its songs show
	only    string             // the album the songs shown were kept to
	// groups are the albums the songs shown fall in, sorted by album; all,
	// those of every song matched, for the album index.
	groups, all []albumGroup
	// The album index: whether it is open, and what it is searched for.
	indexOpen  bool
	indexQuery string
	// backRow is the row the albums showed at the top as one opened, to go
	// back to (ui_album_open.go).
	backRow int
	// move is an album to open or close as the list builds next.
	move *albumMove
}

// albumGroup is an album's songs, together in a list sorted by album: from
// start, n of them.
type albumGroup struct {
	key                 string // albumKey of its songs
	name, artist, cover string
	id                  int64 // the album's, when NetEase knows it
	artistID            int64 // the artist's, for a group of an artist's songs
	start, n            int
	length              time.Duration
}

// Where 按歌手 and 按专辑 are among plSorts: those whose songs show under
// a title for each artist or album.
const (
	sortArtist = 2
	sortAlbum  = 4
)

// artistGroups finds the artists of tracks, sorted by their first artist.
func artistGroups(tracks []netease.Track) []albumGroup {
	var groups []albumGroup
	albums := map[string]bool{}
	for i := range tracks {
		t := &tracks[i]
		name := firstArtist(t)
		if n := len(groups); n > 0 && groups[n-1].name == name {
			g := &groups[n-1]
			g.n++
			g.length += t.Length()
			if g.cover == "" {
				g.cover = t.Album.PicURL
			}
			albums[albumKey(t)] = true
			g.artist = fmt.Sprintf("%d 张专辑", len(albums))
			continue
		}
		clear(albums)
		albums[albumKey(t)] = true
		var id int64
		if len(t.Artists) > 0 {
			id = t.Artists[0].ID
		}
		if name == "" {
			name = "未知歌手"
		}
		groups = append(groups, albumGroup{key: "artist\x1f" + name, name: name, artist: "1 张专辑", cover: t.Album.PicURL,
			artistID: id, start: i, n: 1, length: t.Length()})
	}
	return groups
}

// How a list of songs can be sorted.
var plSorts = []string{"默认排序", "按歌名", "按歌手", "按时长", "按专辑"}

// albumArtist tells apart albums of one name that NetEase does not know,
// as files of the listener's: by their artist, as albumLead names it, in
// any case. NetEase's own albums are told apart by their ID, and keep
// their songs of several artists together.
func albumArtist(t *netease.Track) string {
	if t.Album.ID != 0 {
		return ""
	}
	return strings.ToLower(albumLead(t))
}

// albumLead is the artist of t's album: its file's album artist, or else
// the first of the artists its song names. A file names them all in one,
// "Lil Tjay / Polo G" or "Lil Tjay feat. Polo G": the songs of one album
// with guests were albums of their own (#347).
func albumLead(t *netease.Track) string {
	if a := strings.TrimSpace(t.Album.TagArtist); a != "" {
		return a
	}
	if t.LocalPath != "" && len(t.Artists) > 0 && t.Artists[0].ID == 0 {
		// Named by its tags, not by NetEase, whose artists come apart.
		return leadArtist(firstArtist(t))
	}
	return firstArtist(t)
}

// artistSeparators part the artists a file names in one: the first of them
// leads.
var artistSeparators = []string{" feat. ", " feat ", " ft. ", " ft ", " Feat. ", " Ft. ", " FEAT. ", "(feat.", "(ft.", "/", ";", "；", "、", ",", "，"}

// leadArtist is the first of the artists names says in one.
func leadArtist(names string) string {
	lead := names
	for _, sep := range artistSeparators {
		if i := strings.Index(lead, sep); i > 0 {
			lead = lead[:i]
		}
	}
	if lead = strings.TrimSpace(lead); lead != "" {
		return lead
	}
	return strings.TrimSpace(names)
}

// joinKnownAlbums gives the files of tracks that NetEase knows no album of
// the album of songs of tracks it does know, of their name and artist: one
// album's songs found on NetEase and those not were two albums (#347).
func joinKnownAlbums(tracks []netease.Track) {
	type known struct {
		id      int64
		pic     string
		artists map[string]bool
	}
	albums := map[string][]*known{}
	for i := range tracks {
		t := &tracks[i]
		if t.Album.ID == 0 || t.Album.Name == "" {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(t.Album.Name))
		var k *known
		for _, c := range albums[name] {
			if c.id == t.Album.ID {
				k = c
			}
		}
		if k == nil {
			k = &known{id: t.Album.ID, pic: t.Album.PicURL, artists: map[string]bool{}}
			albums[name] = append(albums[name], k)
		}
		k.artists[strings.ToLower(albumLead(t))] = true
		for _, ar := range t.Artists {
			k.artists[strings.ToLower(ar.Name)] = true
		}
	}
	if len(albums) == 0 {
		return
	}
	for i := range tracks {
		t := &tracks[i]
		if t.Album.ID != 0 || t.Album.Name == "" {
			continue
		}
		cands := albums[strings.ToLower(strings.TrimSpace(t.Album.Name))]
		lead := strings.ToLower(albumLead(t))
		var to *known
		for _, c := range cands {
			if c.artists[lead] {
				to = c
				break
			}
		}
		if to == nil && len(cands) == 1 && (lead == "" || lead == "未知歌手") {
			to = cands[0]
		}
		if to != nil {
			t.Album.ID = to.id
			if t.Album.PicURL == "" {
				t.Album.PicURL = to.pic
			}
		}
	}
}

// byAlbum orders songs so that each album's keep together: by the album's
// name, then which album of that name it is, and within it as the album
// numbers them (albumOrder). Songs of no album come last.
func byAlbum(x, y netease.Track) int {
	if (x.Album.Name == "") != (y.Album.Name == "") {
		if x.Album.Name == "" {
			return 1
		}
		return -1
	}
	if c := strings.Compare(x.Album.Name, y.Album.Name); c != 0 {
		return c
	}
	if x.Album.ID != y.Album.ID {
		if x.Album.ID < y.Album.ID {
			return -1
		}
		return 1
	}
	if c := strings.Compare(albumArtist(&x), albumArtist(&y)); c != 0 {
		return c
	}
	return albumOrder(&x, &y)
}

// albumGroups finds the albums of tracks, sorted by byAlbum.
func albumGroups(tracks []netease.Track) []albumGroup {
	var groups []albumGroup
	for i := range tracks {
		t := &tracks[i]
		if n := len(groups); n > 0 && byAlbumOnly(&tracks[groups[n-1].start], t) {
			g := &groups[n-1]
			g.n++
			g.length += t.Length()
			if g.cover == "" {
				g.cover = t.Album.PicURL
			}
			if g.artist != albumLead(t) {
				g.artist = "多位歌手"
			}
			continue
		}
		name := t.Album.Name
		if name == "" {
			name = "未知专辑"
		}
		groups = append(groups, albumGroup{key: albumKey(t), name: name, artist: albumLead(t), cover: t.Album.PicURL, id: t.Album.ID,
			start: i, n: 1, length: t.Length()})
	}
	return groups
}

// byAlbumOnly reports whether x and y are of one album.
func byAlbumOnly(x, y *netease.Track) bool {
	return albumKey(x) == albumKey(y)
}

// albumKey names the album of t, as byAlbum tells albums apart.
func albumKey(t *netease.Track) string {
	return fmt.Sprintf("%s\x1f%d\x1f%s", t.Album.Name, t.Album.ID, albumArtist(t))
}

// listShown returns the songs of tracks that show, in the order they show.
func (a *app) listShown(tracks []netease.Track) []netease.Track {
	v := &a.plView
	if v.route != a.route.Get() {
		v.route = a.route.Get()
		v.query.Set("")
		v.sort.Set(0)
		v.album.Set("")
	}
	q := strings.ToLower(strings.TrimSpace(v.query.Get()))
	if len(tracks) == 0 || q == "" && v.sort.Get() == 0 {
		// What was sorted before goes with its groups: sorted by album
		// again, it was found here without them, and the switch and the
		// album index were gone (the user, 1.3.2-test.4).
		v.groups, v.all, v.matched = nil, nil, false
		return tracks
	}
	if v.matched && v.of == &tracks[0] && v.n == len(tracks) && v.asked == q && v.sorted == v.sort.Get() && v.only == v.album.Get() {
		return v.tracks
	}
	var out []netease.Track
	for _, tr := range tracks {
		if q == "" || strings.Contains(trackWords(&tr), q) {
			out = append(out, tr)
		}
	}
	a.sortShown(out)
	v.groups, v.all = nil, nil
	switch {
	case v.sort.Get() == sortAlbum && a.route.Get().page != pageAlbum:
		v.all = albumGroups(out)
	case v.sort.Get() == sortArtist && a.route.Get().page != pageArtist:
		v.all = artistGroups(out)
	}
	if v.all != nil {
		v.groups = v.all
		// Kept to the album chosen in the index, if the songs matched have it.
		if v.album.Get() != "" {
			if k := slices.IndexFunc(v.all, func(g albumGroup) bool { return g.key == v.album.Get() }); k >= 0 {
				g := v.all[k]
				out = out[g.start : g.start+g.n]
				g.start = 0
				v.groups = []albumGroup{g}
			}
		}
	}
	v.of, v.n, v.asked, v.sorted, v.tracks, v.matched, v.only = &tracks[0], len(tracks), q, v.sort.Get(), out, true, v.album.Get()
	v.whole = tracks
	return out
}

// sortShown sorts tracks as the list is sorted.
func (a *app) sortShown(tracks []netease.Track) {
	switch a.plView.sort.Get() {
	case 1:
		slices.SortStableFunc(tracks, func(x, y netease.Track) int { return strings.Compare(x.Name, y.Name) })
	case 2:
		slices.SortStableFunc(tracks, func(x, y netease.Track) int { return strings.Compare(firstArtist(&x), firstArtist(&y)) })
	case 3:
		slices.SortStableFunc(tracks, func(x, y netease.Track) int { return int(y.Length() - x.Length()) })
	case sortAlbum:
		a.numberTracks(tracks)
		joinKnownAlbums(tracks) // tracks are the list's copies
		slices.SortStableFunc(tracks, byAlbum)
	}
}

// listKey is what the song list follows: the search, the order and the
// album chosen.
type listKey struct {
	query    string
	sort     int
	album    string
	rows     int // counts changes of the rows themselves, as a like
	settings int // settingsRev: the album grid/list switch lives there
	track    int // trackRev: which row is the current one
}

// toolRows lists tracks as trackRows does, with listTools under the header,
// and footer, if any, after them, made again as the search, the order or
// the album chosen changes.
func (a *app) toolRows(tracks *[]netease.Track, covers bool, header func(), footer ...func()) {
	c := ui.Current()
	if a.plView.route == a.route.Get() {
		a.albumMoved(c.Now())
	}
	ui.DynamicOn(func() listKey {
		return listKey{a.plView.query.Get(), a.plView.sort.Get(), a.plView.album.Get(), a.listRev.Get(), a.settingsRev.Get(), a.trackRev.Get()}
	}, func(listKey) {
		a.toolRowsNow(*tracks, covers, header, footer...)
	})
}

// toolRowsNow lists the rows of toolRows, as it is now.
func (a *app) toolRowsNow(tracks []netease.Track, covers bool, header func(), footer ...func()) {
	shown := a.listShown(tracks)
	var foot []func()
	if len(shown) == 0 && len(tracks) > 0 {
		foot = append(foot, func() { a.empty("没有匹配的歌曲") })
	}
	foot = append(foot, footer...)
	groups := a.plView.groups
	g, open := a.albumOpen()
	if open {
		// The album's own head says which it is: no title over its songs.
		groups = nil
	}
	withTools := func() {
		if open {
			a.albumHead(g, shown)
		} else {
			header()
		}
		a.listTools(tracks, shown)
	}
	a.trackRowsGrouped(shown, groups, covers, withTools, foot...)
}

// pageArt is the picture a page opens under, if it has one: a cover held from
// the card that opened it, until the page has loaded.
func (a *app) pageArt() string {
	id := a.route.Get().id
	switch a.route.Get().page {
	case pagePlaylist:
		if pl := a.playlists[id]; pl != nil {
			return pl.Cover()
		}
	case pageAlbum:
		if d := a.albums[id]; d != nil && d.album != nil {
			return d.album.PicURL
		}
	case pagePodcast:
		if d := a.podcasts[id]; d != nil && d.podcast != nil {
			return d.podcast.PicURL
		}
	case pageArtist:
		if d := a.artists[id]; d != nil && d.profile != nil {
			if d.profile.Avatar != "" {
				return d.profile.Avatar
			}
			return d.profile.PicURL
		}
	case pageDownloads:
		return a.downloadArtURL()
	case pageLocal:
		if covers := listCovers(a.lib.tracks); len(covers) > 0 {
			return covers[0]
		}
	case pageCloud:
		if d := a.cloud.drive; d != nil {
			if covers := listCovers(d.Songs); len(covers) > 0 {
				return covers[0]
			}
		}
	case pageStyle:
		if url := styleCover(a.style.songs.Songs); url != "" {
			return url
		}
	default:
		return ""
	}
	return a.heldCover()
}

// headCover is the cover in a page's header, which a flight lands on and
// leaves from. From the top: the words beside it grow down, or a long name
// would push it from where its skeleton and the flight to it put it.
func (a *app) headCover(url string) {
	// TODO(mygo 1.0): .Shadow(a.pal.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	cover := ui.Box().Style(mygostyle.Width(212), mygostyle.Height(212), mygostyle.Radius(14), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: a.pal.cardShade}), mygostyle.AlignSelf(mygostyle.Start))
	a.headAt = cover.LayoutBounds()
	a.landCover(cover)
	cover.Children(func() { a.pageCover(url) })
}

// trackWords is what a song can be found by, in lower case.
func trackWords(tr *netease.Track) string {
	words := []string{tr.Name, tr.Album.Name}
	words = append(words, tr.Alias...)
	for _, ar := range tr.Artists {
		words = append(words, ar.Name)
	}
	return strings.ToLower(strings.Join(words, "\n"))
}

func firstArtist(tr *netease.Track) string {
	if len(tr.Artists) == 0 {
		return ""
	}
	return tr.Artists[0].Name
}

// longTime says how long a list plays.
func longTime(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	if m < 60 {
		return fmt.Sprintf("%d 分钟", m)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", m/60, m%60)
}

// playPicked plays the song at i of a list it was clicked in: the list as
// the queue, or, as the settings choose, the song alone after the one
// playing, as a song searched for always does.
func (a *app) playPicked(tracks []netease.Track, i int) {
	if a.settings.ClickAdds {
		a.pl.PlayNow(tracks[i])
		return
	}
	if a.heartPick(&tracks[i]) {
		a.heartFrom(tracks[i])
		return
	}
	a.pl.PlayQueue(tracks, i)
}

// queueShown is what plays as the song at i of the songs the page lists is
// chosen, and where that song is in it: the songs listed, or, found by a
// search of the list, all of the list, sorted as it is, rather than the
// songs found replacing the queue (#213). An album the list is kept to
// stays that album.
func (a *app) queueShown(tracks []netease.Track, i int) ([]netease.Track, int) {
	v := &a.plView
	searched := v.matched && v.route == a.route.Get() && v.asked != "" &&
		len(v.tracks) == len(tracks) && &v.tracks[0] == &tracks[0]
	kept := v.album.Get() != "" && len(v.groups) == 1 && v.groups[0].key == v.album.Get()
	if !searched || kept {
		return tracks, i
	}
	// Which of the same songs it is: a list may have one twice.
	nth := 0
	for j := range i {
		if sameSong(&tracks[j], &tracks[i]) {
			nth++
		}
	}
	whole := slices.Clone(v.whole)
	a.sortShown(whole)
	for at := range whole {
		if !sameSong(&whole[at], &tracks[i]) {
			continue
		}
		if nth == 0 {
			return whole, at
		}
		nth--
	}
	return tracks, i
}

// sameSong reports whether x and y are one song: of NetEase, or a file.
func sameSong(x, y *netease.Track) bool {
	return x.ID == y.ID && x.ProgramID == y.ProgramID && x.LocalPath == y.LocalPath
}

// playList plays tracks from the first that can, shuffled or not.
func (a *app) playList(tracks []netease.Track, shuffled bool) {
	if shuffled {
		// Shuffled, from any song that plays: not always the first.
		a.setMode(player.ModeShuffle)
		a.pl.PlayQueue(tracks, randomPlayable(tracks))
		return
	}
	if a.pl.Shuffle() {
		a.pl.ToggleShuffle()
	}
	a.pl.PlayQueue(tracks, firstPlayable(tracks))
}

// randomPlayable returns where a song that plays is in tracks, picked at
// random, or 0 when none does.
func randomPlayable(tracks []netease.Track) int {
	var ok []int
	for i := range tracks {
		if tracks[i].Playable() {
			ok = append(ok, i)
		}
	}
	if len(ok) == 0 {
		return 0
	}
	return ok[rand.IntN(len(ok))]
}

// pageAura fills the top of a page with a cover, blurred, fading
// into the page: it stays as the header scrolls away, fainter, for the songs
// to read over. It is drawn on the page, under all of it.
func (a *app) pageAura(page ui.Element, url string) {
	key := netease.Sized(url, 600)
	// The blurred cover arrives after the page does: the drawing reads
	// what has come, and the effect below has it painted again as the
	// rest arrives, where the page kept the build's picture (none) until
	// it was made again.
	var shown *ui.Bitmap
	if b := backdrop(a.art.peek(key)); artIn(b) {
		shown = b
	}
	bg := a.pal.bg
	strength := float32(0.42)
	if a.pal.dark {
		strength = 0.6
	}
	page.Draw(func(p *ui.Painter, r ui.Rect) {
		if shown == nil {
			return
		}
		gone := clamp01(a.headGone / 420)
		area := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: min(r.H, 620)}
		// Cover-cropped like the other backdrops: the empty source
		// rect stretched the 48px blur to the area's aspect.
		p.ImageRegion(shown, ui.Rect{W: 48, H: 48}, coverRect(area, 48, 48), ui.ImageOptions{Tint: white.Alpha(strength * (1 - 0.6*gone))})
		p.FillGradient(area, ui.LinearGradient{Angle: 180, Oklab: true, From: bg.Alpha(0.08), To: bg}, 0)
	})
	ui.Effect(func() {
		// Its own keys only: another cover's arrival paints no page.
		_ = a.art.keyAt(key).Get()
		_ = a.art.keyAt(key + "#backdrop").Get()
		if b := backdrop(a.art.get(key, true)); b != shown {
			shown = b
			page.Repaint()
		}
	})
}

type stackCover struct {
	key any
	url string
}

// coverStack piles the covers of the first songs beside what a playlist says,
// and fans them out under the pointer, as the daily card's. A narrow window
// has no room for it, nor a list of a single album.
func (a *app) coverStack(pl *netease.Playlist) {
	var items []stackCover
	for i := range pl.Tracks {
		url := pl.Tracks[i].Album.PicURL
		if url == "" || slices.ContainsFunc(items, func(it stackCover) bool { return it.url == url }) {
			continue
		}
		items = append(items, stackCover{key: a.trackCoverIdentity(&pl.Tracks[i]), url: url})
		if len(items) == 3 {
			break
		}
	}
	if !a.stackFits() {
		return // the buttons need the room
	}
	a.coverStackItems(items)
}

// coverStackURLs piles the covers of a page's first songs, where there is
// room for three.
func (a *app) coverStackURLs(urls []string) {
	items := make([]stackCover, len(urls))
	for i, url := range urls {
		items[i] = stackCover{url: url}
	}
	a.coverStackItems(items)
}

func (a *app) coverStackItems(items []stackCover) {
	if a.pageWidth() < 860 {
		return
	}
	if len(items) < 3 {
		return
	}
	stack := ui.Box().Key("stack").Style(mygostyle.Width(204), mygostyle.Height(164), mygostyle.NoShrink(true), mygostyle.AlignSelf(mygostyle.Center)).Label("页面中的封面")
	if a.motionLevel() != motionOff {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		stack.Style(appear(motionFade, true, &motion{}, &motion{})...)
	}
	// Under the pointer the stack fans out wider.
	fanned := ui.NewSignal(false)
	stack.OnHover(func(in bool) { fanned.Set(in) })
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond, Bounce: 0.18}}
	stack.Children(func() {
		for i := 2; i >= 0; i-- {
			k := float32(i)
			pose := func() mygostyle.Transform {
				if fanned.Get() {
					return mygostyle.Transform{Rotate: -11 * k, X: -36 * k, Y: -4 * k}
				}
				return mygostyle.Transform{Rotate: -6 * k, X: -20 * k}
			}
			cov := ui.Box().Key(i).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(0), mygostyle.Top(16), mygostyle.Width(132), mygostyle.Height(132), mygostyle.Radius(14), mygostyle.Opacity(1-0.14*k), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 10, Blur: 22, Spread: -6, Color: mygostyle.RGBA(0, 0, 0, 0.4)}), mygostyle.Pose(pose), ui.Animate(&ui.Transition{Pose: true, Animation: spring}))
			cov.Children(func() { a.coverFillBox(items[i].key, items[i].url, 240, 96, 14) })
		}
	})
}

// listTools are over a list of songs: how many there are and how long they
// play, a search among them, and how they are sorted.
func (a *app) listTools(tracks, shown []netease.Track) {
	if len(tracks) == 0 {
		return
	}
	p, v := a.pal, &a.plView
	ui.Row().Key("tools").Style(mygostyle.MinHeight(32), mygostyle.Gap(10), mygostyle.Align(mygostyle.Center), mygostyle.Margin(0, 12, 10, 12)).Children(func() {
		// An album open counts its own songs (ui_album_open.go).
		_, open := a.albumOpen()
		counted := tracks
		if open {
			counted = shown
		}
		var total time.Duration
		for i := range counted {
			total += counted[i].Length()
		}
		line := fmt.Sprintf("共 %d 首 · %s", len(counted), longTime(total))
		if all, ok := a.artistSongsInAll(tracks); ok && !open {
			// How long they play is known once all are loaded.
			line = fmt.Sprintf("共 %d 首 · 已加载 %d 首", all, len(tracks))
		}
		if strings.TrimSpace(v.query.Get()) != "" {
			line = fmt.Sprintf("找到 %d 首", len(shown))
		}
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		count := ui.Text(line).Style(mygostyle.FontSize(12.5), mygostyle.TextColor(p.muted), mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.SingleLine(true))
		if a.orderable(tracks) != nil {
			count.Tooltip("拖动歌曲可调整顺序")
		}
		if a.route.Get().page == pagePlaylist && a.ordering(a.route.Get().id) {
			// In its own order, all of it: nothing to search or sort.
			return
		}
		// Back to the song playing is a button floating over the list
		// (listFloats), as it scrolls out of view.
		// A playlist's and the downloads' own menus start theirs.
		if pg := a.route.Get().page; pg != pagePlaylist && pg != pageDownloads && pg != pageLocal {
			a.batchEntry()
		}
		field := ui.Row().Style(mygostyle.Width(210), mygostyle.Height(32), mygostyle.Padding(0, 12, 0, 12), mygostyle.Gap(7), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center))
		field.Children(func() {
			ui.Icon(iconSearch).Style(mygostyle.Width(13), mygostyle.Height(13), mygostyle.TextColor(p.muted))
			query := ui.NewSignal(v.query.Get())
			ui.Watch(query.Get, func(q, _ string) { v.query.Set(q) })
			in := ui.TextInputBase(query)
			in.Placeholder("在列表内搜索").Key("filter").Ref(&a.filterBox)
			in.Label("在列表内搜索")
			in.Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.FontSize(12.5))
			field.Style(mygostyle.Dynamic(func() mygostyle.Attr {
				if in.Focused() {
					return mygostyle.Of(mygostyle.Background(p.bg), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.25)}), mygostyle.BorderWidth(1), mygostyle.BorderColor(p.accent.Alpha(0.6)))
				}
				return mygostyle.Of(mygostyle.Background(p.hover), mygostyle.BorderWidth(1), mygostyle.BorderColor(p.hairline))
			}))
			clear := iconButton(iconX, 11, p.muted, "清除搜索").Style(mygostyle.Width(20), mygostyle.Height(20))
			clear.OnClick(func() {
				query.Set("")
				v.query.Set("")
			})
		})
		sort := ui.ButtonBase().Key("sort").Style(mygostyle.Height(32), mygostyle.Padding(0, 12, 0, 12), mygostyle.Gap(6), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.Background(p.hover), mygostyle.Hover(mygostyle.Background(p.press))).FocusRing(false).Label("排序")
		sort.Style(ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}))
		sort.Children(func() {
			ui.Text(plSorts[v.sort.Get()]).Style(mygostyle.FontSize(12.5), mygostyle.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconDown).Style(mygostyle.Width(12), mygostyle.Height(12), mygostyle.TextColor(p.muted))
		})
		if len(v.all) > 1 {
			a.albumIndexButton(v)
			if v.sort.Get() == sortAlbum && a.albumGridPage() && !open {
				a.albumViewSwitch()
			}
		}
		sort.OnClick(func() {
			acts := make([]menuAction, len(plSorts))
			for i, label := range plSorts {
				acts[i] = menuAction{label: label, checked: i == v.sort.Get(), do: func() { v.sort.Set(i) }}
			}
			a.menuBelow(sort, false, [][]menuAction{acts}, nil)
		})
	})
}

// playlistTop is a playlist over the page once its header has scrolled away,
// in the strip along the window's top, by the back button: a click goes back
// to the header, and the button plays it.
func (a *app) playlistTop() {
	pl := a.playlists[a.route.Get().id]
	if a.route.Get().page != pagePlaylist || pl == nil {
		return
	}
	if a.batchActive(pl.ID) {
		return
	}
	p := a.pal
	bar := ui.Row().Key("list-top").Style(mygostyle.Gap(10), mygostyle.Align(mygostyle.Center), mygostyle.Margin(0, 0, 0, 8), mygostyle.Padding(4, 4, 4, 4))
	k := ui.AnimateTo(func() float32 { return b2f(a.headGone > 250) }, motionPane)
	ui.Show(func() bool { return k.Get() > 0 }, func() {
		// On a pane of its own: the songs scroll under it.
		a.pane(bar, 20, false).Style(mygostyle.Opacity(func() float32 { return k.Get() }))
		if a.motionLevel() == motionFull {
			bar.Style(mygostyle.Y(func() float32 { return 6 * (1 - k.Get()) }))
		}
		bar.Children(func() {
			up := ui.ButtonBase().Key("up").Style(mygostyle.Gap(10), mygostyle.Align(mygostyle.Center)).FocusRing(false).Label("回到歌单开头")
			up.Children(func() {
				a.cover(pl.Cover(), 96, 28, 8)
				ui.Text(pl.Name).Style(mygostyle.FontSize(13.5), mygostyle.FontWeight(700), mygostyle.SingleLine(true), mygostyle.MaxWidth(320))
			})
			up.OnClick(func() {
				a.trackList.ScrollTo(0, mygostyle.Start)
			})
			play := iconButton(iconPlay, 13, p.onAccent, "播放").Style(mygostyle.Width(28), mygostyle.Height(28), mygostyle.Background(p.accent))
			play.OnClick(func() {
				a.playList(pl.Tracks, false)
			})
		})
	})
}

// How the visible rows of a list come in, one after another, once it opens.
const (
	rowStep   = 24 * time.Millisecond
	rowTime   = 280 * time.Millisecond
	rowSpread = 360 * time.Millisecond
	// rowsWaitMost is how long the rows wait for the list's first layout
	// before showing without their entrance: a list that is built but not
	// laid out, as in a minimized window, would otherwise keep them hidden
	// and ask for frames on end.
	rowsWaitMost = 250 * time.Millisecond
)

// rowsClock ticks in the frames of a list's entrance, which rowIn follows.
var rowsClock = ui.NewSignal(0)

// rowsEntrance runs the frames of the entrance of items: it waits for the
// list to lay them out, then lets rowIn move them in, and stops as they
// have all come.
func (a *app) rowsEntrance(items []int) {
	// One loop at a time: a page made again disposes the last one's
	// owner (and loop), so re-registering as it is made is what keeps
	// the lock from being stranded pending.
	if a.rowsLoop {
		return
	}
	a.rowsLoop = true
	ui.OnCleanup(func() { a.rowsLoop = false })
	ui.OnFrame(func(f ui.Frame) bool {
		if a.rowsPending && a.trackList != nil {
			if first, last := a.trackList.Visible(); last >= first {
				// A range with no song in it yet (the header
				// alone laid out) is not the lock: the rows
				// below it are about to lay out.
				if start, count := visibleTrackRange(items, first, last); count > 0 {
					a.rowsStart, a.rowsCount = start, count
					a.rowsPending = false
				}
			}
		}
		if a.rowsPending && f.Now.Sub(a.rowsWaited) > rowsWaitMost {
			a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		}
		if !a.rowsPending && a.rowsCount > 0 {
			// The last row has come in (rowIn's own end): stop
			// asking frames this frame, not the next.
			intervals := time.Duration(a.rowsCount - 1)
			step := min(rowStep, rowSpread/max(1, intervals))
			if f.Now.Sub(a.rowsAt) >= rowTime+intervals*step {
				a.rowsCount = 0
			}
		}
		rowsClock.Set(rowsClock.Peek() + 1)
		keep := a.rowsPending || a.rowsCount > 0
		if !keep {
			a.rowsLoop = false
		}
		return keep
	})
}

// rowsWaitedOut drops the entrance once the rows have waited for the
// list's layout too long.
func (a *app) rowsWaitedOut() bool {
	c := ui.Current()
	if a.rowsPending && c.Now().Sub(a.rowsWaited) > rowsWaitMost {
		a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		return true
	}
	return false
}

// listOpened prepares the one-time entrance for the tracks visible when this
// page's list first lays out: a cover on its way gets a head start, and back
// to a list, it is there already.
func (a *app) listOpened(items []int, grid bool) {
	c := ui.Current()
	if a.rowsRoute != a.route.Get() {
		if len(items) == 0 {
			return
		}
		a.rowsRoute = a.route.Get()
		a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		if grid || a.pageDir < 0 || a.motionLevel() != motionFull {
			a.rowsAt = time.Time{}
			return
		}
		a.rowsAt = c.Now()
		if a.flight.url != "" {
			a.rowsAt = a.rowsAt.Add(180 * time.Millisecond)
		}
		// An empty list shown earlier on this route may already have laid out
		// trackList; reset it so the entrance waits for these tracks to lay out.
		if a.trackList != nil {
			if first, last := a.trackList.Visible(); last >= first {
				a.trackList = nil
			}
		}
		a.rowsPending, a.rowsWaited = true, c.Now()
		a.rowsEntrance(items)
		return
	}
	if !a.rowsPending || a.rowsWaitedOut() {
		return
	}
	if grid || len(items) == 0 || a.motionLevel() != motionFull {
		a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		return
	}
	// The loop that releases this lock may have gone with the page
	// made again: register it anew (a live one is kept).
	a.rowsEntrance(items)
	first, last := 0, -1
	if a.trackList != nil {
		first, last = a.trackList.Visible()
	}
	if last < first {
		return
	}
	if start, count := visibleTrackRange(items, first, last); count > 0 {
		a.rowsPending = false
		a.rowsStart, a.rowsCount = start, count
	}
}

// visibleTrackRange maps trackList's visible row range [first, last] to the
// contiguous song indices it covers, skipping the header, group titles, and
// footers.
func visibleTrackRange(items []int, first, last int) (start, count int) {
	if last < first || len(items) == 0 {
		return 0, 0
	}
	lo := max(0, first-1)
	hi := min(len(items)-1, last-1)
	end := -1
	for slot := lo; slot <= hi; slot++ {
		if idx := items[slot]; idx >= 0 {
			if end < 0 {
				start = idx
			}
			end = idx
		}
	}
	if end < 0 {
		return 0, 0
	}
	return start, end - start + 1
}

// rowIn returns how far song i has come in, from 0 to 1: read in a binding,
// it follows the frames of the entrance.
func (a *app) rowIn(i int) float32 {
	rowsClock.Get()
	// Read in bindings, which layout evaluates without a current
	// context: the window's own context is the one viewNow kept.
	if a.mainC == nil {
		return 1
	}
	c := a.mainC
	if a.motionNow() != motionFull {
		return 1
	}
	if a.rowsPending {
		// The lock loop may have gone with a page made again:
		// the wait is still bounded here, as rowsWaitedOut bounds it.
		if c.Now().Sub(a.rowsWaited) > rowsWaitMost {
			a.rowsPending, a.rowsStart, a.rowsCount = false, 0, 0
		} else {
			return 0
		}
	}
	if a.rowsCount <= 0 || i < a.rowsStart || i >= a.rowsStart+a.rowsCount {
		return 1
	}
	intervals := time.Duration(a.rowsCount - 1)
	step := min(rowStep, rowSpread/max(1, intervals))
	elapsed := c.Now().Sub(a.rowsAt)
	if elapsed >= rowTime+intervals*step {
		a.rowsCount = 0
		return 1
	}
	t := float32(elapsed-time.Duration(i-a.rowsStart)*step) / float32(rowTime)
	if t >= 1 {
		return 1
	}
	t = 1 - clamp01(t)
	return 1 - t*t*t
}

// rowTint is the color of a song's cover for its row under the pointer, if
// the cover is here and has one.
func (a *app) rowTint(url string) (mygostyle.Color, bool) {
	art := a.art.peek(netease.Sized(url, 96))
	if art == nil || art.failed {
		return mygostyle.Color{}, false
	}
	h, s, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
	if s < 0.15 {
		return mygostyle.Color{}, false
	}
	v := 0.55
	if a.pal.dark {
		v = 0.8
	}
	return hsvColor(h, min(s, 0.65), v), true
}
