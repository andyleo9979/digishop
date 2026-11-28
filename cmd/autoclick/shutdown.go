// shutdown.go
package main

import (
    "context"
    "time"
    "net/http"
    "autoclick/pkg/logger"
    "autoclick/internal/usecase"
)

// shutdown gracefully stops the campaign, the optional web UI server, and flushes logs.
func shutdown(campaign *usecase.ClickCampaign, webServer *http.Server, log *logger.Logger) {
    log.Info().Msg("Shutting down application...")
    // Stop campaign if running.
    if campaign != nil && campaign.IsRunning() {
        ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
        defer cancel()
        _ = campaign.Stop(ctx)
    }
    // Shut down web UI server if present.
    if webServer != nil {
        ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
        defer cancel()
        _ = webServer.Shutdown(ctx)
    }
    // Flush logger.
    logger.Sync()
}
