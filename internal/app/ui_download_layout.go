package app

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/download"
	"netease-music-mygo/internal/netease"
)

// The download layout's presets as the settings name them, in the order of
// download.FolderPresets and download.NamePresets, and 自定义 after them.
var (
	downloadFolderLabels = []string{"不分类", "歌手", "歌手 / 专辑", "专辑", "自定义"}
	downloadNameLabels   = []string{"歌手 - 歌名", "歌名 - 歌手", "曲目号 - 歌名", "歌名", "自定义"}
)

// downloadLayoutView is what the settings' layout rows hold between
// frames: which of the two the listener writes a template of.
type downloadLayoutView struct {
	customFolder, customName bool
}

// downloadLayoutSample is the song the settings show a path of.
var downloadLayoutSample = netease.Track{
	Name: "晴天", Artists: []netease.Artist{{Name: "周杰伦"}}, Album: netease.Album{Name: "叶惠美"}, No: 3, Cd: 1,
}

// downloadLayoutRows are the settings of how downloads go in the download
// folder: in folders of their artist or album, and what they are called,
// a preset or a template of the listener's own (#83).
func (a *app) downloadLayoutRows(k *settingsKit) {
	ink, s, v := k.ink, &a.settings, &a.dlLayout
	// custom is which of the two templates the listener writes, as the rows
	// follow it: the page is not made anew as a choice changes.
	custom := ui.NewSignal([2]bool{v.customFolder, v.customName})
	mark := func() { custom.Set([2]bool{v.customFolder, v.customName}) }
	chosen := func(value string, presets, labels []string, custom bool) string {
		if i := slices.Index(presets, value); i >= 0 && !custom {
			return labels[i]
		}
		return labels[len(labels)-1]
	}
	name := s.DownloadName
	if name == "" {
		name = download.DefaultName
	}
	k.row("按文件夹整理", "新下载的歌曲放进歌手、专辑的子文件夹", func() {
		k.choose("download-folder-layout", "按文件夹整理", chosen(s.DownloadDirs, download.FolderPresets, downloadFolderLabels, v.customFolder), downloadFolderLabels, func(i int) {
			v.customFolder = i == len(download.FolderPresets)
			if !v.customFolder {
				s.DownloadDirs = download.FolderPresets[i]
			}
			mark()
			a.changed()
		})
	})
	k.row("文件名", a.downloadLayoutSays(), func() {
		k.choose("download-name-layout", "文件名", chosen(name, download.NamePresets, downloadNameLabels, v.customName), downloadNameLabels, func(i int) {
			v.customName = i == len(download.NamePresets)
			if !v.customName {
				s.DownloadName = download.NamePresets[i]
				if i == 0 {
					s.DownloadName = ""
				}
			}
			mark()
			a.changed()
		})
	})
	field := func(key, label, placeholder string, value *string) {
		box := ui.Row().Key(key).Style(style.Width(260), style.Height(32), style.Padding(0, 10, 0, 10), style.Radius(8), style.Align(style.Center), style.Background(ink.hover))
		box.Children(func() {
			draft := ui.NewSignal(*value)
			in := ui.TextInputBase(draft).
				Placeholder(placeholder).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12.5), style.Font("Cascadia Mono, Consolas, monospace")).Key("input").Label(label)
			in.OnChange(func() {
				*value = draft.Get()
				a.changed()
			})
		})
	}
	ui.DynamicOn(custom.Get, func(c [2]bool) {
		if c[0] || k.searching {
			k.sub("文件夹模板", "用 / 分出下一层文件夹", true, func() {
				field("download-folder-template", "文件夹模板", "{artist}/{album}", &s.DownloadDirs)
			})
		}
		if c[1] || k.searching {
			k.sub("文件名模板", "可用 {title} 歌名、{artist} 歌手、{album} 专辑、{track} 曲目号、{disc} 碟号", true, func() {
				field("download-name-template", "文件名模板", download.DefaultName, &s.DownloadName)
			})
		}
	})
}

// downloadLayoutSays is the file name row's description: where a song goes
// as the layout stands.
func (a *app) downloadLayoutSays() string {
	sample := a.downloadLayout().RelPath(downloadLayoutSample, "flac")
	sample = strings.ReplaceAll(sample, string(filepath.Separator), " / ")
	return "新下载的歌会存成 " + sample + "，已经下载的不会移动"
}
