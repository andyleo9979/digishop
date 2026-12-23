// Affiliate Click Bot - Web UI Controller

let ws = null;
let reconnectAttempts = 0;
const maxReconnectAttempts = 10;

document.addEventListener('DOMContentLoaded', () => {
    initTabs();
    loadConfig();
    startStatsPolling();
    startLogsPolling();
});

function initTabs() {
    document.querySelectorAll('.tab-btn').forEach(btn => {
        btn.addEventListener('click', () => {
            document.querySelectorAll('.tab-btn').forEach(b => b.classList.remove('active'));
            document.querySelectorAll('.tab-pane').forEach(p => p.classList.remove('active'));
            
            btn.classList.add('active');
            document.getElementById(`tab-${btn.dataset.tab}`).classList.add('active');
        });
    });
}

function loadConfig() {
    fetch('/api/config')
        .then(res => res.json())
        .then(cfg => {
            populateForm(cfg);
            updateStats(cfg);
        })
        .catch(err => console.error('Failed to load config:', err));
}

function populateForm(cfg) {
    // Affiliate URLs
    document.getElementById('affiliateUrls').value = (cfg.affiliate_urls || []).join(', ');
    updateUrlCount('affiliateUrls', 'affiliateCount');
    
    // Target URLs
    document.getElementById('targetUrls').value = (cfg.target_urls || []).join(', ');
    updateUrlCount('targetUrls', 'targetCount');
    
    // Deduplicate
    document.getElementById('deduplicateTargets').checked = cfg.deduplicate_targets || false;
    
    // Schedule
    document.getElementById('activeStartHour').value = cfg.active_start_hour || 8;
    document.getElementById('activeStartMin').value = cfg.active_start_min || 0;
    document.getElementById('activeEndHour').value = cfg.active_end_hour || 23;
    document.getElementById('activeEndMin').value = cfg.active_end_min || 0;
    
    // Timing
    document.getElementById('affiliateWaitMin').value = cfg.affiliate_wait_min_sec || 5;
    document.getElementById('affiliateWaitMax').value = cfg.affiliate_wait_max_sec || 6;
    document.getElementById('actionStepsMin').value = cfg.action_steps_min || 3;
    document.getElementById('actionStepsMax').value = cfg.action_steps_max || 6;
    document.getElementById('targetWaitMin').value = cfg.target_wait_min_sec || 5;
    document.getElementById('targetWaitMax').value = cfg.target_wait_max_sec || 5;
    document.getElementById('betweenLinkMin').value = cfg.between_link_min_sec || 60;
    document.getElementById('betweenLinkMax').value = cfg.between_link_max_sec || 120;
    document.getElementById('cycleCooldownMin').value = cfg.cycle_cooldown_min_sec || 900;
    document.getElementById('cycleCooldownMax').value = cfg.cycle_cooldown_max_sec || 1200;
    
    // Browser
    document.getElementById('headless').checked = cfg.headless || false;
    document.getElementById('userDataDir').value = cfg.user_data_dir || './browser_profile';
    document.getElementById('viewportWidth').value = cfg.viewport_width || 1366;
    document.getElementById('viewportHeight').value = cfg.viewport_height || 768;
    
    // Advanced
    document.getElementById('autostart').checked = cfg.autostart || false;
    document.getElementById('autoRestartTask').checked = cfg.auto_restart_task || false;
    document.getElementById('deviceId').value = cfg.device_id || '';
    document.getElementById('logLevel').value = cfg.log_level || 'info';
    document.getElementById('webUiPort').value = cfg.web_ui_port || 8080;
}

function updateUrlCount(textareaId, countId) {
    const textarea = document.getElementById(textareaId);
    const urls = textarea.value.split(',').map(u => u.trim()).filter(u => u.length > 0);
    document.getElementById(countId).textContent = `${urls.length} link`;
    
    // Check duplicates for target URLs
    if (textareaId === 'targetUrls') {
        const seen = new Set();
        let duplicates = 0;
        urls.forEach(u => {
            if (seen.has(u)) duplicates++;
            seen.add(u);
        });
        const dupEl = document.getElementById('duplicateCount');
        if (duplicates > 0) {
            dupEl.textContent = `${duplicates} trùng lặp`;
            dupEl.style.display = 'inline-block';
        } else {
            dupEl.style.display = 'none';
        }
    }
}

function normalizeUrls(textareaId) {
    const textarea = document.getElementById(textareaId);
    const urls = textarea.value.split(',').map(u => u.trim()).filter(u => u.length > 0);
    textarea.value = urls.join(', ');
    updateUrlCount(textareaId, textareaId === 'affiliateUrls' ? 'affiliateCount' : 'targetCount');
}

function saveEnv() {
    const cfg = collectFormData();
    
    fetch('/api/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(cfg)
    })
    .then(res => res.json())
    .then(result => {
        if (result.success) {
            addLog('✅ Đã lưu cấu hình vào .env', 'success');
        } else {
            addLog('❌ Lỗi lưu config: ' + result.error, 'error');
        }
    })
    .catch(err => {
        addLog('❌ Lỗi kết nối: ' + err.message, 'error');
    });
}

function collectFormData() {
    const parseUrls = (id) => {
        return document.getElementById(id).value
            .split(',')
            .map(u => u.trim())
            .filter(u => u.length > 0);
    };
    
    return {
        affiliate_urls: parseUrls('affiliateUrls'),
        target_urls: parseUrls('targetUrls'),
        deduplicate_targets: document.getElementById('deduplicateTargets').checked,
        active_start_hour: parseInt(document.getElementById('activeStartHour').value) || 8,
        active_start_min: parseInt(document.getElementById('activeStartMin').value) || 0,
        active_end_hour: parseInt(document.getElementById('activeEndHour').value) || 23,
        active_end_min: parseInt(document.getElementById('activeEndMin').value) || 0,
        affiliate_wait_min_sec: parseInt(document.getElementById('affiliateWaitMin').value) || 5,
        affiliate_wait_max_sec: parseInt(document.getElementById('affiliateWaitMax').value) || 6,
        action_steps_min: parseInt(document.getElementById('actionStepsMin').value) || 3,
        action_steps_max: parseInt(document.getElementById('actionStepsMax').value) || 6,
        target_wait_min_sec: parseInt(document.getElementById('targetWaitMin').value) || 5,
        target_wait_max_sec: parseInt(document.getElementById('targetWaitMax').value) || 5,
        between_link_min_sec: parseInt(document.getElementById('betweenLinkMin').value) || 60,
        between_link_max_sec: parseInt(document.getElementById('betweenLinkMax').value) || 120,
        cycle_cooldown_min_sec: parseInt(document.getElementById('cycleCooldownMin').value) || 900,
        cycle_cooldown_max_sec: parseInt(document.getElementById('cycleCooldownMax').value) || 1200,
        headless: document.getElementById('headless').checked,
        user_data_dir: document.getElementById('userDataDir').value || './browser_profile',
        viewport_width: parseInt(document.getElementById('viewportWidth').value) || 1366,
        viewport_height: parseInt(document.getElementById('viewportHeight').value) || 768,
        autostart: document.getElementById('autostart').checked,
        auto_restart_task: document.getElementById('autoRestartTask').checked,
        device_id: document.getElementById('deviceId').value.trim(),
        log_level: document.getElementById('logLevel').value,
        web_ui_port: parseInt(document.getElementById('webUiPort').value) || 8080,
    };
}

function startCampaign() {
    fetch('/api/start', { method: 'POST' })
        .then(res => res.json())
        .then(result => {
            if (result.success) {
                updateButtons(true);
                addLog('▶ Đã bắt đầu chiến dịch', 'success');
            } else {
                addLog('❌ Lỗi: ' + result.error, 'error');
            }
        });
}

function pauseCampaign() {
    fetch('/api/pause', { method: 'POST' })
        .then(res => res.json())
        .then(result => {
            if (result.success) {
                updateButtons(false, true);
                addLog('⏸ Đã tạm dừng chiến dịch', 'warning');
            }
        });
}

function stopCampaign() {
    fetch('/api/stop', { method: 'POST' })
        .then(res => res.json())
        .then(result => {
            if (result.success) {
                updateButtons(false);
                addLog('⏹ Đã dừng chiến dịch', 'info');
            }
        });
}

function runOnce() {
    fetch('/api/run_once', { method: 'POST' })
        .then(res => res.json())
        .then(result => {
            if (result.success) {
                addLog('🔁 Đang chạy 1 lượt...', 'info');
            } else {
                addLog('❌ Lỗi: ' + result.error, 'error');
            }
        });
}

function toggleTray() {
    fetch('/api/tray', { method: 'POST' })
        .then(res => res.json())
        .then(result => {
            if (result.success) {
                addLog(result.minimized ? '📦 Đã thu nhỏ vào System Tray' : '📦 Đã mở lại cửa sổ', 'info');
            }
        });
}

function updateButtons(running, paused = false) {
    const btnStart = document.getElementById('btnStart');
    const btnPause = document.getElementById('btnPause');
    const btnStop = document.getElementById('btnStop');
    
    if (running) {
        btnStart.disabled = true;
        btnPause.disabled = false;
        btnStop.disabled = false;
        btnPause.textContent = paused ? '▶ Tiếp tục' : '⏸ Tạm dừng';
    } else {
        btnStart.disabled = false;
        btnPause.disabled = true;
        btnStop.disabled = true;
        btnPause.textContent = '⏸ Tạm dừng';
    }
}

// WebSocket disabled - using polling instead (stats every 5s, logs every 2s)
// function connectWebSocket() { ... }

// WebSocket handler disabled - using polling instead
// function handleWebSocketMessage(msg) { ... }

function updateStatusBadge(status) {
    const badge = document.getElementById('statusBadge');
    badge.className = 'status-badge ' + status;
    const labels = {
        'running': 'Đang chạy',
        'paused': 'Tạm dừng',
        'stopped': 'Đã dừng',
        'waiting': 'Đang chờ',
        'waiting_schedule': 'Ngoài khung giờ',
        'error': 'Lỗi'
    };
    badge.textContent = labels[status] || status;
}

function addLog(message, level = 'info') {
    const logBox = document.getElementById('logBox');
    const entry = document.createElement('div');
    entry.className = `log-entry ${level}`;
    
    const now = new Date();
    const timestamp = now.toLocaleTimeString('vi-VN', { hour12: false });
    
    entry.innerHTML = `
        <span class="log-timestamp">[${timestamp}]</span>
        <span>${escapeHtml(message)}</span>
    `;
    
    logBox.appendChild(entry);
    logBox.scrollTop = logBox.scrollHeight;
    
    // Limit log entries
    while (logBox.children.length > 500) {
        logBox.removeChild(logBox.firstChild);
    }
}

function clearLog() {
    document.getElementById('logBox').innerHTML = '';
}

function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

function updateStats(cfg) {
    document.getElementById('affiliateCount').textContent = `${(cfg.affiliate_urls || []).length} link`;
    document.getElementById('targetCount').textContent = `${(cfg.target_urls || []).length} link`;
}

function updateStatsDisplay(stats) {
    const deviceEl = document.getElementById('statDevice');
    if (deviceEl) {
        deviceEl.textContent = stats.device_id || stats.hostname || '--';
    }
    document.getElementById('statClicks').textContent = stats.total_clicks || 0;
    document.getElementById('statErrors').textContent = stats.total_errors || 0;
    document.getElementById('statCycle').textContent = stats.cycle_count || 0;
    
    if (stats.uptime) {
        document.getElementById('statUptime').textContent = formatDuration(stats.uptime);
    }
    
    if (stats.next_action_at) {
        const next = new Date(stats.next_action_at);
        document.getElementById('statNextAction').textContent = next.toLocaleTimeString('vi-VN', { hour12: false });
    }
}

function formatDuration(ms) {
    const seconds = Math.floor(ms / 1000);
    const h = Math.floor(seconds / 3600).toString().padStart(2, '0');
    const m = Math.floor((seconds % 3600) / 60).toString().padStart(2, '0');
    const s = (seconds % 60).toString().padStart(2, '0');
    return `${h}:${m}:${s}`;
}

function refreshStats() {
    fetch('/api/stats')
        .then(res => res.json())
        .then(stats => updateStatsDisplay(stats))
        .catch(() => {});
}

function startStatsPolling() {
    refreshStats();
    setInterval(refreshStats, 5000);
}

function startLogsPolling() {
    setInterval(() => {
        fetch('/api/logs?limit=200')
            .then(res => res.json())
            .then(data => renderLogs(data.logs || []))
            .catch(() => {});
    }, 2000);
}

function renderLogs(logs) {
    const logBox = document.getElementById('logBox');
    if (!logBox) return;
    
    // Only update if there are new logs
    if (logs.length === 0) return;
    
    // Build HTML for logs
    const logHtml = logs.map(entry => {
        const levelClass = entry.level.toLowerCase();
        return `<div class="log-entry log-${levelClass}">[${entry.time}] <span class="log-level">${entry.level}</span> ${escapeHtml(entry.message)}</div>`;
    }).join('');
    
    logBox.innerHTML = logHtml;
    logBox.scrollTop = logBox.scrollHeight;
}

function clearLog() {
    const logBox = document.getElementById('logBox');
    if (logBox) {
        logBox.innerHTML = '';
    }
}

function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

// Auto-update URL counts on input
document.getElementById('affiliateUrls').addEventListener('input', () => updateUrlCount('affiliateUrls', 'affiliateCount'));
document.getElementById('targetUrls').addEventListener('input', () => updateUrlCount('targetUrls', 'targetCount'));