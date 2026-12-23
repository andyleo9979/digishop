//go:build windows
// +build windows

package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"image/color"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"strconv"
	"syscall"
	"unsafe"
	"time"
	_ "time/tzdata" // Embed timezone database for Windows (critical for scheduler)

	"autoclick/internal/domain"
	_ "autoclick/internal/delivery/browser" // CleanupOrphanedBrowsers side-effect import (temp-disabled call)
	"autoclick/internal/usecase"
	"autoclick/pkg/config"
	"autoclick/pkg/logger"
	"autoclick/pkg/utils"
	"github.com/fsnotify/fsnotify"

	"github.com/go-rod/rod"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

//go:embed web/index.html web/style.css web/app.js
var webFS embed.FS

// Package-level paths for absolute file access
var (
	configPath string
	envPath    string
	statePath  string
	logPath    string
	webServer  *http.Server
	trayMenu   *fyne.Menu
)

func findConfigDir() string {
	// Try multiple locations to find the config directory
	// 1. Executable directory (for built binary)
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	
	// 2. Current working directory
	cwd, _ := os.Getwd()
	
	// 3. Project root (parent of cmd/autoclick)
	projectRoot := filepath.Join(filepath.Dir(os.Args[0]), "..", "..")
	
	candidates := []string{exeDir, cwd, projectRoot}
	for _, dir := range candidates {
		configFile := filepath.Join(dir, "config.yaml")
		envFile := filepath.Join(dir, ".env")
		if _, err := os.Stat(configFile); err == nil {
			if _, err := os.Stat(envFile); err == nil {
				return dir
			}
		}
	}
	
	// Fallback to executable directory
	return filepath.Dir(exePath)
}

// appLog is the package-level logger used by RecoverGoroutine, because some
// call sites (package-level funcs like updateTrayStatus) have no logger param.
var appLog *logger.Logger

// RecoverGoroutine turns a panicking goroutine into a logged error instead of
// a process crash. Usage: defer RecoverGoroutine("watchdog") as the first
// statement of any goroutine. With -H=windowsgui there is no stderr, so an
// unrecovered panic would kill the app silently - never allow that.
func RecoverGoroutine(name string) {
	if r := recover(); r != nil {
		msg := fmt.Sprintf("PANIC recovered in goroutine %q: %v\n%s", name, r, debug.Stack())
		if appLog != nil {
			appLog.Error().Msg(msg)
			return
		}
		fmt.Fprintln(os.Stderr, msg)
	}
}

// acquireSingleInstance reports whether this process may run (i.e. it is the
// first bot instance). A named mutex is held for the process lifetime; if a
// second instance starts (user double-launch or the scheduled-task
// auto-restart firing while the bot is already running) it exits immediately
// and silently — the running instance owns the tray, Web UI and campaign.
func acquireSingleInstance() bool {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	procCreateMutex := kernel32.NewProc("CreateMutexW")
	name, err := syscall.UTF16PtrFromString("Global\\AutoclickBotSingleInstance")
	if err != nil {
		return true // cannot build the name — don't block startup
	}
	r1, _, errCode := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if r1 == 0 {
		return true // mutex creation failed — allow startup rather than die
	}
	if errCode == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
		return false
	}
	return true
}

func main() {
	// Single-instance guard: only one bot may click at a time. Required for
	// the scheduled-task auto-restart (which fires every few minutes) so a
	// second instance never starts a second campaign / spawns extra Chrome.
	if !acquireSingleInstance() {
		os.Exit(0)
	}

	// Get config directory
	baseDir := findConfigDir()

	// Ensure directories exist
	os.MkdirAll(filepath.Join(baseDir, "data"), 0755)
	os.MkdirAll(filepath.Join(baseDir, "logs"), 0755)

	// With -H=windowsgui there is no console: the OS-level std handles are
	// invalid. Point fd 1 / fd 2 at a real file so that even Go RUNTIME panic
	// output (which writes to fd 2 directly via WriteFile(-12), bypassing the
	// os.Stderr variable) is captured in crash.log. SetStdHandle must be used
	// because the runtime's write path re-resolves fd 1/2 through GetStdHandle.
	if f, err := os.OpenFile(filepath.Join(baseDir, "logs", "crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644); err == nil {
		os.Stdout = f
		os.Stderr = f
		// Go 1.26 removed syscall.SetStdHandle; call kernel32 directly so the
		// Go runtime's own write path (WriteFile(-11/-12) → GetStdHandle) sees
		// the real file handle and runtime panic output lands in crash.log.
		kernel32 := syscall.NewLazyDLL("kernel32.dll")
		procSetStdHandle := kernel32.NewProc("SetStdHandle")
		h := syscall.Handle(f.Fd())
		procSetStdHandle.Call(uintptr(0xFFFFFFF5), uintptr(h)) // -11 = STD_OUTPUT_HANDLE
		procSetStdHandle.Call(uintptr(0xFFFFFFF4), uintptr(h)) // -12 = STD_ERROR_HANDLE
	} else if nul, err2 := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err2 == nil {
		// Fallback: at least make writes to std handles safe.
		os.Stdout = nul
		os.Stderr = nul
	}

	// Config file paths
	configPath = filepath.Join(baseDir, "config.yaml")
	envPath = filepath.Join(baseDir, ".env")
	statePath = filepath.Join(baseDir, "data", "state.json")
	logPath = filepath.Join(baseDir, "logs", "autoclick.log")
	
	// Load config
	cfg, err := config.Load(configPath, envPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	fmt.Printf("DEBUG: Config loaded - headless=%v, affiliate_urls=%v, target_urls=%v\n", cfg.Browser.Headless, cfg.AffiliateURLs, cfg.TargetURLs)

	// Create LogHub for realtime UI logging
	logHub := usecase.NewLogHub(1000)

	// Initialize logger with hook to forward logs to LogHub
	logCfg := logger.LoggerConfig{
		Level:      cfg.Logging.Level,
		File:       logPath,
		MaxSizeMB:  cfg.Logging.MaxSizeMB,
		MaxBackups: cfg.Logging.MaxBackups,
		Compress:   cfg.Logging.Compress,
	}
	log := logger.Init(logCfg, func(level string, message string) {
		logHub.Add(level, message)
	})
	appLog = log

	// Sync the Windows Scheduled Task (auto-restart every 5 min) with the
	// user configuration. When disabled, the task is REMOVED so the bot
	// stays stopped after the user kills or quits it.
	if err := ApplyAutoRestartTask(cfg.AutoRestartTask); err != nil {
		log.Error().Err(err).Msg("Auto-restart task sync failed")
	} else {
		log.Info().Bool("enabled", cfg.AutoRestartTask).Msg("Auto-restart task synced")
	}

	// Kill orphaned browser processes from previous runs (e.g. runs that were
	// force-killed with taskkill /f /im autoclick.exe and never reached their
	// browser Cleanup). Matches only the bot's own autoclick-profile-* dirs.
	// TEMP-DISABLED for bisection: suspected taskkill /T tree-kill interaction
	// with AUTOSTART-launched chrome.
	// browser.CleanupOrphanedBrowsers()
	// log.Info().Msg("Orphaned browser cleanup done")

	log.Info().Msg("Starting Affiliate Click Bot")

	// Create Fyne app
	fyneApp := app.NewWithID("com.autoclick.bot")
	fyneApp.Settings().SetTheme(&customTheme{})

	// State repository
	stateRepo := domain.NewFileStateRepo(statePath)

	// Scheduler
	scheduler := usecase.NewScheduler(
		cfg.Schedule.ActiveStartHour,
		cfg.Schedule.ActiveStartMin,
		cfg.Schedule.ActiveEndHour,
		cfg.Schedule.ActiveEndMin,
		cfg.Schedule.Timezone,
	)

	// AutoStart
	autostart := usecase.NewAutoStartManager()
	if cfg.Autostart {
		if err := autostart.Enable(); err != nil {
			log.Error().Err(err).Msg("Failed to enable autostart")
		}
	}

	// Browser factory
	browserFactory := &rodBrowserFactory{
		headless: cfg.Browser.Headless,
	}

	// Campaign config
	campaignCfg := &usecase.CampaignConfig{
		AffiliateURLs:       cfg.AffiliateURLs,
		TargetURLs:          cfg.TargetURLs,
		AffiliateWaitMinSec: cfg.Timing.AffiliateWaitMinSec,
		AffiliateWaitMaxSec: cfg.Timing.AffiliateWaitMaxSec,
		ActionStepsMin:      cfg.Timing.ActionStepsMin,
		ActionStepsMax:      cfg.Timing.ActionStepsMax,
		TargetWaitMinSec:    cfg.Timing.TargetWaitMinSec,
		TargetWaitMaxSec:    cfg.Timing.TargetWaitMaxSec,
		BetweenLinkMinSec:   cfg.Timing.BetweenLinkMinSec,
		BetweenLinkMaxSec:   cfg.Timing.BetweenLinkMaxSec,
		CycleCooldownMinSec: cfg.Timing.CycleCooldownMinSec,
		CycleCooldownMaxSec: cfg.Timing.CycleCooldownMaxSec,
		Headless:            cfg.Browser.Headless,
	}

	// Create campaign
	campaign := usecase.NewClickCampaign(
		campaignCfg,
		scheduler,
		stateRepo,
		browserFactory,
		autostart,
		log,
	)
	campaign.SetLogHub(logHub)

	var trayReady bool

	// Setup system tray
if desk, ok := fyneApp.(desktop.App); ok {
    // Create log window for realâ€‘time logs
    logBox := widget.NewMultiLineEntry()
    logBox.Wrapping = fyne.TextWrapWord
    logBox.Disable()
    logWindow := fyneApp.NewWindow("Log (Realtime)")
    logWindow.SetContent(container.NewScroll(logBox))
    logWindow.Resize(fyne.NewSize(800, 400))

    // Register UI callbacks for campaign
    campaign.SetCallbacks(
        func(s string) { updateTrayStatus(trayMenu, campaign, scheduler) },
        func(msg string) {
            // Append to the multiâ€‘line entry and refresh UI
            if logBox.Text == "" {
                logBox.SetText(msg)
            } else {
                logBox.SetText(logBox.Text + "\n" + msg)
            }
            logBox.Refresh()
        },
        func(_ domain.CampaignStats) {},
    )

    // Create tray menu with an item to show the live log window
    trayMenu = fyne.NewMenu("Affiliate Click Bot",
		fyne.NewMenuItem("Trạng thái: Đã dừng", nil),
		fyne.NewMenuItem("Thống kê: 0 click, 0 lỗi", nil),
        fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("▶ Bắt đầu", func() { startCampaign(campaign, log) }),
		fyne.NewMenuItem("⏸ Tạm dừng", func() { pauseCampaign(campaign, log) }),
		fyne.NewMenuItem("⏹ Dừng", func() { stopCampaign(campaign, log) }),
        fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("⚙ Cài đặt", func() { showSettings(fyneApp, cfg, log) }),
		fyne.NewMenuItem("📜 Xem Log Real-time", func() { logWindow.Show() }),
        fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("🌐 Mở Web UI", func() { openWebUI(cfg.WebUI.Port) }),
		fyne.NewMenuItem("❌ Thoát", func() { go func() { shutdown(campaign, webServer, log); fyneApp.Quit() }() }),
    )

		// Set system tray menu and icon on the main UI thread once Fyne starts.
		// Icon MUST be set BEFORE the menu: SetSystemTrayMenu triggers the systray
		// bootstrap, which otherwise falls back to the default SVG app icon and
		// logs "Failed to convert systray icon: image: unknown format".
		fyneApp.Lifecycle().SetOnStarted(func() {
			desk.SetSystemTrayIcon(loadVNPTIcon())
			desk.SetSystemTrayMenu(trayMenu)
			trayReady = true
			// Initialize tray status immediately
			updateTrayStatus(trayMenu, campaign, scheduler)
			if cfg.Autostart {
				go func() {
					defer RecoverGoroutine("autostart")
					time.Sleep(1500 * time.Millisecond)
					startCampaign(campaign, log)
				}()
			}
		})
}



	// Start config watcher to autoâ€‘reload when config.yaml or .env changes
	go func() {
		defer RecoverGoroutine("config-watcher")
		watcher, err := fsnotify.NewWatcher()
		if err != nil {
			log.Printf("fsnotify init failed: %v", err)
			return
		}
		defer watcher.Close()
		_ = watcher.Add(configPath)
		if envPath != "" {
			_ = watcher.Add(envPath)
		}
		var debounceTimer *time.Timer
		var timerCh <-chan time.Time
		lastCampaignCfg := campaignCfg
		lastSchedule := cfg.Schedule
		for {
			select {
			case ev := <-watcher.Events:
				if ev.Op&(fsnotify.Write|fsnotify.Create) != 0 {
					if debounceTimer == nil {
						debounceTimer = time.NewTimer(300 * time.Millisecond)
						timerCh = debounceTimer.C
					} else {
						debounceTimer.Reset(400 * time.Millisecond)
					}
					_ = ev
				}
			case <-timerCh:
				timerCh = nil
				debounceTimer = nil
				log.Printf("Config file changed, reloading")
				newCfg, err := config.Load(configPath, envPath)
				if err != nil {
					log.Printf("Failed reload config: %v", err)
					continue
				}
				newCampaignCfg := &usecase.CampaignConfig{
					AffiliateURLs:       newCfg.AffiliateURLs,
					TargetURLs:          newCfg.TargetURLs,
					AffiliateWaitMinSec: newCfg.Timing.AffiliateWaitMinSec,
					AffiliateWaitMaxSec: newCfg.Timing.AffiliateWaitMaxSec,
					ActionStepsMin:      newCfg.Timing.ActionStepsMin,
					ActionStepsMax:      newCfg.Timing.ActionStepsMax,
					TargetWaitMinSec:    newCfg.Timing.TargetWaitMinSec,
					TargetWaitMaxSec:    newCfg.Timing.TargetWaitMaxSec,
					BetweenLinkMinSec:   newCfg.Timing.BetweenLinkMinSec,
					BetweenLinkMaxSec:   newCfg.Timing.BetweenLinkMaxSec,
					CycleCooldownMinSec: newCfg.Timing.CycleCooldownMinSec,
					CycleCooldownMaxSec: newCfg.Timing.CycleCooldownMaxSec,
					Headless:            newCfg.Browser.Headless,
				}
				cfgChanged := !reflect.DeepEqual(lastCampaignCfg, newCampaignCfg) || !reflect.DeepEqual(lastSchedule, newCfg.Schedule)
				if !cfgChanged {
					continue
				}
				lastCampaignCfg = newCampaignCfg
				lastSchedule = newCfg.Schedule

				campaign.SetConfig(newCampaignCfg)
				scheduler.UpdateSchedule(
					newCfg.Schedule.ActiveStartHour,
					newCfg.Schedule.ActiveStartMin,
					newCfg.Schedule.ActiveEndHour,
					newCfg.Schedule.ActiveEndMin,
					newCfg.Schedule.Timezone,
				)

				// Restart campaign only when running and config actually changed
				if campaign.IsRunning() {
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					_ = campaign.Stop(ctx)
					cancel()
					ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
					_ = campaign.Start(ctx2)
					cancel2()
				}
			case err := <-watcher.Errors:
				log.Printf("Watcher error: %v", err)
			}
		}
	}()

	settingsWindow := fyneApp.NewWindow("Affiliate Click Bot - CÃ i Ä‘áº·t")
	settingsWindow.Resize(fyne.NewSize(900, 700))
	settingsWindow.SetCloseIntercept(func() {
		settingsWindow.Hide()
	})

	// Start web UI server if enabled
	if cfg.WebUI.Enabled {
		webServer = startWebUI(cfg, log, webFS, campaign, scheduler)
	}

	// Handle OS signals for graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		defer RecoverGoroutine("signal-handler")
		<-sigCh
		log.Info().Msg("Received shutdown signal")
		shutdown(campaign, webServer, log)
		fyneApp.Quit()
	}()

	// Periodic UI updates (wait for tray initialization)
	go func() {
		defer RecoverGoroutine("tray-status-ticker")
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if trayReady {
				updateTrayStatus(trayMenu, campaign, scheduler)
			}
		}
	}()
	
	// Watchdog: auto-restart campaign if it stops unexpectedly
	startCampaignOnce := func() {
		if !campaignStarted {
			return
		}
		ctx := context.Background()
		if err := campaign.Start(ctx); err != nil {
			// Already running or other error - ignore
		} else {
			log.Info().Msg("Watchdog: campaign auto-restarted")
		}
	}
	go func() {
		defer RecoverGoroutine("watchdog")
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if !campaignStarted {
				continue
			}
			// Don't restart if user explicitly stopped
			if campaignStoppedExplicitly {
				continue
			}
			// Only auto-restart within active hours
			if !scheduler.IsActiveNow() {
				continue
			}
			// Check in-memory running flag (not state file which can be stale)
			if !campaign.IsRunning() {
				log.Warn().Msg("Watchdog: campaign stopped unexpectedly, restarting")
				startCampaignOnce()
			}
		}
	}()
	
	// Run Fyne app
	fyneApp.Run()
	
	// Final cleanup
	shutdown(campaign, webServer, log)
	
	// Force exit to ensure process terminates (goroutines may still be blocked)
	log.Info().Msg("Exiting application")
	os.Exit(0)
}

var campaignStarted bool
var campaignStoppedExplicitly bool

func startCampaign(campaign *usecase.ClickCampaign, log *logger.Logger) {
	ctx := context.Background()
	if err := campaign.Start(ctx); err != nil {
		log.Error().Err(err).Msg("Failed to start campaign")
		dialog.ShowError(err, fyne.CurrentApp().Driver().AllWindows()[0])
		return
	}
	campaignStarted = true
	campaignStoppedExplicitly = false
}

func stopCampaign(campaign *usecase.ClickCampaign, log *logger.Logger) {
	ctx := context.Background()
	campaignStoppedExplicitly = true
	if err := campaign.Stop(ctx); err != nil {
		log.Error().Err(err).Msg("Failed to stop campaign")
	}
}

func pauseCampaign(campaign *usecase.ClickCampaign, log *logger.Logger) {
	ctx := context.Background()
	if err := campaign.Pause(ctx); err != nil {
		log.Error().Err(err).Msg("Failed to pause campaign")
	}
}

func showSettings(fyneApp fyne.App, cfg *config.Config, log *logger.Logger) {
	window := fyneApp.NewWindow("CÃ i Ä‘áº·t")
	window.Resize(fyne.NewSize(900, 700))

	tabs := container.NewAppTabs(
		container.NewTabItem("Link Affiliate", createAffiliateTab(cfg)),
		container.NewTabItem("Link Sáº£n Pháº©m", createTargetTab(cfg)),
		container.NewTabItem("Thá»i Gian", createTimingTab(cfg)),
		container.NewTabItem("TrÃ¬nh Duyá»‡t", createBrowserTab(cfg)),
		container.NewTabItem("NÃ¢ng Cao", createAdvancedTab(cfg, log)),
	)

	window.SetContent(tabs)
	window.Show()
}

func createAffiliateTab(cfg *config.Config) fyne.CanvasObject {
	entry := widget.NewMultiLineEntry()
	entry.SetText(joinURLs(cfg.AffiliateURLs))
	entry.Wrapping = fyne.TextWrapOff

	saveBtn := widget.NewButton("LÆ°u", func() {
		urls := parseURLs(entry.Text)
		cfg.AffiliateURLs = urls
		if err := cfg.Save(configPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u config tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u .env tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		dialog.ShowInformation("ThÃ nh cÃ´ng", "ÄÃ£ lÆ°u link affiliate", fyne.CurrentApp().Driver().AllWindows()[0])
	})

	return container.NewVBox(
		widget.NewLabel("Danh sÃ¡ch link affiliate (má»—i link má»™t dÃ²ng hoáº·c phÃ¢n cÃ¡ch báº±ng dáº¥u pháº©y):"),
		entry,
		saveBtn,
	)
}

func createTargetTab(cfg *config.Config) fyne.CanvasObject {
	entry := widget.NewMultiLineEntry()
	entry.SetText(joinURLs(cfg.TargetURLs))
	entry.Wrapping = fyne.TextWrapOff

	dedupCheck := widget.NewCheck("Khá»­ trÃ¹ng láº·p tá»± Ä‘á»™ng", func(checked bool) {
		cfg.DeduplicateTargets = checked
		if err := cfg.Save(configPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u config tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u .env tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
	})
	dedupCheck.SetChecked(cfg.DeduplicateTargets)

	saveBtn := widget.NewButton("LÆ°u", func() {
		urls := parseURLs(entry.Text)
		if cfg.DeduplicateTargets {
			urls = utils.Deduplicate(urls)
		}
		cfg.TargetURLs = urls
		if err := cfg.Save(configPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u config tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u .env tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		dialog.ShowInformation("ThÃ nh cÃ´ng", "ÄÃ£ lÆ°u link sáº£n pháº©m", fyne.CurrentApp().Driver().AllWindows()[0])
	})

	return container.NewVBox(
		widget.NewLabel("Danh sÃ¡ch link sáº£n pháº©m Ä‘Ã­ch:"),
		entry,
		dedupCheck,
		saveBtn,
	)
}

func createTimingTab(cfg *config.Config) fyne.CanvasObject {
	// Schedule
	startHour := widget.NewEntry()
	startHour.SetText(fmt.Sprintf("%02d", cfg.Schedule.ActiveStartHour))
	startMin := widget.NewEntry()
	startMin.SetText(fmt.Sprintf("%02d", cfg.Schedule.ActiveStartMin))
	endHour := widget.NewEntry()
	endHour.SetText(fmt.Sprintf("%02d", cfg.Schedule.ActiveEndHour))
	endMin := widget.NewEntry()
	endMin.SetText(fmt.Sprintf("%02d", cfg.Schedule.ActiveEndMin))

	// Timing ranges
	affMin := widget.NewEntry()
	affMin.SetText(fmt.Sprintf("%d", cfg.Timing.AffiliateWaitMinSec))
	affMax := widget.NewEntry()
	affMax.SetText(fmt.Sprintf("%d", cfg.Timing.AffiliateWaitMaxSec))
	actMin := widget.NewEntry()
	actMin.SetText(fmt.Sprintf("%d", cfg.Timing.ActionStepsMin))
	actMax := widget.NewEntry()
	actMax.SetText(fmt.Sprintf("%d", cfg.Timing.ActionStepsMax))
	tgtMin := widget.NewEntry()
	tgtMin.SetText(fmt.Sprintf("%d", cfg.Timing.TargetWaitMinSec))
	tgtMax := widget.NewEntry()
	tgtMax.SetText(fmt.Sprintf("%d", cfg.Timing.TargetWaitMaxSec))
	btwMin := widget.NewEntry()
	btwMin.SetText(fmt.Sprintf("%d", cfg.Timing.BetweenLinkMinSec))
	btwMax := widget.NewEntry()
	btwMax.SetText(fmt.Sprintf("%d", cfg.Timing.BetweenLinkMaxSec))
	cycMin := widget.NewEntry()
	cycMin.SetText(fmt.Sprintf("%d", cfg.Timing.CycleCooldownMinSec))
	cycMax := widget.NewEntry()
	cycMax.SetText(fmt.Sprintf("%d", cfg.Timing.CycleCooldownMaxSec))

	saveBtn := widget.NewButton("LÆ°u táº¥t cáº£", func() {
		// Save all timing settings
		cfg.Schedule.ActiveStartHour = parseInt(startHour.Text, 8)
		cfg.Schedule.ActiveStartMin = parseInt(startMin.Text, 0)
		cfg.Schedule.ActiveEndHour = parseInt(endHour.Text, 23)
		cfg.Schedule.ActiveEndMin = parseInt(endMin.Text, 0)

		cfg.Timing.AffiliateWaitMinSec = parseInt(affMin.Text, 5)
		cfg.Timing.AffiliateWaitMaxSec = parseInt(affMax.Text, 6)
		cfg.Timing.ActionStepsMin = parseInt(actMin.Text, 3)
		cfg.Timing.ActionStepsMax = parseInt(actMax.Text, 6)
		cfg.Timing.TargetWaitMinSec = parseInt(tgtMin.Text, 5)
		cfg.Timing.TargetWaitMaxSec = parseInt(tgtMax.Text, 5)
		cfg.Timing.BetweenLinkMinSec = parseInt(btwMin.Text, 60)
		cfg.Timing.BetweenLinkMaxSec = parseInt(btwMax.Text, 120)
		cfg.Timing.CycleCooldownMinSec = parseInt(cycMin.Text, 900)
		cfg.Timing.CycleCooldownMaxSec = parseInt(cycMax.Text, 1200)

		if err := cfg.Save(configPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u config tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u .env tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		dialog.ShowInformation("ThÃ nh cÃ´ng", "ÄÃ£ lÆ°u cÃ i Ä‘áº·t thá»i gian", fyne.CurrentApp().Driver().AllWindows()[0])
	})

	return container.NewVScroll(container.NewVBox(
		widget.NewLabel("Khung giá» cháº¡y (08:00 - 23:00):"),
		container.NewGridWithColumns(4,
			widget.NewLabel("Giá» báº¯t Ä‘áº§u:"), startHour,
			widget.NewLabel("PhÃºt:"), startMin,
			widget.NewLabel("Giá» káº¿t thÃºc:"), endHour,
			widget.NewLabel("PhÃºt:"), endMin,
		),
		widget.NewSeparator(),
		widget.NewLabel("Thá»i gian chá» (giÃ¢y):"),
		container.NewGridWithColumns(4,
			widget.NewLabel("Aff Min:"), affMin,
			widget.NewLabel("Aff Max:"), affMax,
			widget.NewLabel("Action Min:"), actMin,
			widget.NewLabel("Action Max:"), actMax,
			widget.NewLabel("Target Min:"), tgtMin,
			widget.NewLabel("Target Max:"), tgtMax,
			widget.NewLabel("Between Min:"), btwMin,
			widget.NewLabel("Between Max:"), btwMax,
			widget.NewLabel("Cycle Min:"), cycMin,
			widget.NewLabel("Cycle Max:"), cycMax,
		),
		saveBtn,
	))
}

func createBrowserTab(cfg *config.Config) fyne.CanvasObject {
	headless := widget.NewCheck("Headless (cháº¡y áº©n)", func(checked bool) {
		cfg.Browser.Headless = checked
		if err := cfg.Save(configPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u config tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u .env tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
	})
	headless.SetChecked(cfg.Browser.Headless)

	userDataDir := widget.NewEntry()
	userDataDir.SetText(cfg.Browser.UserDataDir)

	vw := widget.NewEntry()
	vw.SetText(fmt.Sprintf("%d", cfg.Browser.ViewportWidth))
	vh := widget.NewEntry()
	vh.SetText(fmt.Sprintf("%d", cfg.Browser.ViewportHeight))

	saveBtn := widget.NewButton("LÆ°u", func() {
		cfg.Browser.UserDataDir = userDataDir.Text
		cfg.Browser.ViewportWidth = parseInt(vw.Text, 1366)
		cfg.Browser.ViewportHeight = parseInt(vh.Text, 768)
		if err := cfg.Save(configPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u config tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u .env tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		dialog.ShowInformation("ThÃ nh cÃ´ng", "ÄÃ£ lÆ°u cÃ i Ä‘áº·t trÃ¬nh duyá»‡t", fyne.CurrentApp().Driver().AllWindows()[0])
	})

	return container.NewVBox(
		headless,
		widget.NewLabel("User Data Dir:"), userDataDir,
		container.NewGridWithColumns(2,
			widget.NewLabel("Viewport Width:"), vw,
			widget.NewLabel("Viewport Height:"), vh,
		),
		saveBtn,
	)
}

func createAdvancedTab(cfg *config.Config, log *logger.Logger) fyne.CanvasObject {
	autostart := widget.NewCheck("Tá»± cháº¡y khi khá»Ÿi Ä‘á»™ng Windows", func(checked bool) {
		cfg.Autostart = checked
		if checked {
			usecase.NewAutoStartManager().Enable()
		} else {
			usecase.NewAutoStartManager().Disable()
		}
		if err := cfg.Save(configPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u config tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u .env tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
	})
	autostart.SetChecked(cfg.Autostart)

	autoRestart := widget.NewCheck("Tự khởi động lại nếu bot chết (Windows Task)", func(checked bool) {
		cfg.AutoRestartTask = checked
		if err := ApplyAutoRestartTask(checked); err != nil {
			dialog.ShowError(err, fyne.CurrentApp().Driver().AllWindows()[0])
		}
		if err := cfg.Save(configPath); err != nil {
			dialog.ShowError(fmt.Errorf("lưu config thất bại: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lưu .env thất bại: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
	})
	autoRestart.SetChecked(cfg.AutoRestartTask)

	logLevel := widget.NewSelect([]string{"debug", "info", "warn", "error"}, func(s string) {
		cfg.Logging.Level = s
		if err := cfg.Save(configPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u config tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u .env tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		log.Info().Str("level", s).Msg("Log level changed")
	})
	logLevel.SetSelected(cfg.Logging.Level)

	port := widget.NewEntry()
	port.SetText(fmt.Sprintf("%d", cfg.WebUI.Port))

	saveBtn := widget.NewButton("LÆ°u", func() {
		cfg.WebUI.Port = parseInt(port.Text, 8080)
		if err := cfg.Save(configPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u config tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u .env tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		dialog.ShowInformation("ThÃ nh cÃ´ng", "ÄÃ£ lÆ°u cáº¥u hÃ¬nh", fyne.CurrentApp().Driver().AllWindows()[0])
	})

	btnOpenLog := widget.NewButton("Má»Ÿ file log", func() {
		openLogFile(logPath)
	})

	btnSaveEnv := widget.NewButton("LÆ°u ra .env", func() {
		if err := cfg.SaveEnv(envPath); err != nil {
			dialog.ShowError(fmt.Errorf("lÆ°u .env tháº¥t báº¡i: %w", err), fyne.CurrentApp().Driver().AllWindows()[0])
			return
		}
		dialog.ShowInformation("ThÃ nh cÃ´ng", "ÄÃ£ lÆ°u ra file .env", fyne.CurrentApp().Driver().AllWindows()[0])
	})

	return container.NewVBox(
		autostart,
		autoRestart,
		widget.NewLabel("Log Level:"), logLevel,
		widget.NewLabel("Web UI Port:"), port,
		widget.NewSeparator(),
		container.NewHBox(btnOpenLog, btnSaveEnv),
		saveBtn,
	)
}

func findAvailablePort(startPort int, log *logger.Logger) int {
	for port := startPort; port < startPort+100; port++ {
		listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
		if err == nil {
			listener.Close()
			return port
		}
		if port != startPort {
			log.Debug().Int("port", port).Msg("Port in use, trying next")
		}
	}
	log.Error().Int("startPort", startPort).Msg("No available ports found, using original")
	return startPort
}

func startWebUI(cfg *config.Config, log *logger.Logger, webFS embed.FS, campaign *usecase.ClickCampaign, scheduler *usecase.Scheduler) *http.Server {
	// Find available port starting from configured port
	port := findAvailablePort(cfg.WebUI.Port, log)
	if port != cfg.WebUI.Port {
		log.Warn().Int("original", cfg.WebUI.Port).Int("actual", port).Msg("Port conflict, using alternative port")
		cfg.WebUI.Port = port
		_ = cfg.Save(configPath)
	}

	mux := http.NewServeMux()

	// Serve embedded files
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			data, _ := webFS.ReadFile("web/index.html")
			w.Header().Set("Content-Type", "text/html")
			w.Write(data)
			return
		}
		http.NotFound(w, r)
	})

	mux.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) {
		data, _ := webFS.ReadFile("web/style.css")
		w.Header().Set("Content-Type", "text/css")
		w.Write(data)
	})

	mux.HandleFunc("/app.js", func(w http.ResponseWriter, r *http.Request) {
		data, _ := webFS.ReadFile("web/app.js")
		w.Header().Set("Content-Type", "application/javascript")
		w.Write(data)
	})

	// API endpoints
	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			// Parse JSON body
			var req struct {
				AffiliateURLs          []string `json:"affiliate_urls"`
				TargetURLs             []string `json:"target_urls"`
				DeduplicateTargets     bool     `json:"deduplicate_targets"`
				ActiveStartHour        int      `json:"active_start_hour"`
				ActiveStartMin         int      `json:"active_start_min"`
				ActiveEndHour          int      `json:"active_end_hour"`
				ActiveEndMin           int      `json:"active_end_min"`
				AffiliateWaitMinSec    int      `json:"affiliate_wait_min_sec"`
				AffiliateWaitMaxSec    int      `json:"affiliate_wait_max_sec"`
				ActionStepsMin         int      `json:"action_steps_min"`
				ActionStepsMax         int      `json:"action_steps_max"`
				TargetWaitMinSec       int      `json:"target_wait_min_sec"`
				TargetWaitMaxSec       int      `json:"target_wait_max_sec"`
				BetweenLinkMinSec      int      `json:"between_link_min_sec"`
				BetweenLinkMaxSec      int      `json:"between_link_max_sec"`
				CycleCooldownMinSec    int      `json:"cycle_cooldown_min_sec"`
				CycleCooldownMaxSec    int      `json:"cycle_cooldown_max_sec"`
				Headless               bool     `json:"headless"`
				UserDataDir            string   `json:"user_data_dir"`
				ViewportWidth          int      `json:"viewport_width"`
				ViewportHeight         int      `json:"viewport_height"`
				Autostart              bool     `json:"autostart"`
				AutoRestartTask        bool     `json:"auto_restart_task"`
				LogLevel               string   `json:"log_level"`
				WebUIPort              int      `json:"web_ui_port"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				fmt.Fprintf(w, `{"success":false,"error":%q}`, err.Error())
				return
			}
			
			// Update config
			cfg.AffiliateURLs = req.AffiliateURLs
			cfg.TargetURLs = req.TargetURLs
			cfg.DeduplicateTargets = req.DeduplicateTargets
			cfg.Schedule.ActiveStartHour = req.ActiveStartHour
			cfg.Schedule.ActiveStartMin = req.ActiveStartMin
			cfg.Schedule.ActiveEndHour = req.ActiveEndHour
			cfg.Schedule.ActiveEndMin = req.ActiveEndMin
			cfg.Timing.AffiliateWaitMinSec = req.AffiliateWaitMinSec
			cfg.Timing.AffiliateWaitMaxSec = req.AffiliateWaitMaxSec
			cfg.Timing.ActionStepsMin = req.ActionStepsMin
			cfg.Timing.ActionStepsMax = req.ActionStepsMax
			cfg.Timing.TargetWaitMinSec = req.TargetWaitMinSec
			cfg.Timing.TargetWaitMaxSec = req.TargetWaitMaxSec
			cfg.Timing.BetweenLinkMinSec = req.BetweenLinkMinSec
			cfg.Timing.BetweenLinkMaxSec = req.BetweenLinkMaxSec
			cfg.Timing.CycleCooldownMinSec = req.CycleCooldownMinSec
			cfg.Timing.CycleCooldownMaxSec = req.CycleCooldownMaxSec
			cfg.Browser.Headless = req.Headless
			cfg.Browser.UserDataDir = req.UserDataDir
			cfg.Browser.ViewportWidth = req.ViewportWidth
			cfg.Browser.ViewportHeight = req.ViewportHeight
			cfg.Autostart = req.Autostart
			cfg.AutoRestartTask = req.AutoRestartTask
			cfg.Logging.Level = req.LogLevel
			cfg.WebUI.Port = req.WebUIPort
			
			// Save to file
			if err := cfg.Save(configPath); err != nil {
				fmt.Fprintf(w, `{"success":false,"error":%q}`, err.Error())
				return
			}
			
			// Also save to .env
			if err := cfg.SaveEnv(envPath); err != nil {
				fmt.Fprintf(w, `{"success":false,"error":%q}`, err.Error())
				return
			}

			// Apply the auto-restart (scheduled task) switch immediately so
			// the Windows task appears/disappears without restarting the bot
			if err := ApplyAutoRestartTask(cfg.AutoRestartTask); err != nil {
				log.Error().Err(err).Bool("enabled", cfg.AutoRestartTask).Msg("Auto-restart task apply failed")
			} else {
				log.Info().Bool("enabled", cfg.AutoRestartTask).Msg("Auto-restart task synced")
			}

			w.Write([]byte(`{"success":true}`))
		} else {
			// Return config using proper JSON marshaling
			resp := map[string]interface{}{
				"affiliate_urls":          cfg.AffiliateURLs,
				"target_urls":             cfg.TargetURLs,
				"deduplicate_targets":     cfg.DeduplicateTargets,
				"active_start_hour":       cfg.Schedule.ActiveStartHour,
				"active_start_min":        cfg.Schedule.ActiveStartMin,
				"active_end_hour":         cfg.Schedule.ActiveEndHour,
				"active_end_min":          cfg.Schedule.ActiveEndMin,
				"affiliate_wait_min_sec":  cfg.Timing.AffiliateWaitMinSec,
				"affiliate_wait_max_sec":  cfg.Timing.AffiliateWaitMaxSec,
				"action_steps_min":        cfg.Timing.ActionStepsMin,
				"action_steps_max":        cfg.Timing.ActionStepsMax,
				"target_wait_min_sec":     cfg.Timing.TargetWaitMinSec,
				"target_wait_max_sec":     cfg.Timing.TargetWaitMaxSec,
				"between_link_min_sec":    cfg.Timing.BetweenLinkMinSec,
				"between_link_max_sec":    cfg.Timing.BetweenLinkMaxSec,
				"cycle_cooldown_min_sec":  cfg.Timing.CycleCooldownMinSec,
				"cycle_cooldown_max_sec":  cfg.Timing.CycleCooldownMaxSec,
				"headless":                cfg.Browser.Headless,
				"user_data_dir":           cfg.Browser.UserDataDir,
				"viewport_width":          cfg.Browser.ViewportWidth,
				"viewport_height":         cfg.Browser.ViewportHeight,
				"autostart":               cfg.Autostart,
				"auto_restart_task":       cfg.AutoRestartTask,
				"log_level":               cfg.Logging.Level,
				"web_ui_port":             cfg.WebUI.Port,
			}
			json.NewEncoder(w).Encode(resp)
		}
	})

	mux.HandleFunc("/api/start", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		ctx := context.Background()
		err := campaign.Start(ctx)
		if err != nil {
			fmt.Fprintf(w, `{"success":false,"error":%q}`, err.Error())
		} else {
			campaignStarted = true
			w.Write([]byte(`{"success":true}`))
		}
	})

	mux.HandleFunc("/api/pause", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		ctx := context.Background()
		err := campaign.Pause(ctx)
		if err != nil {
			fmt.Fprintf(w, `{"success":false,"error":%q}`, err.Error())
		} else {
			w.Write([]byte(`{"success":true}`))
		}
	})

	mux.HandleFunc("/api/stop", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		campaignStoppedExplicitly = true
		ctx := context.Background()
		err := campaign.Stop(ctx)
		if err != nil {
			fmt.Fprintf(w, `{"success":false,"error":%q}`, err.Error())
		} else {
			w.Write([]byte(`{"success":true}`))
		}
	})

	mux.HandleFunc("/api/run_once", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"success":true}`))
	})

	mux.HandleFunc("/api/tray", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"success":true,"minimized":true}`))
	})

	mux.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		state := campaign.GetStats()
		fmt.Fprintf(w, `{"current_affiliate":%q,"current_product":%q,"cycle_count":%d,"total_clicks":%d,"total_errors":%d,"uptime":%d,"next_action_at":%q,"status":%q}`,
			state.CurrentAffiliate, state.CurrentProduct, state.CycleCount,
			state.TotalClicks, state.TotalErrors, state.Uptime.Milliseconds(),
			state.NextActionAt.Format(time.RFC3339), state.Status)
	})

	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		
		// Parse limit parameter
		limit := 100
		if l := r.URL.Query().Get("limit"); l != "" {
			if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
				limit = parsed
			}
		}
		
		logHub := campaign.GetLogHub()
		entries := logHub.Get(limit)
		
		// Build JSON response
		w.Write([]byte(`{"logs":[`))
		for i, entry := range entries {
			if i > 0 {
				w.Write([]byte(`,`))
			}
			fmt.Fprintf(w, `{"time":%q,"level":%q,"message":%q}`, entry.Time, entry.Level, entry.Message)
		}
		w.Write([]byte(`]}`))
	})

	// WebSocket for real-time updates
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "WebSocket not implemented", http.StatusNotImplemented)
	})

	port = cfg.WebUI.Port
	var ln net.Listener
	var err error
	for p := port; p < port+10; p++ {
		ln, err = net.Listen("tcp", fmt.Sprintf(":%d", p))
		if err == nil {
			if p != port {
				log.Warn().Int("original", port).Int("actual", p).Msg("Port conflict, using alternative port")
			}
			port = p
			break
		}
	}

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: mux,
	}

	go func() {
		defer RecoverGoroutine("web-server")
		log.Info().Int("port", port).Msg("Web UI server started")
		var serveErr error
		if ln != nil {
			serveErr = server.Serve(ln)
		} else {
			serveErr = server.ListenAndServe()
		}
		if serveErr != nil && serveErr != http.ErrServerClosed {
			log.Error().Err(serveErr).Msg("Web UI server error")
		}
	}()

	return server
}

func updateTrayStatus(trayMenu *fyne.Menu, campaign *usecase.ClickCampaign, scheduler *usecase.Scheduler) {
	defer RecoverGoroutine("update-tray-status")
	if trayMenu == nil {
		return
	}

	stats := campaign.GetStats()
	status := campaign.GetStatus()

	var statusText string
	switch status {
	case "running":
		statusText = "🟢 Đang chạy"
	case "paused":
		statusText = "🟡 Tạm dừng"
	case "waiting":
		statusText = "⏳ Đang chờ"
	case "waiting_schedule":
		statusText = "🌙 Ngoài khung giờ"
	case "error":
		statusText = "🔴 Lỗi"
	default:
		statusText = "⚪ Đã dừng"
	}

	// Update first menu item (status)
	if len(trayMenu.Items) > 0 {
		trayMenu.Items[0].Label = "Trạng thái: " + statusText
	}

	// Update stats
	if len(trayMenu.Items) > 1 {
		trayMenu.Items[1].Label = fmt.Sprintf("Thống kê: %d click, %d lỗi | Vòng: %d",
			stats.TotalClicks, stats.TotalErrors, stats.CycleCount)
	}

	trayMenu.Refresh()
}



func joinURLs(urls []string) string {
	result := ""
	for i, u := range urls {
		if i > 0 {
			result += ", "
		}
		result += u
	}
	return result
}

func parseURLs(text string) []string {
	var urls []string
	for _, part := range splitAndTrim(text, ",") {
		if part != "" {
			urls = append(urls, part)
		}
	}
	return urls
}

func splitAndTrim(s, sep string) []string {
	parts := splitString(s, sep)
	result := make([]string, len(parts))
	for i, p := range parts {
		result[i] = trimSpace(p)
	}
	return result
}

func splitString(s, sep string) []string {
	// Simple split implementation
	var result []string
	start := 0
	for i := 0; i <= len(s)-len(sep); i++ {
		if s[i:i+len(sep)] == sep {
			result = append(result, s[start:i])
			start = i + len(sep)
			i += len(sep) - 1
		}
	}
	result = append(result, s[start:])
	return result
}

func trimSpace(s string) string {
	start := 0
	end := len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}

func parseInt(s string, def int) int {
	var result int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			result = result*10 + int(c-'0')
		}
	}
	if result == 0 {
		return def
	}
	return result
}

func loadVNPTIcon() fyne.Resource {
	// Load VNPT PNG icon from file (Fyne's toOSIcon requires PNG/JPEG/GIF, not .ico)
	exePath, _ := os.Executable()
	baseDir := filepath.Dir(exePath)

	iconPaths := []string{
		filepath.Join(baseDir, "vnpt_icon.png"),
		filepath.Join(baseDir, "resources", "vnpt_icon.png"),
		"vnpt_icon.png",
		"resources/vnpt_icon.png",
		filepath.Join(baseDir, "..", "vnpt_icon.png"),
		filepath.Join(baseDir, "..", "resources", "vnpt_icon.png"),
	}

	for _, p := range iconPaths {
		if data, err := os.ReadFile(p); err == nil && len(data) > 0 {
			return fyne.NewStaticResource("vnpt_icon.png", data)
		}
	}

	// Fallback to default theme icon
	return theme.ComputerIcon()
}

func openLogFile(path string) {
	// Open log file with default application
	log.Println("Open log file:", path)
}

func openWebUI(port int) {
	url := fmt.Sprintf("http://localhost:%d", port)
	cmd := exec.Command("cmd", "/c", "start", url)
	cmd.Run()
}

type customTheme struct{}

func (t *customTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	return theme.DefaultTheme().Color(name, variant)
}

func (t *customTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DefaultTheme().Font(style)
}

func (t *customTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

func (t *customTheme) Size(name fyne.ThemeSizeName) float32 {
	return theme.DefaultTheme().Size(name)
}

type rodBrowserFactory struct {
	headless bool
}

func (f *rodBrowserFactory) NewBrowser() (*usecase.BrowserInstance, error) {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		inst, err := f.tryNewBrowser()
		if err == nil {
			return inst, nil
		}
		lastErr = err
		fmt.Printf("Browser launch attempt %d/3 failed: %v\n", attempt, err)
		time.Sleep(1 * time.Second)
	}
	return nil, fmt.Errorf("failed to create browser after 3 attempts: %w", lastErr)
}

func (f *rodBrowserFactory) tryNewBrowser() (*usecase.BrowserInstance, error) {
	// Use isolated per-session profile dir in TEMP to avoid lock-file conflicts
	userDataDir, err := os.MkdirTemp("", "autoclick-profile-*")
	if err != nil {
		return nil, fmt.Errorf("create temp profile dir: %w", err)
	}

	// Find browser binary (prefer Chrome on Windows for better CDP support)
	var browserBin string
	if runtime.GOOS == "windows" {
		chromePaths := []string{
			filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("LocalAppData"), "Microsoft", "Edge", "Application", "msedge.exe"),
		}
		for _, p := range chromePaths {
			if _, err := os.Stat(p); err == nil {
				browserBin = p
				fmt.Printf("Found browser: %s\n", browserBin)
				break
			}
		}
	}

	if browserBin == "" {
		return nil, fmt.Errorf("no supported browser found (Edge or Chrome required)")
	}

	// Launch browser directly with remote debugging port (bypass launcher/leakless)
	debugPort := findFreePort(9222, 9232)

	// Build browser args
	args := []string{
		fmt.Sprintf("--remote-debugging-port=%d", debugPort),
		fmt.Sprintf("--user-data-dir=%s", userDataDir),
		"--remote-debugging-address=127.0.0.1",
		"--disable-blink-features=AutomationControlled",
		"--disable-features=IsolateOrigins,site-per-process,TranslateUI",
		"--disable-site-isolation-trials",
		"--no-first-run",
		"--no-default-browser-check",
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--disable-gpu",
		"--disable-software-rasterizer",
		"--disable-extensions",
		"--disable-background-networking",
		"--disable-background-timer-throttling",
		"--disable-renderer-backgrounding",
	}
	if f.headless {
		args = append(args, "--headless=new")
	}

	// Start browser process
	cmd := exec.Command(browserBin, args...)
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start browser process: %w", err)
	}

	// Wait for CDP to be ready and get WebSocket debugger URL
	ctrlURL := fmt.Sprintf("http://127.0.0.1:%d", debugPort)

	var wsURL string
	maxRetries := 30
	client := &http.Client{Timeout: 1 * time.Second}
	for i := 0; i < maxRetries; i++ {
		time.Sleep(500 * time.Millisecond)

		resp, err := client.Get(ctrlURL + "/json/version")
		if err == nil {
			var versionInfo map[string]interface{}
			if json.NewDecoder(resp.Body).Decode(&versionInfo) == nil {
				resp.Body.Close()
				if webSocketURL, ok := versionInfo["webSocketDebuggerUrl"].(string); ok && webSocketURL != "" {
					wsURL = webSocketURL
					fmt.Printf("Found WebSocket URL: %s\n", wsURL)
					break
				}
			} else {
				resp.Body.Close()
			}
		}
	}

	if wsURL == "" {
		// Fallback - let Rod try to find it
		wsURL = ctrlURL
		fmt.Printf("Using fallback URL: %s\n", wsURL)
	}

	browser := rod.New().ControlURL(wsURL).Timeout(60 * time.Second)

	// Connect with retry
	for i := 0; i < 6; i++ {
		err = browser.Connect()
		if err == nil {
			fmt.Printf("CDP connected successfully on attempt %d\n", i+1)
			break
		}
		fmt.Printf("CDP connect attempt %d failed: %v, retrying...\n", i+1, err)
		time.Sleep(500 * time.Millisecond)
	}
	
	if err != nil {
		if runtime.GOOS == "windows" {
			_ = exec.Command("taskkill", "/F", "/T", "/PID", fmt.Sprintf("%d", cmd.Process.Pid)).Run()
		} else {
			cmd.Process.Kill()
		}
		_ = os.RemoveAll(userDataDir)
		return nil, fmt.Errorf("connect to browser via CDP after retries: %w", err)
	}

	return &usecase.BrowserInstance{
		Browser: browser,
		Cleanup: func() {
			// Kill the Chrome process tree and clean up session profile dir
			if cmd != nil && cmd.Process != nil {
				if runtime.GOOS == "windows" {
					_ = exec.Command("taskkill", "/F", "/T", "/PID", fmt.Sprintf("%d", cmd.Process.Pid)).Run()
				} else {
					cmd.Process.Kill()
				}
			}
			_ = os.RemoveAll(userDataDir)
		},
	}, nil
}

func findFreePort(start, end int) int {
	for port := start; port < end; port++ {
		listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			listener.Close()
			return port
		}
	}
	return 9222 // fallback
}








