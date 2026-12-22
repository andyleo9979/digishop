package systray

import (
    "context"
    "time"
    "autoclick/pkg/config"
    "autoclick/internal/usecase"
    "github.com/fsnotify/fsnotify"
)

// WatchConfig watches the config.yaml and .env files for changes and reloads them.
func (t *TrayApp) watchConfig(cfgPath, envPath string) {
    watcher, err := fsnotify.NewWatcher()
    if err != nil {
        t.log.Error().Err(err).Msg("fsnotify init failed")
        return
    }
    go func() {
        defer watcher.Close()
        var debounceTimer *time.Timer
        var timerCh <-chan time.Time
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
                t.log.Info().Msg("Config file changed, reloading")
                newCfg, err := config.Load(cfgPath, envPath)
                if err != nil {
                    t.log.Error().Err(err).Msg("Failed to reload config")
                    continue
                }
                t.applyConfigChanges(newCfg)
            case err := <-watcher.Errors:
                t.log.Error().Err(err).Msg("Config watcher error")
            }
        }
    }()
    // Watch files (ignore errors)
    _ = watcher.Add(cfgPath)
    if envPath != "" {
        _ = watcher.Add(envPath)
    }
}

// applyConfigChanges updates runtime components with the new config.
func (t *TrayApp) applyConfigChanges(newCfg *config.Config) {
    // Update campaign config (URLs, timing, headless)
    campaignCfg := &usecase.CampaignConfig{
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
    t.campaign.UpdateConfig(campaignCfg)

    // Update scheduler (active hours)
    t.scheduler.UpdateSchedule(
        newCfg.Schedule.ActiveStartHour,
        newCfg.Schedule.ActiveStartMin,
        newCfg.Schedule.ActiveEndHour,
        newCfg.Schedule.ActiveEndMin,
        newCfg.Schedule.Timezone,
    )

    // Restart campaign if it was running
    if t.campaign.IsRunning() {
        ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
        _ = t.campaign.Stop(ctx)
        cancel()
        ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
        _ = t.campaign.Start(ctx2)
        cancel2()
    }
}
