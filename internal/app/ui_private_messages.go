package app

import (
	"fmt"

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
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	ink := a.inkOn(false)
	mounted := a.dialogProgress("private-messages", 0.3, &open, func(panel ui.Element, k float32, dismissed bool) {
		if dismissed {
			a.requestPrivateClose()
		}
		p.admit(k, d.open, a.motion)
		panel.Style(s.Width(min(940, w-48))).Style(s.Height(max(h-72, 320))).Style(s.TextColor(ink.text)).Label("私信")
		a.privateMessagePane(panel, func() {
			if !p.contents {
				return
			}
			ui.Column().Key("dm-visible-content").Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Row().Style(s.Height(68), s.Padding(0, 20, 0, 34), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text("私信").Style(s.FontSize(20), s.FontWeight(700))
					ui.Box().Style(s.Grow(1))
					// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
					iconButton(iconX, 16, ink.muted, "关闭私信").OnClick(func() {
						a.requestPrivateClose()
					})
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.profile == nil {
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(16)).Children(func() {
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("登录后查看私信").Style(s.TextColor(ink.muted))
						primaryButton("登录", nil, a.pal, false).OnClick(func() {
							a.openLogin()
						})
					})
					return
				}
				ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
					a.privateContacts(min(264, (w-48)*0.34))
					// TODO(mygo 1.0): .Background(ink.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	c := ui.Current()
	d := &a.dm
	ink := a.inkOn(false)
	ui.Column().Key("dm-contacts").Style(s.Width(width), s.NoShrink(true), s.Padding(2, 4, 16, 22), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(ink.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Height(36), s.Margin(0, 10, 0, 0), s.Padding(0, 12, 0, 12), s.Gap(8), s.Radius(999), s.Align(s.Center), s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconSearch).Style(s.Width(15), s.Height(15), s.TextColor(ink.muted))
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep d.query in a *ui.Signal and pass it
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			ui.TextInputBase(&d.query).Placeholder("搜索会话").Key("dm-query").Ref(&d.searchBox).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13)).Label("搜索会话")
		})
		ui.ScrollView().Key("dm-contact-list").TrackScroll(&d.listScroll).Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 10, 0, 0), s.Gap(4)).Children(func() {
			query := strings.ToLower(strings.TrimSpace(d.query))
			viewport := d.listScroll.Bounds()
			// Elements stay local to this build, never in persistent app state.
			var entering []ui.Element
			var contactKeys []privateMessageIdentity
			var keys []privateMessageIdentity
			laidOut := viewport.H > 0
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
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if !selected && row.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Style(s.Background(ink.hover))
				}
				key := privateMessageIdentity{id: contact.User.UserID}
				entering = append(entering, row)
				contactKeys = append(contactKeys, key)
				bounds := row.LayoutBounds()
				laidOut = laidOut && bounds.H > 0
				inViewport := viewport.H > 0 && bounds.H > 0 && bounds.Y < viewport.Y+viewport.H && bounds.Y+bounds.H > viewport.Y
				if inViewport {
					keys = append(keys, key)
				}
				row.Children(func() {
					if selected {
						// TODO(mygo 1.0): .Background(ink.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(ink.line) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(…), s.BorderColor(…), or the style s.Dynamic(func() s.Attr {…})
						pill := ui.Box().Key("dm-contact-pill").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(14), s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line)).PassThrough(true)
						if a.motion == motionFull {
							// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
							// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
							pill.Style(ui.Animate(&ui.Transition{Animation: motionPane, Match: dmContactPillMatch{}}))
						}
					}
					a.privateAvatar(contact.User, 38, ink.hover, inViewport)
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Text(name).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true))
						// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(contact.Summary).Style(s.FontSize(11.5), s.TextColor(ink.muted), s.SingleLine(true))
						if contact.Time > 0 {
							// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
			if shown > 0 && !laidOut {
				// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
				c.AnimationFrame() // Measure new rows before looking up their avatars.
			}
			a.preparePrivateContactsIn(query, keys, laidOut)
			for i, row := range entering {
				shown := d.contactsIn.progress(contactKeys[i], a.motion)
				if d.contactsIn.pending && a.motion != motionOff {
					shown = 0
				}
				a.privateEntranceStyle(row, shown, 8)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if d.err != "" {
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(d.err).Style(s.FontSize(12), s.TextColor(ink.muted), s.LineHeight(1.4))
				// TODO(mygo 1.0): textLink no longer takes a context: give the key to the element it makes with .Key
				textLink("重试会话", ink.text).Disabled(d.loading).OnClick(func() {
					a.loadPrivateContacts(false)
				})
			} else if d.loaded && shown == 0 {
				label := "暂无私信"
				if query != "" {
					label = "没有匹配的会话"
				}
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(s.FontSize(12), s.TextColor(ink.muted))
			}
			// TODO(mygo 1.0): textLink no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if d.more && textLink("更多会话", ink.text).Disabled(d.loading).Clicked() {
				a.loadPrivateContacts(true)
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
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("选择一个会话开始聊天").Style(s.FontSize(14), s.TextColor(ink.muted))
			})
			return
		}
		ui.Column().Key("dm-viewport").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			ui.Column().Key(chat.user.UserID).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(12)).
				Children(func() { a.privateChatContent(chat) })
		})
		t := c.Theme()
		// TODO(mygo 1.0): ui.TextAreaBase takes a signal in 1.0, not a pointer: keep chat.draft in a *ui.Signal and pass it
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MinHeight(t.Space(20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		composer := ui.TextAreaBase(&chat.draft).
			Placeholder("输入消息…").Key(fmt.Sprintf("dm-compose-%d", chat.user.UserID)).
			Bind(&d.composer).Label("私信内容").
			Style(s.Padding(t.Space(1.5), t.Space(2.5)), s.Height(80), s.MinHeight(t.Space(20)), s.Radius(14), s.Background(s.Palette.
				Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border), s.FontSize(13)).FocusRing(false)
		if caret := d.stickers.emojiCaret; caret != nil {
			composer.SetTextSelection(*caret, *caret)
			d.stickers.emojiCaret = nil
		}
		// The platform owns IME keys. The pinned MyGo can still deliver a
		// plain Enter during marked text, so leave that composition intact.
		composing := composer.Composing()
		composer.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 {
				return false
			}
			if !composing {
				chat.draft = k.Text()
				a.sendPrivateMessage(time.Now())
				if chat.draft == "" {
					k.SetText("")
				}
			}
			return true
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			a.privateStickerButton(chat, ink)
			// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d / 1000 · Enter 发送 · Shift+Enter 换行", len([]rune(chat.draft))).Style(s.FontSize(10.5), s.TextColor(ink.faint), s.Grow(1), s.Shrink(1), s.MinWidth(0))
			// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
			primaryButton("发送", nil, a.pal, chat.sending || strings.TrimSpace(chat.draft) == "" || len([]rune(chat.draft)) > 1000).OnClick(func() {
				a.sendPrivateMessage(c.Now())
				d.composer.Focus()
			})
		})
	})
}

func (a *app) privateChatContent(chat *privateChat) {
	c := ui.Current()
	ink := a.inkOn(false)
	historyReady := chat.historyRows != nil && chat.historyCount == len(chat.messages)
	if historyReady && chat.loaded && a.privateReading(chat.user.UserID) && chat.history.AtEnd() {
		if (chat.unread > 0 || chat.hasNewTail) && a.privateChatReadReady(chat) {
			chat.clearPrivateUnread()
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(time.Millisecond)
		}
	}
	ui.Row().Style(s.Height(46), s.Gap(10), s.Align(s.Center)).Children(func() {
		a.privateAvatar(chat.user, 36, ink.hover, true)
		ui.Text(privateDisplayName(chat.user.Nickname)).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
		// TODO(mygo 1.0): textLink no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if (chat.unread > 0 || chat.hasNewTail) && textLink("有新消息", a.pal.accent).Clicked() {
			chat.history.ScrollToEnd()
		}
		// TODO(mygo 1.0): textLink no longer takes a context: give the key to the element it makes with .Key
		textLink("查看主页", ink.muted).OnClick(func() {
			id := chat.user.UserID
			a.closePrivateMessages()
			a.open(route{page: pageUser, id: id})
		})
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		refresh := iconButton(iconRefresh, 15, ink.muted, "刷新消息").Disabled(chat.loading)
		if chat.err != "" {
			refresh.Tooltip(chat.err)
		}
		refresh.OnClick(func() {
			a.loadPrivateHistory(false)
		})
	})
	chat.prepareHistoryRows()
	entries := chat.historyRows // an inline retry/older action may invalidate the next build
	a.preparePrivateMessagesIn(chat, historyReady)
	if chat.bottom {
		chat.history.ScrollToEnd()
		chat.bottom = false
	}
	chat.history.FollowAnimation = nil
	if a.motion == motionFull {
		chat.history.FollowAnimation = &privateHistoryFollow
	}
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	// TODO(mygo 1.0): ItemKey is gone: a collection's key is its second argument (ui.List(items, key, row))
	list := ui.List(&chat.history, len(entries)).Key(fmt.Sprintf("dm-history-%d", chat.user.UserID)).
		Label("私信消息列表").Style(s.Grow(1), s.MinHeight(0), s.Gap(12), s.Padding(4, 0)).
		ItemKey(func(i int) any { return entries[i].key })
	if a.dm.messagesIn.pending && (len(chat.messages) > 0 || len(chat.outgoing) > 0) {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		list.Style(ui.LiveOpacity(float32(0))) // Measure the tail without flashing the previous viewport.
	}
	// TODO(mygo 1.0): .Rows is not in 1.0: see docs/ui/migration.md
	list.Rows(func(item ui.ListRow) {
		cc := item.Context
		entry := entries[item.Index]
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch entry.key.kind {
		case privateHistoryOlder:
			textLink(cc.Key("dm-older"), "加载更早消息", ink.muted).Disabled(chat.loading).OnClick(func() {
				a.loadPrivateHistory(true)
			})
		case privateHistoryTime:
			// TODO(mygo 1.0): .TextColor(ink.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(cc, privateMessageTime(entry.time)).Style(s.FontSize(11), s.TextColor(ink.faint), s.TextAlign(s.Center))
		case privateHistoryError:
			ui.Column(cc).Style(s.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(cc, chat.err).Style(s.FontSize(12), s.TextColor(ink.muted))
				textLink(cc.Key("dm-history-retry"), "重试消息", ink.text).Disabled(chat.loading).OnClick(func() {
					a.loadPrivateHistory(false)
				})
			})
		case privateHistoryEmpty:
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(cc, "暂无消息").Style(s.FontSize(13), s.TextColor(ink.muted))
		case privateHistoryEnd:
			ui.Box(cc).Style(s.Height(1))
		case privateHistoryOutgoing:
			a.privateOutgoingRow(cc, entry.outgoing, &chat.history)
		case privateHistoryMessage:
			msg := chat.messages[entry.message].WithContentCache()
			chat.messages[entry.message] = msg
			own := msg.From.UserID == a.profile.UserID
			row := ui.Row(cc.Key(entry.key.message)).Style(s.Align(s.Start))
			a.privateMessageMotion(cc, row, chat, msg)
			row.Children(func() {
				if own {
					ui.Box(cc).Style(s.Grow(1))
				}
				if sticker := msg.Content().Sticker; sticker != nil {
					a.privateStickerImage(cc, *sticker, 112, true)
				} else {
					a.privateMessageBubble(cc, msg, own)
				}
				if !own {
					ui.Box(cc).Style(s.Grow(1))
				}
			})
		}
	})
	if !historyReady && chat.loaded && a.privateReading(chat.user.UserID) {
		// Check after the new list has committed its tail, including when
		// reduced motion and zero local unread would otherwise leave it idle.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Millisecond)
	} else {
		a.markPrivateRead(chat)
	}
}
func privateMessageTime(ms int64) string { return time.UnixMilli(ms).Format("01-02 15:04") }

func privateDisplayName(nickname string) string {
	if strings.TrimSpace(nickname) == "" {
		return "私信联系人"
	}
	return nickname
}
