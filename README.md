# Affiliate Click Bot

Công cụ tự động hóa click affiliate cho Digishop VNPT. Chạy ngầm trong System Tray, tuân thủ khung giờ 08:00-23:00, mô phỏng hành vi người thật.

## ✨ Tính năng

- 🎯 **Click affiliate tự động**: Mở link affiliate → chờ load → cuộn/rê chuột ngẫu nhiên → click random 1 link sản phẩm
- ⏰ **Lịch trình thông minh**: Chạy 08:00-23:00 hàng ngày, nghỉ 1-2 phút giữa các link, nghỉ 15-20 phút sau 1 vòng
- 🖱 **Mô phỏng người thật**: Đường cong Bezier cho chuột, cuộn momentum, delay phân phối Gaussian
- 📦 **System Tray**: Thu nhỏ vào khay hệ thống, menu chuột phải điều khiển
- 🌐 **Web UI**: Giao diện web realtime tại `http://localhost:8080` để cấu hình & xem log
- 💾 **State persistence**: Tự lưu tiến trình, resume khi restart
- 🚀 **Auto-start**: Tự chạy khi khởi động Windows
- 📊 **Thống kê realtime**: Click hôm nay, lỗi, vòng lặp, uptime

## 🚀 Cài đặt nhanh

### Yêu cầu
- Windows 10/11
- Go 1.23+ (chỉ cần để build, binary chạy độc lập)

### Build từ source
```bash
# Clone repo
git clone <repo-url>
cd autoclick

# Cài dependencies
make install-deps

# Build production (không có console)
make build

# Chạy
./bin/autoclick.exe
```

### Hoặc tải binary release
Tải `autoclick.exe` từ [Releases](../../releases) và chạy trực tiếp.

## ⚙️ Cấu hình

### File cấu hình chính: `configs/config.yaml`
```yaml
affiliate_urls:
  - "https://digishop.vnpt.vn/seller/31dd1631"
  - "https://digishop.vnpt.vn/seller/55043339"

target_urls:
  - "https://digishop.vnpt.vn/internet-tv/home-sanh-2/4126"
  - "https://digishop.vnpt.vn/internet-tv/home-dinh/4282"

schedule:
  active_start_hour: 8
  active_end_hour: 23

timing:
  affiliate_wait_min_sec: 5
  affiliate_wait_max_sec: 6
  between_link_min_sec: 60
  between_link_max_sec: 120
  cycle_cooldown_min_sec: 900
  cycle_cooldown_max_sec: 1200
```

### Override bằng `.env` (ưu tiên hơn config.yaml)
```bash
cp configs/.env.example .env
# Chỉnh sửa .env
```

### Web UI
Mở trình duyệt tại `http://localhost:8080` để:
- Thêm/sửa/xóa link affiliate & sản phẩm
- Cấu hình thời gian chờ, khung giờ chạy
- Xem log realtime
- Điều khiển Start/Pause/Stop

## 📖 Hướng dẫn sử dụng

1. **Chạy lần đầu**: Double-click `autoclick.exe` hoặc chạy từ terminal
2. **Cấu hình**: Mở Web UI tại `http://localhost:8080`, nhập link affiliate & sản phẩm, bấm **Lưu .env**
3. **Khởi động**: Bấm **▶ Bắt đầu** trên Web UI hoặc menu System Tray
4. **Theo dõi**: Xem log realtime trên Web UI hoặc menu Tray
5. **Thu nhỏ**: Bấm **📦 Thu nhỏ Tray** - tool chạy ngầm
6. **Tự động**: Tool sẽ tự chạy 08:00-23:00 hàng ngày

## 🎮 Điều khiển

| Hành động | Web UI | System Tray | CLI |
|-----------|--------|-------------|-----|
| Bắt đầu | ▶ Bắt đầu | ▶ Bắt đầu | - |
| Tạm dừng | ⏸ Tạm dừng | ⏸ Tạm dừng | - |
| Dừng | ⏹ Dừng | ⏹ Dừng | - |
| Chạy 1 lượt | 🔁 Chạy 1 lượt | - | - |
| Cài đặt | ⚙ Tab Cài đặt | ⚙ Cài đặt | - |
| Xem log | 📋 Log realtime | 📋 Xem Log | - |
| Thu nhỏ | 📦 Thu nhỏ Tray | - | --minimized |

## 🏗️ Kiến trúc

```
autoclick/
├── cmd/autoclick/main.go       # Entry point, Fyne app, Web server
├── internal/
│   ├── domain/                 # Entities: AffiliateLink, ProductLink, RuntimeState
│   ├── usecase/                # Business logic: ClickCampaign, Scheduler, HumanBehavior
│   └── delivery/
│       ├── browser/            # Rod browser wrapper, HumanBehavior interactor
│       └── systray/            # Fyne System Tray app
├── pkg/
│   ├── config/                 # YAML + .env config loader
│   ├── logger/                 # Zerolog structured logging
│   └── utils/                  # Random, Bezier, Gaussian helpers
├── web/                        # Embedded Web UI (HTML/CSS/JS)
├── configs/                    # Config files
└── data/                       # Runtime state (auto-created)
```

## 🛠️ Development

```bash
# Chạy dev mode (có console log)
make run-dev

# Test
make test

# Format & vet
make fmt vet

# Tạo release
make release
```

## 📝 Log

Log được ghi ra:
- Console (khi chạy dev mode)
- File: `./logs/autoclick.log` (xoay vòng 10MB, giữ 30 ngày)
- Web UI: Realtime qua WebSocket

## ⚠️ Lưu ý

- Tool sử dụng **go-rod** điều khiển Chrome/Chromium thật
- Mỗi session tạo **profile tạm** riêng → tránh tracking, cookie collision
- Không lưu credential, chỉ xử lý URL công khai
- Chạy single-threaded, 1 browser instance tại 1 thời điểm
- RAM ~100-150MB, CPU <5% khi idle

## 🐛 Troubleshooting

**Lỗi "browser not found"**
```bash
# Cài Chrome/Chromium nếu chưa có
winget install Google.Chrome
```

**Web UI không mở được**
- Kiểm tra port 8080 không bị chiếm
- Firewall cho phép localhost:8080

**Auto-start không hoạt động**
- Chạy terminal as Administrator
- `make install-autostart`

## 📄 License

MIT License - Tự do sử dụng, sửa đổi, phân phối.

## 🤝 Contributing

PRs welcome! Vui lòng:
1. Fork repo
2. Tạo feature branch
3. Commit changes
4. Tạo Pull Request