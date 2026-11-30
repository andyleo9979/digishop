# run-opencode-team-v2.ps1 - Nhớ thư mục dự án lần trước
# Lần đầu chọn D:\PROJECT\Autoclick, lần sau bấm Enter là dùng lại luôn

$lastProjectFile = "$env:USERPROFILE\.opencode-team-last-project.txt"

Write-Host "==============================================" -ForegroundColor Cyan
Write-Host "  OPENCODE TEAM v2 - NHỚ DỰ ÁN LẦN TRƯỚC" -ForegroundColor Cyan
Write-Host "==============================================" -ForegroundColor Cyan
Write-Host ""

# 1. Đọc thư mục lần trước nếu có
$lastProject = ""
if (Test-Path $lastProjectFile) {
    $lastProject = Get-Content $lastProjectFile -Raw
    $lastProject = $lastProject.Trim()
}

if (-not [string]::IsNullOrWhiteSpace($lastProject)) {
    Write-Host "Lần trước bạn làm dự án: $lastProject" -ForegroundColor Yellow
    Write-Host "Bấm Enter để dùng lại, hoặc gõ N để chọn dự án khác" -ForegroundColor Gray
    $choice = Read-Host "Dùng lại thư mục này? (Enter = Dùng lại / N = Chọn mới)"
    if ($choice -eq "N" -or $choice -eq "n") {
        $lastProject = ""
    } else {
        $projectPath = $lastProject
    }
}

# Nếu chưa có hoặc chọn mới thì hiện hộp chọn thư mục
if ([string]::IsNullOrWhiteSpace($lastProject) -or [string]::IsNullOrWhiteSpace($projectPath)) {
    Add-Type -AssemblyName System.Windows.Forms
    $folderDialog = New-Object System.Windows.Forms.FolderBrowserDialog
    $folderDialog.Description = "Chọn thư mục dự án (VD: D:\PROJECT\Autoclick)"
    $folderDialog.SelectedPath = "D:\PROJECT"
    if ($folderDialog.ShowDialog() -eq "OK") {
        $projectPath = $folderDialog.SelectedPath
    } else {
        $projectPath = Read-Host "Nhập đường dẫn dự án (VD: D:\PROJECT\Autoclick)"
    }
}

# Lưu lại thư mục vừa chọn để lần sau dùng
Set-Content -Path $lastProjectFile -Value $projectPath -Encoding UTF8
Write-Host "Dự án đang làm: $projectPath (Đã lưu để lần sau dùng lại)" -ForegroundColor Green
Write-Host ""

# 2. Khai báo key cho từng cửa sổ
Write-Host "--- KHAI BÁO KEY (Để trống nếu không dùng cửa sổ đó) ---" -ForegroundColor Yellow
$key1 = Read-Host "Key cửa sổ 1 - TỔNG CHỈ HUY (plan.md)"
$key2 = Read-Host "Key cửa sổ 2 - LOGIC (task-claude.md)"
$key3 = Read-Host "Key cửa sổ 3 - TEST (task-gemini.md)"
$key4 = Read-Host "Key cửa sổ 4 - REVIEW (task-codex.md, Enter để bỏ qua)"

Write-Host ""
Write-Host "Đang mở các cửa sổ..." -ForegroundColor Green

function Start-OpencodeWindow {
    param($title, $key, $prompt)
    if ([string]::IsNullOrWhiteSpace($key)) { return }
    $envLine = ""
    if ($key -like "sk-or-v1-*") { $envLine = "`$env:OPENROUTER_API_KEY='$key';" }
    elseif ($key -like "sk-ant-*") { $envLine = "`$env:ANTHROPIC_API_KEY='$key';" }
    elseif ($key -like "AIza*") { $envLine = "`$env:GEMINI_API_KEY='$key';" }
    elseif ($key -like "sk-*") { $envLine = "`$env:OPENAI_API_KEY='$key';" }
    else { $envLine = "`$env:OPENROUTER_API_KEY='$key';" }
    $cmd = "$envLine cd '$projectPath'; `$Host.UI.RawUI.WindowTitle = '$title'; Write-Host '=== $title ===' -ForegroundColor Cyan; Write-Host 'Dự án: $projectPath' -ForegroundColor Green; Write-Host 'Task: $prompt' -ForegroundColor Yellow; Write-Host ''; opencode"
    Start-Process powershell -ArgumentList "-NoExit", "-Command", $cmd
}

Start-OpencodeWindow -title "1-OPENCODE-TONG-CHI-HUY" -key $key1 -prompt "Phân tích dự án, tạo plan.md"
Start-OpencodeWindow -title "2-OPENCODE-LOGIC" -key $key2 -prompt "Đọc task-claude.md, làm logic"
Start-OpencodeWindow -title "3-OPENCODE-TEST" -key $key3 -prompt "Đọc task-gemini.md, làm test"
Start-OpencodeWindow -title "4-OPENCODE-REVIEW" -key $key4 -prompt "Đọc task-codex.md, review"

Write-Host ""
Write-Host "Đã mở xong! Lần sau chạy lại file này, bấm Enter là nó tự dùng lại $projectPath" -ForegroundColor Green
Write-Host "Nhấn Enter để thoát..." -ForegroundColor Gray
Read-Host
