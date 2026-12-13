package app

import (
	"errors"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

// What the home page showed one listener does not come back for the next:
// not from a load still on its way, nor where the next load fails (#143).
func TestHomeOfEarlierLogin(t *testing.T) {
	old := fetchHome
	defer func() { fetchHome = old }()
	// The load's answer is held until let says so: signedIn loads
	// again on its own, and that answer landing mid-test (it ends
	// the load it belongs to) must not be what is asserted on.
	held := make(chan struct{}, 8)
	landed := make(chan struct{}, 8)
	fetchHome = func(bool) homeReply {
		<-held
		landed <- struct{}{}
		return homeReply{err: errors.New("offline")}
	}
	release := func() {
		for range 4 {
			select {
			case held <- struct{}{}:
			default:
			}
		}
	}
	defer release()

	reply := func(id int64) homeReply {
		return homeReply{
			charts: []netease.Playlist{{ID: 1}},
			rec:    []netease.Playlist{{ID: id}},
			daily:  []netease.Track{{ID: id}},
		}
	}
	a := newTestApp()
	a.loadHome()
	a.homeAnswered(a.homeGen, time.Now(), reply(100))
	if len(a.daily) != 1 || a.homeLoading {
		t.Fatal("the home page did not load")
	}

	a.loadHome()
	late := a.homeGen
	a.signedIn(nil)
	if len(a.daily) != 0 || len(a.recPlaylists) != 0 {
		t.Fatal("the earlier login's songs still show")
	}
	a.homeAnswered(late, time.Now(), reply(100))
	if len(a.daily) != 0 || len(a.recPlaylists) != 0 {
		t.Fatal("a late reply brought the earlier login's songs back")
	}
	if !a.homeLoading {
		t.Fatal("a late reply ended the load of the next login")
	}
	// Let this login's own load land: it answers with the held
	// failure, which ends the load and keeps the page empty.
	release()
	for deadline := time.Now().Add(2 * time.Second); ; {
		if !a.homeLoading {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the load never landed")
		}
		time.Sleep(time.Millisecond)
	}
	a.homeAnswered(a.homeGen, time.Now(), homeReply{err: errors.New("offline")})
	if len(a.daily) != 0 || a.homeLoading {
		t.Fatal("a load that failed left the earlier login's songs, or goes on")
	}

	a.homeAnswered(a.homeGen, time.Now(), reply(200))
	if len(a.daily) != 1 || a.daily[0].ID != 200 {
		t.Fatalf("daily %+v", a.daily)
	}
	// Every load this test armed has landed: fetchHome counted
	// them on their way back, and a short settle lets the last
	// load's post run, so nothing of this test posts into the
	// next test's window. Armed: the first load, the second's,
	// and signedIn's.
	release()
	for i := 0; i < 3; i++ {
		select {
		case <-landed:
		case <-time.After(2 * time.Second):
			t.Fatal("a load this test armed never landed")
		}
	}
	// And nothing of this test is still on its way to a post: the
	// loads this test armed also started style/radar/listening
	// reads, whose answers post when they come. Wait until the
	// fetchHome count is quiet for a little, or the next test's
	// mount runs on a context stack a straggler of this one broke.
	for {
		select {
		case <-landed:
			continue
		case <-time.After(100 * time.Millisecond):
			return
		}
	}
}
