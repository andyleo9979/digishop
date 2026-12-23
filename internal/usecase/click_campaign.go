package usecase

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"sync"
	"time"

	"autoclick/internal/delivery/browser"
	"autoclick/internal/domain"
	"autoclick/pkg/logger"
	"autoclick/pkg/utils"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

type CampaignConfig struct {
	AffiliateURLs        []string
	TargetURLs           []string
	AffiliateWaitMinSec  int
	AffiliateWaitMaxSec  int
	ActionStepsMin       int
	ActionStepsMax       int
	TargetWaitMinSec     int
	TargetWaitMaxSec     int
	BetweenLinkMinSec    int
	BetweenLinkMaxSec    int
	CycleCooldownMinSec  int
	CycleCooldownMaxSec  int
	Headless             bool
	DeviceID             string
	Hostname             string
}

// BrowserInstance wraps a rod.Browser with a cleanup function that kills
// the Chrome process tree (prevents RAM leak from orphaned processes).
type BrowserInstance struct {
	*rod.Browser
	Cleanup func()
}

// BrowserFactory creates browser instances.
type BrowserFactory interface {
	NewBrowser() (*BrowserInstance, error)
}

// NewClickCampaign creates a new campaign.
func NewClickCampaign(
	cfg *CampaignConfig,
	scheduler *Scheduler,
	stateRepo domain.StateRepo,
	browserFactory BrowserFactory,
	autostart *AutoStartManager,
	log *logger.Logger,
) *ClickCampaign {
	return &ClickCampaign{
		cfg:            cfg,
		scheduler:      scheduler,
		stateRepo:      stateRepo,
		browserFactory: browserFactory,
		human:          browser.NewHumanBehavior(cfg.ActionStepsMin, cfg.ActionStepsMax),
		autostart:      autostart,
		log:            log,
		logHub:         NewLogHub(1000),
		stopCh:         make(chan struct{}),
		pauseCh:        make(chan struct{}),
		resumeCh:       make(chan struct{}),
	}
}

type ClickCampaign struct {
	cfg            *CampaignConfig
	scheduler      *Scheduler
	stateRepo      domain.StateRepo
	browserFactory BrowserFactory
	human          *browser.HumanBehavior
	autostart      *AutoStartManager
	log            *logger.Logger
	logHub         *LogHub

	mu       sync.Mutex
	running  bool
	paused   bool
	stopCh   chan struct{}
	pauseCh  chan struct{}
	resumeCh chan struct{}

	// Callbacks for UI updates
	onStatusChange func(string)
	onLog          func(string)
	onStatsUpdate  func(domain.CampaignStats)
}

// SetConfig updates the campaign configuration at runtime.
func (c *ClickCampaign) SetConfig(cfg *CampaignConfig) {
	c.cfg = cfg
	c.updateStateStatus()
}

// SetCallbacks registers UI callbacks.
func (c *ClickCampaign) SetCallbacks(
	onStatusChange func(string),
	onLog func(string),
	onStatsUpdate func(domain.CampaignStats),
) {
	c.onStatusChange = onStatusChange
	c.onLog = onLog
	c.onStatsUpdate = onStatsUpdate
}

// deviceInfo returns the configured device id plus the real OS hostname.
func (c *ClickCampaign) deviceInfo() (string, string) {
	deviceID := ""
	if c.cfg != nil {
		deviceID = c.cfg.DeviceID
	}
	if deviceID == "" {
		deviceID = "unknown-device"
	}
	hostname, _ := os.Hostname()
	if c.cfg != nil && c.cfg.Hostname != "" {
		hostname = c.cfg.Hostname
	}
	return deviceID, hostname
}

// stampDevice attributes loaded state to this installation before saving or
// returning stats, so old state files without device fields get upgraded.
func (c *ClickCampaign) stampDevice(state *domain.RuntimeState) {
	if state == nil {
		return
	}
	deviceID, hostname := c.deviceInfo()
	state.SetDevice(deviceID, hostname)
}

// updateStateStatus updates the state repo with current campaign status.
func (c *ClickCampaign) updateStateStatus() {
	if c.stateRepo != nil {
		state, err := c.stateRepo.Load()
		if err == nil {
			c.stampDevice(state)
			switch c.GetStatus() {
			case "running":
				state.SetStatus(domain.StatusRunning)
			case "paused":
				state.SetStatus(domain.StatusPaused)
			case "stopped":
				state.SetStatus(domain.StatusStopped)
			case "waiting":
				state.SetStatus(domain.StatusWaiting)
			case "error":
				state.SetStatus(domain.StatusError)
			default:
				state.SetStatus(domain.StatusIdle)
			}
			_ = c.stateRepo.Save(state)
		}
	}
}

// Start begins the campaign loop.
func (c *ClickCampaign) Start(ctx context.Context) error {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return fmt.Errorf("campaign already running")
	}
	c.running = true
	c.paused = false
	c.stopCh = make(chan struct{})
	c.pauseCh = make(chan struct{})
	c.resumeCh = make(chan struct{})
	c.mu.Unlock()

	c.updateStateStatus()

	// Load state to resume
	state, err := c.stateRepo.Load()
	if err != nil || state == nil {
		c.log.Error().Err(err).Msg("Failed to load state, starting fresh")
		state = domain.NewRuntimeState()
	}
	c.stampDevice(state)
	_ = c.stateRepo.Save(state)

	startIdx := state.CurrentAffiliateIndex
	if startIdx >= len(c.cfg.AffiliateURLs) {
		startIdx = 0
	}
	c.log.Info().Int("start_index", startIdx).Int("cycle", state.CycleCount).Msg("Resuming campaign")

	go c.runLoop(ctx, startIdx, state.CycleCount)
	return nil
}

// Stop stops the campaign.
func (c *ClickCampaign) Stop(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.running {
		return nil
	}

	close(c.stopCh)
	c.running = false
	c.updateStatus("stopped")
	return nil
}

// Pause pauses the campaign.
func (c *ClickCampaign) Pause(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.running || c.paused {
		return nil
	}

	c.paused = true
	close(c.pauseCh)
	c.pauseCh = make(chan struct{})
	c.updateStatus("paused")
	return nil
}

// Resume resumes the paused campaign.
func (c *ClickCampaign) Resume(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.running || !c.paused {
		return nil
	}

	c.paused = false
	close(c.resumeCh)
	c.resumeCh = make(chan struct{})
	c.updateStatus("running")
	return nil
}

// IsRunning returns true if the campaign loop is active.
func (c *ClickCampaign) IsRunning() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

// IsPaused returns true if the campaign is paused.
func (c *ClickCampaign) IsPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.paused
}

// GetStatus returns the current campaign status string.
func (c *ClickCampaign) GetStatus() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running {
		return "stopped"
	}
	if c.paused {
		return "paused"
	}
	return "running"
}

// GetStats returns campaign statistics.
func (c *ClickCampaign) GetStats() domain.CampaignStats {
	state, err := c.stateRepo.Load()
	if err != nil {
		c.log.Error().Err(err).Msg("Failed to load state for affiliate click, skipping increment")
		return domain.CampaignStats{} // skip increment to avoid resetting counter
	}
	if state == nil {
		state = domain.NewRuntimeState()
	}
	c.stampDevice(state)
	return state.GetStats()
}

// GetStatsState returns the full runtime state (for watchdog).
func (c *ClickCampaign) GetStatsState() (*domain.RuntimeState, error) {
	return c.stateRepo.Load()
}

// GetLogHub returns the log hub for realtime UI.
func (c *ClickCampaign) GetLogHub() *LogHub {
	return c.logHub
}

// SetLogHub sets the log hub for realtime UI logging.
func (c *ClickCampaign) SetLogHub(logHub *LogHub) {
	c.logHub = logHub
}

func (c *ClickCampaign) notifyStats() {
	if c.onStatsUpdate != nil {
		state, err := c.stateRepo.Load()
		if err != nil || state == nil {
			state = domain.NewRuntimeState()
		}
		c.stampDevice(state)
		c.onStatsUpdate(state.GetStats())
	}
}

func (c *ClickCampaign) writeLog(msg string) {
	if c.onLog != nil {
		c.onLog(msg)
	}
	c.log.Info().Msg(msg)
	if c.logHub != nil {
		c.logHub.Add("INFO", msg)
	}
}

func (c *ClickCampaign) updateStatus(status string) {
	if c.onStatusChange != nil {
		c.onStatusChange(status)
	}
	c.updateStateStatus()
}

// runLoop is the main campaign processing loop.
// IMPORTANT: This loop is designed to NEVER exit on errors - only on
// explicit Stop() or context cancellation. All errors are logged and skipped.
func (c *ClickCampaign) runLoop(ctx context.Context, startIdx, cycleCount int) {
	defer func() {
		if r := recover(); r != nil {
			errMsg := "runLoop panic recovered: " + fmt.Sprintf("%v", r)
			c.log.Error().Interface("panic", r).Msg("runLoop panic recovered")
			if c.logHub != nil {
				c.logHub.Add("ERROR", errMsg)
			}
		}
		c.mu.Lock()
		c.running = false
		c.mu.Unlock()
		c.updateStatus("stopped")
	}()

	c.log.Info().Int("startIdx", startIdx).Int("cycleCount", cycleCount).Msg("runLoop started")
	if c.logHub != nil {
		c.logHub.Add("INFO", fmt.Sprintf("runLoop started (index=%d, cycle=%d)", startIdx, cycleCount))
	}

	state, err := c.stateRepo.Load()
	if err != nil || state == nil {
		c.log.Error().Err(err).Msg("Failed to load state, creating new")
		state = domain.NewRuntimeState()
	}
	c.stampDevice(state)
	state.CycleCount = cycleCount
	state.SetRunning(true)
	c.stateRepo.Save(state)

	for {
		// Check stop/context at top of loop
		select {
		case <-ctx.Done():
			c.log.Warn().Msg("runLoop exiting: context cancelled")
			return
		case <-c.stopCh:
			c.log.Warn().Msg("runLoop exiting: stop signal received")
			return
		default:
		}

		// Handle pause
		c.mu.Lock()
		paused := c.paused
		c.mu.Unlock()

		if paused {
			c.updateStatus("paused")
			select {
			case <-ctx.Done():
				c.log.Warn().Msg("runLoop exiting: context cancelled while paused")
				return
			case <-c.stopCh:
				c.log.Warn().Msg("runLoop exiting: stop signal while paused")
				return
			case <-c.resumeCh:
				c.updateStatus("running")
				continue
			}
		}

		// Check schedule (timezone-aware, e.g. Asia/Ho_Chi_Minh 08:00-23:00)
		if !c.scheduler.IsActiveNow() {
			c.updateStatus("waiting_schedule")
			next := c.scheduler.NextActiveTime()
			c.log.Info().Time("next_active", next).Msg("Outside active hours, sleeping")
			if c.logHub != nil {
				c.logHub.Add("INFO", fmt.Sprintf("Ngoài khung giờ, chờ đến %s", next.Format("15:04:05")))
			}

			_ = c.sleepUntil(ctx, next)
			continue
		}

		c.updateStatus("running")

		// Process affiliates
		affiliates := c.cfg.AffiliateURLs
		targets := c.cfg.TargetURLs
		if len(affiliates) == 0 || len(targets) == 0 {
			c.log.Error().Int("affiliates", len(affiliates)).Int("targets", len(targets)).Msg("Empty URL config, waiting 60s")
			if c.logHub != nil {
				c.logHub.Add("ERROR", "Danh sách link trống! Vui lòng cấu hình link affiliate/sản phẩm.")
			}
			_ = c.sleep(ctx, 60)
			continue
		}

		for i := startIdx; i < len(affiliates); i++ {
			// Check stop/pause before each affiliate
			if c.isStopped() {
				c.log.Warn().Msg("runLoop exiting: isStopped detected")
				return
			}
			if c.isPaused() {
				i-- // Re-process this affiliate after resume
				continue
			}

			affURL := affiliates[i]
			targetURL := targets[rand.Intn(len(targets))]

			state.UpdateProgress(i, affURL, targetURL, time.Now().Add(time.Duration(c.cfg.BetweenLinkMinSec)*time.Second))
			c.stateRepo.Save(state)
			c.notifyStats()

			// Process this affiliate - NEVER stops the campaign on error
			_ = c.processAffiliate(ctx, affURL, targetURL)

			// Inter-affiliate wait
			if i < len(affiliates)-1 {
				_ = c.randomSleep(ctx, c.cfg.BetweenLinkMinSec, c.cfg.BetweenLinkMaxSec)
			}
		}

		// Cycle complete - reload fresh state to avoid stale data
		freshState, err := c.stateRepo.Load()
		if err != nil || freshState == nil {
			freshState = domain.NewRuntimeState()
		}
		c.stampDevice(freshState)
		freshState.NewCycle()
		state = freshState
		startIdx = 0
		c.stateRepo.Save(state)
		c.log.Info().Int("cycle", state.CycleCount).Msg("Cycle completed")
		if c.logHub != nil {
			c.logHub.Add("INFO", fmt.Sprintf("Hoàn thành vòng %d, nghỉ trước vòng tiếp theo", state.CycleCount))
		}
		c.notifyStats()

		// Cycle cooldown - don't stop campaign on error
		_ = c.randomSleep(ctx, c.cfg.CycleCooldownMinSec, c.cfg.CycleCooldownMaxSec)
	}
}

// processAffiliate processes one affiliate link + one random product link.
// IMPORTANT: NEVER returns an error - all failures are logged and skipped
// so the campaign continues to the next link.
func (c *ClickCampaign) processAffiliate(ctx context.Context, affURL, targetURL string) error {
	start := time.Now()
	defer func() {
		if r := recover(); r != nil {
			c.log.Error().Interface("panic", r).Str("affiliate", affURL).Msg("Recovered from panic in processAffiliate")
			if c.logHub != nil {
				c.logHub.Add("ERROR", fmt.Sprintf("Lỗi xử lý link %s: %v", affURL, r))
			}
		}
	}()

	br, err := c.browserFactory.NewBrowser()
	if err != nil {
		c.log.Error().Err(err).Str("affiliate", affURL).Msg("Failed to create browser, continuing to next")
		if c.logHub != nil {
			c.logHub.Add("ERROR", "Không tạo được trình duyệt: "+err.Error())
		}
		return nil // Don't return error, just continue
	}

	// Ensure browser cleanup (kills Chrome process tree - prevents RAM leak)
	defer func() {
		if br != nil && br.Cleanup != nil {
			br.Cleanup()
		}
		if br != nil && br.Browser != nil {
			br.Browser.Close()
		}
	}()

	page, err := br.Browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		c.log.Error().Err(err).Str("affiliate", affURL).Msg("Failed to create page, continuing to next")
		return nil // Don't return error, just continue
	}

	// Set viewport
	_ = page.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
		Width:  1366,
		Height: 768,
		Mobile: false,
	})

	// 1. Navigate to affiliate
	c.log.Info().Str("url", affURL).Msg("Opening affiliate link")
	c.writeLog(fmt.Sprintf("Mở link affiliate: %s", affURL))

	if err := c.navigateWithRetry(page, affURL, 3); err != nil {
		c.log.Error().Err(err).Str("affiliate", affURL).Msg("Navigate affiliate failed, continuing to next")
		if c.logHub != nil {
			c.logHub.Add("ERROR", "Lỗi mở link affiliate, bỏ qua link này")
		}
		return nil // Don't return error, just continue
	}

	// Load state once for this cycle
	state, err := c.stateRepo.Load()
	if err != nil {
		c.log.Error().Err(err).Msg("Failed to load state for click counting, skipping increment")
		// Continue without counting this click
	} else {
		if state == nil {
			state = domain.NewRuntimeState()
		}
		c.stampDevice(state)
		// Increment click for affiliate link
		state.IncrementClicks()
		state.SetRunning(true)
		c.stateRepo.Save(state)
	}


	// 2. Wait for page load
	waitSec := utils.RandomInt(c.cfg.AffiliateWaitMinSec, c.cfg.AffiliateWaitMaxSec)
	c.writeLog(fmt.Sprintf("Chờ %ds để tải trang...", waitSec))
	if err := c.sleep(ctx, waitSec); err != nil {
		return nil // Don't return error, just continue
	}

	// 3. Human behavior simulation
	c.writeLog("Thực hiện cuộn & rê chuột ngẫu nhiên...")
	if err := c.human.Simulate(page); err != nil {
		c.log.Warn().Err(err).Msg("Human behavior simulation failed")
	}

	// 4. Navigate to target product
	c.log.Info().Str("url", targetURL).Msg("Opening target product")
	c.writeLog(fmt.Sprintf("Mở link sản phẩm ngẫu nhiên: %s", targetURL))

	if err := c.navigateWithRetry(page, targetURL, 3); err != nil {
		c.log.Error().Err(err).Str("target", targetURL).Msg("Navigate target failed, continuing to next")
		if c.logHub != nil {
			c.logHub.Add("ERROR", "Lỗi mở link sản phẩm, bỏ qua link này")
		}
		return nil // Don't return error, just continue
	}

	// Increment click for target product
	state2, err := c.stateRepo.Load()
	if err != nil || state2 == nil {
		state2 = domain.NewRuntimeState()
	}
	c.stampDevice(state2)
	state2.IncrementClicks()
	state2.SetRunning(true)
	c.stateRepo.Save(state2)
	c.notifyStats()

	// 5. Wait for product page
	waitSec = utils.RandomInt(c.cfg.TargetWaitMinSec, c.cfg.TargetWaitMaxSec)
	c.writeLog(fmt.Sprintf("Chờ %ds để tải trang sản phẩm...", waitSec))
	if err := c.sleep(ctx, waitSec); err != nil {
		return nil // Don't return error, just continue
	}

	// 6. Light interaction on product page
	if err := c.human.SimulateLight(page); err != nil {
		c.log.Warn().Err(err).Msg("Light interaction failed")
	}

	elapsed := time.Since(start).Round(time.Millisecond)
	c.log.Info().Str("affiliate", affURL).Str("target", targetURL).Dur("duration", elapsed).Msg("SUCCESS")
	c.writeLog(fmt.Sprintf("SUCCESS (%s): %s -> %s", elapsed, affURL, targetURL))
	return nil // Always return nil - never stop the campaign
}

// navigateWithRetry navigates to a URL with retries and 60s timeout per attempt.
func (c *ClickCampaign) navigateWithRetry(page *rod.Page, url string, maxRetries int) error {
	var lastErr error
	for i := 0; i <= maxRetries; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		err := page.Context(ctx).Navigate(url)
		cancel()

		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(i+1) * time.Second)
			continue
		}

		ctx2, cancel2 := context.WithTimeout(context.Background(), 60*time.Second)
		err = page.Context(ctx2).WaitLoad()
		cancel2()

		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(i+1) * time.Second)
			continue
		}
		return nil
	}
	return fmt.Errorf("navigate failed after %d retries: %w", maxRetries, lastErr)
}

// randomSleep sleeps for a random duration between minSec and maxSec.
func (c *ClickCampaign) randomSleep(ctx context.Context, minSec, maxSec int) error {
	sec := utils.RandomInt(minSec, maxSec)
	c.writeLog(fmt.Sprintf("Nghỉ %ds...", sec))
	return c.sleep(ctx, sec)
}

// sleep sleeps for the given seconds. Returns nil on interruption
// (never returns error so the campaign loop never stops on sleep issues).
func (c *ClickCampaign) sleep(ctx context.Context, seconds int) error {
	timer := time.NewTimer(time.Duration(seconds) * time.Second)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return nil
	case <-c.stopCh:
		return nil
	case <-timer.C:
		return nil
	}
}

// sleepUntil sleeps until the target time. Returns nil on interruption.
func (c *ClickCampaign) sleepUntil(ctx context.Context, target time.Time) error {
	duration := time.Until(target)
	if duration <= 0 {
		return nil
	}

	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return nil
	case <-c.stopCh:
		return nil
	case <-timer.C:
		return nil
	}
}

func (c *ClickCampaign) isStopped() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.running
}

func (c *ClickCampaign) isPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.paused
}