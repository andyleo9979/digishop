//go:build windows
// +build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// autoRestartTaskName is the Windows Scheduled Task that revives the bot
// every 5 minutes if it is not running. The user controls this mechanism
// through configuration (Web UI checkbox, config.yaml auto_restart_task,
// or .env AUTO_RESTART_TASK).
const autoRestartTaskName = "AutoclickBot"

// ApplyAutoRestartTask syncs the Windows Scheduled Task with the user
// configuration:
//   - enabled=true  -> (re)register the task (idempotent, -Force)
//   - enabled=false -> remove the task if it exists, so the bot stays
//     stopped after the user kills or quits it
func ApplyAutoRestartTask(enabled bool) error {
	if enabled {
		return registerAutoRestartTask()
	}
	return removeAutoRestartTask()
}

func registerAutoRestartTask() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	exe, _ = filepath.Abs(exe)
	workDir := filepath.Dir(exe)

	// Same task definition as scripts/register-task.ps1:
	//   - repeat every 5 minutes, forever
	//   - MultipleInstances IgnoreNew + in-app single-instance mutex
	//     prevent double launches
	//   - ExecutionTimeLimit 0 = never kill the bot by time limit
	script := fmt.Sprintf(`$action = New-ScheduledTaskAction -Execute '%s' -WorkingDirectory '%s'
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 5) -RepetitionDuration (New-TimeSpan -Days 3650)
$settings = New-ScheduledTaskSettingsSet -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Seconds 0) -StartWhenAvailable
$principal = New-ScheduledTaskPrincipal -UserId "$env:USERDOMAIN\$env:USERNAME" -LogonType Interactive -RunLevel Highest
Register-ScheduledTask -TaskName '%s' -Action $action -Trigger $trigger -Settings $settings -Principal $principal -Force | Out-Null`,
		exe, workDir, autoRestartTaskName)

	cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("register scheduled task: %v: %s", err, string(out))
	}
	return nil
}

func removeAutoRestartTask() error {
	// Only spawn PowerShell when the task actually exists, so startups
	// with the feature disabled stay fast.
	script := fmt.Sprintf(`$t = Get-ScheduledTask -TaskName '%s' -ErrorAction SilentlyContinue
if ($t) { Unregister-ScheduledTask -TaskName '%s' -Confirm:$false }`,
		autoRestartTaskName, autoRestartTaskName)

	cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("remove scheduled task: %v: %s", err, string(out))
	}
	return nil
}
