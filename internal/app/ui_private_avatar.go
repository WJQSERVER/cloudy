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
	url := netease.Sized(user.AvatarURL, max(114, int(size*3)))
	// Shown as it comes into view, as it scrolls. The loop, started
	// here in the builder every time the row is made, follows the
	// row's bounds (none on the first layout) until it shows and its
	// picture is here, then stops asking for frames; a row remade
	// starts it again. A held image for this contact shows at once
	// while a replacement loads.
	shown := ui.NewSignal(user.AvatarURL != "" && (a.heldArt[key] != nil || visible()))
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
		return a.art.peek(url) == nil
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
			// The chat header shares the 38px contact row's artwork. What is
			// there is taken without touching the cache's order: shown again
			// and again, it would keep itself from ever being evicted.
			held := a.heldArt[key]
			var art *artwork
			switch {
			case a.art.peek(url) != nil:
				art = a.art.peek(url)
			case held != nil:
				// The held image shows while its replacement
				// loads, so the load still has to start.
				a.art.get(url, false)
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
