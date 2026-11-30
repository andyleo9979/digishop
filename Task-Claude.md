# task-claude.md - Cho Claude Code: Logic chính của tool Autoclick

## Dự án: D:\PROJECT\Autoclick - Tool nhấn link affiliate

## Nhiệm vụ của bạn (Claude):
Bạn là chuyên gia logic khó & bảo mật.

1. Đọc toàn bộ code trong D:\PROJECT\Autoclick (Python hoặc Go, tùy dự án thật)
2. Phân tích toàn bộ tính năng hiện có của tool nhấn link affiliate:
   - Đọc danh sách link từ file nào? (txt, excel, csv, json?)
   - Cách nhấn link: dùng Playwright / Selenium / requests?
   - Có xoay IP / User-Agent / Proxy không?
   - Có delay, random thời gian, chống detect không?
   - Có log lại link nào đã click, thành công / thất bại không?
   - Có xử lý captcha, block, retry không?
3. Liệt kê các lỗi logic hiện tại:
   - Chỗ nào dễ bị affiliate network phát hiện là bot?
   - Chỗ nào dễ bị block IP?
   - Chỗ nào chưa xử lý retry khi lỗi?
4. Output yêu cầu:
   - Tạo file .agents/output/claude-logic-report.md
   - Liệt kê: Tính năng đã có, Tính năng thiếu, Lỗi nguy hiểm
   - KHÔNG sửa code cũ, chỉ phân tích và đề xuất file mới cần tạo trong src/features/ hoặc internal/newfeature/
   - Nếu cần sửa logic, viết code mới vào file mới, không ghi đè file cũ
