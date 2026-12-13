package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

var iconPrivateSmile = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M8 14a4 4 0 0 0 8 0M9 10h.01M15 10h.01"/>`)

const (
	privateStickerPanelWidth   = 350
	privateStickerPanelPadding = 12
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// pickerKey is what the picker is made of: whether it shows, and which of
// its own tabs.
type pickerKey struct {
	open, emoji, small, classic bool
	rev                         int
}

// tabs are the picker's three own tabs, made as first asked for.
func (p *privateStickerPicker) tabs() (emoji, small, classic *ui.Signal[bool]) {
	if p.emoji == nil {
		p.emoji = ui.NewSignal(false)
		p.smallEmoji = ui.NewSignal(false)
		p.classic = ui.NewSignal(false)
	}
	return p.emoji, p.smallEmoji, p.classic
}

// openSignal is whether the picker shows, made as it is first asked for.
func (p *privateStickerPicker) openSignal() *ui.Signal[bool] {
	if p.open == nil {
		p.open = ui.NewSignal(false)
	}
	return p.open
}

type privateStickerPicker struct {
	open                        *ui.Signal[bool] // the picker shows, made as first asked for
	loading                     bool
	groupsLoading, groupsLoaded bool
	groupsErr                   string
	groups                      []netease.PrivateStickerGroup
	pages                       map[string]netease.PrivateStickerPage
	pageRequests                map[string]privateStickerPageRequest
	group, err                  string
	page                        netease.PrivateStickerPage
	pageGroup                   string // The group on screen can lag behind the requested group.
	scroll                      *ui.ScrollState
	emoji, smallEmoji, classic  *ui.Signal[bool] // the tab shown, made as first asked for
	emojiCaret                  *int
	rev                         *ui.Signal[int] // counts the picker's data changes, which its grid follows
}

// revSig is the picker's revision, made as first asked for.
func (p *privateStickerPicker) revSig() *ui.Signal[int] {
	if p.rev == nil {
		p.rev = ui.NewSignal(0)
	}
	return p.rev
}

func (p *privateStickerPicker) bump() { p.revSig().Set(p.revSig().Get() + 1) }

// scrollState is where the picker's grid is scrolled, made the first time
// it is needed.
func (p *privateStickerPicker) scrollState() *ui.ScrollState {
	if p.scroll == nil {
		p.scroll = ui.NewScrollState()
	}
	return p.scroll
}

func privateFavoriteStickerGroup(id string) bool {
	return id == "1" || id == "-2"
}

func privateStickerGroupName(group netease.PrivateStickerGroup) string {
	if group.Name == "" {
		return "表情"
	}
	return group.Name
}

func (p *privateStickerPicker) title() string {
	_, smallEmoji, classic := p.tabs()
	if smallEmoji.Get() {
		return privateSmallEmojiTitle
	}
	if classic.Get() {
		return privateClassicEmojiTitle
	}
	if p.emoji.Get() {
		return "Emoji"
	}
	for _, group := range p.groups {
		if group.ID.String() == p.group {
			return privateStickerGroupName(group)
		}
	}
	return "表情"
}

func (a *app) privateStickerButton(chat *privateChat, ink paneInk) {
	p := &a.dm.stickers
	// Whether the picker shows, as the view follows it; open keeps it for
	// what reads it outside.
	open := p.openSignal()
	button := iconButton(iconPrivateSmile, 18, ink.muted, "网易云表情").Style(s.Width(32), s.Height(32)).Disabled(chat.sending)
	button.OnClick(func() {
		open.Set(!open.Peek())
		if !open.Peek() || p.loading {
			return
		}
		if p.group == "" && len(p.groups) != 0 {
			a.selectPrivateStickerGroup(p.firstGroup())
		}
	})
	// Made again as it opens or closes.
	// Made again as it opens, and as its tabs change.
	ui.DynamicOn(func() pickerKey {
		e, sm, cl := p.tabs()
		return pickerKey{open.Get(), e.Get(), sm.Get(), cl.Get(), p.revSig().Get()}
	}, func(pk pickerKey) {
		open := pk.open
		const key = "dm-sticker-picker"
		// It grows up out of its button, and goes back into it.
		k := a.growK(key, open, growOpen)
		if k <= growGone && !open {
			return
		}
		from := button.Bounds()
		// What the picker holds, live as it opens and inert as it goes:
		// going, its tiles are pictures, not buttons, and nothing loads.
		fill := func(live bool, body ui.Element) {
			body.Style(s.Padding(privateStickerPanelPadding)).Style(s.Gap(8))
			body.Children(func() {
				title := p.title()
				ui.Text(title).Key("sticker-title").Style(s.FontSize(16), s.FontWeight(600), s.NoShrink(true), s.SingleLine(true)).Label("表情分组：" + title)
				if p.emoji.Get() || p.smallEmoji.Get() || p.classic.Get() {
					a.privateEmojiGrid(chat, ink)
					a.privateStickerTabs(ink)
					return
				}
				ui.ScrollView().Key("sticker-grid").Style(s.Grow(1), s.MinHeight(0), s.Gap(5)).TrackScroll(p.scrollState()).Children(func() {
					passive := !live || p.loading && p.pageGroup != p.group
					ui.Row().Key("sticker-tiles").Style(s.Wrap(true), s.Gap(5), s.Align(s.Center)).Children(func() {
						for _, sticker := range p.page.Items {
							a.privateStickerTile(chat, sticker, passive, ink)
						}
					})
					err := p.err
					if p.group == "" {
						err = p.groupsErr
					}
					switch {
					case p.loading || p.group == "" && p.groupsLoading:
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("正在加载表情…").Style(s.FontSize(12), s.TextColor(ink.muted))
					case err != "":
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(err).Style(s.FontSize(12), s.TextColor(ink.muted))
						// TODO(mygo 1.0): textLink no longer takes a context: give the key to the element it makes with .Key
						textLink("重试", ink.text).Label("重试加载表情").OnClick(func() {
							if !p.openSignal().Get() {
								return
							}
							if p.group == "" {
								a.loadPrivateStickerGroups()
							} else {
								a.loadPrivateStickerPage()
							}
						})
					case p.page.Cursor != "":
						// A short page can have a cursor without providing anything to scroll.
						// TODO(mygo 1.0): textLink no longer takes a context: give the key to the element it makes with .Key
						textLink("加载更多表情", ink.text).OnClick(func() {
							if p.openSignal().Get() {
								a.loadPrivateStickerPage()
							}
						})
						if live {
							// Near the end, ask for the next page: the
							// scroll's place is followed, as a frame
							// build would have read it before.
							ui.Effect(func() {
								at := p.scrollState()
								if at.Y() > 0 && at.MaxY()-at.Y() <= 20 {
									a.loadPrivateStickerPage()
								}
							})
						}
					case len(p.page.Items) == 0:
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("暂无可用表情").Style(s.FontSize(12), s.TextColor(ink.muted))
					}
				})
				a.privateStickerTabs(ink)
			})
		}
		if open {
			ui.PopoverBase(button, p.openSignal(), func(panel ui.Element) {
				panel.Style(s.Width(privateStickerPanelWidth), s.Height(310), s.TextColor(ink.text))
				panel.Label("选择网易云表情")
				a.growInside(panel, key, k, true, from, 14, 20, privateStickerPanelWidth, 310, func(body ui.Element) { fill(true, body) })
			}, ui.Placement{Side: ui.SideTop, Align: s.Start})
			return
		}
		// Going back into its button: the popover builds it no more once
		// closed, so it goes as a ghost where it was, inert, until its
		// growth is gone (growGhost).
		kAnim := a.growKeep(key).kAnim
		ui.Show(func() bool { return kAnim != nil && kAnim.Get() > growGone }, func() {
			a.growGhost(key, k, from, 14, 20, privateStickerPanelWidth, 310, func(body ui.Element) { fill(false, body) })
		})
	})
}

func (a *app) privateStickerTile(chat *privateChat, sticker netease.PrivateSticker, passive bool, ink paneInk) {
	c := ui.Current()
	size, imageSize := float32(52), float32(42)
	if sticker.Width > 0 && sticker.Height > 0 && max(sticker.Width, sticker.Height) <= 64 {
		size, imageSize = 40, 30
	}
	key := sticker.ID.String()
	var cell ui.Element
	if passive {
		// Keep the artwork at full opacity without a send action.
		cell = ui.Row().Key(key).Style(s.NoShrink(true))
	} else {
		label := "发送表情"
		if sticker.Name != "" {
			label += "：" + sticker.Name
		}
		cell = ui.ButtonBase().Key(key).Label(label).Tooltip(label).Disabled(chat.sending)
	}
	cell.Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center), s.Radius(8))
	if !passive {
		cell.Style(s.Hover(s.Background(ink.hover)))
	}
	cell.Children(func() { sticker.URL = a.privateStickerImage(sticker, imageSize, false) })
	if passive {
		return
	}
	cell.Disabled(chat.sending || sticker.URL == "")
	cell.OnClick(func() { a.sendPrivateSticker(chat, sticker, c.Now()) })
}

func (a *app) privateStickerTabs(ink paneInk) {
	// The tab signals the rows below read: made here, as the picker
	// itself is not the only caller (its tests call this directly).
	a.dm.stickers.tabs()
	// TODO(mygo 1.0): .Background(ink.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key("sticker-tabs-divider").Style(s.Height(1), s.NoShrink(true), s.AlignSelf(s.Stretch), s.Margin(0, -privateStickerPanelPadding, 0, -privateStickerPanelPadding), s.Background(ink.line))
	p := &a.dm.stickers
	const size, gap = 40, 6
	const width = privateStickerPanelWidth - 2*privateStickerPanelPadding
	tabButton := func(key, name, hint string) ui.Element {
		if !p.openSignal().Get() {
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			return ui.Row().Key(key).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.TextColor(ink.muted))
		}
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		return ui.ButtonBase().Key(key).Style(s.Width(size), s.Height(size), s.Radius(8), s.TextColor(ink.muted)).Label(name).Tooltip(hint)
	}
	tabContent := func(tab ui.Element, selected bool, content func()) {
		if selected {
			tab.Style(s.TextColor(ink.text))
		}
		tab.Children(func() {
			if selected {
				// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				pill := ui.Box().Key("dm-sticker-tab-pill").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(8), s.Background(ink.hover)).PassThrough(true)
				if a.motion == motionFull {
					// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
					// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
					pill.Style(ui.Animate(&ui.Transition{Animation: motionPane, Match: dmContactPillMatch{stickers: true}}))
				}
			}
			// Keep the glyph above the absolute selection background.
			ui.Row().Key("dm-sticker-tab-icon").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(content)
		})
	}
	remoteTab := func(group netease.PrivateStickerGroup, favorites bool) {
		id, name := group.ID.String(), privateStickerGroupName(group)
		var bmp *ui.Bitmap
		hint := name
		if !favorites {
			var detail string
			bmp, detail = a.privateStickerTabBitmap(id)
			if detail != "" {
				hint += " · " + detail
			}
		}
		tab := tabButton(id, name, hint)
		tabContent(tab, !p.emoji.Get() && !p.smallEmoji.Get() && !p.classic.Get() && id == p.group, func() {
			if favorites {
				// TODO(mygo 1.0): .TextColor(ink.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconHeart).Style(s.Width(22), s.Height(22), s.TextColor(ink.text))
			} else if bmp != nil {
				ui.Image(bmp).Fit(ui.Contain).Style(s.Width(26), s.Height(26))
			} else {
				// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(16), s.Height(16), s.Radius(4), s.Background(ink.hover), s.BorderWidth(1), s.BorderColor(ink.muted))
			}
		})
		if p.openSignal().Get() {
			tab.OnClick(func() {
				e, sm, cl := p.tabs()
				e.Set(false)
				sm.Set(false)
				cl.Set(false)
				if p.group != id {
					a.selectPrivateStickerGroup(id)
				}
			})
		}
	}
	tabs := func() {
		emoji := tabButton("local-emoji", "Emoji 分类", "Emoji")
		tabContent(emoji, p.emoji.Get(), func() {
			// TODO(mygo 1.0): .TextColor(ink.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconPrivateSmile).Style(s.Width(22), s.Height(22), s.TextColor(ink.text))
		})
		if p.openSignal().Get() {
			emoji.OnClick(func() { e, sm, cl := p.tabs(); e.Set(true); sm.Set(false); cl.Set(false) })
		}
		for _, group := range p.groups {
			if privateFavoriteStickerGroup(group.ID.String()) {
				remoteTab(group, true)
			}
		}
		small := tabButton("local-small-emoji", privateSmallEmojiTitle, privateSmallEmojiTitle)
		tabContent(small, p.smallEmoji.Get(), func() {
			marker := privateSmallEmojiMarkers[0]
			// Made again as its picture arrives: opening asks for the
			// cover, and its arrival is what the tab then shows.
			ui.DynamicOn(func() *ui.Bitmap {
				_ = a.art.keyAt(privateSmallEmojiURLs[marker]).Get()
				if p.openSignal().Get() {
					return a.privateSmallEmojiBitmap(marker)
				}
				return bitmap(a.art.peek(privateSmallEmojiURLs[marker]))
			}, func(bmp *ui.Bitmap) {
				if bmp != nil {
					ui.Image(bmp).Fit(ui.Contain).Style(s.Width(26), s.Height(26))
				} else {
					ui.Text("多").Style(s.FontSize(16), s.FontWeight(600), s.SingleLine(true))
				}
			})
		})
		if p.openSignal().Get() {
			small.OnClick(func() { e, sm, cl := p.tabs(); e.Set(false); sm.Set(true); cl.Set(false) })
		}
		classic := tabButton("local-classic-emoji", privateClassicEmojiTitle, privateClassicEmojiTitle)
		tabContent(classic, p.classic.Get(), func() {
			marker := privateClassicEmojiMarkers[0]
			// Only a picture already loaded: the tab alone never asks for one.
			ui.DynamicOn(func() *ui.Bitmap {
				_ = a.art.keyAt(privateSmallEmojiURLs[marker]).Get()
				return bitmap(a.art.peek(privateSmallEmojiURLs[marker]))
			}, func(bmp *ui.Bitmap) {
				if bmp != nil {
					ui.Image(bmp).Fit(ui.Contain).Style(s.Width(21), s.Height(21))
				} else {
					ui.Text("经典").Style(s.FontSize(11), s.FontWeight(600), s.SingleLine(true))
				}
			})
		})
		if p.openSignal().Get() {
			classic.OnClick(func() { e, sm, cl := p.tabs(); e.Set(false); sm.Set(false); cl.Set(true) })
		}
		for _, group := range p.groups {
			if !privateFavoriteStickerGroup(group.ID.String()) {
				remoteTab(group, false)
			}
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if (len(p.groups)+3)*size+(len(p.groups)+2)*gap <= width {
		ui.Row().Key("sticker-groups").Style(s.Height(size), s.NoShrink(true), s.Gap(gap), s.Justify(s.Start)).Children(tabs)
	} else {
		ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(size), s.NoShrink(true), s.Gap(gap), s.Justify(s.Start)).Key("sticker-groups").Children(tabs)
	}
}

func (a *app) privateStickerTabBitmap(id string) (*ui.Bitmap, string) {
	page, visited := a.dm.stickers.pages[id]
	if !visited {
		return nil, "封面等待贴图加载"
	}
	for _, sticker := range page.Items {
		// The page may outlive its artwork in the shared cache.
		art, _ := a.privateStickerArtwork(sticker, false)
		if bmp := bitmap(art); bmp != nil {
			return bmp, ""
		}
		if art == nil {
			return nil, "封面等待贴图加载"
		}
	}
	return nil, "封面暂不可用"
}

func (a *app) privateStickerArtwork(sticker netease.PrivateSticker, animate bool) (*artwork, string) {
	src := sticker.URL
	art := a.privateStickerGet(src, animate)
	if art != nil && art.failed && sticker.AlternateURL != "" {
		src = sticker.AlternateURL
		art = a.privateStickerGet(src, animate)
	}
	return art, src
}

// privateStickerGet asks the cover cache for a sticker and notes it, so
// that closing the messages lets go of every sticker they loaded.
func (a *app) privateStickerGet(src string, animate bool) *artwork {
	key := src
	if animate {
		key += "#sticker" // as getArtwork keys it
	}
	if a.dm.stickerArt == nil {
		a.dm.stickerArt = map[string]bool{}
	}
	a.dm.stickerArt[key] = true
	return a.art.getSticker(src, animate)
}

// Return the same official image URL the picker is showing.
func (a *app) privateStickerImage(sticker netease.PrivateSticker, size float32, animate bool) string {
	src := sticker.URL
	// Made again as its artwork arrives (either address of it: a
	// failed main one falls back to the alternate): the placeholder
	// built while loading is replaced by the picture then.
	at := func() int {
		n := a.art.keyAt(src).Get()
		if sticker.AlternateURL != "" {
			n += a.art.keyAt(sticker.AlternateURL).Get()
		}
		if animate {
			n += a.art.keyAt(src + "#sticker").Get()
			if sticker.AlternateURL != "" {
				n += a.art.keyAt(sticker.AlternateURL + "#sticker").Get()
			}
		}
		return n
	}
	ui.DynamicOn(at, func(int) {
		art, s2 := a.privateStickerArtwork(sticker, animate)
		src = s2
		bmp := bitmap(art)
		a.privateStickerImageNow(sticker, size, animate, art, bmp)
	})
	return src
}

func (a *app) privateStickerImageNow(sticker netease.PrivateSticker, size float32, animate bool, art *artwork, bmp *ui.Bitmap) {
	println("DEBUGIMG2 animate=", animate, "bmpNil=", bmp == nil)
	label := "表情"
	if sticker.Name != "" {
		label += "：" + sticker.Name
	}
	if !animate && bmp != nil {
		ui.Image(bmp).Fit(ui.Contain).Key("sticker-image").Style(s.Width(size), s.Height(size)).Label(label)
		return
	}
	box := ui.Box().Key("sticker-image").Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center)).Role(ui.RoleImage).Label(label)
	if bmp == nil {
		box.Style(s.Radius(8), s.Background(a.pal.hover))
		if art != nil && art.failed {
			box.Role(ui.RoleGroup).Label("图片加载失败").Children(func() {
				ui.Text("加载失败").Style(s.FontSize(10), s.TextColor(a.pal.muted))
			})
		}
		return
	}
	box.Style(s.Radius(8))
	// What comes in fades from nothing, as the artwork lands: once
	// per sticker, not at every rebuild that shows it again.
	fade := func(el ui.Element) ui.Element {
		if a.motionLevel() == motionOff || !a.artFadeFirst(sticker.URL, bmp) {
			return el
		}
		return el.Style(s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: artFade}))
	}
	box.Children(func() {
		if animate && art.sticker != nil && a.motion != motionOff {
			img := ui.Box().Style(s.Width(size), s.Height(size))
			img.Draw(func(p *ui.Painter, r ui.Rect) {
				// Keep the cache entry alive for as long as its frames are drawn.
				art.sticker.paint(p, r)
			})
			// Repainted as each frame of the animation ends: a
			// timer chain, so no frame is asked for in between
			// (a counted animation's chain ends with it). While
			// it fades in, frames are asked for outright, as the
			// fade is itself a motion to draw.
			c := ui.Current()
			var schedule func()
			schedule = func() {
				if d, ok := art.sticker.nextBoundary(c.Now()); ok {
					c.After(d, func() {
						img.Repaint()
						schedule()
					})
				}
			}
			schedule()
			var fadeStart time.Time
			ui.OnFrame(func(f ui.Frame) bool {
				if fadeStart.IsZero() {
					fadeStart = f.Now
				}
				img.Repaint()
				return f.Now.Sub(fadeStart) < artFade.Duration && !art.sticker.finished(f.Now)
			})
			fade(img)
		} else {
			fade(ui.Image(bmp).Fit(ui.Contain).Style(s.Width(size), s.Height(size)))
		}
	})
}

// Use the server history row for a sent sticker, so it only enters once.
func (a *app) sendPrivateSticker(chat *privateChat, sticker netease.PrivateSticker, at time.Time) {
	d := &a.dm
	id := chat.user.UserID
	if !d.open.Get() || d.selected != id || chat.sending {
		return
	}
	d.stickers.openSignal().Set(false)
	chat.setSending(true)
	account, epoch, ctx, client := a.accountGen, d.epoch, d.ctx, d.client
	go func() {
		err := client.SendSticker(ctx, id, sticker)
		a.post(func() { a.privateStickerAnswered(account, epoch, id, err) })
	}()
}

func (a *app) privateStickerAnswered(account, epoch int, id int64, err error) {
	if !a.privateRequestCurrent(account, epoch) {
		return
	}
	chat := a.dm.chats[id]
	chat.setSending(false)
	a.dm.moved()
	if err != nil {
		a.toast.Set("表情发送未确认，请先刷新会话")
		return
	}
	a.refreshPrivateAfterSend(chat)
}
