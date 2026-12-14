package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

type privateAvatarKey struct {
	account int
	userID  int64
	size    float32
}

func (a *app) privateAvatar(user netease.MessageUser, size float32, empty s.Color, visible func() bool) {
	key := privateAvatarKey{account: a.accountGen, userID: user.UserID, size: size}
	box := ui.Box().Key(key).Style(s.Width(size), s.Height(size), s.Radius(size/2), s.NoShrink(true))
	// The last image shown at this size for this contact, kept alive
	// through cache eviction and while a replacement loads: keyed
	// by size, as the chat header (36) and the contact row (38)
	// are different elements showing different sizes of the avatar.
	if a.heldArt == nil {
		a.heldArt = map[any]*artwork{}
		a.heldArtURL = map[any]string{}
		a.shownOnce = map[any]bool{}
	}
	url := netease.Sized(user.AvatarURL, max(114, int(size*3)))
	// Shown as it comes into view, as it scrolls. The loop, started
	// here in the builder every time the row is made, follows the
	// row's bounds (none on the first layout) until it shows and its
	// picture is here, then stops asking for frames; a row remade
	// starts it again. A held image for this contact shows at once
	// while a replacement loads.
	shown := ui.NewSignal(user.AvatarURL != "" && (a.heldArt[key] != nil || a.art.lookup(url) != nil || visible()))
	ui.OnFrame(func(ui.Frame) bool {
		if user.AvatarURL == "" {
			return false
		}
		if box.Bounds().H <= 0 {
			// Not laid out yet: nothing is known about showing.
			return true
		}
		if on := visible(); on != shown.Peek() {
			shown.Set(on)
		}
		if shown.Peek() && visible() && !a.shownOnce[key] {
			// First showing: it counts as used now (once, so later
			// rebuilds do not keep refreshing it).
			if art := a.art.lookup(url); art != nil {
				art.used = a.art.now()
				a.shownOnce[key] = true
			}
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
	// Made again as its picture arrives. The group is the box's
	// child, as coverBox: the picture is absolute, placed from its
	// parent's edges, so made beside the box it filled the row
	// instead (TestTrackRowCoverStaysInItsBox).
	box.Children(func() {
		ui.DynamicOn(func() privateAvatarKey2 {
			return privateAvatarKey2{shown.Get(), a.art.keyAt(url).Get()}
		}, func(privateAvatarKey2) {
			ui.Show(shown, func() {
				// The chat header shares the 38px contact row's
				// artwork. What there is is taken without marking
				// it used (shown again and again, it would keep
				// itself from eviction): a copy the cache let go
				// of but this element still holds shows from the
				// held image, and only a picture not there at all
				// is asked for.
				held := a.heldArt[key]
				art := a.art.lookup(url)
				if art == nil {
					art = a.art.get(url, false)
				}
				bmp := bitmap(art)
				if bmp != nil {
					held = art
					a.heldArtURL[key] = url
				} else {
					bmp = bitmap(held)
				}
				if held == nil {
					delete(a.heldArt, key)
					delete(a.heldArtURL, key)
				} else {
					a.heldArt[key] = held
				}
				if !artIn(bmp) {
					box.Style(s.Background(empty))
				}
				// In a box made by the run, inside the group:
				// Children-ing into box would keep every run's
				// picture in it.
				inner := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Width(size), s.Height(size)).PassThrough(true)
				inner.Children(func() { artImageFade(bmp, size/2, a.artFadeFirst(key, bmp) && a.motionLevel() != motionOff, size) })
			})
		})
	})
}

// privateAvatarKey2 is what the avatar is made of: whether it shows, and
// the pictures arrived.
type privateAvatarKey2 struct {
	shown bool
	art   int
}
