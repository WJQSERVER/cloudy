package app

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The pictures kept for the main window's background (#222): a gallery of
// them, in a pane that grows out of 设置 → 外观 → 自定义背景, each shown as
// the window would look over it, to choose one, add another or delete one.

// pageImageItem is a picture kept for the background: the copy in the
// app's data, and what the listener's file was called.
type pageImageItem struct {
	Path  string `json:"path"`
	Label string `json:"label,omitempty"`
}

// pageGallery is the gallery's state: open, the picture asked to be
// deleted and when (a second click deletes it), and the pictures' small
// copies for its previews, by path.
type pageGallery struct {
	open     bool
	shutAt   time.Time // when a press outside it closed it
	deleting string
	deleteAt time.Time
	leave    *pageLeave // the picture on its way out, or back in
	undo     *pageUndo  // the picture last deleted, which may be put back
	cellH    float32    // how far down a row of cards the next one is
	cols     int        // how many cards a row has
	// gpuAt is when the gallery last painted on the GPU, which a card
	// burns on: on the CPU it fades, as in Lite. A paint off screen, on the
	// CPU, as a capture of the window hidden, leaves it.
	gpuAt     time.Time
	thumbs    map[string]*pageThumb
	thumbBusy map[string]bool
}

// pageThumb is a picture of the gallery small, as it is and blurred.
type pageThumb struct {
	sharp, soft *ui.Bitmap
	w, h        float32
	failed      bool
}

// pageThumbLong is how many pixels across a picture's preview keeps.
const pageThumbLong = 480

// pageShutFor is how soon after a press outside closed the gallery a
// click on what opens it is the end of that press, not one to open it.
const pageShutFor = 500 * time.Millisecond

// pageDeleteFor is how long the second click that deletes a picture may
// come after the first.
const pageDeleteFor = 3 * time.Second

// pageImages are the pictures kept, the one chosen among them: one chosen
// before there was a gallery is kept in it.
func (a *app) pageImages() []pageImageItem {
	s := &a.settings
	if s.PageImage != "" && !slices.ContainsFunc(s.PageImages, func(it pageImageItem) bool { return it.Path == s.PageImage }) {
		s.PageImages = append(s.PageImages, pageImageItem{Path: s.PageImage, Label: s.PageImageLabel})
	}
	return s.PageImages
}

// pageThumbOf is the preview of the picture at path, loaded off the main
// thread the first time it is asked for: nil until it is.
func (a *app) pageThumbOf(path string) *pageThumb {
	g := &a.pageGallery
	if t := g.thumbs[path]; t != nil {
		return t
	}
	if g.thumbBusy[path] || a.win == nil {
		return nil
	}
	if g.thumbBusy == nil {
		g.thumbBusy, g.thumbs = map[string]bool{}, map[string]*pageThumb{}
	}
	g.thumbBusy[path] = true
	go func() {
		t := readPageThumb(path)
		a.post(func() {
			delete(g.thumbBusy, path)
			g.thumbs[path] = t
		})
	}()
	return nil
}

// readPageThumb reads the picture at path small, as it is and blurred.
func readPageThumb(path string) *pageThumb {
	b, err := os.ReadFile(path)
	if err != nil {
		return &pageThumb{failed: true}
	}
	img, err := decodeImage(b)
	if err != nil {
		return &pageThumb{failed: true}
	}
	small := fitImage(img, pageThumbLong)
	r := small.Bounds()
	return &pageThumb{sharp: ui.NewBitmap(small), soft: ui.NewBitmap(blurPageImage(small)), w: float32(r.Dx()), h: float32(r.Dy())}
}

// pickPageImage asks for pictures for the main window's background, keeps
// a copy of each in the app's data and the gallery, and chooses the first.
func (a *app) pickPageImage() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "添加背景图片", Multiple: true,
			Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp", "gif"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		var kept []pageImageItem
		failed := false
		for _, p := range paths {
			to, err := keepPageImage(p)
			if err != nil {
				failed = true
				continue
			}
			kept = append(kept, pageImageItem{Path: to, Label: filepath.Base(p)})
		}
		a.post(func() { a.addPageImages(kept, failed) })
	}()
}

// addPageImages keeps pictures in the gallery, and chooses the first.
func (a *app) addPageImages(kept []pageImageItem, failed bool) {
	if failed {
		a.toast = "有图片读取失败，请换一张"
	}
	if len(kept) == 0 {
		return
	}
	a.pageImages()
	a.settings.PageImages = append(a.settings.PageImages, kept...)
	a.choosePageImage(kept[0].Path)
}

// choosePageImage makes the kept picture at path the background, or none
// if "".
func (a *app) choosePageImage(path string) {
	s := &a.settings
	// The picture there was fades out as none is chosen.
	a.pageImgOut = pageImageState{}
	if path == "" && s.PageImage != "" && a.pageImg.bmp != nil && a.pageImg.path == s.PageImage {
		a.pageImgOut = a.pageImg
	}
	s.PageImage, s.PageImageLabel = path, ""
	for _, it := range a.pageImages() {
		if it.Path == path {
			s.PageImageLabel = it.Label
		}
	}
	a.pageImg = pageImageState{}
	a.loadPageImage()
	a.changed()
}

// setPageImage makes path the background picture, or none if "".
func (a *app) setPageImage(path string) { a.choosePageImage(path) }

// deletePageImage takes the picture at path out of the gallery and deletes
// its copy; the background it was is none then.
func (a *app) deletePageImage(path string) {
	s := &a.settings
	list := a.pageImages()
	s.PageImages = slices.DeleteFunc(slices.Clone(list), func(it pageImageItem) bool { return it.Path == path })
	if s.PageImage == path {
		a.choosePageImage("")
	} else {
		a.changed()
	}
	if isKeptPageImage(path) {
		os.Remove(path) // at once: 撤销删除 may write it back
	}
}

// isKeptPageImage says path is a copy the app keeps, which it may delete,
// not a picture of the listener's own.
func isKeptPageImage(path string) bool {
	return strings.HasPrefix(filepath.Base(path), pageImageName+"-")
}

// keepPageImage copies the picture at from into the app's data, under a
// name of its own.
func keepPageImage(from string) (string, error) {
	b, err := os.ReadFile(from)
	if err != nil {
		return "", err
	}
	if _, err := decodeImage(b); err != nil {
		return "", err
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(from))
	to := filepath.Join(dir, pageImageName+"-"+strconv.FormatInt(time.Now().UnixNano(), 36)+ext)
	if err := os.WriteFile(to, b, 0o644); err != nil {
		return "", err
	}
	return to, nil
}

// pageImageRows are the background's settings: 自定义背景, which opens the
// gallery, saying the picture chosen; chosen, how much of it shows, and
// whether it is soft.
func (a *app) pageImageRows(k *settingsKit) {
	c, s := k.c, &a.settings
	g := &a.pageGallery
	value := "未使用"
	if s.PageImage != "" {
		value = s.PageImageLabel
		if value == "" {
			value = "已设置"
		}
	}
	o := &rowOpens{key: "page-gallery", name: "自定义背景", open: g.open}
	o.toggle = func() {
		switch {
		case g.open:
			g.open = false
			a.growShut("page-gallery")
		case c.Now().Sub(g.shutAt) < pageShutFor:
			// The press that closed it, outside it, on this row: the
			// click it ends in does not open it again.
		default:
			a.growFromRect("page-gallery", o.at, 14)
			g.open = true
		}
	}
	k.rowOf(settingRow{label: "自定义背景", desc: "用自己的图片作为主界面的背景，铺在侧栏和页面后面；播放页仍用封面", opens: o}, func() {
		bg := style.Color{}
		if o.hovered {
			bg = k.ink.hover
		}
		ui.Row().Key("page-gallery-value").Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(k.ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(value).Style(style.FontSize(13), style.TextColor(k.ink.muted), style.SingleLine(true), style.MaxWidth(180))
			chevron := ui.Box().Key("page-gallery-chevron").Style(style.Width(30), style.Height(30), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true))
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			chevron.Style(style.Background(chevron.AnimateColor("bg", bg, motionHover)))
			chevron.Children(func() {
				// TODO(mygo 1.0): .TextColor(k.ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconForward).Style(style.Width(13), style.Height(13), style.TextColor(k.ink.muted))
			})
		})
	})
	a.pageGalleryPane(o.at)
	on := s.PageImage != ""
	k.sub("图片显示程度", "越高图片越清楚，越低文字越好认", on, func() {
		v := float64(s.pageImageShowOf())
		a.settingSlider("图片显示程度", &v, on, k.ink).Key("page-image-show")
		v = max(pageImageShowMin, min(v, pageImageShowMax))
		if float32(v) != s.pageImageShowOf() {
			s.PageImageShow = v
		}
	})
	k.sub("模糊图片", "", on, func() {
		k.toggle("page-image-blur", "模糊背景图片", &s.PageImageBlur, !on, nil)
	})
}

// pageGalleryW is how wide the gallery is, and pageCardW one of its cards.
const (
	pageGalleryW = 600
	pageCardW    = 172
	pageCardH    = pageCardW * 10 / 16
)

// pageGalleryPane is the gallery, grown out of the row that opens it, from:
// 不使用, then the pictures kept, each as the window would look over it,
// the one chosen ringed, then 添加图片.
func (a *app) pageGalleryPane(from ui.Rect) {
	c := ui.Current()
	g := &a.pageGallery
	// A picture on its way ends with its motion, or as the gallery shuts,
	// which takes 撤销删除 with it.
	a.settlePageLeave(c.Now(), !g.open)
	if u := g.undo; u != nil && (!g.open || c.Now().Sub(u.at) >= pageUndoFor) {
		a.settlePageUndo()
	}
	k := a.growK("page-gallery", g.open, growOpen)
	if !g.open && k <= growGone {
		return
	}
	if g.leave != nil {
		// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
		c.AnimationFrame()
	}
	ink := a.inkOn(false)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	sz := c.Size().Get()
	ww, wh := sz.Width, sz.Height
	w := min(float32(pageGalleryW), ww-48)
	h := a.growEasedH("page-gallery")
	if h <= 0 {
		h = 420
	}
	full := ui.Rect{X: (ww - w) / 2, Y: max(24, (wh-h)/2), W: w}
	ui.Overlay(func() {
		spec := growSpec{key: "page-gallery", k: k, open: g.open, from: from, fromRadius: 14, full: full, guess: h, radius: 26, easeH: true}
		shape, _ := a.growPane(spec, func(panel ui.Element) {
			// Solid, not glass: it opens over the settings, a pane of their
			// own, and a light glass over another let their rows read
			// through it.
			panel.Style(style.Radius(26)).Style(style.Background(a.pal.bg)).Style(style.Padding(14, 16, 18, 16)).Style(style.Gap(12)).Style(style.TextColor(ink.text)).Label("自定义背景")
			panel.Children(func() {
				ui.Row().Style(style.Height(32), style.Align(style.Center), style.Padding(0, 4, 0, 4)).Children(func() {
					ui.Text("自定义背景").Style(style.FontSize(17), style.FontWeight(700), style.LetterSpacing(-0.2), style.Grow(1))
					// The picture last deleted can be put back for a while.
					undo := ui.Box().Key("page-undo-room")
					// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
					offered := ui.NewAnimated(b2f(g.undo != nil), motionFast)
					if g.undo != nil {
						// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
						c.After(time.Until(g.undo.at.Add(pageUndoFor)))
					}
					if offered > 0.01 {
						// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
						undo.Style(ui.LiveOpacity(offered)).Style(style.Margin(0, 4, 0, 0)).Children(func() {
							// TODO(mygo 1.0): settingAction no longer takes a context: give the key to the element it makes with .Key
							b := settingAction(ink, a.pal.accent, "撤销删除", nil, g.undo == nil, false)
							b.OnClick(func() {
								a.undoPageDelete(c.Now())
							})
						})
					}
					// TODO(mygo 1.0): this handler changes g.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
					iconButton(iconX, 12, ink.muted, "关闭").Style(style.Width(28), style.Height(28)).OnClick(func() {
						g.open = false
						a.growShut("page-gallery")
					})
				})
				items := a.pageImages()
				cols := max(1, int((w-32-8+14)/(pageCardW+14)))
				// TODO(mygo 1.0): .MaxHeight(min(wh-160, 3*(pageCardH+46))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.ScrollView().Key("page-gallery-cards").Style(style.MaxHeight(min(wh-160, 3*(pageCardH+46)))).Children(func() {
					// Room about the cards for the ring of the one chosen, and
					// their shadow, which the scroll would cut.
					// The cards after one on its way slide up a place into
					// its, or, after one coming back, down out of it.
					lead, slide := -1, float32(0)
					if l := g.leave; l != nil {
						if i := slices.IndexFunc(items, func(it pageImageItem) bool { return it.Path == l.item.Path }); i >= 0 {
							lead, slide = i+1, l.look(a.motion, c.Now()).slide
						}
					}
					place := 0
					shift := func() (dx, dy float32, j int) {
						j = place
						place++
						if lead >= 0 && j > lead {
							dx, dy = a.pageSlotShift(j, cols, slide)
						}
						return dx, dy, j
					}
					g.cols = cols
					// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key("page-gallery-grid").Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(14), style.GapY(14), style.Padding(4)).Children(func() {
						if col := a.pageCard(pageImageItem{}, ink, shift); col.LayoutBounds().H > 0 {
							g.cellH = col.LayoutBounds().H + 14
						}
						for _, it := range items {
							a.pageCard(it, ink, shift)
						}
						a.pageAddCard(ink, shift)
					})
				})
			})
		})
		if g.open && (shape.PressedOutside() || shape.OverlayShortcut(0, ui.KeyEscape)) {
			g.open, g.shutAt = false, c.Now()
			a.growShut("page-gallery")
		}
	})
}

// pageCard is a card of the gallery: it, as the window would look over it
// (none for 不使用), its name under it, ringed if chosen; under the pointer
// it rises a little and offers to delete it, which a second click does.
// shift says how far it stands from its place, as the cards about one on
// its way slide (pageSlotShift); it returns the card's column.
func (a *app) pageCard(it pageImageItem, ink paneInk, shift func() (float32, float32, int)) ui.Element {
	c := ui.Current()
	s, g := &a.settings, &a.pageGallery
	chosen := s.PageImage == it.Path
	label := it.Label
	if it.Path == "" {
		label = "不使用"
	}
	var thumb *pageThumb
	if it.Path != "" {
		thumb = a.pageThumbOf(it.Path)
	}
	look, leaving := a.pageLeaving(it, c.Now())
	col := ui.Column().Key("page-card-" + it.Path).Style(style.Gap(8))
	dx, dy, j := shift()
	// Near a card burning, lit on the side facing it, leaning away.
	heat, fire := a.pageBurnLight(j, g.cols, c.Now())
	if heat > 0.005 {
		ax, ay := pageCardW/2-fire.X, pageCardH/2-fire.Y
		if n := float32(math.Hypot(float64(ax), float64(ay))); n > 0 {
			lean := 3 * heat / 0.42
			dx, dy = dx+ax/n*lean, dy+ay/n*lean
		}
		k := 1 - 0.006*heat/0.42
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		col.Style(style.ScaleX(k), style.ScaleY(k))
	}
	if dx != 0 || dy != 0 {
		col.Style(style.Translate(dx, dy))
	}
	col.Children(func() {
		card := ui.ButtonBase().Key("card").Style(style.Width(pageCardW), style.Height(pageCardH), style.Radius(14)).FocusRing(false).
			Role(ui.RoleRadio).Checked(chosen).Label("背景：" + label)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		hot := card.Hovered() && !leaving
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		lift := ui.NewAnimated(b2f(hot && !card.Pressed()), motionFast)
		press := style.Transform{}
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if card.Pressed() && !leaving {
			press.Scale = 0.97
		}
		card.AnimatePose(press, ui.Snappy)
		ring := ui.NewAnimated(b2f(chosen), motionFast)
		if leaving {
			a.pageLeaveCard(card, look)
		}
		accent := a.pal.accent
		dark, bg, text := a.pal.dark, a.pal.bg, a.pal.text
		show, soft := s.pageImageShowOf(), s.PageImageBlur
		card.Draw(func(p *ui.Painter, r ui.Rect) {
			if p.Accelerated() {
				g.gpuAt = p.Now()
			}
			if lift > 0.01 {
				p.Shadow(r, 14, 0, 4+6*lift, 10+12*lift, -4, style.RGBA(0, 0, 0, 0.14+0.14*lift))
			}
			p.Clip(r, 14, func() {
				drawPagePreview(p, r, thumb, show, soft, dark, bg, text)
			})
			drawBurnLight(p, r, heat, fire, dark)
			p.Border(r, text.Alpha(0.08), 1, 14)
			if ring > 0.01 {
				o := ui.Rect{X: r.X - 3, Y: r.Y - 3, W: r.W + 6, H: r.H + 6}
				p.Border(o, accent.Alpha(ring.Get()), 2, 17)
			}
		})
		card.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if chosen {
				// TODO(mygo 1.0): .Background(accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("check").Style(style.Position(style.Absolute), style.Right(8), style.Top(8), style.Width(20), style.Height(20), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Background(accent)).
					PassThrough(true).Children(func() {
					// TODO(mygo 1.0): .TextColor(a.pal.onAccent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(iconCheck).Style(style.Width(11), style.Height(11), style.TextColor(a.pal.onAccent))
				})
			}
			if it.Path != "" && !leaving && (hot || g.deleting == it.Path) {
				a.pageDeleteButton(it)
			}
			// Burning, its 删除 burns first, with the card.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if leaving && look.burning {
				// TODO(mygo 1.0): .Width(max(g.leave.dotW, 24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("delete").Style(style.Position(style.Absolute), style.Left(8), style.Top(8), style.Height(24), style.Width(max(g.leave.dotW, 24)), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Background(dangerColor)).PassThrough(true).Children(func() {
					ui.Text("删除").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(white), style.SingleLine(true))
				})
			}
			if thumb != nil && thumb.failed {
				ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true).Children(func() {
					// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("读取失败").Style(style.FontSize(12), style.TextColor(ink.muted))
				})
			}
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		card.OnClick(func() {
			if !chosen && !leaving {
				a.choosePageImage(it.Path)
			}
		})
		weight := 500
		if chosen {
			weight = 600
		}
		// TODO(mygo 1.0): .TextColor(ink.text.Alpha(0.86)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		name := ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(style.Weight(weight)), style.TextColor(ink.text.Alpha(0.86)), style.SingleLine(true), style.MaxWidth(pageCardW), style.TextAlign(style.Center), style.Width(pageCardW))
		if leaving {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			name.Style(ui.LiveOpacity(1 - look.name))
			// Its sparks, over it, not burnt with it.
			a.pageBurnSparks(look)
		}
	})
	return col
}

// pageDeleteButton deletes the picture it of the gallery: once clicked it
// says 删除 in red, and a second click in pageDeleteFor deletes it.
func (a *app) pageDeleteButton(it pageImageItem) {
	c := ui.Current()
	g := &a.pageGallery
	asking := g.deleting == it.Path && time.Since(g.deleteAt) < pageDeleteFor
	if g.deleting == it.Path && !asking {
		g.deleting = ""
	}
	b := ui.ButtonBase().Key("delete").Style(style.Position(style.Absolute), style.Left(8), style.Top(8), style.Height(24), style.Radius(999), style.Align(style.Center), style.Justify(style.Center)).FocusRing(false)
	fill := style.RGBA(20, 20, 24, 0.62)
	if asking {
		fill = dangerColor
		// TODO(mygo 1.0): .PaddingX is an attribute now: put s.PaddingX(…) in the element's Style, given a signal or a function of the state
		b.PaddingX(10).Label("确认删除 " + it.Label)
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Until(g.deleteAt.Add(pageDeleteFor)))
	} else {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Width(24)).Label("删除 " + it.Label)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() && !asking {
		fill = style.RGBA(20, 20, 24, 0.8)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(style.Background(b.AnimateColor("bg", fill, motionHover))).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if asking {
			ui.Text("删除").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(white))
		} else {
			ui.Icon(iconX).Style(style.Width(10), style.Height(10), style.TextColor(white))
		}
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
	if b.Clicked() {
		if asking {
			g.deleting = ""
			a.startPageDelete(it, b.LayoutBounds().W, c.Now())
			return
		}
		g.deleting, g.deleteAt = it.Path, time.Now()
	}
}

// pageAddCard adds pictures to the gallery.
func (a *app) pageAddCard(ink paneInk, shift func() (float32, float32, int)) {
	col := ui.Column().Key("page-card-add").Style(style.Gap(8))
	if dx, dy, _ := shift(); dx != 0 || dy != 0 {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		col.Style(style.Translate(dx, dy))
	}
	col.Children(func() {
		card := ui.ButtonBase().Key("card").Style(style.Width(pageCardW), style.Height(pageCardH), style.Radius(14), style.Align(style.Center), style.Justify(style.Center)).FocusRing(false).Label("添加图片")
		fill := ink.hover.Alpha(0)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })


		card.Style(style.Hover(style.Background(ink.hover)))
		card.Style(ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}))
		press := style.Transform{}
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if card.Pressed() {
			press.Scale = 0.97
		}
		card.AnimatePose(press, ui.Snappy)
		line := ink.faint
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		card.Style(style.Background(ink.hover.Alpha(0))).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Border(r, line, 1, 14)
		}).Children(func() {
			// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconPlus).Style(style.Width(20), style.Height(20), style.TextColor(ink.muted))
		})
		card.OnClick(func() {
			a.pickPageImage()
		})
		// TODO(mygo 1.0): .TextColor(ink.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("添加图片").Style(style.FontSize(12.5), style.TextColor(ink.muted), style.Width(pageCardW), style.TextAlign(style.Center))
	})
}

// drawPagePreview draws, in r, the window as it would look over the picture
// of thumb (none, plain), shown show of the way, soft or sharp: its
// sidebar, a page of cards, the bar floating at its foot.
func drawPagePreview(p *ui.Painter, r ui.Rect, thumb *pageThumb, show float32, soft, dark bool, bg, text style.Color) {
	p.Fill(r, bg, 0)
	if thumb != nil && !thumb.failed {
		bmp := thumb.sharp
		if soft {
			bmp = thumb.soft
		}
		p.ImageRegion(bmp, ui.Rect{}, coverRect(r, thumb.w, thumb.h), ui.ImageOptions{Tint: white.Alpha(show)})
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H / 3}, ui.LinearGradient{Angle: 180, From: bg.Alpha(0.35), To: bg.Alpha(0)}, 0)
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H*2/3, W: r.W, H: r.H / 3}, ui.LinearGradient{Angle: 180, From: bg.Alpha(0), To: bg.Alpha(0.4)}, 0)
	}
	// The sidebar, under a heavier veil, and its rows.
	sw := r.W * 0.27
	if thumb != nil && !thumb.failed {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: sw, H: r.H}, bg.Alpha(0.34), 0)
	} else {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: sw, H: r.H}, text.Alpha(0.04), 0)
	}
	ink := text.Alpha(0.28)
	if dark {
		ink = text.Alpha(0.34)
	}
	for i := range 5 {
		p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + 12 + float32(i)*11, W: sw - 18 - float32(i%3)*6, H: 4}, ink, 2)
	}
	// A page: its title, and a row of cards.
	px := r.X + sw + 10
	p.Fill(ui.Rect{X: px, Y: r.Y + 12, W: r.W * 0.28, H: 7}, text.Alpha(0.5), 3.5)
	cw := (r.X + r.W - 10 - px - 12) / 3
	for i := range 3 {
		p.Fill(ui.Rect{X: px + float32(i)*(cw+6), Y: r.Y + 28, W: cw, H: cw}, text.Alpha(0.1), 5)
	}
	// The bar, floating.
	bar := ui.Rect{X: px - 4, Y: r.Y + r.H - 20, W: r.X + r.W - 6 - (px - 4), H: 12}
	p.Fill(bar, bg.Alpha(0.82), 6)
	p.Border(bar, text.Alpha(0.08), 0.5, 6)
}
