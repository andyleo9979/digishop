# Safety review: Autoclick affiliate tool

**Phạm vi:** static review toàn bộ mã nguồn Go/JS, cấu hình YAML/.env và tài liệu trong `D:\PROJECT\Autoclick`. Không chạy binary hay gửi bất kỳ request affiliate nào.

## Kết luận

**🔴 Không nên chạy tool này với tài khoản affiliate thật.** Tool tự động tạo chuỗi truy cập affiliate → trang sản phẩm, lặp vô hạn, đồng thời có mã mô phỏng chuột/cuộn trang và tham số làm giảm dấu vết automation. Đây là artificial/incentiveless traffic chứ không phải traffic do người dùng chủ động tạo ra. Không có thay đổi “delay lâu hơn” nào biến hành vi đó thành hợp lệ; chỉ affiliate network và điều khoản chương trình mới quyết định, nhưng rủi ro khóa/thu hồi hoa hồng là **rất cao**.

## 🔴 NGUY HIỂM — phải dừng/sửa ngay

### 1. Tự tạo click/visit affiliate có chủ đích

- `internal/usecase/click_campaign.go:164` khởi động vòng lặp campaign nền; vòng lặp chạy liên tục và lặp chu kỳ (`:427`).
- Mỗi URL affiliate được mở rồi chuyển tiếp sang một target ngẫu nhiên (`:481` và `:515`); bộ đếm click tăng sau mỗi navigation (`:494`, `:529`).
- Cấu hình đang được dùng trong `configs/config.yaml:41-51` chỉ nghỉ 2–5 giây giữa link, 30–60 giây giữa chu kỳ, `headless: true`, `autostart: true`. `bin/config.yaml:44-54` cũng headless/autostart và chu kỳ rất ngắn.
- Một vòng có 7 affiliate trong `configs/config.yaml`; với cấu hình này, tool có thể sinh nhiều trăm navigation được ghi là click mỗi giờ. Không có quota theo ngày/giờ/IP/tài khoản, giới hạn tổng click, hay circuit breaker.

**Rủi ro:** rất cao bị network đánh dấu invalid traffic, khóa affiliate, từ chối/thu hồi commission; có thể làm ảnh hưởng uy tín IP/tài khoản. **Khuyến nghị:** tắt `autostart`, không chạy campaign và chỉ dùng nguồn traffic được network cho phép, có sự đồng ý thực của người dùng.

### 2. Có hành vi automation/né nhận diện thay vì traffic hợp lệ

- `internal/delivery/browser/rod_browser.go:66` truyền `--disable-blink-features=AutomationControlled`; `:80-88` có chế độ `--headless=new`.
- `internal/delivery/browser/interactor.go` mô phỏng đường đi chuột Bezier, scroll, pause ngẫu nhiên; `click_campaign.go:509` và `:539` gọi mô phỏng này.
- Browser dùng profile tạm mới mỗi session (`rod_browser.go:64`), viewport cố định 1366×768 và headless trong cấu hình.

**Rủi ro:** các dấu hiệu này làm hành vi giống bot hơn và thể hiện mục đích tạo traffic nhân tạo. Không khuyến nghị thêm kỹ thuật né phát hiện. **Khuyến nghị:** bỏ cơ chế auto-click/synthetic interaction; nếu mục tiêu là QA, dùng môi trường staging/link test được network cho phép và không gắn tracking/commission thật.

### 3. Không phát hiện CAPTCHA/chặn và vẫn ghi nhận “click”

- Không tìm thấy xử lý CAPTCHA/challenge, HTTP 403/429 hoặc trang block trong source.
- Sau navigation thành công ở mức browser, code tăng `TotalClicks` (`click_campaign.go:494`, `:529`) trước khi xác nhận trang là nội dung hợp lệ hoặc click tracking được affiliate network chấp nhận.
- Retry tối đa 3 lần (`click_campaign.go:481`, `:558-585`) có thể biến một link lỗi/challenge thành nhiều request liên tiếp.

**Rủi ro:** traffic bị chặn vẫn tiếp tục, làm tín hiệu bất thường nặng hơn; dashboard có thể báo click thành công giả. **Khuyến nghị:** không retry để tạo thêm traffic; dừng hẳn khi phát hiện challenge/block và yêu cầu người vận hành xử lý theo quy định của network.

## 🟡 CẦN CHÚ Ý

### Secrets, `.env`, proxy và dữ liệu nhạy cảm

- Đã kiểm tra `.env`, `bin/.env` và hai file `.env.example`: chỉ có URLs, timing, browser, logging và Web UI; không thấy trường API key, affiliate token, password, account hoặc proxy.
- Không thấy hard-code API key/token/password/proxy trong mã nguồn đã review.
- Tuy nhiên `pkg/config/config.go:168` in **toàn bộ raw `.env`** ra stdout; `:173`, `:177`, `:187` cũng log biến môi trường/affiliate URLs. Nếu sau này thêm credential vào `.env`, chúng sẽ bị lộ vào console/log/CI output.
- URLs affiliate/target đang nằm plaintext trong YAML/.env, được trả qua Web UI `/api/config` (`cmd/autoclick/main.go:768-872`) và ghi vào log/state. Đây không phải token đã phát hiện, nhưng vẫn là dữ liệu cần kiểm soát truy cập.

**Khuyến nghị:** tuyệt đối không đưa secret vào các file/log hiện tại; xóa debug dump trước khi phát hành; đưa cấu hình và log vào quyền truy cập tối thiểu. Không ghi giá trị bí mật vào UI, state hay log.

### User-Agent và fingerprint

- Không có code đặt `User-Agent` tùy biến. Non-headless sẽ dùng UA của Chrome/Edge cài trên máy; headless dùng dấu hiệu headless mặc định của browser.
- Không có nghĩa là traffic “thật”: profile mới mỗi lượt, headless, CDP remote debugging, viewport cố định và interaction tổng hợp là fingerprint bất thường.

**Khuyến nghị:** không cố giả/che fingerprint để qua kiểm tra affiliate. Chỉ tạo referral từ các kênh đã được phê duyệt và người dùng thật.

### Song song, lỗi và logging

- **🟢 Không thấy xử lý nhiều worker song song:** campaign chỉ gọi một `go c.runLoop(...)` (`click_campaign.go:164`) và xử lý từng affiliate lần lượt. Vì vậy không có burst do concurrent worker trong code hiện tại.
- Nhưng code tiếp tục sau hầu hết lỗi (`processAffiliate` nuốt lỗi), không tăng `TotalErrors` tại nơi navigation thất bại, và không có ngưỡng tự dừng. Retry làm tăng request.
- **🟢 Có log cơ bản:** mở affiliate/target và `SUCCESS` được ghi (`click_campaign.go:475-478`, `:513-515`, `:547-548`); state lưu URL hiện hành, số cycle, số click và last update.
- **🟡 Log không đủ để kiểm toán compliance:** không có event ID/network request ID, HTTP status/final redirect, lý do fail, CAPTCHA/block, hoặc phân biệt "navigation local" với "tracking click được network chấp nhận". Log URL affiliate có thể lộ tracking identifier.

### Web UI không có xác thực và bind mọi interface

- `cmd/autoclick/main.go:973` bind `:<port>`, không dùng `web_ui.host` dù YAML đặt `127.0.0.1`. Các endpoint start/pause/stop/config không có authentication (`:768-928`).

**Rủi ro:** một máy/thiết bị khác cùng mạng có thể xem links/logs hoặc điều khiển campaign nếu firewall cho phép. **Khuyến nghị:** bind chính xác `127.0.0.1`, thêm xác thực/CSRF nếu cần remote access, và không mở port công khai.

## 🟢 OK / điểm tích cực có điều kiện

- Không phát hiện API key, token affiliate, mật khẩu, tài khoản hoặc proxy hard-code trong scope review.
- `.env` được hỗ trợ thay vì hard-code; chỉ an toàn khi không dump nội dung như hiện tại.
- Có stop/pause, scheduler, cleanup browser profile và log rotation.
- Không có worker song song trong luồng campaign hiện tại.

Các điểm trên **không giảm** rủi ro cốt lõi của artificial affiliate traffic.

## Quyết định vận hành

1. **Dừng tool với link affiliate production và tắt autostart ngay.**
2. Xác nhận bằng văn bản với affiliate network liệu automated navigation, synthetic interaction và self-generated referral có được phép hay không. Nếu không có chấp thuận rõ ràng, coi là không được phép.
3. Nếu mục tiêu là kiểm thử kỹ thuật, chuyển sang staging/test tracking không trả commission, với tần suất giới hạn và owner/network phê duyệt.
4. Trước bất kỳ phát hành nào, xử lý các vấn đề secret logging và Web UI exposed ở trên. Không triển khai thêm kỹ thuật né bot/CAPTCHA/fingerprint.

## Verification note

Đã thực hiện static review; không chạy binary hoặc live browser để tránh phát sinh traffic. `go test ./...` ban đầu bị chặn bởi quyền cache Go mặc định; thử lại với cache workspace không trả kết quả test rõ ràng từ wrapper, nên report này không khẳng định build/runtime pass.
