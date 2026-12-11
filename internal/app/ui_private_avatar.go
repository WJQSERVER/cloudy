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
	// This element's last displayed image, kept alive through cache
	// eviction and while a replacement loads (ui.Local before 1.0):
	// a builder variable the rebuilds below close over.
	var held *artwork
	url := netease.Sized(user.AvatarURL, max(114, int(size*3)))
	// Shown as it comes into view, as it scrolls. The loop, started
	// here in the builder every time the row is made, follows the
	// row's bounds (none on the first layout) until it shows and its
	// picture is here, then stops asking for frames; a row remade
	// starts it again. A held image for this contact shows at once
	// while a replacement loads.
	shown := ui.NewSignal(user.AvatarURL != "" && (held != nil || a.art.lookup(url) != nil || visible()))
	ui.OnFrame(func(ui.Frame) bool {
		if user.AvatarURL == "" {
			return false
		}
		if on := visible(); on != shown.Peek() {
			shown.Set(on)
		}
		if !shown.Peek() {
			return true
		}
		return a.art.lookup(url) == nil
	})
	box.Style(s.Background(func() s.Color {
		if shown.Get() {
			return s.Transparent
		}
		return empty
	}))
	// Made again as pictures arrive.
	ui.DynamicOn(func() privateAvatarKey2 {
		return privateAvatarKey2{shown.Get(), a.art.at().Get()}
	}, func(privateAvatarKey2) {
		ui.Show(shown, func() {
			// The chat header shares the 38px contact row's artwork.
			// What there is is taken without marking it used (shown
			// again and again, it would keep itself from eviction):
			// a copy the cache let go of but this element still
			// holds shows from the held image, and only a picture
			// not there at all is asked for.
			art := a.art.lookup(url)
			if art == nil {
				art = a.art.get(url, false)
			}
			bmp := bitmap(art)
			if bmp != nil {
				held = art
			} else {
				bmp = bitmap(held)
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
