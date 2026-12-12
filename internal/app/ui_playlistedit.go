package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The listener's own playlists: making them, renaming them, deleting them,
// and adding songs to them or taking songs out.

// These edit playlists with NetEase; tests replace them.
var (
	createPlaylist     = netease.CreatePlaylist
	renamePlaylist     = netease.RenamePlaylist
	addToPlaylist      = netease.AddToPlaylist
	removeFromPlaylist = netease.RemoveFromPlaylist
	deletePlaylist     = netease.DeletePlaylist
	savePlaylist       = netease.SubscribePlaylist
)

// nameDialog asks for a playlist's name: a new one's, or one's new name.
type nameDialog struct {
	open *ui.Signal[bool]
	name string
	// nameSig is the field's text as a signal, kept with the dialog:
	// a signal made per build seeded from name raced openNaming's
	// flush (the caller writes name after opening), so the field
	// showed the last name renamed or nothing at all.
	nameSig *ui.Signal[string]
	rename  int64           // the playlist renamed, or 0 to make one
	add     *netease.Track  // the song to add to the playlist made, if any
	addAll  []netease.Track // or the songs, as the queue's 全部加入歌单
	busy    bool            // NetEase is making the playlist
}

// deleteDialog asks whether to delete one of the listener's playlists.
type deleteDialog struct {
	open *ui.Signal[bool]
	id   int64
	name string
}

// editable returns the listener's playlist id if they may edit its songs
// and name, or nil: the liked songs' are their hearts'.
func (a *app) editable(id int64) *netease.Playlist {
	for i := range a.mine {
		if a.mine[i].ID == id && a.mine[i].SpecialType != 5 {
			return &a.mine[i]
		}
	}
	return nil
}

// isSaved reports whether the listener saved playlist pl, as its page or
// the sidebar says.
func (a *app) isSaved(pl *netease.Playlist) bool {
	return pl.Subscribed || slices.ContainsFunc(a.saved, func(s netease.Playlist) bool { return s.ID == pl.ID })
}

// savable reports whether the listener may save playlist pl: anyone's but
// their own. Signed out, saving asks them to sign in.
func (a *app) savable(pl *netease.Playlist) bool {
	return a.profile == nil || pl.Creator.UserID != a.profile.UserID
}

// toggleSaved saves playlist pl for the listener, or unsaves it, at once
// in the app and then with NetEase, going back if NetEase refuses. Signed
// out, it asks the listener to sign in.
func (a *app) toggleSaved(pl netease.Playlist) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	id := pl.ID
	if a.savingPl[id] {
		return
	}
	if a.savingPl == nil {
		a.savingPl = map[int64]bool{}
	}
	a.savingPl[id] = true
	save := !a.isSaved(&pl)
	at := a.setSaved(pl, save, 0)
	uid := a.profile.UserID
	go func() {
		err := savePlaylist(id, save)
		a.post(func() {
			delete(a.savingPl, id)
			switch {
			case a.profile == nil || a.profile.UserID != uid:
				// Signed out or in as someone else meanwhile.
			case err != nil:
				a.setSaved(pl, !save, max(at, 0))
				a.toast.Set("操作失败，请稍后再试")
			case save:
				a.say("save-playlist", "已收藏")
			default:
				a.say("save-playlist", "已取消收藏")
			}
		})
	}()
}

// setSaved marks playlist pl saved or not, on its page and in the sidebar,
// where a saved one goes at index at, and returns where it was there, or
// -1.
func (a *app) setSaved(pl netease.Playlist, save bool, at int) int {
	if loaded := a.playlists[pl.ID]; loaded != nil {
		// Counted in among those who saved it, or out.
		if a.isSaved(loaded) != save {
			if save {
				loaded.SubscribedCount++
			} else if loaded.SubscribedCount > 0 {
				loaded.SubscribedCount--
			}
		}
		loaded.Subscribed = save
	}
	// A new slice, not shifting the one the sidebar may be listing.
	saved := slices.Clone(a.saved)
	was := slices.IndexFunc(saved, func(s netease.Playlist) bool { return s.ID == pl.ID })
	if was >= 0 {
		saved = slices.Delete(saved, was, was+1)
	}
	if save {
		pl.Subscribed = true
		pl.Tracks, pl.TrackIDs = nil, nil
		saved = slices.Insert(saved, min(at, len(saved)), pl)
	}
	a.saved = saved
	// The sidebar's lists and the playlist page follow it: the
	// optimistic mark and its refusal both show at once there,
	// where a redraw alone kept the old button and count.
	if a.listRev != nil {
		a.listRev.Set(a.listRev.Get() + 1)
	}
	a.playlistRev().Set(a.playlistRev().Peek() + 1)
	return was
}

// loadMine loads the playlists the listener uid made and saved.
func (a *app) loadMine(uid int64) {
	go func() {
		made, saved, err := netease.UserPlaylists(uid)
		a.post(func() {
			if err == nil && a.profile != nil && a.profile.UserID == uid {
				a.mine, a.saved = made, saved
			}
		})
	}()
}

// playlistChanged forgets what was loaded of playlist id, which NetEase
// changed: loaded anew if shown, and the sidebar's covers with it.
func (a *app) playlistChanged(id int64) {
	delete(a.playlists, id)
	if a.route.Get().page == pagePlaylist && a.route.Get().id == id {
		a.loadPlaylist(id, false)
	}
	if a.profile != nil {
		a.loadMine(a.profile.UserID)
	}
}

// newPlaylist asks for the name of a playlist to make, then adds tr to it
// if set. Signed out, it asks the listener to sign in.
func (a *app) newPlaylist(tr *netease.Track) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	a.openNaming()
	a.naming.add = tr
}

// newPlaylistOf is newPlaylist for many songs: they are added to the
// playlist made. name, if any, is the field's starting text, seeded
// before the dialog opens (a signal made per build raced the flush
// and showed the last name instead).
func (a *app) newPlaylistOf(tracks []netease.Track, name string) {
	a.naming.name = name
	a.newPlaylist(nil)
	if a.naming.open.Get() {
		a.naming.addAll = tracks
	}
}

// startRename asks for a new name for the listener's playlist pl.
func (a *app) startRename(pl *netease.Playlist) {
	a.naming.name, a.naming.rename = pl.Name, pl.ID
	a.openNaming()
}

// submitName makes the playlist named, or renames one: at once in the app,
// as NetEase may refuse, when renaming.
func (a *app) submitName() {
	d := &a.naming
	name := strings.TrimSpace(d.name)
	if name == "" || d.busy {
		return
	}
	if d.rename != 0 {
		id := d.rename
		d.open.Set(false)
		pl := a.editable(id)
		if pl == nil || pl.Name == name {
			return
		}
		old := pl.Name
		a.setPlaylistName(id, name)
		// What shows the name, the page and the sidebar, made again.
		a.listRev.Set(a.listRev.Get() + 1)
		a.settingsRev.Set(a.settingsRev.Get() + 1)
		go func() {
			err := renamePlaylist(id, name)
			a.post(func() {
				if err != nil {
					a.setPlaylistName(id, old)
					a.listRev.Set(a.listRev.Get() + 1)
					a.settingsRev.Set(a.settingsRev.Get() + 1)
					a.toast.Set("重命名失败，请稍后再试")
				}
			})
		}()
		return
	}
	d.busy = true
	add, addAll := d.add, d.addAll
	gen := a.accountGen
	go func() {
		pl, err := createPlaylist(name)
		a.post(func() { a.playlistCreated(gen, pl, err, add, addAll) })
	}()
}

// playlistCreated shows a playlist just made, and adds the songs it was made
// for, unless another login took the place of the one that made it.
func (a *app) playlistCreated(gen int, pl *netease.Playlist, err error, add *netease.Track, addAll []netease.Track) {
	a.naming.busy = false
	if gen != a.accountGen {
		a.naming.open.Set(false)
		return
	}
	if err != nil {
		a.toast.Set("创建歌单失败，请稍后再试")
		return
	}
	a.naming.open.Set(false)
	// Under the liked songs, as NetEase lists the newest.
	at := 0
	if len(a.mine) > 0 && a.mine[0].SpecialType == 5 {
		at = 1
	}
	a.mine = slices.Insert(a.mine, at, *pl)
	pl.Tracks = nil
	a.playlists[pl.ID] = pl
	a.open(route{page: pagePlaylist, id: pl.ID})
	if add != nil {
		a.addTo(pl.ID, add)
	}
	if len(addAll) > 0 {
		a.addAllTo(pl.ID, addAll)
	}
}

// openNaming shows the dialog that asks a playlist's name, keeping its open
// signal: the view follows the one it first made.
func (a *app) openNaming() {
	d := &a.naming
	if d.open == nil {
		d.open = ui.NewSignal(false)
	}
	if d.nameSig == nil {
		d.nameSig = ui.NewSignal(d.name)
	}
	// Whatever the caller seeded into name (a rename, a week's
	// report): the field shows it, not the last name typed.
	d.nameSig.Set(d.name)
	d.open.Set(true)
}

// openDeleting shows the dialog that asks to delete a playlist.
func (a *app) openDeleting() {
	if a.deleting.open == nil {
		a.deleting.open = ui.NewSignal(false)
	}
	a.deleting.open.Set(true)
}

// confirmDelete asks whether to delete the listener's playlist pl.
func (a *app) confirmDelete(pl *netease.Playlist) {
	a.openDeleting()
	a.deleting.id, a.deleting.name = pl.ID, pl.Name
}

// deleteChosen deletes the playlist the dialog asked about: at once from
// the sidebar, leaving its page, and then with NetEase, which may refuse:
// it comes back then.
func (a *app) deleteChosen() {
	id := a.deleting.id
	a.deleting.open.Set(false)
	i := slices.IndexFunc(a.mine, func(pl netease.Playlist) bool { return pl.ID == id })
	if i < 0 || a.mine[i].SpecialType == 5 {
		return
	}
	pl := a.mine[i]
	a.mine = slices.Delete(slices.Clone(a.mine), i, i+1)
	// Leave no way back to its page, and leave it for the page before.
	gone := func(r route) bool { return r.page == pagePlaylist && r.id == id }
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if gone(a.route.Get()) {
		r := route{page: pageHome}
		if n := len(a.history); n > 0 {
			r, a.history = a.history[n-1], a.history[:n-1]
		}
		a.show(r)
	}
	go func() {
		err := deletePlaylist(id)
		a.post(func() {
			if err != nil {
				a.mine = slices.Insert(a.mine, min(i, len(a.mine)), pl)
				a.toast.Set("删除失败，请稍后再试")
				return
			}
			delete(a.playlists, id)
			a.toast.Set("已删除歌单")
		})
	}()
}

func (a *app) setPlaylistName(id int64, name string) {
	if pl := a.editable(id); pl != nil {
		pl.Name = name
	}
	if pl := a.playlists[id]; pl != nil {
		pl.Name = name
	}
}

// addTo adds tr to the listener's playlist pid; a toast says how it went.
func (a *app) addTo(pid int64, tr *netease.Track) {
	id := tr.ID
	go func() {
		err := addToPlaylist(pid, id)
		a.post(func() {
			switch {
			case errors.Is(err, netease.ErrInPlaylist):
				a.toast.Set("歌曲已在歌单中")
			case err != nil:
				a.toast.Set("添加失败，请稍后再试")
			default:
				a.toast.Set("已添加到歌单")
				a.playlistChanged(pid)
			}
		})
	}()
}

// addableSongs are those of tracks a playlist can hold, once each: songs
// of NetEase, not episodes or files of the computer.
func addableSongs(tracks []netease.Track) []int64 {
	var ids []int64
	seen := map[int64]bool{}
	for _, t := range tracks {
		if t.ID > 0 && t.ProgramID == 0 && !seen[t.ID] {
			seen[t.ID] = true
			ids = append(ids, t.ID)
		}
	}
	return ids
}

// addAllTo adds tracks to the listener's playlist pid at once; a toast
// says how it went.
func (a *app) addAllTo(pid int64, tracks []netease.Track) {
	ids := addableSongs(tracks)
	if len(ids) == 0 {
		a.toast.Set("没有可以加入歌单的歌曲")
		return
	}
	go func() {
		err := addToPlaylist(pid, ids...)
		a.post(func() {
			switch {
			case errors.Is(err, netease.ErrInPlaylist):
				a.toast.Set("这些歌曲已在歌单中")
			case err != nil:
				a.toast.Set("添加失败，请稍后再试")
			default:
				a.toast.Set(fmt.Sprintf("已添加 %d 首到歌单", len(ids)))
				a.playlistChanged(pid)
			}
		})
	}()
}

// addAllMenu opens, under b, the listener's playlists tracks can all be
// added to, and 新建歌单; signed out, it asks the listener to sign in.
func (a *app) addAllMenu(b ui.Element, onDark bool, tracks []netease.Track) {
	if a.profile == nil {
		a.toast.Set("登录后才能添加到歌单")
		a.openLogin()
		return
	}
	tracks = slices.Clone(tracks)
	var to []menuAction
	for i := range a.mine {
		if pl := &a.mine[i]; pl.SpecialType != 5 {
			id := pl.ID
			to = append(to, menuAction{label: pl.Name, icon: iconNote, pictured: true, cover: pl.Cover(), key: menuPlaylist(id), do: func() { a.addAllTo(id, tracks) }})
		}
	}
	groups := [][]menuAction{{{label: "新建歌单…", icon: iconPlus, do: func() { a.newPlaylistOf(tracks, "") }}}}
	if len(to) > 0 {
		groups = append(groups, to)
	}
	a.menuBelow(b, onDark, groups, nil)
}

// removeFrom takes tr out of the listener's playlist pid, at once in the
// app and then with NetEase, which may refuse: the song comes back then.
func (a *app) removeFrom(pid int64, tr *netease.Track) {
	id := tr.ID
	pl := a.playlists[pid]
	var before []netease.Track
	if pl != nil {
		// A new list: the player may be playing the old one.
		before = pl.Tracks
		pl.Tracks = slices.DeleteFunc(slices.Clone(before), func(t netease.Track) bool { return t.ID == id })
		a.listRev.Set(a.listRev.Get() + 1)
	}
	go func() {
		err := removeFromPlaylist(pid, id)
		a.post(func() {
			if err != nil {
				if pl != nil && a.playlists[pid] == pl {
					pl.Tracks = before
					a.listRev.Set(a.listRev.Get() + 1)
				}
				a.toast.Set("移除失败，请稍后再试")
				return
			}
			// The songs listed are right: only the sidebar's covers may
			// have changed.
			if a.profile != nil {
				a.loadMine(a.profile.UserID)
			}
		})
	}()
}

// playlistActions are the actions of a song's menu that put it in the
// listener's playlists, or take it out of pid, the one it is listed in, if
// set.
func (a *app) playlistActions(tr *netease.Track, pid int64) []menuAction {
	if a.profile == nil {
		return nil
	}
	var to []menuAction
	for i := range a.mine {
		if pl := &a.mine[i]; pl.SpecialType != 5 && pl.ID != pid {
			to = append(to, menuAction{label: pl.Name, icon: iconNote, pictured: true, cover: pl.Cover(), key: menuPlaylist(pl.ID), do: func() { a.addTo(pl.ID, tr) }})
		}
	}
	sub := [][]menuAction{{{label: "新建歌单…", icon: iconPlus, do: func() { a.newPlaylist(tr) }}}}
	if len(to) > 0 {
		sub = append(sub, to)
	}
	acts := []menuAction{{label: "添加到歌单", icon: iconPlus, sub: sub}}
	if a.editable(pid) != nil {
		acts = append(acts, menuAction{label: "从歌单中移除", icon: iconTrash, do: func() { a.removeFrom(pid, tr) }})
	}
	return acts
}

// playlistNameDialog asks for the name of a playlist to make, or a new
// name for one.
func (a *app) playlistNameDialog() {
	p := a.pal
	d := &a.naming
	if d.open == nil {
		d.open = ui.NewSignal(false)
	}
	a.dialog("playlist-name", 0.35, d.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Style(style.Width(400)).Style(style.TextColor(a.inkOn(false).text))
		title, action := "新建歌单", "创建"
		if d.rename != 0 {
			title, action = "重命名歌单", "保存"
		}
		if d.busy {
			action = "正在创建…"
		}
		ink := a.inkOn(false)
		dialogHeader(ink, title, "", func() { d.open.Set(false) })
		ui.Column().Style(style.Padding(0, 28)).Children(func() {
			if d.nameSig == nil {
				d.nameSig = ui.NewSignal(d.name)
			}
			in := ui.TextInput(d.nameSig)
			in.OnChange(func() { d.name = d.nameSig.Get() })
			in.OnSubmit(func() {
				d.name = d.nameSig.Get()
				a.submitName()
			})
			in.Placeholder("歌单名称").Key("name").Label("歌单名称").Style(style.FontSize(14))
			in.AutoFocus()
		})
		dialogFooter(func() {
			settingButton(ink, "取消", nil, false, false).OnClick(func() {
				d.open.Set(false)
			})
			primaryButton(action, nil, p, strings.TrimSpace(d.name) == "" || d.busy).OnClick(func() {
				a.submitName()
			})
		})
	})
}

// deletePlaylistDialog asks whether to delete a playlist, which can't be
// undone.
func (a *app) deletePlaylistDialog() {
	d := &a.deleting
	if d.open == nil {
		d.open = ui.NewSignal(false)
	}
	a.dialog("playlist-delete", 0.35, d.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(style.Width(400)).Style(style.TextColor(ink.text))
		dialogHeader(ink, "删除歌单", "确定删除歌单“"+d.name+"”吗？删除后无法恢复。", func() { d.open.Set(false) })
		dialogFooter(func() {
			// TODO(mygo 1.0): this handler changes d.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
			settingButton(ink, "取消", nil, false, false).OnClick(func() {
				d.open.Set(false)
			})
			// TODO(mygo 1.0): dangerButton no longer takes a context: give the key to the element it makes with .Key
			dangerButton("删除", iconTrash, false).OnClick(func() {
				a.deleteChosen()
			})
		})
	})
}

// playlistMenu is what can be done with a playlist of the listener's.
func (a *app) playlistMenu(pl *netease.Playlist) [][]menuAction {
	look := append([]menuAction{{label: "重命名…", icon: iconRename, do: func() { a.startRename(pl) }}},
		a.ownCoverActions(ownPlaylistKey(pl.ID), "")...)
	return [][]menuAction{
		look,
		{a.shareAction(pl)},
		{{label: "删除歌单…", icon: iconTrash, danger: true, do: func() { a.confirmDelete(pl) }}},
	}
}
