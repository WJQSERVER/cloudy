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
	a := newTestApp()
	old := fetchHome
	defer func() { fetchHome = old }()
	// The load's answer is held until let says so: signedIn loads
	// again on its own, and that answer landing mid-test (it ends
	// the load it belongs to) must not be what is asserted on.
	// Installed after newTestApp, which stubs fetchHome to answer
	// at once (helpers_test.go): installed before, the stub would
	// land this login's load before the assertions below.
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
	// Every load this test armed has landed by now (the release
	// above let them through, counted on landed): drain what is
	// left of them, and wait for quiet, so nothing of this test
	// posts into the next test's window. The loads it armed also
	// started style/radar/listening reads, whose answers post when
	// they come; wait until the fetch count is quiet for a little,
	// or the next test's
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
