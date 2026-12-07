package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Cloudy comes out on two channels: releases (1.4.5), and previews of the
// next one (1.4.5-preview.7), which preview.yml makes of main. The version
// they lead to is in NEXT_VERSION, left far enough that a fix of the
// release before (1.4.3) comes before it.

// channelPreview is settings.UpdateChannel's value for the previews; empty
// is the releases.
const channelPreview = "preview"

// previewTag is the release that holds the manifests of the newest preview,
// put over those before: its address stays, so mirrors carry it.
const previewTag = "preview"

// channelChoice is a channel as the listener chooses it.
type channelChoice struct{ channel, label, about string }

// updateChannels are the channels, in the order they are offered.
func updateChannels() []channelChoice {
	return []channelChoice{
		{"", "稳定版", "先在预览版里试过再发布，更新较慢，适合大多数人"},
		{channelPreview, "预览版", "最先用上新功能和修复，更新频繁，偶尔会遇到 bug"},
	}
}

// previewsHere reports whether previews are made for this system; tests
// swap it. Elsewhere there is no channel to choose.
var previewsHere = previewsOn(runtime.GOOS)

// previewsOn reports whether preview.yml builds previews for goos: the
// systems releases are made for, since 1.5.0-preview.2 (Windows alone
// before it).
func previewsOn(goos string) bool {
	switch goos {
	case "windows", "darwin", "linux":
		return true
	}
	return false
}

// updatesEnabled reports whether this copy can update itself; tests swap it.
var updatesEnabled = func() bool { return mygo.Updater.Enabled() }

// appVersion is the version running; tests swap it.
var appVersion = func() string { return mygo.App.Version() }

// isPreview reports whether version is one of the previews.
func isPreview(version string) bool { return strings.Contains(version, "-preview.") }

// releaseTag is the tag of the release on GitHub of version.
func releaseTag(version string) string {
	version = strings.TrimPrefix(version, "v")
	if isPreview(version) {
		return "preview-" + version
	}
	return "v" + version
}

// takesPreviews reports whether the listener chose the previews.
func (s *settings) takesPreviews() bool { return previewsHere && s.UpdateChannel == channelPreview }

// applyUpdateChannel has the updater look on the channel chosen.
func (a *app) applyUpdateChannel() {
	mygo.Updater.SetPrereleaseTag(previewTag)
	mygo.Updater.SetPrereleases(a.settings.takesPreviews())
}

// setUpdateChannel chooses a channel. What a check found on the other one
// is dropped; the next check looks on this.
func (a *app) setUpdateChannel(channel string) {
	if a.settings.UpdateChannel == channel {
		return
	}
	a.settings.UpdateChannel = channel
	a.applyUpdateChannel()
	if u := &a.update; !u.downloading && !u.ready {
		u.up, u.err, u.checked = nil, "", false
	}
	a.changed()
}

// backupSettings keeps a copy of the settings before an older version takes
// over, which drops what it doesn't know of them as it saves: beside them,
// named by the version that wrote them.
func (a *app) backupSettings(version string) error {
	path := a.settings.path
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(filepath.Dir(path), "settings-"+version+".json"), b, 0o600)
}

// channelAsk is the pane that asks once, after the update that brought the
// channels, which of them the listener takes.
type channelAsk struct {
	open   *ui.Signal[bool]
	asking bool   // until they answer, or close it
	chosen string // the channel picked in it
	check  bool   // it was answered with a channel to look on at once
}

// askChannel opens that pane, unless it was answered or there is nothing to
// choose. A first install isn't asked: it keeps to the channel it came
// from. The pane before an answer leaves the channel as it is.
func (a *app) askChannel(version string, updated bool) {
	s := &a.settings
	if s.ChannelAsked || !previewsHere || !a.updates {
		return
	}
	channel := ""
	if isPreview(version) {
		channel = channelPreview // a preview they installed by hand
	}
	if !updated {
		s.UpdateChannel, s.ChannelAsked = channel, true
		a.applyUpdateChannel()
		s.save()
		return
	}
	if !updatesEnabled() {
		return
	}
	if a.channel.open == nil {
		a.channel.open = ui.NewSignal(false)
	}
	a.channel.open.Set(true)
	a.channel.asking, a.channel.chosen = true, channel
}

// answerChannel takes what the pane was answered with; closed without one,
// it is the channel of the version running.
func (a *app) answerChannel(channel string) {
	ask := &a.channel
	if ask.open != nil {
		ask.open.Set(false)
	}
	ask.asking = false
	a.settings.ChannelAsked = true
	// Not a channel they are on already: there is nothing to get yet.
	ask.check = channel == channelPreview && !isPreview(appVersion())
	a.setUpdateChannel(channel)
	a.settings.save()
	// The check follows the answer at once, rather than the frame after
	// the pane closes, which a view made once does not run again.
	if ask.check {
		ask.check = false
		a.checkForUpdates()
	}
}

// channelSettled follows the pane: closed any way, it is answered; then
// comes the check it asked for, and then what the update brought, which
// waited for both.
func (a *app) channelSettled() {
	ask := &a.channel
	if ask.asking && !ask.open.Get() {
		channel := ""
		if isPreview(appVersion()) {
			channel = channelPreview
		}
		a.answerChannel(channel)
	}
	if ask.asking {
		return
	}
	if ask.check {
		ask.check = false
		a.checkForUpdates()
	}
	if w := &a.whatsNew; w.held && !a.update.open.Get() {
		w.held = false
		w.open.Set(true)
	}
}

// channelDialog is that pane: the two channels, each with what it is.
func (a *app) channelDialog() {
	ask := &a.channel
	a.channelSettled()
	ink := a.inkOn(false)
	a.dialog("channel", 0.35, ask.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Style(style.Width(440)).Style(style.TextColor(ink.text)).Label("选择发布渠道")
		dialogHeader(ink, "选择发布渠道", "以后 Cloudy 会分两个渠道更新，选一个适合你的", func() { ask.open.Set(false) })
		ui.Column().Style(style.Padding(0, 20), style.Gap(4)).Children(func() {
			chosen := ui.NewSignal(ask.chosen)
			for _, ch := range updateChannels() {
				ch := ch
				on := func() bool { return chosen.Get() == ch.channel }
				row := ui.ButtonBase().Key(ch.label).Style(style.Height(60), style.Padding(0, 12, 0, 12), style.Gap(10), style.Radius(14), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false).Label(ch.label).Selected(on)
				row.Style(
					style.Hover(style.Background(ink.hover)),
					style.Pressed(style.Background(ink.press)),
					style.FocusVisible(style.Background(ink.hover)),
					style.When(on, style.Background(a.pal.accent.Alpha(0.12))),
					ui.Animate(&ui.Transition{Colors: true, Animation: motionHover}),
				)
				row.Children(func() {
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(ch.label).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(ink.text), style.SingleLine(true))
						ui.Text(ch.about).Style(style.FontSize(12.5), style.TextColor(ink.muted), style.SingleLine(true))
					})
					ui.Show(on, func() {
						ui.Icon(iconCheck).Style(style.Width(16), style.Height(16), style.NoShrink(true), style.TextColor(a.pal.accent))
					})
				})
				row.OnClick(func() {
					chosen.Set(ch.channel)
					ask.chosen = ch.channel
				})
			}
			ui.Text("之后可以在「设置 → 关于 → 更新」里更改").Style(style.FontSize(12), style.TextColor(ink.muted), style.Margin(8, 0, 0, 12))
		})
		dialogFooter(func() {
			primaryButton("确定", nil, a.pal, false).OnClick(func() {
				a.answerChannel(ask.chosen)
			})
		})
	})
}

// channelRow is the settings' choice of a channel, each said as the pointer
// rests on it. It takes effect at the next check.
func (a *app) channelRow(k *settingsKit) {
	if !previewsHere {
		return
	}
	k.row("发布渠道", "切换后点「检查更新」，就会更新到那个渠道的版本；从预览版也可以回到稳定版", func() {
		channels := updateChannels()
		segs := make([]segment, len(channels))
		chosen := 0
		for i, ch := range channels {
			segs[i] = segment{label: ch.label, tip: ch.about}
			if ch.channel == a.settings.UpdateChannel {
				chosen = i
			}
		}
		// The choice is the control's own signal, which the page keeps:
		// choosing another channel applies it as it is chosen.
		sel := ui.NewSignal(chosen)
		a.segmentedAt("update-channel", sel, segs, true, func(int) {
			// The watch may hand back the value the control was made
			// with, before the one chosen: read the signal itself.
			if ch := channels[sel.Peek()]; ch.channel != a.settings.UpdateChannel {
				a.setUpdateChannel(ch.channel)
			}
		})
	})
}
