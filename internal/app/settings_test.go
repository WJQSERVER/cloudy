package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Global glass takes effect only after confirmation, and can be turned off
// directly. Cancelling the prompt keeps the previous setting.
func TestGlobalGlassRequiresConfirmation(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open.Set(true)
	settingsTab.Set(settingsAppearance)
	a.settingsView.materialOpen = true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("切换全局液态玻璃")
	if !a.settingsView.confirmGlass.Get() || a.settings.GlobalGlass {
		t.Fatal("enabling glass should wait for confirmation")
	}
	click("取消")
	if a.settingsView.confirmGlass.Get() || a.settings.GlobalGlass || !a.settingsView.open.Get() {
		t.Fatal("cancelling should leave settings open with global glass off")
	}
	click("切换全局液态玻璃")
	click("确认开启")
	if a.settingsView.confirmGlass.Get() || !a.settings.GlobalGlass || !loadSettingsFrom(a.settings.path).GlobalGlass {
		t.Fatal("confirmation should apply and save global glass")
	}
	click("切换全局液态玻璃")
	if a.settingsView.confirmGlass.Get() || a.settings.GlobalGlass || loadSettingsFrom(a.settings.path).GlobalGlass {
		t.Fatal("disabling should apply and save directly")
	}
}

// Switching categories keeps edited settings and each category's scroll position.
func TestSettingsCategoryNavigation(t *testing.T) {
	asked := make(chan struct{}, 1)
	defer fakeUpdateCheck(asked)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open.Set(true)
	a.updates = true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	choose := func(label string, want settingsCategory) {
		t.Helper()
		if err := tt.Click("设置分类：" + label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settingsView.tab != want {
			t.Fatalf("%s opened category %d", label, a.settingsView.tab)
		}
	}
	toggle := func(label, desc string) {
		t.Helper()
		// What a row has to say is under its card, or a tooltip: the row
		// is its name.
		_ = desc
		title, ok1 := tt.Find(label)
		pane, ok3 := tt.Find(settingsCategories[a.settingsView.tab].label + "设置项")
		if !ok1 || !ok3 {
			t.Fatalf("the %s control is not in this category", label)
		}
		tt.ClickAt(ui.Point{X: pane.X + pane.W - 30 - 14 - 22, Y: title.Y + title.H/2})
		tt.Frame()
	}
	choose("外观", settingsAppearance)
	wasAccent := a.settings.AccentCover
	a.settings.AccentCover = !wasAccent
	pane, _ := tt.Find("外观设置项")
	tt.Scroll(ui.Point{X: pane.X + 40, Y: pane.Y + pane.H/2}, 0, 320)
	tt.Advance(time.Second)
	tt.Frame()
	at := a.settingsView.scroll[settingsAppearance].Y()
	if at <= 0 {
		t.Fatal("the effects category did not scroll")
	}
	choose("账号", settingsAccount)
	if a.settingsView.scroll[settingsAccount].Y() != 0 || a.settings.AccentCover == wasAccent {
		t.Fatal("switching categories lost the edit or shared the scroll position")
	}
	choose("外观", settingsAppearance)
	if math.Abs(float64(a.settingsView.scroll[settingsAppearance].Y()-at)) > 1 {
		t.Fatal("returning to effects lost its scroll position")
	}
	choose("播放", settingsPlayback)
	choose("关于", settingsAbout)
	toggle("自动安装更新", "后台发现新版本时直接装好，下次打开软件时生效；手动检查仍会先问你")
	if !a.settings.UpdateInstall {
		t.Fatal("the update preference did not change")
	}
	choose("账号", settingsAccount)
	choose("关于", settingsAbout)
	if !a.settings.UpdateInstall {
		t.Fatal("returning to about lost the update preference")
	}
	// The software card stands above 更新: down to its button.
	if pane, ok := tt.Find("关于设置项"); ok {
		tt.Scroll(ui.Point{X: pane.X + 40, Y: pane.Y + pane.H/2}, 0, 220)
		tt.Advance(time.Second)
		tt.Frame()
	}
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-asked:
	case <-time.After(2 * time.Second):
		t.Fatal("the about category did not check for updates")
	}
}

// With NM_FRAMES set, saves each settings category at regular and compact sizes.
func TestSettingsCategoryFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, size := range []struct{ w, h int }{{1180, 780}, {880, 580}} {
		for category := settingsAccount; category < settingsCategoryCount; category++ {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settingsView.open.Set(true)
			a.updates = true
			settingsTab.Set(category)
			a.profile = &netease.Profile{UserID: 1, Nickname: "试听者"}
			tt := ui.NewTester(a.view, float32(size.w), float32(size.h))
			tt.SetDark(true)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			name := fmt.Sprintf("settings-%d-%d.png", int(size.w), category)
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}

// Every category opens, and each has something in it.
func TestSettingsEveryCategory(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open.Set(true)
	a.updates = true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	for i, cat := range settingsCategories {
		if err := tt.Click("设置分类：" + cat.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settingsView.tab != settingsCategory(i) {
			t.Fatalf("%s opened category %d", cat.label, a.settingsView.tab)
		}
		if _, ok := tt.Find(cat.label + "设置项"); !ok {
			t.Fatalf("%s shows no settings", cat.label)
		}
	}
	for _, label := range []string{"律动效果", "桌面歌词字号", "歌词字号"} {
		// The desk lyrics' are with the lyrics, the rest with Now Playing.
		page := "播放页"
		if label == "桌面歌词字号" {
			page = "歌词"
		}
		if err := tt.Click("设置分类：" + page); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		_, ok := tt.Find(label)
		if want := label == "歌词字号"; ok != want {
			t.Fatalf("%s shown: %v, with its switch off", label, ok)
		}
	}
}

// The search finds settings in any category, by their words or their
// group's, and says so when nothing matches.
func TestSettingsSearch(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open.Set(true)
	a.updates = true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	search := func(q string) {
		t.Helper()
		settingsQuery.Set(q)
		tt.Frame()
		tt.Frame()
	}
	search("翻译")
	if !tt.HasText("歌词翻译") || tt.HasText("音量均衡") {
		t.Fatal("searching 翻译 did not find just the translation")
	}
	search("缓存")
	if !tt.HasText("歌曲缓存上限") || !tt.HasText("歌曲") || !tt.HasText("下载与缓存") {
		t.Fatal("searching 缓存 did not find the cache under its category")
	}
	// A group's title shows all its rows.
	search("桌面歌词")
	if !tt.HasText("锁定") || !tt.HasText("字号") {
		t.Fatal("searching a group did not show all its rows")
	}
	search("没有这种设置")
	if !tt.HasText("没有找到「没有这种设置」相关的设置") {
		t.Fatal("an empty search said nothing")
	}
	if err := tt.Click("设置分类：播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsView.query != "" || a.settingsView.tab != settingsPlayback {
		t.Fatal("choosing a category did not leave the search")
	}
}

// The power saver turns the costly effects off and puts them back as they
// were; turning one on by hand leaves it.
func TestPowerSaver(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	s := &a.settings
	s.Fog, s.Smoke = true, false
	s.GlobalGlass, s.SidebarGlass, s.MainGlass = true, true, false
	a.setPowerSaver(true)
	if s.panelGlass() || s.playerGlass() || s.sidebarGlass() || s.mainGlass() || s.BarSpin || s.NpLight || s.Fog || s.Smoke || !s.PowerSaver {
		t.Fatal("the saver left an effect on")
	}
	a.setPowerSaver(false)
	if !s.LiquidGlass || !s.GlobalGlass || !s.SidebarGlass || s.MainGlass || !s.BarSpin || !s.NpLight || !s.Fog || s.Smoke || s.PowerSaver {
		t.Fatalf("the saver did not put the effects back: %+v", s)
	}
	a.setPowerSaver(true)
	s.Fog = true
	a.leavePowerSaver()
	if s.PowerSaver || s.LiquidGlass || !s.Fog {
		t.Fatal("turning an effect on did not leave the saver as it was")
	}
}

// With NM_FRAMES set, saves a search of the settings, and a category in the
// light theme.
func TestSettingsSearchFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, shot := range []struct {
		name, query string
		tab         settingsCategory
		dark        bool
	}{{"settings-search.png", "缓存", 0, true}, {"settings-light.png", "", settingsAppearance, false}} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settingsView.open.Set(true)
		a.updates = true
		settingsTab.Set(shot.tab)
		settingsQuery.Set(shot.query)
		tt := ui.NewTester(a.view, 1180, 780)
		tt.SetDark(shot.dark)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, shot.name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

// While NetEase counts none of the plays told it, the setting shows as not
// open yet, its switch off and not to be turned on, whatever was kept.
func TestScrobbleNotOpen(t *testing.T) {
	defer func(works bool) { scrobbleWorks = works }(scrobbleWorks)
	scrobbleWorks = false
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Scrobble = true
	a.profile = &netease.Profile{UserID: 1, Nickname: "试听者"}
	a.settingsView.open.Set(true)
	settingsTab.Set(settingsAccount)
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if !tt.HasText("未开放") || !tt.HasText("计入网易云听歌记录") {
		t.Fatal("the setting is not shown as not open")
	}
	_ = tt.Click("计入网易云听歌记录（未开放）")
	tt.Frame()
	if !a.settings.Scrobble {
		t.Fatal("clicking the closed switch changed what was kept")
	}
}

// A segmented pick in the settings writes the setting it shows, and the
// motion level built from it follows at once: the retained control's
// bool return could never be true (it compared the seed with itself),
// so 界面动画 (and every pick/pickTips/pickIcons caller) showed the
// choice without ever keeping it.
func TestSettingsPickWritesSetting(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open.Set(true)
	settingsTab.Set(settingsAppearance)
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	// The 精简 segment sits far down the page: scroll it into the window.
	if r, ok := tt.Find("精简"); ok && r.Y > 620 {
		if pane, ok2 := tt.Find("外观设置项"); ok2 {
			tt.Scroll(ui.Point{X: pane.X + 40, Y: pane.Y + 200}, 0, r.Y-300)
			tt.Advance(time.Second)
			tt.Frame()
		}
	}
	if err := tt.Click("精简"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if a.settings.Motion != "lite" {
		t.Fatalf("界面动画 pick wrote Motion %q, want lite", a.settings.Motion)
	}
	// The test window asks for reduced motion, so the tree's level stays
	// off (motionLevel folds that in): what must follow at once is the
	// *setting*, read back by motionNow/motionLevel at the next build.
	if got := a.motionNow(); got != motionOff {
		t.Logf("motionNow=%d (test window ReduceMotion folds lite to off)", got)
	}
	if got := loadSettingsFrom(a.settings.path).Motion; got != "lite" {
		t.Fatalf("Motion saved as %q", got)
	}
}

// An accent swatch repaints the palette at once: a.pal is read into the
// window as it is made, so a pick that only bumped the revision left
// every switch and swatch on the old accent until the window remade.
func TestAccentPickRepaintsPalette(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open.Set(true)
	settingsTab.Set(settingsAppearance)
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	before := a.pal.accent
	if err := tt.Click("主题色：海蓝"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if a.settings.Accent != "#3D7BD9" {
		t.Fatalf("accent wrote %q", a.settings.Accent)
	}
	if a.pal.accent == before {
		t.Fatal("palette kept the old accent after the pick")
	}
}

// The 自定义 drawer opens on its first click: its open state was a plain
// bool read once at build, so the row's toggle re-read the stale false
// each time and the drawer never showed until the pane reopened.
func TestMaterialCustomDrawerOpens(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open.Set(true)
	settingsTab.Set(settingsAppearance)
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("自定义材质"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("全局液态玻璃") {
		t.Fatal("the drawer did not show its rows on the first click")
	}
}

// The dialog glass choice re-glazes the settings pane itself at once:
// dialogPane bound its material once at build, so picking the pane's
// own glass kind left the pane plain (or glass) as it had opened,
// ghosting over the page behind it until reopened.
func TestDialogGlassChoiceReglazesPane(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.GlassPanels = false
	a.settings.MenuPlain, a.settings.DialogPlain, a.settings.AnalysisPlain = false, false, false
	a.settingsView.open.Set(true)
	settingsTab.Set(settingsAppearance)
	a.settingsView.materialOpen = true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	before := tt.Image().RGBAAt(500, 100)
	// The segments repeat across the glass rows (播放栏/菜单/对话框/分析):
	// click the 液态玻璃 segment in the dialog row's own band. The row's
	// label rect is its name at the left; its control is at the row's
	// right end, 默认 | 液态玻璃 | 毛玻璃. Find returns the first match
	// among the rows' segments, so click by the dialog row's band and
	// scan the control's width for the segment that takes the pick.
	row, ok := tt.Find("对话框与设置玻璃")
	if !ok {
		t.Fatal("no dialog glass row")
	}
	// Scroll the row into the window if it sits below it.
	if row.Y > 620 {
		if pane, ok2 := tt.Find("外观设置项"); ok2 {
			tt.Scroll(ui.Point{X: pane.X + 40, Y: pane.Y + 200}, 0, row.Y-300)
			tt.Advance(time.Second)
			tt.Frame()
		}
		if r2, ok3 := tt.Find("对话框与设置玻璃"); ok3 {
			row = r2
		}
	}
	// The segments repeat across the glass rows, so Find's first
	// 液态玻璃 may be another row's and off-screen. The accessibility
	// tree lists every segment with its (clipped) bounds: pick the one
	// in the dialog row's band, on screen.
	var seg ui.Rect
	foundSeg := false
	for _, info := range tt.AccessAll() {
		if info.Name == "液态玻璃" && !info.Offscreen && info.Bounds.W > 0 &&
			info.Bounds.Y >= row.Y-4 && info.Bounds.Y <= row.Y+row.H+4 {
			seg, foundSeg = info.Bounds, true
			break
		}
	}
	if !foundSeg {
		t.Fatalf("no on-screen 液态玻璃 segment in the dialog row (row %+v)", row)
	}
	tt.ClickAt(ui.Point{X: seg.X + seg.W/2, Y: seg.Y + seg.H/2})
	tt.Frame()
	tt.Frame()
	if !a.settings.glassIn(sceneDialog) {
		t.Fatalf("dialog glass is not on after the pick (panels %v plain %v)", a.settings.GlassPanels, a.settings.DialogPlain)
	}
	after := tt.Image().RGBAAt(500, 100)
	if after == before {
		t.Fatal("the settings pane kept its build's material after its own glass was picked")
	}
}

// Enabling any glass option exits the saver without restoring unrelated effects.
func TestGlassOptionLeavesPowerSaver(t *testing.T) {
	for _, which := range []string{"global", "sidebar", "main", "panels"} {
		t.Run(which, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.setPowerSaver(true)
			switch which {
			case "global":
				a.settings.GlobalGlass = true
			case "sidebar":
				a.settings.SidebarGlass = true
			case "main":
				a.settings.MainGlass = true
			case "panels":
				a.settings.GlassPanels = true
			}
			a.leavePowerSaver()
			if a.settings.PowerSaver || a.settings.SaverBefore != nil || a.settings.BarSpin {
				t.Fatal("glass option did not leave the saver independently")
			}
		})
	}
}
