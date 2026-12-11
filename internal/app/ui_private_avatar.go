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

func (a *app) privateAvatar(user netease.MessageUser, size float32, empty s.Color, visible func() bool) {
	key := privateAvatarKey{account: a.accountGen, userID: user.UserID}
	box := ui.Box().Key(key).Style(s.Width(size), s.Height(size), s.Radius(size/2), s.NoShrink(true))
	// The last image shown for the contact, kept alive through cache
	// eviction and while a replacement loads: state of the app's, as it
	// outlives the row it shows in (ui.Local before 1.0).
	if a.heldArt == nil {
		a.heldArt = map[any]*artwork{}
	}
	// Shown as it comes into view, as it scrolls: followed, not read once.
	shows := func() bool {
		on := visible() && user.AvatarURL != ""
		if !on {
			// Gone from view, its image need not be kept.
			delete(a.heldArt, key)
		}
		return on
	}
	box.Style(s.Background(func() s.Color {
		if shows() {
			return s.Transparent
		}
		return empty
	}))
	// Made again as pictures arrive.
	ui.DynamicOn(func() privateAvatarKey2 {
		return privateAvatarKey2{shows(), a.art.at().Get()}
	}, func(privateAvatarKey2) {
		ui.Show(shows, func() {
			// The chat header shares the 38px contact row's artwork. What is
			// there is taken without touching the cache's order: shown again
			// and again, it would keep itself from ever being evicted.
			url := netease.Sized(user.AvatarURL, max(114, int(size*3)))
			held := a.heldArt[key]
			var art *artwork
			switch {
			case a.art.peek(url) != nil:
				art = a.art.peek(url)
			case held != nil:
				art = held
			default:
				art = a.art.get(url, false)
			}
			bmp := bitmap(art)
			if bmp != nil {
				held = art
			} else {
				bmp = bitmap(held)
			}
			if held == nil {
				delete(a.heldArt, key)
			} else {
				a.heldArt[key] = held
			}
			if !artIn(bmp) {
				box.Style(s.Background(empty))
			}
			box.Children(func() { artImage(bmp, size/2) })
		})
	})
}

// privateAvatarKey2 is what the avatar is made of: whether it shows, and
// the pictures arrived.
type privateAvatarKey2 struct {
	shown bool
	art   int
}
