package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// cloudState is the listener's music cloud drive, as the 我的音乐云盘 page
// lists it.
type cloudState struct {
	pageData // the revision its page follows
	drive    *netease.CloudDrive
	loading  bool
	err      string
	gen      int  // the account the drive is loading for (accountGen)
	stale    bool // read again once the reading under way is done
	// deletion asks before songs leave the drive (#75).
	deletion cloudDelete
}

// fetchCloud reads the drive; tests replace it.
var fetchCloud = netease.CloudSongs

// loadCloud reads the drive once, or again with again.
func (a *app) loadCloud(again bool) {
	s := &a.cloud
	if s.loading && again {
		s.stale = true
	}
	if a.profile == nil || s.loading || (s.drive != nil && !again) {
		return
	}
	s.loading, s.err = true, ""
	gen := a.accountGen
	s.gen = gen
	go func() {
		drive, err := fetchCloud()
		a.post(func() {
			if a.accountGen != gen {
				return
			}
			defer s.moved()
			s.loading = false
			if s.stale {
				s.stale = false
				defer a.loadCloud(true)
			}
			if err != nil {
				s.err = "无法读取音乐云盘，请检查网络后重试"
				return
			}
			s.drive = drive
		})
	}()
}

// cloudUsage says how much of the drive the songs take: how many, how long
// they play, and the room they take of the drive's.
func cloudUsage(d *netease.CloudDrive) string {
	var total time.Duration
	for i := range d.Songs {
		total += d.Songs[i].Length()
	}
	songs := fmt.Sprintf("%d 首 · %s", len(d.Songs), longTime(total))
	gb := func(n int64) string {
		if n < 1<<30 {
			return fmt.Sprintf("%d MB", n>>20)
		}
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	if d.Max <= 0 {
		return songs
	}
	return fmt.Sprintf("%s · 已用 %s / %s", songs, gb(d.Used), gb(d.Max))
}

// cloudPage lists the songs the listener uploaded to their cloud drive,
// which play whole whatever their rights: those taken down, or for VIPs.
func (a *app) cloudPage() {
	s := &a.cloud
	ui.DynamicOn(s.at().Get, func(int) { a.cloudPageNow(s) })
}

func (a *app) cloudPageNow(s *cloudState) {
	if a.profile == nil {
		a.centered("登录后可以播放上传到网易云音乐云盘的歌曲", nil)
		return
	}
	a.loadCloud(false)
	switch {
	case s.err != "":
		a.centered(s.err, func() { a.loadCloud(true) })
		return
	case s.drive == nil:
		a.centered("正在读取音乐云盘…", nil)
		return
	}
	tracks := s.drive.Songs
	header := a.cloudHeader
	if len(tracks) == 0 {
		a.trackRows(nil, true, header, func() {
			a.empty("云盘里还没有歌曲，点「上传音乐」把电脑里的歌传上来")
		})
		return
	}
	a.toolRows(&tracks, true, header)
}

// cloudHeader is the drive's page as a playlist is (listHeader): the cover
// of its newest song, what it holds, and what plays or uploads.
func (a *app) cloudHeader() {
	s := &a.cloud
	tracks := s.drive.Songs
	covers := listCovers(tracks)
	cover := ""
	if len(covers) > 0 {
		cover = covers[0]
	}
	a.listHeader(listHead{
		kind: "云盘", title: "我的音乐云盘", meta: cloudUsage(s.drive),
		cover: cover, covers: covers, tracks: tracks,
		buttons: func(words bool) {
			// TODO(mygo 1.0): wordPill no longer takes a context: give the key to the element it makes with .Key
			a.wordPill(iconUpload, "上传音乐", words).OnClick(func() {
				a.pickUploads()
			})
			// How far the song going up has come stays in the words,
			// following the queue's own revision: the page is not
			// made again per progress step for it.
			ui.DynamicOn(a.up.queue.revision().Get, func(int) {
				label := "上传列表"
				if q := &a.up.queue; q.running != nil && q.size > 0 && q.done > 0 {
					label = fmt.Sprintf("上传中 %d%%", q.done*100/q.size)
				}
				// TODO(mygo 1.0): countPill no longer takes a context: give the key to the element it makes with .Key
				a.countPill(iconQueue, label, a.uploadQueueCount(), words).OnClick(func() {
					a.openUploadQueue()
				})
			})
		},
		more: func() [][]menuAction {
			label := "刷新"
			if s.loading {
				label = "正在刷新…"
			}
			return [][]menuAction{{{label: label, icon: iconReload, do: func() { a.loadCloud(true) }}}}
		},
	})
}
