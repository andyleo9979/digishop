//go:build windows
// +build windows

package main

import (
	_ "embed"
	"runtime"
	"sync/atomic"

	"autoclick/internal/usecase"
	"autoclick/pkg/config"
	"autoclick/pkg/logger"

	"fyne.io/fyne/v2"
	"fyne.io/systray"
)

// tray.ico is embedded so the single .exe works without external icon files.
// Windows systray expects real .ico bytes (LoadImage IMAGE_ICON).
//
//go:embed tray.ico
var trayIconData []byte

// Menu item handles updated by updateTrayStatus (2s ticker).
var (
	trayStatusItem *systray.MenuItem
	trayStatsItem  *systray.MenuItem
	trayReady      atomic.Bool
)

// startSystemTray runs the systray window/message loop on a dedicated OS
// thread. This is REQUIRED on Windows: systray creates its hidden window on
// the thread that calls Register/Run, and only that thread can pump its
// message queue. Fyne's desktop.SetSystemTrayMenu ran on a different thread
// from the message pump, so right-click (WM_RBUTTONUP) was never dispatched.
func startSystemTray(
	fyneApp fyne.App,
	cfg *config.Config,
	campaign *usecase.ClickCampaign,
	scheduler *usecase.Scheduler,
	log *logger.Logger,
	logWindow fyne.Window,
) {
	go func() {
		defer RecoverGoroutine("system-tray")
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		systray.Run(func() {
			if len(trayIconData) > 0 {
				systray.SetIcon(trayIconData)
			}
			systray.SetTooltip("Affiliate Click Bot - " + cfg.DeviceID)

			trayStatusItem = systray.AddMenuItem("Trạng thái: Đang khởi động", "Trạng thái chiến dịch")
			trayStatsItem = systray.AddMenuItem("Thống kê: 0 click, 0 lỗi | Vòng: 0", "Thống kê click")
			systray.AddSeparator()

			startItem := systray.AddMenuItem("▶ Bắt đầu", "Bắt đầu chiến dịch")
			pauseItem := systray.AddMenuItem("⏸ Tạm dừng", "Tạm dừng chiến dịch")
			stopItem := systray.AddMenuItem("⏹ Dừng", "Dừng chiến dịch")
			systray.AddSeparator()

			settingsItem := systray.AddMenuItem("⚙ Cài đặt", "Mở cài đặt")
			logItem := systray.AddMenuItem("📜 Xem Log Real-time", "Xem log realtime")
			systray.AddSeparator()

			webUIItem := systray.AddMenuItem("🌐 Mở Web UI", "Mở giao diện web")
			quitItem := systray.AddMenuItem("❌ Thoát", "Thoát ứng dụng")

			onClick := func(item *systray.MenuItem, fn func()) {
				go func() {
					defer RecoverGoroutine("tray-menu-click")
					for range item.ClickedCh {
						go func() {
							defer RecoverGoroutine("tray-menu-action")
							fn()
						}()
					}
				}()
			}

			onClick(startItem, func() { startCampaign(campaign, log) })
			onClick(pauseItem, func() { pauseCampaign(campaign, log) })
			onClick(stopItem, func() { stopCampaign(campaign, log) })
			onClick(settingsItem, func() { showSettings(fyneApp, cfg, log) })
			onClick(logItem, func() { logWindow.Show() })
			onClick(webUIItem, func() { openWebUI(cfg.WebUI.Port) })
			onClick(quitItem, func() {
				shutdown(campaign, webServer, log)
				fyneApp.Quit()
			})

			trayReady.Store(true)
			updateTrayStatus(campaign, scheduler)
		}, func() {
			trayReady.Store(false)
		})
	}()
}
