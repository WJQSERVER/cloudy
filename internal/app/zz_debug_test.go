package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

func TestZZDebugHome(t *testing.T) {
	a := transitionPlaylist()
	a.route.Set(route{page: pageHome})
	a.playlistAt = map[int64]time.Time{}
	for i := range 30 {
		pl := netease.Playlist{ID: int64(i + 100), Name: "Recommendation " + string(rune('A'+i))}
		a.featured = append(a.featured, pl)
		a.recPlaylists = append(a.recPlaylists, pl)
		a.playlists[pl.ID] = &pl
		a.playlistAt[pl.ID] = time.Now()
	}
	a.charts = a.featured[:4]
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	a.pageScroll.ScrollTo(a.pageScroll.X(), 250)
	tt.Frame()
	y := a.pageScroll.Y()
	a.nowPlaying.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	a.nowPlaying.Set(false)
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	a.nowPlaying.Set(true)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Advance(time.Second)
	tt.Frame()
	fmt.Printf("DBGZZ open=%v focused=%v scroll=%v was=%v\n", a.nowPlaying.Get(), tt.Focused("搜索"), a.pageScroll.Y(), y)
	for _, pl := range a.recPlaylists[:8] {
		r, ok := tt.Find(pl.Name)
		fmt.Printf("DBGZZ card %q ok=%v rect=%+v\n", pl.Name, ok, r)
	}
	fmt.Printf("DBGZZ texts: %v\n", tt.Texts())
}
