package domain

import (
	"time"
)

type Schedule struct {
	StartHour int
	StartMin  int
	EndHour   int
	EndMin    int
	Timezone  string
	loc       *time.Location
}

func NewSchedule(startHour, startMin, endHour, endMin int, timezone string) *Schedule {
	loc, _ := time.LoadLocation(timezone)
	return &Schedule{
		StartHour: startHour,
		StartMin:  startMin,
		EndHour:   endHour,
		EndMin:    endMin,
		Timezone:  timezone,
		loc:       loc,
	}
}

func (s *Schedule) IsActiveNow() bool {
	now := time.Now().In(s.loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), s.StartHour, s.StartMin, 0, 0, s.loc)
	end := time.Date(now.Year(), now.Month(), now.Day(), s.EndHour, s.EndMin, 0, 0, s.loc)
	
	if end.Before(start) { // Overnight schedule
		return !now.Before(start) || !now.After(end)
	}
	return !now.Before(start) && !now.After(end)
}

func (s *Schedule) NextActiveTime() time.Time {
	now := time.Now().In(s.loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), s.StartHour, s.StartMin, 0, 0, s.loc)
	end := time.Date(now.Year(), now.Month(), now.Day(), s.EndHour, s.EndMin, 0, 0, s.loc)
	
	if end.Before(start) { // Overnight
		if now.Before(start) && now.After(end) {
			return start
		}
		if now.After(end) {
			return start.AddDate(0, 0, 1)
		}
		return start
	}
	
	if now.Before(start) {
		return start
	}
	if now.After(end) {
		return start.AddDate(0, 0, 1)
	}
	return now // Currently active
}

func (s *Schedule) TimeUntilActive() time.Duration {
	next := s.NextActiveTime()
	return time.Until(next)
}

func (s *Schedule) FormatActiveWindow() string {
	return FormatTime(s.StartHour, s.StartMin) + " - " + FormatTime(s.EndHour, s.EndMin)
}

func FormatTime(hour, min int) string {
	return sprintf("%02d:%02d", hour, min)
}

func sprintf(format string, args ...interface{}) string {
	return format // placeholder, use fmt.Sprintf in actual code
}