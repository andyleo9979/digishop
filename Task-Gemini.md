# task-gemini.md - Cho Gemini CLI: Test & Docs cho tool Autoclick

## Dự án: D:\PROJECT\Autoclick

## Nhiệm vụ của bạn (Gemini):
Bạn là chuyên gia Test + Docs.

1. Đọc toàn bộ code trong D:\PROJECT\Autoclick và file plan.md của opencode
2. Viết test cho toàn bộ tính năng nhấn link affiliate:
   - Test đọc danh sách link: file rỗng, file sai format, link lỗi
   - Test click link: mô phỏng click thành công / thất bại / timeout
   - Test xoay proxy / User-Agent có hoạt động không
   - Test log: có ghi đúng log không
   - Test chống click trùng link 2 lần
3. Tạo test:
   - Nếu Python: tạo tests/test_autoclick.py dùng pytest
   - Nếu Go: tạo *_test.go dùng go test
4. Viết docs:
   - Tạo README-AUTOCLICK.md: Cách chạy tool, cách thêm link mới, cách xem log
   - Tạo PERSONAL_NOTES.md: Sau 3 tháng quên thì đọc cái này để chạy lại
5. Output:
   - tests/ và docs/
   - KHÔNG sửa logic chính, chỉ viết test và docs
