package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

type privateAvatarKey struct {
	account int
	userID  int64
}

func (a *app) privateAvatar(user netease.MessageUser, size float32, empty s.Color, visible bool) {
	key := privateAvatarKey{account: a.accountGen, userID: user.UserID}
	box := ui.Box().Key(key).Style(s.Width(size), s.Height(size), s.Radius(size/2), s.NoShrink(true))
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	held := ui.Local(box, "artwork", func() *artwork { return nil })
	if !visible || user.AvatarURL == "" {
		*held = nil
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(empty)
		return
	}
	// The chat header shares the 38px contact row's artwork.
	art := a.art.get(netease.Sized(user.AvatarURL, max(114, int(size*3))), false)
	bmp := bitmap(art)
	// Keep the last displayed image alive through cache eviction and while
	// a replacement for the same contact loads.
	if bmp != nil {
		*held = art
	} else {
		bmp = bitmap(*held)
	}
	in := artIn(box, bmp)
	if in < 1 {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(empty)
	}
	box.Children(func() { artImage(bmp, size/2, in) })
}
