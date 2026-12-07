package app

import (
	"netease-music-mygo/internal/netease"
)

type trackRowLayout struct {
	route route
	first *netease.Track
	rows  int
	keys  []any
}

// trackRowKeys returns the identity of each row of the long song list,
// cached rather than rebuilt whenever the list asks for a key.
func (a *app) trackRowKeys(tracks []netease.Track, items []int, groups []albumGroup, rows int) []any {
	var first *netease.Track
	if len(tracks) > 0 {
		first = &tracks[0]
	}
	l := &a.trackLayout
	if l.route != a.route.Get() || l.first != first || l.rows != rows || l.keys == nil {
		*l = trackRowLayout{route: a.route.Get(), first: first, rows: rows, keys: make([]any, rows)}
		l.keys[0] = "header"
		seen := map[[2]int64]int{}
		for n, item := range items {
			if item < 0 {
				g := -1 - item
				l.keys[n+1] = "group:" + groups[g].key
			} else {
				t := tracks[item]
				id := [2]int64{t.ID, t.ProgramID}
				l.keys[n+1] = struct {
					ID         [2]int64
					Occurrence int
				}{id, seen[id]}
				seen[id]++
			}
		}
		for n := len(items) + 1; n < rows; n++ {
			l.keys[n] = n
		}
	}
	return l.keys
}
