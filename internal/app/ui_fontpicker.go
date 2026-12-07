package app

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fontPicker is the dialog of the fonts beyond those on offer: every
// family of the system's, and the files the listener imports.
type fontPicker struct {
	open   *ui.Signal[bool]
	query  string
	scroll *ui.ScrollState
	names  []string // the system's families, read as the dialog opens
	// lyric says the font chosen is the lyrics' (settings.LyricFont),
	// not the app's.
	lyric bool
}

// moreFonts is the last choice of the font select, which opens the picker.
const moreFonts = "更多字体…"

// fontPickerLimit is how many families the list shows at once: each is
// drawn in its own font, which DirectWrite loads the first time.
const fontPickerLimit = 200

func (a *app) openFontPicker(lyric bool) {
	p := &a.settingsView.fontPick
	p.open.Set(true)
	p.query, p.scroll, p.lyric = "", ui.NewScrollState(), lyric
	p.names = systemFontNames()
	a.redraw()
}

// setFont makes id the app's font, or the lyrics' when the picker was
// opened for them.
func (a *app) setFont(id string) {
	if a.settingsView.fontPick.lyric {
		a.settings.LyricFont = id
	} else {
		a.settings.Font = id
	}
	a.loadFont()
	a.changed()
	a.redraw()
}

// fontPickerDialog lists the system's fonts, each in itself, to search and
// choose from, and imports a font file.
func (a *app) fontPickerDialog() {
	c := ui.Current()
	p := &a.settingsView.fontPick
	ink := a.inkOn(false)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	if p.open == nil {
		p.open = ui.NewSignal(false)
	}
	a.dialog("font-picker", 0.35, p.open, func(panel ui.Element) {
		panel.Style(s.Width(min(560, w-80))).Style(s.Height(min(640, h-56))).Style(s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			title := "选择界面字体"
			if p.lyric {
				title = "选择歌词字体"
			}
			dialogHeader(ink, title, "本机已安装的字体；缺少的汉字会用默认字体显示", func() { p.open.Set(false) })
			field := ui.Row().Style(s.Height(34), s.Padding(0, 12, 0, 12), s.Gap(7), s.Radius(999), s.Align(s.Center), s.Margin(0, 28, 10, 28),
				s.Background(ink.hover), s.BorderWidth(1), s.BorderColor(ink.line),
				s.FocusWithin(s.Background(a.pal.bg), s.Shadow(s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: a.pal.accent.Alpha(0.25)}), s.BorderColor(a.pal.accent.Alpha(0.6))))
			query := ui.NewSignal(p.query)
			field.Children(func() {
				ui.Icon(iconSearch).Style(s.Width(13), s.Height(13), s.TextColor(ink.muted))
				ui.TextInputBase(query).
					Placeholder("搜索字体名称").Key("font-filter").Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5)).AutoFocus().
					Label("搜索字体名称").
					OnChange(func() { p.query = query.Get() })
				ui.Show(func() bool { return query.Get() != "" }, func() {
					iconButton(iconX, 11, ink.muted, "清除搜索").Style(s.Width(20), s.Height(20)).OnClick(func() {
						query.Set("")
						p.query = ""
					})
				})
			})
			chosen := a.settings.Font
			if p.lyric {
				chosen = a.settings.LyricFont
			}
			picked := ui.NewSignal(chosen)
			ui.ScrollView().Key("font-list").Style(s.Grow(1), s.Shrink(1), s.Padding(0, 20, 4, 20)).TrackScroll(p.scroll).Children(func() {
				ui.Dynamic(func() {
					q := strings.ToLower(strings.TrimSpace(query.Get()))
					var shown []string
					more := 0
					for _, name := range p.names {
						if q != "" && !strings.Contains(strings.ToLower(name), q) {
							continue
						}
						if len(shown) == fontPickerLimit {
							more++
							continue
						}
						shown = append(shown, name)
					}
					if len(shown) == 0 {
						ui.Text("没有找到匹配的字体").Style(s.FontSize(13), s.TextColor(ink.faint), s.Margin(24, 0, 0, 10))
					}
					for _, name := range shown {
						id := systemFontPrefix + name
						row := ui.ButtonBase().Key(name).Style(s.Height(52), s.Padding(0, 12, 0, 12), s.Gap(10), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
							s.Hover(s.Background(ink.hover)),
							s.When(func() bool { return picked.Get() == id }, s.Background(a.pal.accent.Alpha(0.12))),
							ui.Animate(&ui.Transition{Colors: true, Animation: motionHover})).FocusRing(false).Label(name)
						row.Children(func() {
							ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(name).Style(s.FontSize(12), s.TextColor(ink.muted), s.SingleLine(true))
								ui.Text("云音乐 Cloudy 0123").Style(s.Font(name), s.FontSize(16), s.SingleLine(true))
							})
							ui.Show(func() bool { return picked.Get() == id }, func() {
								ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(a.pal.accent))
							})
						})
						row.OnClick(func() {
							picked.Set(id)
							a.setFont(id)
						})
					}
					if more > 0 {
						ui.Textf("还有 %d 个字体，输入名称缩小范围", more).Style(s.FontSize(12), s.TextColor(ink.faint), s.Margin(10, 0, 6, 12))
					}
				})
			})
			dialogFooter(func() {
				// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
				settingButton(ink, "导入字体文件…", iconPlus, false, false).OnClick(func() {
					a.importFont()
				})
				// TODO(mygo 1.0): settingButton no longer takes a context: give the key to the element it makes with .Key
				settingButton(ink, "恢复默认", iconReload, false, false).OnClick(func() {
					a.setFont("")
				})
				ui.Spacer()
				// TODO(mygo 1.0): this handler changes p.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): primaryButton no longer takes a context: give the key to the element it makes with .Key
				primaryButton("完成", iconCheck, a.pal, false).OnClick(func() {
					p.open.Set(false)
				})
			})
		})
	})
}

// chooseFontFile asks for a font file; tests replace it.
var chooseFontFile = func(parent *mygo.Window) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: "选择字体文件",
		Filters: []mygo.FileFilter{{Name: "字体", Extensions: []string{"ttf", "otf", "ttc", "otc"}}}})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// importFont copies a font file the listener picks into the app's data,
// where it is registered at every start, and makes it the app's font. The
// dialog waits for the main thread, which shows it.
func (a *app) importFont() {
	win := a.win
	go func() {
		path, err := chooseFontFile(win)
		if err != nil || path == "" {
			return
		}
		file, err := copyFontFile(path)
		a.post(func() {
			if err == nil {
				err = registerImportedFont(file)
			}
			if err != nil {
				log.Printf("import font %s: %v", path, err)
				a.toast.Set("无法导入这个字体文件")
				a.redraw()
				return
			}
			id := importedFontPrefix + file
			if a.fontsLoaded == nil {
				a.fontsLoaded = map[string]bool{}
			}
			a.fontsLoaded[id] = true
			a.setFont(id)
			a.toast.Set("已导入并使用「" + fontOf(id).label + "」")
		})
	}()
}

// copyFontFile copies a font into the imported fonts' directory, under its
// own name, and returns that name.
func copyFontFile(path string) (string, error) {
	dir, err := importedFontsDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := filepath.Base(path)
	dst := filepath.Join(dir, name)
	if filepath.Clean(path) == filepath.Clean(dst) {
		return name, nil
	}
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return "", err
	}
	return name, out.Close()
}
