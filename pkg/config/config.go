package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

type ScheduleConfig struct {
	ActiveStartHour int    `yaml:"active_start_hour" env:"ACTIVE_START_HOUR" validate:"min=0,max=23"`
	ActiveStartMin  int    `yaml:"active_start_min" env:"ACTIVE_START_MIN" validate:"min=0,max=59"`
	ActiveEndHour   int    `yaml:"active_end_hour" env:"ACTIVE_END_HOUR" validate:"min=0,max=23"`
	ActiveEndMin    int    `yaml:"active_end_min" env:"ACTIVE_END_MIN" validate:"min=0,max=59"`
	Timezone        string `yaml:"timezone" env:"TIMEZONE" validate:"required"`
}

func (s *ScheduleConfig) ActiveStart() time.Time {
	now := time.Now()
	loc, _ := time.LoadLocation(s.Timezone)
	return time.Date(now.Year(), now.Month(), now.Day(), s.ActiveStartHour, s.ActiveStartMin, 0, 0, loc)
}

func (s *ScheduleConfig) ActiveEnd() time.Time {
	now := time.Now()
	loc, _ := time.LoadLocation(s.Timezone)
	return time.Date(now.Year(), now.Month(), now.Day(), s.ActiveEndHour, s.ActiveEndMin, 0, 0, loc)
}

func (s *ScheduleConfig) IsActiveNow() bool {
	now := time.Now()
	loc, _ := time.LoadLocation(s.Timezone)
	nowInLoc := now.In(loc)
	
	start := time.Date(now.Year(), now.Month(), now.Day(), s.ActiveStartHour, s.ActiveStartMin, 0, 0, loc)
	end := time.Date(now.Year(), now.Month(), now.Day(), s.ActiveEndHour, s.ActiveEndMin, 0, 0, loc)
	
	// Handle overnight schedule (e.g., 22:00 - 06:00)
	if end.Before(start) {
		return !nowInLoc.Before(start) || !nowInLoc.After(end)
	}
	return !nowInLoc.Before(start) && !nowInLoc.After(end)
}

func (s *ScheduleConfig) NextActiveTime() time.Time {
	now := time.Now()
	loc, _ := time.LoadLocation(s.Timezone)
	nowInLoc := now.In(loc)
	
	start := time.Date(now.Year(), now.Month(), now.Day(), s.ActiveStartHour, s.ActiveStartMin, 0, 0, loc)
	end := time.Date(now.Year(), now.Month(), now.Day(), s.ActiveEndHour, s.ActiveEndMin, 0, 0, loc)
	
	if end.Before(start) { // Overnight
		if nowInLoc.Before(start) && nowInLoc.After(end) {
			return start
		}
		if nowInLoc.After(end) {
			return start.AddDate(0, 0, 1)
		}
		return start
	}
	
	if nowInLoc.Before(start) {
		return start
	}
	if nowInLoc.After(end) {
		return start.AddDate(0, 0, 1)
	}
	return nowInLoc // Currently active
}

type TimingConfig struct {
	AffiliateWaitMinSec int `yaml:"affiliate_wait_min_sec" env:"AFFILIATE_WAIT_MIN_SEC" validate:"min=1"`
	AffiliateWaitMaxSec int `yaml:"affiliate_wait_max_sec" env:"AFFILIATE_WAIT_MAX_SEC" validate:"gtefield=AffiliateWaitMinSec"`
	ActionStepsMin      int `yaml:"action_steps_min" env:"ACTION_STEPS_MIN" validate:"min=1"`
	ActionStepsMax      int `yaml:"action_steps_max" env:"ACTION_STEPS_MAX" validate:"gtefield=ActionStepsMin"`
	TargetWaitMinSec    int `yaml:"target_wait_min_sec" env:"TARGET_WAIT_MIN_SEC" validate:"min=1"`
	TargetWaitMaxSec    int `yaml:"target_wait_max_sec" env:"TARGET_WAIT_MAX_SEC" validate:"gtefield=TargetWaitMinSec"`
	BetweenLinkMinSec   int `yaml:"between_link_min_sec" env:"BETWEEN_LINK_MIN_SEC" validate:"min=1"`
	BetweenLinkMaxSec   int `yaml:"between_link_max_sec" env:"BETWEEN_LINK_MAX_SEC" validate:"gtefield=BetweenLinkMinSec"`
	CycleCooldownMinSec int `yaml:"cycle_cooldown_min_sec" env:"CYCLE_COOLDOWN_MIN_SEC" validate:"min=1"`
	CycleCooldownMaxSec int `yaml:"cycle_cooldown_max_sec" env:"CYCLE_COOLDOWN_MAX_SEC" validate:"gtefield=CycleCooldownMinSec"`
}

type BrowserConfig struct {
	Headless      bool   `yaml:"headless" env:"HEADLESS"`
	BrowserType   string `yaml:"browser_type" env:"BROWSER_TYPE" validate:"oneof=chromium firefox webkit"`
	UserDataDir   string `yaml:"user_data_dir" env:"USER_DATA_DIR"`
	ViewportWidth int    `yaml:"viewport_width" env:"VIEWPORT_WIDTH" validate:"min=800,max=3840"`
	ViewportHeight int   `yaml:"viewport_height" env:"VIEWPORT_HEIGHT" validate:"min=600,max=2160"`
}

type LoggingConfig struct {
	Level       string `yaml:"level" env:"LOG_LEVEL" validate:"oneof=debug info warn error"`
	File        string `yaml:"file" env:"LOG_FILE"`
	MaxSizeMB   int    `yaml:"max_size_mb" env:"LOG_MAX_SIZE_MB" validate:"min=1"`
	MaxBackups  int    `yaml:"max_backups" env:"LOG_MAX_BACKUPS" validate:"min=1"`
	Compress    bool   `yaml:"compress" env:"LOG_COMPRESS"`
}

type WebUIConfig struct {
	Enabled bool   `yaml:"enabled" env:"WEB_UI_ENABLED"`
	Port    int    `yaml:"port" env:"WEB_UI_PORT" validate:"min=1,max=65535"`
	Host    string `yaml:"host" env:"WEB_UI_HOST" validate:"required"`
}

type Config struct {
	AffiliateURLs     []string       `yaml:"affiliate_urls" env:"AFFILIATE_URLS" envSeparator:"," validate:"required,min=1,dive,url"`
	TargetURLs        []string       `yaml:"target_urls" env:"TARGET_URLS" envSeparator:"," validate:"required,min=1,dive,url"`
	DeduplicateTargets bool          `yaml:"deduplicate_targets" env:"DEDUPLICATE_TARGETS"`
	Schedule          ScheduleConfig `yaml:"schedule"`
	Timing            TimingConfig   `yaml:"timing"`
	Browser           BrowserConfig  `yaml:"browser"`
	Autostart         bool           `yaml:"autostart" env:"AUTOSTART"`
	AutoRestartTask   bool           `yaml:"auto_restart_task" env:"AUTO_RESTART_TASK"`
	DeviceID          string         `yaml:"device_id" env:"DEVICE_ID"`
	Logging           LoggingConfig  `yaml:"logging"`
	WebUI             WebUIConfig    `yaml:"web_ui"`
}

var validate *validator.Validate

func init() {
	validate = validator.New()
	validate.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("env"), ",", 2)[0]
		if name == "" {
			name = strings.SplitN(fld.Tag.Get("yaml"), ",", 2)[0]
		}
		return name
	})
}

func Load(configPath string, envPath string) (*Config, error) {
	// 1. Load default config from YAML
	cfg := &Config{}
	
	if configPath != "" {
		data, err := os.ReadFile(configPath)
		if err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("read config file: %w", err)
		}
		if err == nil {
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("parse yaml: %w", err)
			}
			fmt.Printf("DEBUG: After YAML - headless=%v, affiliate_urls=%v\n", cfg.Browser.Headless, cfg.AffiliateURLs)
		} else if os.IsNotExist(err) {
			// Create default config if file doesn't exist
			cfg = DefaultConfig()
			if err := cfg.Save(configPath); err != nil {
				return nil, fmt.Errorf("create default config: %w", err)
			}
		}
	}
	
	// 2. Load .env file (overrides YAML) - use explicit path
	if envPath != "" {
		if _, err := os.Stat(envPath); err == nil {
			fmt.Printf("DEBUG: Loading .env from %s\n", envPath)
			// Read raw file content
			data, _ := os.ReadFile(envPath)
			fmt.Printf("DEBUG: Raw .env content:\n%s\n", string(data))
			// Use Overload to force overwrite existing environment variables
			if err := godotenv.Overload(envPath); err != nil {
				return nil, fmt.Errorf("load .env: %w", err)
			}
			fmt.Printf("DEBUG: After .env - HEADLESS=%s, AFFILIATE_URLS=%s\n", os.Getenv("HEADLESS"), os.Getenv("AFFILIATE_URLS"))
			// Debug: show raw env
			for _, e := range os.Environ() {
				if strings.HasPrefix(e, "AFFILIATE_URLS=") || strings.HasPrefix(e, "HEADLESS=") {
					fmt.Printf("DEBUG: Raw env: %s\n", e)
				}
			}
		} else {
			fmt.Printf("DEBUG: .env file not found at %s\n", envPath)
		}
	}
	
	// 3. Apply environment variables (overrides .env)
	applyEnvOverrides(cfg)
	// Default device identifier to this machine's hostname so multiple
	// installations report separate click counters in logs/Web UI.
	if strings.TrimSpace(cfg.DeviceID) == "" {
		cfg.DeviceID = DefaultDeviceID()
	}
	fmt.Printf("DEBUG: After env override - headless=%v, affiliate_urls=%v\n", cfg.Browser.Headless, cfg.AffiliateURLs)
	
	// 4. Deduplicate target URLs if enabled
	if cfg.DeduplicateTargets {
		cfg.TargetURLs = deduplicate(cfg.TargetURLs)
	}
	
	// 5. Validate - skip validation for empty URLs (allow empty config for first run)
	if err := validate.StructExcept(cfg, "AffiliateURLs", "TargetURLs"); err != nil {
		return nil, fmt.Errorf("config validation: %w", err)
	}
	
	return cfg, nil
}

// DefaultConfig returns a config with sensible defaults
func DefaultConfig() *Config {
	return &Config{
		AffiliateURLs:      []string{"https://digishop.vnpt.vn/seller/example"},
		TargetURLs:         []string{"https://digishop.vnpt.vn/product/example"},
		DeduplicateTargets: true,
		Schedule: ScheduleConfig{
			ActiveStartHour: 8,
			ActiveStartMin:  0,
			ActiveEndHour:   23,
			ActiveEndMin:    0,
			Timezone:        "Asia/Ho_Chi_Minh",
		},
		Timing: TimingConfig{
			AffiliateWaitMinSec: 5,
			AffiliateWaitMaxSec: 6,
			ActionStepsMin:      3,
			ActionStepsMax:      6,
			TargetWaitMinSec:    5,
			TargetWaitMaxSec:    5,
			BetweenLinkMinSec:   60,
			BetweenLinkMaxSec:   120,
			CycleCooldownMinSec: 900,
			CycleCooldownMaxSec: 1200,
		},
		Browser: BrowserConfig{
			Headless:       false,
			BrowserType:    "chromium",
			UserDataDir:    "",
			ViewportWidth:  1366,
			ViewportHeight: 768,
		},
		Autostart:       false,
		AutoRestartTask: false,
		DeviceID:        DefaultDeviceID(),
		Logging: LoggingConfig{
			Level:      "info",
			File:       "logs/autoclick.log",
			MaxSizeMB:  10,
			MaxBackups: 5,
			Compress:   true,
		},
		WebUI: WebUIConfig{
			Enabled: true,
			Port:    8080,
			Host:    "localhost",
		},
	}
}

// DefaultDeviceID returns the machine hostname, used as the default device
// identifier for per-machine click monitoring.
func DefaultDeviceID() string {
	if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
		return h
	}
	return "unknown-device"
}

func findEnvFile() string {
	// Get executable directory
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)
	
	candidates := []string{
		filepath.Join(exeDir, ".env"),
		filepath.Join(exeDir, "configs", ".env"),
		".env",
		"configs/.env",
		"../.env",
		"../../.env",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func applyEnvOverrides(cfg *Config) {
	v := reflect.ValueOf(cfg).Elem()
	t := v.Type()
	
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		fieldType := t.Field(i)
		
		envTag := fieldType.Tag.Get("env")
		if envTag == "" {
			continue
		}
		
		envName := strings.Split(envTag, ",")[0]
		envValue := os.Getenv(envName)
		if envValue == "" {
			continue
		}
		
		setFieldFromEnv(field, fieldType, envValue)
	}
}

func setFieldFromEnv(field reflect.Value, fieldType reflect.StructField, value string) {
	if !field.CanSet() {
		return
	}
	
	envTag := fieldType.Tag.Get("env")
	parts := strings.Split(envTag, ",")
	separator := ""
	for _, p := range parts[1:] {
		if strings.HasPrefix(p, "envSeparator:") {
			separator = strings.TrimPrefix(p, "envSeparator:")
			break
		}
	}
	
	kind := field.Kind()
	switch kind {
	case reflect.String:
		field.SetString(value)
	case reflect.Bool:
		field.SetBool(parseBool(value))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if val, err := strconv.ParseInt(value, 10, 64); err == nil {
			field.SetInt(val)
		}
	case reflect.Slice:
		if separator != "" {
			items := strings.Split(value, separator)
			slice := reflect.MakeSlice(field.Type(), len(items), len(items))
			for i, item := range items {
				slice.Index(i).SetString(strings.TrimSpace(item))
			}
			field.Set(slice)
		}
	case reflect.Struct:
		// Nested struct - recursively apply
		nestedPtr := field.Addr().Interface()
		if nestedCfg, ok := nestedPtr.(interface{ ApplyEnv(map[string]string) }); ok {
			envMap := make(map[string]string)
			// Collect all env vars with prefix
			prefix := parts[0] + "_"
			for _, e := range os.Environ() {
				kv := strings.SplitN(e, "=", 2)
				if strings.HasPrefix(kv[0], prefix) {
					envMap[kv[0]] = kv[1]
				}
			}
			nestedCfg.ApplyEnv(envMap)
		}
	}
}

func parseBool(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "1" || s == "true" || s == "yes" || s == "on"
}

func deduplicate(urls []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(urls))
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		result = append(result, u)
	}
	return result
}

func (c *Config) Save(configPath string) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal yaml: %w", err)
	}
	return os.WriteFile(configPath, data, 0644)
}

func (c *Config) SaveEnv(envPath string) error {
	var sb strings.Builder
	
	sb.WriteString("# Affiliate Click Bot - Environment Configuration\n")
	sb.WriteString("# Generated at: " + time.Now().Format(time.RFC3339) + "\n\n")
	
	writeEnvLine(&sb, "AFFILIATE_URLS", strings.Join(c.AffiliateURLs, ","))
	writeEnvLine(&sb, "TARGET_URLS", strings.Join(c.TargetURLs, ","))
	writeEnvBool(&sb, "DEDUPLICATE_TARGETS", c.DeduplicateTargets)
	
	writeEnvLine(&sb, "ACTIVE_START_HOUR", strconv.Itoa(c.Schedule.ActiveStartHour))
	writeEnvLine(&sb, "ACTIVE_START_MIN", strconv.Itoa(c.Schedule.ActiveStartMin))
	writeEnvLine(&sb, "ACTIVE_END_HOUR", strconv.Itoa(c.Schedule.ActiveEndHour))
	writeEnvLine(&sb, "ACTIVE_END_MIN", strconv.Itoa(c.Schedule.ActiveEndMin))
	writeEnvLine(&sb, "TIMEZONE", c.Schedule.Timezone)
	
	writeEnvLine(&sb, "AFFILIATE_WAIT_MIN_SEC", strconv.Itoa(c.Timing.AffiliateWaitMinSec))
	writeEnvLine(&sb, "AFFILIATE_WAIT_MAX_SEC", strconv.Itoa(c.Timing.AffiliateWaitMaxSec))
	writeEnvLine(&sb, "ACTION_STEPS_MIN", strconv.Itoa(c.Timing.ActionStepsMin))
	writeEnvLine(&sb, "ACTION_STEPS_MAX", strconv.Itoa(c.Timing.ActionStepsMax))
	writeEnvLine(&sb, "TARGET_WAIT_MIN_SEC", strconv.Itoa(c.Timing.TargetWaitMinSec))
	writeEnvLine(&sb, "TARGET_WAIT_MAX_SEC", strconv.Itoa(c.Timing.TargetWaitMaxSec))
	writeEnvLine(&sb, "BETWEEN_LINK_MIN_SEC", strconv.Itoa(c.Timing.BetweenLinkMinSec))
	writeEnvLine(&sb, "BETWEEN_LINK_MAX_SEC", strconv.Itoa(c.Timing.BetweenLinkMaxSec))
	writeEnvLine(&sb, "CYCLE_COOLDOWN_MIN_SEC", strconv.Itoa(c.Timing.CycleCooldownMinSec))
	writeEnvLine(&sb, "CYCLE_COOLDOWN_MAX_SEC", strconv.Itoa(c.Timing.CycleCooldownMaxSec))
	
	writeEnvBool(&sb, "HEADLESS", c.Browser.Headless)
	writeEnvLine(&sb, "BROWSER_TYPE", c.Browser.BrowserType)
	writeEnvLine(&sb, "USER_DATA_DIR", c.Browser.UserDataDir)
	writeEnvLine(&sb, "VIEWPORT_WIDTH", strconv.Itoa(c.Browser.ViewportWidth))
	writeEnvLine(&sb, "VIEWPORT_HEIGHT", strconv.Itoa(c.Browser.ViewportHeight))
	
	writeEnvBool(&sb, "AUTOSTART", c.Autostart)
	writeEnvBool(&sb, "AUTO_RESTART_TASK", c.AutoRestartTask)
	writeEnvLine(&sb, "DEVICE_ID", c.DeviceID)
	
	writeEnvLine(&sb, "LOG_LEVEL", c.Logging.Level)
	writeEnvLine(&sb, "LOG_FILE", c.Logging.File)
	writeEnvLine(&sb, "LOG_MAX_SIZE_MB", strconv.Itoa(c.Logging.MaxSizeMB))
	writeEnvLine(&sb, "LOG_MAX_BACKUPS", strconv.Itoa(c.Logging.MaxBackups))
	writeEnvBool(&sb, "LOG_COMPRESS", c.Logging.Compress)
	
	writeEnvBool(&sb, "WEB_UI_ENABLED", c.WebUI.Enabled)
	writeEnvLine(&sb, "WEB_UI_PORT", strconv.Itoa(c.WebUI.Port))
	writeEnvLine(&sb, "WEB_UI_HOST", c.WebUI.Host)
	
	return os.WriteFile(envPath, []byte(sb.String()), 0644)
}

func writeEnvLine(sb *strings.Builder, key, value string) {
	sb.WriteString(key + "=" + value + "\n")
}

func writeEnvBool(sb *strings.Builder, key string, value bool) {
	val := "false"
	if value {
		val = "true"
	}
	sb.WriteString(key + "=" + val + "\n")
}