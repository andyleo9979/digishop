# build_package.ps1
# Build Autoclick into a single GUI executable and create a batch file for systray.

# 1️⃣ Verify Go is installed
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Error "Go is not installed. Install Go 1.23+ and retry."
    exit 1
}

# 2️⃣ Clean previous output
Remove-Item -Recurse -Force .\bin -ErrorAction SilentlyContinue

# 3️⃣ Build GUI executable (subsystem windowsgui) with size optimizations
go build -trimpath -ldflags="-H windowsgui -s -w" -o .\bin\autoclick.exe .\cmd\autoclick
if ($LASTEXITCODE -ne 0) {
    Write-Error "Build failed."
    exit $LASTEXITCODE
}

# 4️⃣ Create batch file to launch exe without console (systray works)
$bat = @"
@echo off
rem === Run Autoclick with systray (no console window) ===
pushd "%~dp0"
start "" "%~dp0autoclick.exe"
popd
exit
"@
$batPath = Join-Path -Path ".\bin" -ChildPath "run_autoclick.bat"
Set-Content -Path $batPath -Value $bat -Encoding ASCII

# 5️⃣ Write short README for end users
@"
# Autoclick – Single‑File Build (GUI)

- Config files are embedded and extracted at runtime.
- Requires Chrome or Edge installed on the target machine.
- Double‑click **run_autoclick.bat** to start (systray icon will appear).
- Logs are saved to `logs\autoclick.log` next to the exe.
"@ | Set-Content -Path ".\bin\README.txt" -Encoding UTF8

Write-Host "✅ Build complete. Check the \bin folder for autoclick.exe, run_autoclick.bat and README.txt"
