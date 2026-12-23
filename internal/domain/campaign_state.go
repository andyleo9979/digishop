package domain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type CampaignStatus string

const (
	StatusIdle     CampaignStatus = "idle"
	StatusRunning  CampaignStatus = "running"
	StatusPaused   CampaignStatus = "paused"
	StatusStopped  CampaignStatus = "stopped"
	StatusError    CampaignStatus = "error"
	StatusWaiting  CampaignStatus = "waiting"
)

type RuntimeState struct {
	mu sync.RWMutex `json:"-"`

	DeviceID              string    `json:"device_id"`
	Hostname              string    `json:"hostname"`
	CurrentAffiliateIndex int       `json:"current_affiliate_index"`
	CycleCount            int       `json:"cycle_count"`
	TotalClicks           int       `json:"total_clicks"`
	TotalErrors           int       `json:"total_errors"`
	LastCycleStart        time.Time `json:"last_cycle_start"`
	LastUpdate            time.Time `json:"last_update"`
	IsRunning             bool      `json:"is_running"`
	Status                CampaignStatus `json:"status"`
	CurrentAffiliateURL   string    `json:"current_affiliate_url"`
	CurrentProductURL     string    `json:"current_product_url"`
	NextActionAt          time.Time `json:"next_action_at"`
}

func NewRuntimeState() *RuntimeState {
	return &RuntimeState{
		Status: StatusIdle,
	}
}

// SetDevice stamps the machine identity onto the persisted state so the click
// counter can be attributed to a specific installation.
func (s *RuntimeState) SetDevice(deviceID, hostname string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if deviceID != "" {
		s.DeviceID = deviceID
	}
	if hostname != "" {
		s.Hostname = hostname
	}
}

func (s *RuntimeState) SetRunning(running bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.IsRunning = running
	if running {
		s.Status = StatusRunning
	} else {
		s.Status = StatusIdle
	}
	s.LastUpdate = time.Now()
}

func (s *RuntimeState) SetStatus(status CampaignStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Status = status
	s.LastUpdate = time.Now()
}

func (s *RuntimeState) UpdateProgress(affIndex int, affURL, prodURL string, nextAction time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.CurrentAffiliateIndex = affIndex
	s.CurrentAffiliateURL = affURL
	s.CurrentProductURL = prodURL
	s.NextActionAt = nextAction
	s.LastUpdate = time.Now()
}

func (s *RuntimeState) IncrementClicks() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TotalClicks++
	s.LastUpdate = time.Now()
}

func (s *RuntimeState) IncrementErrors() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TotalErrors++
	s.LastUpdate = time.Now()
}

func (s *RuntimeState) NewCycle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.CycleCount++
	s.CurrentAffiliateIndex = 0
	s.LastCycleStart = time.Now()
	s.LastUpdate = time.Now()
}

func (s *RuntimeState) GetStatus() CampaignStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Status
}

func (s *RuntimeState) GetStats() CampaignStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return CampaignStats{
		DeviceID:         s.DeviceID,
		Hostname:         s.Hostname,
		CurrentAffiliate: s.CurrentAffiliateURL,
		CurrentProduct:   s.CurrentProductURL,
		CycleCount:       s.CycleCount,
		TotalClicks:      s.TotalClicks,
		TotalErrors:      s.TotalErrors,
		Uptime:           time.Since(s.LastCycleStart),
		NextActionAt:     s.NextActionAt,
		Status:           s.Status,
	}
}

type CampaignStats struct {
	DeviceID         string        `json:"device_id"`
	Hostname         string        `json:"hostname"`
	CurrentAffiliate string        `json:"current_affiliate"`
	CurrentProduct   string        `json:"current_product"`
	CycleCount       int           `json:"cycle_count"`
	TotalClicks      int           `json:"total_clicks"`
	TotalErrors      int           `json:"total_errors"`
	Uptime           time.Duration `json:"uptime"`
	NextActionAt     time.Time     `json:"next_action_at"`
	Status           CampaignStatus `json:"status"`
}

type StateRepo interface {
	Load() (*RuntimeState, error)
	Save(state *RuntimeState) error
}

type FileStateRepo struct {
	path string
	mu   sync.Mutex
}

func NewFileStateRepo(path string) *FileStateRepo {
	return &FileStateRepo{path: path}
}

func (r *FileStateRepo) Load() (*RuntimeState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	data, err := os.ReadFile(r.path)
	if err != nil {
		if os.IsNotExist(err) {
			return NewRuntimeState(), nil
		}
		return nil, err
	}
	
	var state RuntimeState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	
	// Reset running state on load
	state.IsRunning = false
	state.Status = StatusIdle
	return &state, nil
}

func (r *FileStateRepo) Save(state *RuntimeState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(r.path), 0755); err != nil {
		return err
	}
	
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	
	// Atomic write
	tmpPath := r.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, r.path)
}