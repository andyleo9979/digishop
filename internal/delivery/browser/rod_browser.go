package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

type RodBrowser struct {
	browser  *rod.Browser
	tempDir  string
	headless bool
	cmd      *exec.Cmd
}

// CleanupOrphanedBrowsers kills leftover Chrome/Edge processes from previous
// runs whose command line carries the bot's temp profile marker
// ("autoclick-profile-"). It never touches the user's own browser, because
// only processes launched with the bot's --user-data-dir are selected.
// It also removes stale temp profile directories. Best effort: errors ignored.
func CleanupOrphanedBrowsers() {
	if runtime.GOOS != "windows" {
		return
	}
	probe, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		`Get-CimInstance Win32_Process -Filter "Name='chrome.exe' or Name='msedge.exe'" | Where-Object { $_.CommandLine -match 'autoclick-profile-' } | ForEach-Object { $_.ProcessId }`).Output()
	if err == nil {
		for _, line := range strings.Split(string(probe), "\n") {
			pid := strings.TrimSpace(line)
			if n, err := strconv.Atoi(pid); err == nil && n > 0 {
				_ = exec.Command("taskkill", "/F", "/PID", strconv.Itoa(n), "/T").Run()
			}
		}
	}
	// Remove stale temp profile dirs left by killed runs (best effort: a dir
	// still in use cannot be removed and is silently skipped).
	if entries, err := os.ReadDir(os.TempDir()); err == nil {
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), "autoclick-profile-") {
				_ = os.RemoveAll(filepath.Join(os.TempDir(), e.Name()))
			}
		}
	}
}

func NewRodBrowser(headless bool) (*RodBrowser, error) {
	// Use isolated per-session profile dir in TEMP to avoid lock-file conflicts
	userDataDir, err := os.MkdirTemp("", "autoclick-profile-*")
	if err != nil {
		return nil, fmt.Errorf("create temp profile dir: %w", err)
	}

	// Find browser binary (prefer Chrome on Windows for better CDP support)
	var browserBin string
	if runtime.GOOS == "windows" {
		chromePaths := []string{
			filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("LocalAppData"), "Microsoft", "Edge", "Application", "msedge.exe"),
		}
		for _, p := range chromePaths {
			if _, err := os.Stat(p); err == nil {
				browserBin = p
				fmt.Printf("Found browser: %s\n", browserBin)
				break
			}
		}
	}

	if browserBin == "" {
		return nil, fmt.Errorf("no supported browser found (Edge or Chrome required)")
	}

	// Launch browser directly with remote debugging port (bypass launcher/leakless)
	// Use a fixed port to avoid conflicts
	debugPort := findFreePort(9222, 9232)

	// Build browser args
	args := []string{
		fmt.Sprintf("--remote-debugging-port=%d", debugPort),
		fmt.Sprintf("--user-data-dir=%s", userDataDir),
		"--remote-debugging-address=127.0.0.1",
		"--disable-blink-features=AutomationControlled",
		"--disable-features=IsolateOrigins,site-per-process,TranslateUI",
		"--disable-site-isolation-trials",
		"--no-first-run",
		"--no-default-browser-check",
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--disable-gpu",
		"--disable-software-rasterizer",
		"--disable-extensions",
		"--disable-background-networking",
		"--disable-background-timer-throttling",
		"--disable-renderer-backgrounding",
	}
	if headless {
		args = append(args,
			"--headless=new",
			"--disable-gpu",
			"--no-sandbox",
			"--disable-dev-shm-usage",
			"--disable-software-rasterizer",
			"--window-size=1366,768",
			"--force-device-scale-factor=1",
		)
	}

	// Start browser process
	cmd := exec.Command(browserBin, args...)
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start browser process: %w", err)
	}

	// Wait for CDP to be ready and get WebSocket debugger URL
	ctrlURL := fmt.Sprintf("http://127.0.0.1:%d", debugPort)
	
	var wsURL string
	maxRetries := 30
	client := &http.Client{Timeout: 1 * time.Second}
	for i := 0; i < maxRetries; i++ {
		time.Sleep(500 * time.Millisecond)

		// Try to get WebSocket debugger URL from /json/version (with timeout to avoid blocking forever)
		resp, err := client.Get(ctrlURL + "/json/version")
		if err == nil {
			var versionInfo map[string]interface{}
			if json.NewDecoder(resp.Body).Decode(&versionInfo) == nil {
				resp.Body.Close()
				if webSocketURL, ok := versionInfo["webSocketDebuggerUrl"].(string); ok && webSocketURL != "" {
					wsURL = webSocketURL
					fmt.Printf("Found WebSocket URL: %s\n", wsURL)
					break
				}
			} else {
				resp.Body.Close()
			}
		}
	}

	if wsURL == "" {
		// Fallback - let Rod try to find it
		wsURL = ctrlURL
		fmt.Printf("Using fallback URL: %s\n", wsURL)
	}

	browser := rod.New().ControlURL(wsURL).Timeout(60 * time.Second)

	// Connect with retry
	for i := 0; i < 6; i++ {
		err = browser.Connect()
		if err == nil {
			fmt.Printf("CDP connected successfully on attempt %d\n", i+1)
			break
		}
		fmt.Printf("CDP connect attempt %d failed: %v, retrying...\n", i+1, err)
		time.Sleep(500 * time.Millisecond)
	}
	
	if err != nil {
		cmd.Process.Kill()
		return nil, fmt.Errorf("connect to browser via CDP after retries: %w", err)
	}

	return &RodBrowser{
		browser:  browser,
		tempDir:  userDataDir,
		headless: headless,
		cmd:      cmd,
	}, nil
}

func findFreePort(start, end int) int {
	for port := start; port < end; port++ {
		listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			listener.Close()
			return port
		}
	}
	return 9222 // fallback
}

func (b *RodBrowser) NewPage(ctx context.Context) (*rod.Page, error) {
	page, err := b.browser.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		return nil, fmt.Errorf("create page: %w", err)
	}

	_ = page.SetViewport(&proto.EmulationSetDeviceMetricsOverride{
		Width:  1366,
		Height: 768,
		Mobile: false,
	})

	return page, nil
}

func (b *RodBrowser) NavigateWithRetry(page *rod.Page, url string, maxRetries int) error {
	var lastErr error
	for i := 0; i <= maxRetries; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		err := page.Context(ctx).Navigate(url)
		cancel()

		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(i+1) * 2 * time.Second)
			continue
		}

		ctx2, cancel2 := context.WithTimeout(context.Background(), 60*time.Second)
		err = page.Context(ctx2).WaitLoad()
		cancel2()

		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(i+1) * 2 * time.Second)
			continue
		}
		return nil
	}
	return fmt.Errorf("navigate failed after %d retries: %w", maxRetries, lastErr)
}

func (b *RodBrowser) Close() {
	if b.browser != nil {
		b.browser.Close()
	}
	if b.cmd != nil && b.cmd.Process != nil {
		if runtime.GOOS == "windows" {
			_ = exec.Command("taskkill", "/F", "/T", "/PID", fmt.Sprintf("%d", b.cmd.Process.Pid)).Run()
		} else {
			_ = b.cmd.Process.Kill()
		}
	}
	if b.tempDir != "" {
		_ = os.RemoveAll(b.tempDir)
	}
}

func (b *RodBrowser) Browser() *rod.Browser {
	return b.browser
}