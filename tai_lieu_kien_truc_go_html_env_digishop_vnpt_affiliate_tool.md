# Tài liệu Kiến trúc Hệ thống: Tool Tự động hóa Chiến dịch Affiliate Digishop VNPT (Go + Embedded HTML + `.env`)

## 1. Tổng quan kiến trúc

Hệ thống được thiết kế theo mô hình **Go backend + HTML/CSS/JS nhúng (`//go:embed`)**, cấu hình lưu tập trung vào file `.env`, điều khiển trình duyệt thật qua CDP (`go-rod/rod`), chạy nền theo khung giờ `08:00` – `23:00` mỗi ngày, hỗ trợ thu nhỏ xuống **System Tray** và **tự khởi động cùng hệ điều hành**.

### 1.1. Sơ đồ luồng thành phần

```text
+-------------------------------------------------------------------+
|                        Process Go (.exe)                          |
|                                                                   |
|  +------------------------+         +---------------------------+  |
|  |   Web UI (HTML/CSS/JS) | <-----> |  Local HTTP Server (Go)   |  |
|  |   //go:embed web/      |  JSON   |  127.0.0.1:<port>         |  |
|  +------------------------+         +-------------+-------------+  |
|                                                   |               |
|                                                   v               |
|  +------------------------+         +---------------------------+  |
|  |  System Tray &         | <-----> |  Config Manager (.env)    |  |
|  |  Autostart (Windows)   |         |  Load / Parse / Save      |  |
|  +------------------------+         +-------------+-------------+  |
|                                                   |               |
|                                                   v               |
|  +--------------------------------------------------------------+ |
|  |             Scheduler & Campaign Runner (Goroutines)         | |
|  |  - Check time window (08:00 - 23:00)                         | |
|  |  - Open Affiliate URL -> wait 5-6s -> random scroll & move   | |
|  |  - Pick random Target URL -> open -> wait ~5s -> scroll       | |
|  |  - Random rest 1-2m between affiliates                      | |
|  |  - Random cooldown 15-20m after full cycle                   | |
|  +-------------------------------+------------------------------+ |
|                                  |                                |
+----------------------------------|--------------------------------+
                                   v
                   +-------------------------------+
                   |  Browser via CDP (go-rod/rod) |
                   |  Temp profile per visit       |
                   +-------------------------------+
```

### 1.2. Lý do chọn Go + Embedded HTML + `.env`

* **1 file thực thi duy nhất:** Toàn bộ `index.html`, `style.css`, `app.js` được nhúng vào binary Go qua `//go:embed`, không cần mang theo thư mục giao diện rời.
* **Giao diện dễ tùy biến & hỗ trợ scroll ngang/dọc:** CSS `overflow-x: auto; overflow-y: auto; white-space: pre;` giúp quản lý danh sách link dài phân cách bằng dấu phẩy gọn gàng mà không vỡ layout.
* **Lưu trữ `.env` rõ ràng:** Dễ đọc, dễ chỉnh sửa tay khi cần và tự động đồng bộ lại với giao diện UI mỗi khi mở tool.

---

## 2. Cấu trúc thư mục dự án

```text
vnpt-aff-go-html/
├── go.mod
├── main.go
├── config.go
├── runner.go
├── browser.go
├── server.go
├── tray_windows.go
├── autostart_windows.go
├── .env
└── web/
    ├── index.html
    ├── style.css
    └── app.js
```

---

## 3. Đặc tả file cấu hình `.env`

Mọi thông số cấu hình trên UI đều được lưu xuống file `.env` và tải lại khi khởi động ứng dụng:

```env
# Danh sách link affiliate, phân cách bằng dấu phẩy (,)
AFFILIATE_URLS=https://digishop.vnpt.vn/seller/31dd1631,https://digishop.vnpt.vn/seller/55043339,https://digishop.vnpt.vn/seller/181f553b

# Danh sách link gói dịch vụ đích, phân cách bằng dấu phẩy (,)
TARGET_URLS=https://digishop.vnpt.vn/internet-tv/home-sanh-2/4126,https://digishop.vnpt.vn/internet-tv/home-dinh/4282,https://digishop.vnpt.vn/internet-tv/hometv-1-mesh/5098,https://digishop.vnpt.vn/internet-tv/hometv-1/5089,https://digishop.vnpt.vn/internet-tv/hometv-3/5440,https://digishop.vnpt.vn/internet-tv/home-1-2-mesh/5428,https://digishop.vnpt.vn/internet-tv/home-1-mesh/5070,https://digishop.vnpt.vn/internet-tv/home-1/5066,https://digishop.vnpt.vn/internet-tv/home-cam-1/5118,https://digishop.vnpt.vn/internet-tv/home-cam-1-mesh/5435,https://digishop.vnpt.vn/internet-tv/home-cam-2/5170,https://digishop.vnpt.vn/internet-tv/vip-max/4925,https://digishop.vnpt.vn/internet-tv/vip-lite/4747,https://digishop.vnpt.vn/internet-tv/vip/4321,https://digishop.vnpt.vn/internet-tv/mytv-flexi-1/4121,https://digishop.vnpt.vn/internet-tv/mytv-flexi-2/4104,https://digishop.vnpt.vn/internet-tv/mytv-film/4106

# Khử trùng lặp danh sách link gói dịch vụ (true/false)
DEDUPLICATE_TARGETS=true

# Khung giờ chạy trong ngày (mặc định 08:00 -> 23:00)
ACTIVE_START_HOUR=8
ACTIVE_START_MIN=0
ACTIVE_END_HOUR=23
ACTIVE_END_MIN=0

# Thời gian chờ tải trang affiliate (giây) & số bước cuộn/rê chuột ngẫu nhiên
AFFILIATE_WAIT_MIN_SEC=5
AFFILIATE_WAIT_MAX_SEC=6
ACTION_STEPS_MIN=3
ACTION_STEPS_MAX=6

# Thời gian chờ sau khi mở link gói dịch vụ (giây)
TARGET_WAIT_MIN_SEC=5
TARGET_WAIT_MAX_SEC=5

# Thời gian nghỉ ngẫu nhiên giữa 2 link affiliate liên tiếp (giây: 60-120s = 1-2 phút)
BETWEEN_LINK_MIN_SEC=60
BETWEEN_LINK_MAX_SEC=120

# Thời gian nghỉ sau khi chạy hết toàn bộ danh sách affiliate - chu kỳ lặp lại (giây: 900-1200s = 15-20 phút)
CYCLE_COOLDOWN_MIN_SEC=900
CYCLE_COOLDOWN_MAX_SEC=1200

# Tùy chọn trình duyệt, system tray & khởi động cùng máy
HEADLESS=false
START_MINIMIZED=false
AUTOSTART=true
```

### Quy tắc xử lý `.env`
* **Đọc (`LoadEnvConfig`)**:
  * Bỏ qua dòng rỗng và dòng comment bắt đầu bằng `#`.
  * Tách cặp `KEY=VALUE` theo dấu `=` đầu tiên, cắt khoảng trắng hai đầu và bỏ dấu nháy kép bao quanh nếu có.
  * Tách `AFFILIATE_URLS` và `TARGET_URLS` theo dấu `,`, `strings.TrimSpace` từng link và loại bỏ phần tử rỗng. Nếu `DEDUPLICATE_TARGETS=true`, lọc bỏ các link trùng lặp nhưng giữ nguyên thứ tự xuất hiện đầu tiên.
* **Ghi (`SaveEnvConfig`)**:
  * Nối danh sách link bằng dấu `,` và ghi toàn bộ cấu hình ra `.env` khi người dùng bấm **Lưu vào `.env`**.

---

## 4. Thiết kế giao diện Web UI (`web/index.html`, `style.css`, `app.js`)

### 4.1. Các thành phần giao diện chính

1. **Thanh điều khiển & trạng thái**:
   * Trạng thái hiện tại: `Đang chạy`, `Đang nghỉ giữa link`, `Đang nghỉ chu kỳ`, `Ngoài khung giờ (08:00-23:00)`, `Tạm dừng`.
   * Các nút thao tác: **Lưu `.env`**, **Bắt đầu / Tiếp tục**, **Tạm dừng**, **Chạy ngay 1 lượt**, **Mở/Thu nhỏ Tray**.
2. **Hai khung nhập danh sách link riêng biệt (phân cách bằng dấu phẩy, có thanh cuộn ngang & dọc)**:
   * **Khung Link Affiliate (`AFFILIATE_URLS`)**: ô `textarea` có cả thanh cuộn ngang và dọc, hiển thị số lượng link đang có, nút **Chuẩn hóa dấu phẩy**.
   * **Khung Link Gói dịch vụ đích (`TARGET_URLS`)**: ô `textarea` tách riêng với cả thanh cuộn ngang và dọc, hiển thị số lượng link hợp lệ và thông báo số link trùng lặp đã phát hiện.
3. **Khung cấu hình thời gian & chu kỳ**:
   * **Khung giờ chạy hằng ngày**: Giờ/phút bắt đầu (`08:00`) – Giờ/phút kết thúc (`23:00`).
   * **Thời gian chờ tải trang Affiliate**: Min (`5`s) – Max (`6`s), số bước cuộn/rê chuột ngẫu nhiên (`3`–`6` bước).
   * **Thời gian chờ trang Gói dịch vụ**: Min (`5`s) – Max (`5`s).
   * **Nghỉ ngẫu nhiên giữa các link Affiliate**: Min (`60`s) – Max (`120`s) (`1`–`2` phút).
   * **Chu kỳ lặp lại (nghỉ sau khi chạy hết danh sách)**: Min (`900`s) – Max (`1200`s) (`15`–`20` phút).
   * **Tùy chọn hệ thống**: `HEADLESS`, `AUTOSTART`, `DEDUPLICATE_TARGETS`.
4. **Khung Log thời gian thực**:
   * Ghi nhận từng thao tác: mở link affiliate, chờ tải trang, cuộn/rê chuột ngẫu nhiên, mở link gói dịch vụ ngẫu nhiên, nghỉ giữa các link, nghỉ giữa các vòng lặp.

### 4.2. CSS cho ô Link có thanh cuộn ngang & dọc (`web/style.css`)

```css
.link-box {
  width: 100%;
  min-height: 130px;
  max-height: 220px;
  overflow-x: auto;
  overflow-y: auto;
  white-space: pre;
  font-family: Consolas, Monaco, "Courier New", monospace;
  font-size: 13px;
  line-height: 1.5;
  padding: 10px 12px;
  border: 1px solid #cbd5e1;
  border-radius: 8px;
  background: #0f172a;
  color: #e2e8f0;
  resize: vertical;
}
```

---

## 5. Thiết kế chi tiết các module Go

### 5.1. `config.go` — Đọc/ghi `.env` và quản lý danh sách link

```go
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type AppConfig struct {
	AffiliateURLs       []string `json:"affiliate_urls"`
	TargetURLs          []string `json:"target_urls"`
	DeduplicateTargets  bool     `json:"deduplicate_targets"`
	ActiveStartHour     int      `json:"active_start_hour"`
	ActiveStartMin      int      `json:"active_start_min"`
	ActiveEndHour       int      `json:"active_end_hour"`
	ActiveEndMin        int      `json:"active_end_min"`
	AffiliateWaitMinSec int      `json:"affiliate_wait_min_sec"`
	AffiliateWaitMaxSec int      `json:"affiliate_wait_max_sec"`
	ActionStepsMin      int      `json:"action_steps_min"`
	ActionStepsMax      int      `json:"action_steps_max"`
	TargetWaitMinSec    int      `json:"target_wait_min_sec"`
	TargetWaitMaxSec    int      `json:"target_wait_max_sec"`
	BetweenLinkMinSec   int      `json:"between_link_min_sec"`
	BetweenLinkMaxSec   int      `json:"between_link_max_sec"`
	CycleCooldownMinSec int      `json:"cycle_cooldown_min_sec"`
	CycleCooldownMaxSec int      `json:"cycle_cooldown_max_sec"`
	Headless            bool     `json:"headless"`
	StartMinimized      bool     `json:"start_minimized"`
	Autostart           bool     `json:"autostart"`
}

func DefaultConfig() AppConfig {
	return AppConfig{
		AffiliateURLs: []string{
			"https://digishop.vnpt.vn/seller/31dd1631",
			"https://digishop.vnpt.vn/seller/55043339",
			"https://digishop.vnpt.vn/seller/181f553b",
		},
		TargetURLs: []string{
			"https://digishop.vnpt.vn/internet-tv/home-sanh-2/4126",
			"https://digishop.vnpt.vn/internet-tv/home-dinh/4282",
			"https://digishop.vnpt.vn/internet-tv/hometv-1-mesh/5098",
			"https://digishop.vnpt.vn/internet-tv/hometv-1/5089",
			"https://digishop.vnpt.vn/internet-tv/hometv-3/5440",
			"https://digishop.vnpt.vn/internet-tv/home-1-2-mesh/5428",
			"https://digishop.vnpt.vn/internet-tv/home-1-mesh/5070",
			"https://digishop.vnpt.vn/internet-tv/home-1/5066",
			"https://digishop.vnpt.vn/internet-tv/home-cam-1/5118",
			"https://digishop.vnpt.vn/internet-tv/home-cam-1-mesh/5435",
			"https://digishop.vnpt.vn/internet-tv/home-cam-2/5170",
			"https://digishop.vnpt.vn/internet-tv/vip-max/4925",
			"https://digishop.vnpt.vn/internet-tv/vip-lite/4747",
			"https://digishop.vnpt.vn/internet-tv/vip/4321",
			"https://digishop.vnpt.vn/internet-tv/mytv-flexi-1/4121",
			"https://digishop.vnpt.vn/internet-tv/mytv-flexi-2/4104",
			"https://digishop.vnpt.vn/internet-tv/mytv-film/4106",
		},
		DeduplicateTargets:  true,
		ActiveStartHour:     8,
		ActiveStartMin:      0,
		ActiveEndHour:       23,
		ActiveEndMin:        0,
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
		Headless:            false,
		StartMinimized:      false,
		Autostart:           true,
	}
}

func parseCommaList(raw string, dedup bool) []string {
	parts := strings.Split(raw, ",")
	seen := make(map[string]bool)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		item := strings.TrimSpace(p)
		if item == "" {
			continue
		}
		if dedup {
			if seen[item] {
				continue
			}
			seen[item] = true
		}
		out = append(out, item)
	}
	return out
}

func parseIntDefault(val string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(val))
	if err != nil {
		return def
	}
	return n
}

func parseBoolDefault(val string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func LoadEnvConfig(path string) (AppConfig, error) {
	cfg := DefaultConfig()
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			_ = SaveEnvConfig(path, cfg)
			return cfg, nil
		}
		return cfg, err
	}
	defer f.Close()

	kv := make(map[string]string)
	scanner := bufio.NewScanner(f)
	// Tăng buffer cho chuỗi danh sách URL dài
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		if len(v) >= 2 && strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`) {
			v = v[1 : len(v)-1]
		}
		kv[k] = v
	}
	if err := scanner.Err(); err != nil {
		return cfg, err
	}

	if v, ok := kv["DEDUPLICATE_TARGETS"]; ok {
		cfg.DeduplicateTargets = parseBoolDefault(v, cfg.DeduplicateTargets)
	}
	if v, ok := kv["AFFILIATE_URLS"]; ok {
		cfg.AffiliateURLs = parseCommaList(v, false)
	}
	if v, ok := kv["TARGET_URLS"]; ok {
		cfg.TargetURLs = parseCommaList(v, cfg.DeduplicateTargets)
	}
	if v, ok := kv["ACTIVE_START_HOUR"]; ok {
		cfg.ActiveStartHour = parseIntDefault(v, cfg.ActiveStartHour)
	}
	if v, ok := kv["ACTIVE_START_MIN"]; ok {
		cfg.ActiveStartMin = parseIntDefault(v, cfg.ActiveStartMin)
	}
	if v, ok := kv["ACTIVE_END_HOUR"]; ok {
		cfg.ActiveEndHour = parseIntDefault(v, cfg.ActiveEndHour)
	}
	if v, ok := kv["ACTIVE_END_MIN"]; ok {
		cfg.ActiveEndMin = parseIntDefault(v, cfg.ActiveEndMin)
	}
	if v, ok := kv["AFFILIATE_WAIT_MIN_SEC"]; ok {
		cfg.AffiliateWaitMinSec = parseIntDefault(v, cfg.AffiliateWaitMinSec)
	}
	if v, ok := kv["AFFILIATE_WAIT_MAX_SEC"]; ok {
		cfg.AffiliateWaitMaxSec = parseIntDefault(v, cfg.AffiliateWaitMaxSec)
	}
	if v, ok := kv["ACTION_STEPS_MIN"]; ok {
		cfg.ActionStepsMin = parseIntDefault(v, cfg.ActionStepsMin)
	}
	if v, ok := kv["ACTION_STEPS_MAX"]; ok {
		cfg.ActionStepsMax = parseIntDefault(v, cfg.ActionStepsMax)
	}
	if v, ok := kv["TARGET_WAIT_MIN_SEC"]; ok {
		cfg.TargetWaitMinSec = parseIntDefault(v, cfg.TargetWaitMinSec)
	}
	if v, ok := kv["TARGET_WAIT_MAX_SEC"]; ok {
		cfg.TargetWaitMaxSec = parseIntDefault(v, cfg.TargetWaitMaxSec)
	}
	if v, ok := kv["BETWEEN_LINK_MIN_SEC"]; ok {
		cfg.BetweenLinkMinSec = parseIntDefault(v, cfg.BetweenLinkMinSec)
	}
	if v, ok := kv["BETWEEN_LINK_MAX_SEC"]; ok {
		cfg.BetweenLinkMaxSec = parseIntDefault(v, cfg.BetweenLinkMaxSec)
	}
	if v, ok := kv["CYCLE_COOLDOWN_MIN_SEC"]; ok {
		cfg.CycleCooldownMinSec = parseIntDefault(v, cfg.CycleCooldownMinSec)
	}
	if v, ok := kv["CYCLE_COOLDOWN_MAX_SEC"]; ok {
		cfg.CycleCooldownMaxSec = parseIntDefault(v, cfg.CycleCooldownMaxSec)
	}
	if v, ok := kv["HEADLESS"]; ok {
		cfg.Headless = parseBoolDefault(v, cfg.Headless)
	}
	if v, ok := kv["START_MINIMIZED"]; ok {
		cfg.StartMinimized = parseBoolDefault(v, cfg.StartMinimized)
	}
	if v, ok := kv["AUTOSTART"]; ok {
		cfg.Autostart = parseBoolDefault(v, cfg.Autostart)
	}

	return cfg, nil
}

func SaveEnvConfig(path string, cfg AppConfig) error {
	targets := parseCommaList(strings.Join(cfg.TargetURLs, ","), cfg.DeduplicateTargets)
	affs := parseCommaList(strings.Join(cfg.AffiliateURLs, ","), false)

	content := fmt.Sprintf(`# Danh sách link affiliate, phân cách bằng dấu phẩy (,)
AFFILIATE_URLS=%s

# Danh sách link gói dịch vụ đích, phân cách bằng dấu phẩy (,)
TARGET_URLS=%s

# Khử trùng lặp danh sách link gói dịch vụ (true/false)
DEDUPLICATE_TARGETS=%t

# Khung giờ chạy trong ngày
ACTIVE_START_HOUR=%d
ACTIVE_START_MIN=%d
ACTIVE_END_HOUR=%d
ACTIVE_END_MIN=%d

# Thời gian chờ tải trang affiliate (giây) & số bước cuộn/rê chuột ngẫu nhiên
AFFILIATE_WAIT_MIN_SEC=%d
AFFILIATE_WAIT_MAX_SEC=%d
ACTION_STEPS_MIN=%d
ACTION_STEPS_MAX=%d

# Thời gian chờ sau khi mở link gói dịch vụ (giây)
TARGET_WAIT_MIN_SEC=%d
TARGET_WAIT_MAX_SEC=%d

# Thời gian nghỉ ngẫu nhiên giữa 2 link affiliate liên tiếp (giây: 60-120s = 1-2 phút)
BETWEEN_LINK_MIN_SEC=%d
BETWEEN_LINK_MAX_SEC=%d

# Thời gian nghỉ sau khi chạy hết toàn bộ danh sách affiliate - chu kỳ lặp lại (giây: 900-1200s = 15-20 phút)
CYCLE_COOLDOWN_MIN_SEC=%d
CYCLE_COOLDOWN_MAX_SEC=%d

# Tùy chọn trình duyệt, system tray & khởi động cùng máy
HEADLESS=%t
START_MINIMIZED=%t
AUTOSTART=%t
`,
		strings.Join(affs, ","),
		strings.Join(targets, ","),
		cfg.DeduplicateTargets,
		cfg.ActiveStartHour,
		cfg.ActiveStartMin,
		cfg.ActiveEndHour,
		cfg.ActiveEndMin,
		cfg.AffiliateWaitMinSec,
		cfg.AffiliateWaitMaxSec,
		cfg.ActionStepsMin,
		cfg.ActionStepsMax,
		cfg.TargetWaitMinSec,
		cfg.TargetWaitMaxSec,
		cfg.BetweenLinkMinSec,
		cfg.BetweenLinkMaxSec,
		cfg.CycleCooldownMinSec,
		cfg.CycleCooldownMaxSec,
		cfg.Headless,
		cfg.StartMinimized,
		cfg.Autostart,
	)

	return os.WriteFile(path, []byte(content), 0644)
}
```

### 5.2. `browser.go` — Điều khiển trình duyệt, cuộn/rê chuột ngẫu nhiên và mở link đích

```go
package main

import (
	"fmt"
	"math/rand"
	"os"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

func randIntRange(minVal, maxVal int) int {
	if maxVal <= minVal {
		return minVal
	}
	return minVal + rand.Intn(maxVal-minVal+1)
}

func randFloatRange(minVal, maxVal float64) float64 {
	if maxVal <= minVal {
		return minVal
	}
	return minVal + rand.Float64()*(maxVal-minVal)
}

func randomScrollAndMouse(page *rod.Page, steps int) {
	width, height := 1366.0, 850.0
	if metrics, err := page.GetLayoutMetrics(); err == nil && metrics.CSSVisualViewport != nil {
		if metrics.CSSVisualViewport.ClientWidth > 200 {
			width = metrics.CSSVisualViewport.ClientWidth
		}
		if metrics.CSSVisualViewport.ClientHeight > 200 {
			height = metrics.CSSVisualViewport.ClientHeight
		}
	}

	for i := 0; i < steps; i++ {
		x := randFloatRange(100, width-100)
		y := randFloatRange(120, height-120)
		_ = page.Mouse.MoveLinear(proto.Point{X: x, Y: y}, randIntRange(5, 12))

		deltaY := randFloatRange(-250, 480)
		_ = page.Mouse.Scroll(0, deltaY, randIntRange(4, 10))

		time.Sleep(time.Duration(randIntRange(450, 1150)) * time.Millisecond)
	}
}

func runSingleAffiliateSession(cfg AppConfig, affURL, targetURL string, logFn func(string)) error {
	tmpDir, err := os.MkdirTemp("", "vnpt-aff-profile-*")
	if err != nil {
		return fmt.Errorf("không tạo được thư mục profile tạm: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	ctrlURL, err := launcher.New().
		UserDataDir(tmpDir).
		Headless(cfg.Headless).
		Set("disable-blink-features", "AutomationControlled").
		Launch()
	if err != nil {
		return fmt.Errorf("khởi chạy trình duyệt thất bại: %w", err)
	}

	browser := rod.New().ControlURL(ctrlURL).Timeout(25 * time.Second)
	if err := browser.Connect(); err != nil {
		return fmt.Errorf("kết nối CDP thất bại: %w", err)
	}
	defer browser.Close()

	page, err := browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		return fmt.Errorf("mở tab thất bại: %w", err)
	}
	_ = page.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
		Width:  1366,
		Height: 850,
		Mobile: false,
	})

	// 1. Mở link affiliate và chờ 5-6s để tải nội dung
	logFn(fmt.Sprintf("Mở link affiliate: %s", affURL))
	if err := page.Navigate(affURL); err != nil {
		return fmt.Errorf("lỗi mở link affiliate: %w", err)
	}
	_ = page.WaitLoad()
	affWait := randIntRange(cfg.AffiliateWaitMinSec, cfg.AffiliateWaitMaxSec)
	time.Sleep(time.Duration(affWait) * time.Second)

	// 2. Cuộn và rê chuột ngẫu nhiên
	steps := randIntRange(cfg.ActionStepsMin, cfg.ActionStepsMax)
	logFn(fmt.Sprintf("Thực hiện %d thao tác cuộn & rê chuột ngẫu nhiên...", steps))
	randomScrollAndMouse(page, steps)

	// 3. Mở ngẫu nhiên 1 link gói dịch vụ và chờ ~5s
	logFn(fmt.Sprintf("Mở link gói dịch vụ ngẫu nhiên: %s", targetURL))
	if err := page.Navigate(targetURL); err != nil {
		return fmt.Errorf("lỗi mở link gói dịch vụ: %w", err)
	}
	_ = page.WaitLoad()
	targetWait := randIntRange(cfg.TargetWaitMinSec, cfg.TargetWaitMaxSec)
	time.Sleep(time.Duration(targetWait) * time.Second)

	// Thao tác cuộn nhẹ trên trang gói dịch vụ
	randomScrollAndMouse(page, randIntRange(1, 2))

	return nil
}
```

### 5.3. `autostart_windows.go` — Tự chạy khi khởi động máy (Windows)

```go
//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	windowsRunPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	windowsAppKey  = "DigishopVNPTTool"
)

func ApplyAutostart(enabled bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, windowsRunPath, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if !enabled {
		err := k.DeleteValue(windowsAppKey)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(windowsAppKey, `"`+exePath+`" --minimized`)
}
```

---

## 6. Quy trình Build & Vận hành

1. Cài đặt dependencies và build ứng dụng:
   ```bash
   go mod tidy
   go build -ldflags="-H=windowsgui" -o digishop-tool.exe .
   ```
2. Chạy `digishop-tool.exe`, giao diện web local sẽ mở để bạn nhập danh sách link affiliate, danh sách link gói dịch vụ, cấu hình thời gian/chu kỳ và bấm **Lưu `.env`**.
3. Thu nhỏ ứng dụng xuống System Tray; tool sẽ tự chạy trong khung giờ `08:00` – `23:00`, nghỉ `1–2` phút giữa mỗi link affiliate và nghỉ `15–20` phút sau mỗi vòng lặp.