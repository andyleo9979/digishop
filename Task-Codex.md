# task-codex.md - Cho Codex: Review an toàn cho tool Autoclick

## Dự án: D:\PROJECT\Autoclick - Tool nhấn link affiliate

## Nhiệm vụ của bạn (Codex):
Bạn là chuyên gia Review & Bảo mật.

1. Đọc toàn bộ code trong D:\PROJECT\Autoclick
2. Review với mindset: "Tool này đang chạy, sửa có làm sập không? Có bị affiliate network ban tài khoản không?"
3. Checklist review BẮT BUỘC:
   - Có để lộ API key, token affiliate trong code không? Nếu có -> báo đỏ ngay
   - Có lưu proxy / tài khoản trong file .env không, hay hardcode trong code?
   - Có xử lý chống spam click quá nhanh không? Nếu click quá nhanh sẽ bị ban.
   - Có chạy song song quá nhiều luồng gây quá tải không?
   - Có ghi log đầy đủ để biết link nào đã click không?
   - Có dùng User-Agent thật hay dùng UA mặc định dễ bị detect là bot?
   - Có xử lý khi bị chặn captcha không?
4. Output:
   - Tạo .agents/output/codex-safety-review.md
   - Phân loại: 🔴 NGUY HIỂM (phải sửa ngay), 🟡 CẦN CHÚ Ý, 🟢 OK
   - KHÔNG tự sửa code, chỉ review và đề xuất
