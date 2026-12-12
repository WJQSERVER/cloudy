package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Each answer of the QR poll remakes the login dialog's QR face: the
// scanned and expired states show, and an expired code offers to
// refresh, where the made-once branch repainted the waiting face
// forever and an expired code left no way on (the poll only ever
// painted, and a redraw in retained mode rebuilds nothing).
func TestLoginDialogFollowsThePoll(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(func() { a.loginDialog() }, 500, 500)
	if a.login.open == nil {
		a.login.open = ui.NewSignal(false)
	}
	if a.login.rev == nil {
		a.login.rev = ui.NewSignal(0)
	}
	a.login.open.Set(true)
	tt.Frame()
	settle(tt)
	has := func(s string) bool {
		for _, x := range tt.Texts() {
			if strings.Contains(x, s) {
				return true
			}
		}
		return false
	}
	if !has("打开网易云音乐 App") {
		t.Fatalf("the waiting face does not show: %v", tt.Texts())
	}
	a.login.status = netease.QRScanned
	a.login.bump()
	tt.Frame()
	if !has("扫描成功") {
		t.Fatalf("the scanned face never showed: %v", tt.Texts())
	}
	a.login.status = netease.QRExpired
	a.login.bump()
	tt.Frame()
	if !has("二维码已失效") || !has("刷新二维码") {
		t.Fatalf("an expired code shows neither its reason nor the refresh: %v", tt.Texts())
	}
}
