package usecase

import (
    "context"
    "time"

    "autoclick/internal/domain"
)

type Scheduler struct {
    schedule *domain.Schedule
}

// NewScheduler creates a new Scheduler with the given active window configuration.
func NewScheduler(startHour, startMin, endHour, endMin int, timezone string) *Scheduler {
    return &Scheduler{
        schedule: domain.NewSchedule(startHour, startMin, endHour, endMin, timezone),
    }
}

// UpdateSchedule recreates the underlying schedule with new parameters.
func (s *Scheduler) UpdateSchedule(startHour, startMin, endHour, endMin int, timezone string) {
    s.schedule = domain.NewSchedule(startHour, startMin, endHour, endMin, timezone)
}

// IsActiveNow reports whether the current time falls within the active window.
func (s *Scheduler) IsActiveNow() bool {
    return s.schedule.IsActiveNow()
}

// NextActiveTime returns the next time the schedule becomes active.
func (s *Scheduler) NextActiveTime() time.Time {
    return s.schedule.NextActiveTime()
}

// SleepUntilActive blocks until the schedule becomes active or the context is cancelled.
func (s *Scheduler) SleepUntilActive(ctx context.Context) error {
    if s.IsActiveNow() {
        return nil
    }
    next := s.NextActiveTime()
    duration := time.Until(next)
    timer := time.NewTimer(duration)
    defer timer.Stop()
    select {
    case <-ctx.Done():
        return ctx.Err()
    case <-timer.C:
        return nil
    }
}

// GetActiveWindow returns a human‑readable description of the active window.
func (s *Scheduler) GetActiveWindow() string {
    return s.schedule.FormatActiveWindow()
}

// TimeUntilActive returns the duration until the next active window.
func (s *Scheduler) TimeUntilActive() time.Duration {
    return s.schedule.TimeUntilActive()
}
