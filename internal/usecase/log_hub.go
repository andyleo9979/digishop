package usecase

import (
    "sync"
    "time"
)

// LogEntry represents a log entry
type LogEntry struct {
    Time    string `json:"time"`
    Level   string `json:"level"`
    Message string `json:"message"`
}

// LogHub is a thread‑safe log buffer for realtime UI updates
type LogHub struct {
    mu      sync.Mutex
    entries []LogEntry
    maxSize int
}

// NewLogHub creates a new LogHub with an optional max size (default 1000)
func NewLogHub(maxSize int) *LogHub {
    if maxSize <= 0 {
        maxSize = 1000
    }
    return &LogHub{entries: make([]LogEntry, 0, maxSize), maxSize: maxSize}
}

// Add adds a log entry to the hub
func (h *LogHub) Add(level, message string) {
    h.mu.Lock()
    defer h.mu.Unlock()

    entry := LogEntry{Time: time.Now().Format("15:04:05"), Level: level, Message: message}
    h.entries = append(h.entries, entry)
    if len(h.entries) > h.maxSize {
        h.entries = h.entries[len(h.entries)-h.maxSize:]
    }
}

// Get returns the last n entries (or all if n <= 0)
func (h *LogHub) Get(limit int) []LogEntry {
    h.mu.Lock()
    defer h.mu.Unlock()
    if limit <= 0 || limit > len(h.entries) {
        limit = len(h.entries)
    }
    start := len(h.entries) - limit
    result := make([]LogEntry, limit)
    copy(result, h.entries[start:])
    return result
}

// GetAll returns all log entries
func (h *LogHub) GetAll() []LogEntry {
    h.mu.Lock()
    defer h.mu.Unlock()
    result := make([]LogEntry, len(h.entries))
    copy(result, h.entries)
    return result
}
