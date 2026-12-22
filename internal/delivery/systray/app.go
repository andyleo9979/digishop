package systray

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"autoclick/internal/delivery/browser"
	"autoclick/internal/domain"
	"autoclick/internal/usecase"
	"autoclick/pkg/config"
	"autoclick/pkg/logger"

	"github.com/go-rod/rod"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/driver/desktop"
)

	logHub    *usecase.LogHub
	fyneApp   fyne.App
	window    fyne.Window
	campaign  *usecase.ClickCampaign
	scheduler *usecase.Scheduler
	autostart *usecase.AutoStartManager
	stateRepo domain.StateRepo
	cfg       *config.Config
	log       *logger.Logger
	webServer *http.Server
	webUIPort int
	
	mu     sync.Mutex
	status string
	stats  domain.CampaignStats
}

type rodBrowserFactory struct {
	headless bool
}

func (f *rodBrowserFactory) NewBrowser() (*rod.Browser, error) {
	rb, err := browser.NewRodBrowser(f.headless)
	if err != nil {
		return nil, err
	}
	return rb.Browser(), nil
}

func NewTrayApp() *TrayApp {
	return &TrayApp{}
}

func (t *TrayApp) Run() error {
	// Load config
	cfg, err := config.Load("configs/config.yaml")
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	t.cfg = cfg

	// Initialize logger
	logCfg := logger.LoggerConfig{
		Level:      cfg.Logging.Level,
		File:       cfg.Logging.File,
		MaxSizeMB:  cfg.Logging.MaxSizeMB,
		MaxBackups: cfg.Logging.MaxBackups,
		Compress:   cfg.Logging.Compress,
	}
	t.log = logger.Init(logCfg, func(level string, msg string) { if t.logHub != nil { t.logHub.Add(level, msg) } })
	t.log.Info().Msg("Starting Affiliate Click Bot")

	// Create Fyne app
	t.fyneApp = app.NewWithID("com.autoclick.bot")
	
	// Setup system tray
	if desk, ok := t.fyneApp.(desktop.App); ok {
		t.setupSystemTray(desk)
	}

	// Create hidden window for settings
	t.window = t.fyneApp.NewWindow("Affiliate Click Bot - Settings")
	t.window.Resize(fyne.NewSize(800, 600))
	t.window.SetCloseIntercept(func() {
		t.window.Hide()
	})

	// Initialize components
	t.initComponents()

	// Start web UI server if enabled
	if cfg.WebUI.Enabled {
		// Register SSE endpoint for real‑time logs
		t.startWebUI()
		t.registerLogSSE()
	}

	// Apply autostart setting
	if cfg.Autostart {
		if err := t.autostart.Enable(); err != nil {
			t.log.Error().Err(err).Msg("Failed to enable autostart")
		}
		// Auto‑start the click campaign when autostart is enabled
		go func() {
			ctx := context.Background()
			if err := t.campaign.Start(ctx); err != nil {
				t.log.Error().Err(err).Msg("Failed to auto‑start campaign")
			}
		}()
	}

	// Handle OS signals for graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		t.log.Info().Msg("Received shutdown signal")
		t.Shutdown()
		t.fyneApp.Quit()
	}()

	// Run Fyne app
	t.fyneApp.Run()
	return nil
}

func (t *TrayApp) setupSystemTray(desk desktop.App) {
	// Build system tray menu with basic actions
	startItem := fyne.NewMenuItem("Start", func() {
		go func() {
			ctx := context.Background()
			if err := t.campaign.Start(ctx); err != nil {
				t.log.Error().Err(err).Msg("Start error from tray menu")
			}
		}()
	})
	pauseItem := fyne.NewMenuItem("Pause", func() {
		go func() {
			ctx := context.Background()
			if err := t.campaign.Pause(ctx); err != nil {
				t.log.Error().Err(err).Msg("Pause error from tray menu")
			}
		}()
	})
	stopItem := fyne.NewMenuItem("Stop", func() {
		go func() {
			ctx := context.Background()
			if err := t.campaign.Stop(ctx); err != nil {
				t.log.Error().Err(err).Msg("Stop error from tray menu")
			}
		}()
	})
	quitItem := fyne.NewMenuItem("Quit", func() {
		t.Shutdown()
		desk.Quit()
	})
	trayMenu = fyne.NewMenu("Autoclick", startItem, pauseItem, stopItem, quitItem)
	desk.SetSystemTrayMenu(trayMenu)
}

func (t *TrayApp) initComponents() {
	// State repository
	// State repository
-	t.stateRepo = domain.NewFileStateRepo("./data/state.json")
+	// State repository – use absolute path based on executable location for portability
+	exePath, _ := os.Executable()
+	exeDir := filepath.Dir(exePath)
+	statePath := filepath.Join(exeDir, "data", "state.json")
+	t.stateRepo = domain.NewFileStateRepo(statePath)


	// Scheduler
	t.scheduler = usecase.NewScheduler(
		t.cfg.Schedule.ActiveStartHour,
		t.cfg.Schedule.ActiveStartMin,
		t.cfg.Schedule.ActiveEndHour,
		t.cfg.Schedule.ActiveEndMin,
		t.cfg.Schedule.Timezone,
	)

	// AutoStart
	t.autostart = usecase.NewAutoStartManager()

	// Browser factory
	browserFactory := &rodBrowserFactory{
		headless: t.cfg.Browser.Headless,
	}

	// Campaign config
	campaignCfg := &usecase.CampaignConfig{
		AffiliateURLs:       t.cfg.AffiliateURLs,
		TargetURLs:          t.cfg.TargetURLs,
		AffiliateWaitMinSec: t.cfg.Timing.AffiliateWaitMinSec,
		AffiliateWaitMaxSec: t.cfg.Timing.AffiliateWaitMaxSec,
		ActionStepsMin:      t.cfg.Timing.ActionStepsMin,
		ActionStepsMax:      t.cfg.Timing.ActionStepsMax,
		TargetWaitMinSec:    t.cfg.Timing.TargetWaitMinSec,
		TargetWaitMaxSec:    t.cfg.Timing.TargetWaitMaxSec,
		BetweenLinkMinSec:   t.cfg.Timing.BetweenLinkMinSec,
		BetweenLinkMaxSec:   t.cfg.Timing.BetweenLinkMaxSec,
		CycleCooldownMinSec: t.cfg.Timing.CycleCooldownMinSec,
		CycleCooldownMaxSec: t.cfg.Timing.CycleCooldownMaxSec,
		Headless:            t.cfg.Browser.Headless,
	}

	// Create campaign
	t.campaign = usecase.NewClickCampaign(
		campaignCfg,
		t.scheduler,
		t.stateRepo,
		browserFactory,
		t.autostart,
		t.log,
	)

	// Set callbacks for UI updates
	t.campaign.SetCallbacks(
		func(status string) {
			t.mu.Lock()
			t.status = status
			t.mu.Unlock()
			t.updateTrayMenu()
		},
		func(message string) {
			t.log.Info().Msg(message)
		},
		func(stats domain.CampaignStats) {
			t.mu.Lock()
			t.stats = stats
			t.mu.Unlock()
			t.updateTrayMenu()
		},
	)

	// Load initial state
	state, _ := t.stateRepo.Load()
	t.stats = state.GetStats()
}

func (t *TrayApp) startWebUI() {
	mux := http.NewServeMux()
	
	// Serve embedded web UI
	mux.HandleFunc("/", t.serveIndex)
	mux.HandleFunc("/style.css", t.serveStyle)
	mux.HandleFunc("/app.js", t.serveAppJS)
	
	// API endpoints
	mux.HandleFunc("/api/config", t.handleConfig)
	mux.HandleFunc("/api/start", t.handleStart)
	mux.HandleFunc("/api/pause", t.handlePause)
	mux.HandleFunc("/api/stop", t.handleStop)
	mux.HandleFunc("/api/run_once", t.handleRunOnce)
	mux.HandleFunc("/api/tray", t.handleTray)
	mux.HandleFunc("/api/stats", t.handleStats)
	mux.HandleFunc("/ws", t.handleWebSocket)

	t.webUIPort = t.cfg.WebUI.Port
	t.webServer = &http.Server{
		Addr:    fmt.Sprintf(":%d", t.webUIPort),
		Handler: mux,
	}

	go func() {
		t.log.Info().Int("port", t.webUIPort).Msg("Starting Web UI server")
		if err := t.webServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			t.log.Error().Err(err).Msg("Web UI server error")
		}
	}()
}

func (t *TrayApp) serveIndex(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "web/index.html")
}

func (t *TrayApp) serveStyle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css")
	http.ServeFile(w, r, "web/style.css")
}

func (t *TrayApp) serveAppJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript")
	http.ServeFile(w, r, "web/app.js")
}

func (t *TrayApp) handleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodPost {
		w.Write([]byte(`{"success":true}`))
	} else {
		t.writeJSON(w, t.getConfigJSON())
	}
}

func (t *TrayApp) handleStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	ctx := context.Background()
	err := t.campaign.Start(ctx)
	if err != nil {
		fmt.Fprintf(w, `{"success":false,"error":%q}`, err.Error())
		return
	}
	w.Write([]byte(`{"success":true}`))
}

func (t *TrayApp) handlePause(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	ctx := context.Background()
	err := t.campaign.Pause(ctx)
	if err != nil {
		fmt.Fprintf(w, `{"success":false,"error":%q}`, err.Error())
		return
	}
	w.Write([]byte(`{"success":true}`))
}

func (t *TrayApp) handleStop(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	ctx := context.Background()
	err := t.campaign.Stop(ctx)
	if err != nil {
		fmt.Fprintf(w, `{"success":false,"error":%q}`, err.Error())
		return
	}
	w.Write([]byte(`{"success":true}`))
}

func (t *TrayApp) handleRunOnce(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"success":true}`))
}

func (t *TrayApp) handleTray(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	t.window.Hide()
	w.Write([]byte(`{"success":true,"minimized":true}`))
}

func (t *TrayApp) handleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	t.mu.Lock()
	stats := t.stats
	t.mu.Unlock()
	t.writeJSON(w, stats)
}

func (t *TrayApp) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "WebSocket not implemented", http.StatusNotImplemented)
}

func (t *TrayApp) getConfigJSON() map[string]interface{} {
	return map[string]interface{}{
		"affiliate_urls":           t.cfg.AffiliateURLs,
		"target_urls":              t.cfg.TargetURLs,
		"deduplicate_targets":      t.cfg.DeduplicateTargets,
		"active_start_hour":        t.cfg.Schedule.ActiveStartHour,
		"active_start_min":         t.cfg.Schedule.ActiveStartMin,
		"active_end_hour":          t.cfg.Schedule.ActiveEndHour,
		"active_end_min":           t.cfg.Schedule.ActiveEndMin,
		"affiliate_wait_min_sec":   t.cfg.Timing.AffiliateWaitMinSec,
		"affiliate_wait_max_sec":   t.cfg.Timing.AffiliateWaitMaxSec,
		"action_steps_min":         t.cfg.Timing.ActionStepsMin,
		"action_steps_max":         t.cfg.Timing.ActionStepsMax,
		"target_wait_min_sec":      t.cfg.Timing.TargetWaitMinSec,
		"target_wait_max_sec":      t.cfg.Timing.TargetWaitMaxSec,
		"between_link_min_sec":     t.cfg.Timing.BetweenLinkMinSec,
		"between_link_max_sec":     t.cfg.Timing.BetweenLinkMaxSec,
		"cycle_cooldown_min_sec":   t.cfg.Timing.CycleCooldownMinSec,
		"cycle_cooldown_max_sec":   t.cfg.Timing.CycleCooldownMaxSec,
		"headless":                 t.cfg.Browser.Headless,
		"user_data_dir":            t.cfg.Browser.UserDataDir,
		"viewport_width":           t.cfg.Browser.ViewportWidth,
		"viewport_height":          t.cfg.Browser.ViewportHeight,
		"autostart":                t.cfg.Autostart,
		"log_level":                t.cfg.Logging.Level,
		"web_ui_port":              t.cfg.WebUI.Port,
	}
}

func (t *TrayApp) writeJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"message":"OK"}`)
}

func (t *TrayApp) updateTrayMenu() {
	// Update tray tooltip/menu
}

func (t *TrayApp) Shutdown() {
	t.log.Info().Msg("Shutting down...")
	
	if t.campaign.IsRunning() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		t.campaign.Stop(ctx)
	}
	
	if t.webServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		t.webServer.Shutdown(ctx)
	}
	
	logger.Sync()
}