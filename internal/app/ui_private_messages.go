package app

import (
	"fmt"
	"slices"

	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) privateMessagesPanel() {
	c := ui.Current()
	d := &a.dm
	p := &d.presentation
	open := d.open
	ui.Watch(open.Get, func(v, was bool) {
		if was && !v {
			a.privateClosed()
		}
	})
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	ink := a.inkOn(false)
	mounted := a.dialogProgress("private-messages", 0.3, open, func(panel ui.Element, k float32, dismissed bool) {
		if dismissed {
			a.requestPrivateClose()
		}
		p.admit(k, d.open.Get(), a.motionLevel(), d.moved)
		panel.Style(s.Width(min(940, w-48))).Style(s.Height(max(h-72, 320))).Style(s.TextColor(ink.text)).Label("私信")
		a.privateMessagePane(panel, func() {
			// Made again as the inbox and the chat change.
			// What it holds comes in as the pane grows: followed as the growth
			// moves, and the panel made again as it does.
			if an := a.growKeep("private-messages").kAnim; an != nil {
				was := p.contents
				ui.Watch(an.Get, func(v, _ float32) {
					// At growGone, not 0: the dialog's own watch lets
					// the layer go there, taking this watch with it.
					if !d.open.Get() && v <= growGone {
						// The shared dialog keeps its content while it
						// closes; once it is gone, so is what it held.
						a.privatePresentationGone()
						return
					}
					p.admit(v, d.open.Get(), a.motionLevel(), d.moved)
					if p.contents != was {
						was = p.contents
						// After the flush: a write in a watch's own apply waits
						// for the next one.
						ui.Current().After(time.Millisecond, d.moved)
					}
				})
			}
			ui.DynamicOn(d.at().Get, func(int) {
				if !p.contents {
					return
				}
				ui.Column().Key("dm-visible-content").Style(s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Row().Style(s.Height(68), s.Padding(0, 20, 0, 34), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Text("私信").Style(s.FontSize(20), s.FontWeight(700))
						ui.Box().Style(s.Grow(1))
						iconButton(iconX, 16, ink.muted, "关闭私信").OnClick(func() {
							a.requestPrivateClose()
						})
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if a.profile == nil {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(16)).Children(func() {
							ui.Text("登录后查看私信").Style(s.TextColor(ink.muted))
							primaryButton("登录", nil, a.pal, false).OnClick(func() {
								a.openLogin()
							})
						})
						return
					}
					ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
						a.privateContacts(min(264, (w-48)*0.34))
						ui.Box().Style(s.Width(0.5), s.Background(ink.line))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if p.chat || d.selected == 0 {
							a.privateChatBody()
						} else {
							ui.Box().Key("dm-chat-wait").Style(s.Grow(1), s.MinWidth(0))
						}
					})
				})

			})
		})
	})
	if !mounted {
		*p = privatePresentation{}
		if d.shown {
			// Its rows, stickers and avatars are garbage now, which an idle app
			// would keep for minutes, their textures with them.
			d.shown = false
			a.art.letGo(d.stickerArt)
			d.stickerArt = nil
			a.releaseSoon()
		}
	} else {
		d.shown = true
	}
}

func (a *app) privateContacts(width float32) {
	d := &a.dm
	ink := a.inkOn(false)
	ui.Column().Key("dm-contacts").Style(s.Width(width), s.NoShrink(true), s.Padding(2, 4, 16, 22), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Height(36), s.Margin(0, 10, 0, 0), s.Padding(0, 12, 0, 12), s.Gap(8), s.Radius(999), s.Align(s.Center), s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line)).Children(func() {
			ui.Icon(iconSearch).Style(s.Width(15), s.Height(15), s.TextColor(ink.muted))
			queryIn := ui.NewSignal(d.query)
			in := ui.TextInputBase(queryIn).Placeholder("搜索会话").Style(s.Grow(1), s.MinWidth(0), s.FontSize(13)).Key("dm-query").Label("搜索会话").Ref(&d.searchBox)
			in.OnChange(func() {
				d.query = queryIn.Get()
				// The list below is made from the query as the
				// panel is made: the panel rebuilt is what filters.
				d.moved()
			})
		})
		lst := ui.ScrollView().Key("dm-contact-list").Label("dm-contact-list")
		lst.TrackScroll(d.listScroll).Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 10, 0, 0), s.Gap(4)).Children(func() {
			query := strings.ToLower(strings.TrimSpace(d.query))
			// Elements stay local to this build, never in persistent app state.
			var entering []ui.Element
			var contactKeys []privateMessageIdentity
			shown := 0
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, contact := range d.contacts {
				name := privateDisplayName(contact.User.Nickname)
				if !strings.Contains(strings.ToLower(name), query) {
					continue
				}
				shown++
				row := ui.ButtonBase().Key(contact.User.UserID).Style(s.Padding(10, 8), s.Radius(14), s.Gap(10), s.Align(s.Center), s.BorderWidth(0.5), s.BorderColor(s.Transparent)).FocusRing(false).Label("会话：" + name)
				selected := d.selected == contact.User.UserID
				if !selected {
					row.Style(s.Hover(s.Background(ink.hover)), ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
				}
				key := privateMessageIdentity{id: contact.User.UserID}
				entering = append(entering, row)
				contactKeys = append(contactKeys, key)
				row.Children(func() {
					if selected {
						pill := ui.Box().Key("dm-contact-pill").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(14), s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line)).PassThrough(true)
						if a.motion == motionFull {
							pill.Style(ui.Animate(&ui.Transition{Animation: motionPane, Match: dmContactPillMatch{}}))
						}
					}
					a.privateAvatar(contact.User, 38, ink.hover, func() bool {
						// Reading the scroll place ties the avatar's
						// remake to scrolling: it follows the row into
						// and out of the list's viewport. The bounds
						// are the last layout's, so a row not yet laid
						// out, or outside the list, does not show.
						_ = d.listScroll.Y()
						rb, lb := row.Bounds(), lst.Bounds()
						return rb.H > 0 && lb.H > 0 && rb.Y < lb.Y+lb.H && rb.Y+rb.H > lb.Y
					})
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Text(name).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true))
						ui.Text(contact.Summary).Style(s.FontSize(11.5), s.TextColor(ink.muted), s.SingleLine(true))
						if contact.Time > 0 {
							ui.Text(privateMessageTime(contact.Time)).Style(s.FontSize(10.5), s.TextColor(ink.faint))
						}
					})
					if chat := d.chats[contact.User.UserID]; chat != nil && chat.unread > 0 {
						privateUnreadBadge(chat.unread, "会话未读私信")
					}
				})
				row.OnClick(func() {
					a.selectPrivateChat(contact.User)
				})
			}
			// The entrance batch is the rows the viewport shows, which
			// only the layout after this build knows: follow frames
			// from this build (a loop made in an effect would die
			// with it) until the batch is taken, then stop.
			var prevKeys []privateMessageIdentity
			ui.OnFrame(func(f ui.Frame) bool {
				if d.contactsIn.clock != nil {
					d.contactsIn.clock.Set(f.Now)
				}
				if d.contactsIn.pending {
					keys, laidOut := a.privateVisibleContactKeys(lst, entering, contactKeys)
					// The first laid-out frame may still precede the
					// scroll restore (a reopened panel): take the batch
					// only once the visible set stands for two frames.
					if laidOut && !slices.Equal(keys, prevKeys) {
						prevKeys = keys
						laidOut = false
					}
					a.preparePrivateContactsIn(query, keys, laidOut)
				}
				return d.contactsIn.pending || !d.contactsIn.finishedAt(f.Now, a.motion)
			})
			for i, row := range entering {
				shown := d.contactsIn.progress(contactKeys[i], a.motion)
				if d.contactsIn.pending && a.motion != motionOff {
					shown = 0
				}
				a.privateEntranceStyle(row, shown, 8)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if d.err != "" {
				ui.Text(d.err).Style(s.FontSize(12), s.TextColor(ink.muted), s.LineHeight(1.4))
				textLink("重试会话", ink.text).Disabled(d.loading).OnClick(func() {
					a.loadPrivateContacts(false)
				})
			} else if d.loaded && shown == 0 {
				label := "暂无私信"
				if query != "" {
					label = "没有匹配的会话"
				}
				ui.Text(label).Style(s.FontSize(12), s.TextColor(ink.muted))
			}
			if d.more {
				textLink("更多会话", ink.text).Disabled(d.loading).OnClick(func() {
					a.loadPrivateContacts(true)
				})
			}
		})
	})
}

func (a *app) privateChatBody() {
	c := ui.Current()
	d := &a.dm
	ink := a.inkOn(false)
	chat := d.chats[d.selected]
	ui.Column().Key("dm-body").Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.MinHeight(0), s.Padding(0, 24, 20, 20), s.Gap(12)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if chat == nil {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text("选择一个会话开始聊天").Style(s.FontSize(14), s.TextColor(ink.muted))
			})
			return
		}
		ui.Column().Key("dm-viewport").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			ui.Column().Key(chat.user.UserID).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(12)).
				Children(func() { a.privateChatContent(chat) })
		})
		t := c.Theme()
		if chat.sendingSig == nil {
			chat.sendingSig = ui.NewSignal(chat.sending)
		}
		draft := chat.draftSig
		if draft == nil {
			draft = ui.NewSignal(chat.draft)
			chat.draftSig = draft // the emoji picker inserts into it
		} else if draft.Peek() != chat.draft {
			// The app writes the draft too, as a send clears it: the
			// composer follows the field.
			draft.Set(chat.draft)
		}
		composer := ui.TextAreaBase(draft).
			Placeholder("输入消息…").
			OnChange(func() { chat.draft = draft.Get() })
		if caret := d.stickers.emojiCaret; caret != nil {
			composer.SetTextSelection(*caret, *caret)
			d.stickers.emojiCaret = nil
		}
		// The platform owns IME keys. The pinned MyGo can still deliver a
		// plain Enter during marked text, so leave that composition intact.
		composer.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 {
				return false
			}
			if !composer.Composing() {
				chat.draft = draft.Get()
				a.sendPrivateMessage(time.Now())
				if chat.draft == "" {
					k.SetText("")
					draft.Set("")
				}
			}
			return true
		})
		composer.Style(s.Padding(t.Space(1.5), t.Space(2.5)), s.Height(80), s.MinHeight(t.Space(20)), s.Radius(14), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.FontSize(13)).
			Key(fmt.Sprintf("dm-compose-%d", chat.user.UserID)).
			Label("私信内容").FocusRing(false)
		d.composer = composer
		if d.focusComposer {
			// The chat was made again around the draft: the new field
			// takes back the focus, once the frame that removes the old
			// one has let go of it.
			d.focusComposer = false
			c.After(time.Millisecond, func() {
				if d.composer != nil {
					d.composer.Focus()
				}
			})
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			a.privateStickerButton(chat, ink)
			ui.Text(func() string {
				return fmt.Sprintf("%d / 1000 · Enter 发送 · Shift+Enter 换行", len([]rune(draft.Get())))
			}).Style(s.FontSize(10.5), s.TextColor(ink.faint), s.Grow(1), s.Shrink(1), s.MinWidth(0))
			// The button follows the draft: what is typed enables it, and
			// what is sent disables it again.
			ui.DynamicOn(func() bool {
				return chat.sendingSig.Get() || strings.TrimSpace(draft.Get()) == "" || len([]rune(draft.Get())) > 1000
			}, func(disabled bool) {
				primaryButton("发送", nil, a.pal, disabled).OnClick(func() {
					a.sendPrivateMessage(c.Now())
					d.composer.Focus()
				})
			})
		})
	})
}

func (a *app) privateChatContent(chat *privateChat) {
	ink := a.inkOn(false)
	historyReady := chat.historyRows != nil && chat.historyCount == len(chat.messages)
	if historyReady && chat.loaded && a.privateReading(chat.user.UserID) && chat.history.AtEnd() {
		if (chat.unread > 0 || chat.hasNewTail) && a.privateChatReadReady(chat) {
			// Clears the unread counts and bumps readRev, which
			// the head below follows (no redraw could undo the
			// made-once head's 有新消息 link).
			chat.clearPrivateUnread()
		}
	}
	if chat.readRev == nil {
		chat.readRev = ui.NewSignal(0)
	}
	ui.DynamicOn(chat.readRev.Get, func(int) {
		ui.Row().Style(s.Height(46), s.Gap(10), s.Align(s.Center)).Children(func() {
			a.privateAvatar(chat.user, 36, ink.hover, func() bool { return true })
			ui.Text(privateDisplayName(chat.user.Nickname)).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
			if chat.unread > 0 || chat.hasNewTail {
				textLink("有新消息", a.pal.accent).OnClick(func() {
					chat.history.ScrollToEnd()
				})
			}
			textLink("查看主页", ink.muted).OnClick(func() {
				id := chat.user.UserID
				a.closePrivateMessages()
				a.open(route{page: pageUser, id: id})
			})
			refresh := iconButton(iconRefresh, 15, ink.muted, "刷新消息").Disabled(chat.loading)
			if chat.err != "" {
				refresh.Tooltip(chat.err)
			}
			refresh.OnClick(func() {
				a.loadPrivateHistory(false)
			})
		})
	})
	// The chat's list is made once for it, its rows following; the rest of
	// the pane may be made again around it.
	if a.dm.chatKey == nil {
		a.dm.chatKey = ui.NewSignal(int64(0))
	}
	ui.DynamicOn(a.dm.chatKey.Get, func(int64) {
		// While the entrance is still pending, the tail jump this
		// build owes (a switch or reopen just asked for it) must
		// survive the rows being prepared: that looks at the list
		// made for the previous showing, which shows a reading
		// place, not this jump being cancelled.
		owedBottom := chat.bottom && a.dm.messagesIn.pending
		chat.prepareHistoryRows()
		if owedBottom {
			chat.bottom = true
		}

		a.preparePrivateMessagesIn(chat)
		// The history list, a row for each entry as it comes into view.
		list := ui.List(chat.rowsSig, func(e privateHistoryEntry) privateHistoryKey { return e.key }, func(entry privateHistoryEntry, item ui.ListRow) {
			switch entry.key.kind {
			case privateHistoryOlder:
				textLink("加载更早消息", ink.muted).Disabled(chat.loading).OnClick(func() {
					a.loadPrivateHistory(true)
				})
			case privateHistoryTime:
				ui.Text(privateMessageTime(entry.time)).Style(s.FontSize(11), s.TextColor(ink.faint), s.TextAlign(s.Center))
			case privateHistoryError:
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Text(chat.err).Style(s.FontSize(12), s.TextColor(ink.muted))
					textLink("重试消息", ink.text).Disabled(chat.loading).OnClick(func() {
						a.loadPrivateHistory(false)
					})
				})
			case privateHistoryEmpty:
				ui.Text("暂无消息").Style(s.FontSize(13), s.TextColor(ink.muted))
			case privateHistoryEnd:
				ui.Box().Style(s.Height(1))
			case privateHistoryOutgoing:
				a.privateOutgoingRow(entry.outgoing, &chat.history)
			case privateHistoryMessage:
				msg := chat.messages[entry.message].WithContentCache()
				chat.messages[entry.message] = msg
				own := msg.From.UserID == a.profile.UserID
				row := ui.Row().Key(entry.key.message).Style(s.Align(s.Start))
				a.privateMessageMotion(row, chat, msg)
				row.Children(func() {
					if own {
						ui.Box().Style(s.Grow(1))
					}
					if sticker := msg.Content().Sticker; sticker != nil {
						a.privateStickerImage(*sticker, 112, true)
					} else {
						// A media card's later metadata arrives
						// after the row is made: the bubble is
						// made again when what it shows changes,
						// the panel revision telling the key
						// when to look again.
						ui.DynamicOn(func() privateMediaBubbleKey {
							_ = a.dm.at().Get()
							if media := msg.Content().Media; media != nil {
								resolved := a.privateMedia(*media)
								return privateMediaBubbleKey{resolved.Kind, resolved.ID, resolved.Title, resolved.Subtitle, resolved.CoverURL}
							}
							return privateMediaBubbleKey{}
						}, func(privateMediaBubbleKey) {
							a.privateMessageBubble(msg, own)
						})
					}
					if !own {
						ui.Box().Style(s.Grow(1))
					}
				})
			}
		})
		list.Key(fmt.Sprintf("dm-history-%d", chat.user.UserID))
		list.Label("私信消息列表")
		// The panel is made again as its data changes, this list with it:
		// where it shows is kept in the chat's scroll state, as the track
		// list's is, rather than lost to the top on every arrival. The
		// state restores by the anchor row's key, so rows prepended
		// above it do not move the reading place.
		if chat.historyScroll == nil {
			chat.historyScroll = ui.NewScrollState()
		}
		list.TrackScroll(chat.historyScroll)
		list.Style(s.Grow(1), s.MinHeight(0), s.Gap(12), s.Padding(4, 0))
		// The chat keeps the list shown, which the rest of it scrolls and reads.
		// It is a value of ListElement, sharing the element and its state.
		chat.history = *list
		chat.historyMade = true
		// (The anchor restoration itself is below, once the list is
		// bound.)
		if chat.bottom {
			// Follow the end while it shows: the list may be made again
			// before it gets there, so it jumps on every frame until it is.
			list.FollowEnd()
			chat.history.ScrollToEnd()
		}
		// Reading follows the scroll: reaching the end ends the jump and
		// sends the read acknowledgement, in a frame the view does not run
		// again.
		ui.Watch(chat.history.AtEnd, func(atEnd, _ bool) {
			if !atEnd {
				return
			}
			chat.bottom = false
			if !chat.loaded || !a.privateReading(chat.user.UserID) {
				return
			}
			if (chat.unread > 0 || chat.hasNewTail) && a.privateChatReadReady(chat) {
				chat.clearPrivateUnread()
			}
			a.markPrivateRead(chat)
		})
		if a.motion == motionFull {
			chat.history.FollowAnimation(privateHistoryFollow)
		}
		if a.dm.messagesIn.pending {
			// Measure the tail without flashing the previous viewport; the
			// rows paint as the entrance begins.
			shown := a.historyShownSignal()
			list.Style(ui.LiveOpacity(func() float32 {
				if shown.Get() {
					return 1
				}
				return 0
			}))
			// The batch is taken from the committed viewport, which
			// this build has not laid out yet: follow frames from
			// this build until the entrance begins, then stop. A
			// loop made in an effect would die with that effect.
			ui.OnFrame(func(f ui.Frame) bool {
				if a.dm.messagesIn.clock != nil {
					a.dm.messagesIn.clock.Set(f.Now)
				}
				if a.dm.messagesIn.pending {
					a.preparePrivateMessagesIn(chat)
				}
				return a.dm.messagesIn.pending || !a.dm.messagesIn.finishedAt(f.Now, a.motion)
			})
		}
	})
	// markPrivateRead self-guards while the history list is not
	// committed yet, and the panel is made again as messages arrive
	// (dm.at), which asks again then; no timer needs to re-ask.
	if chat.loaded && a.privateReading(chat.user.UserID) {
		a.markPrivateRead(chat)
	}
}

// privateMediaBubbleKey is what a bubble shows of its media: the card
// is made again when any of it changes.
type privateMediaBubbleKey struct {
	kind                   string
	id                     int64
	title, subtitle, cover string
}

func privateMessageTime(ms int64) string { return time.UnixMilli(ms).Format("01-02 15:04") }

func privateDisplayName(nickname string) string {
	if strings.TrimSpace(nickname) == "" {
		return "私信联系人"
	}
	return nickname
}
