# Registers a Windows Scheduled Task that auto-restarts the Autoclick bot
# every 5 minutes if it is not already running (immune to shell job kills).
# Run once as Administrator:
#   powershell -ExecutionPolicy Bypass -File scripts\register-task.ps1

$exe = 'D:\PROJECT\Autoclick\bin\autoclick.exe'
$workdir = 'D:\PROJECT\Autoclick\bin'

$action = New-ScheduledTaskAction -Execute $exe -WorkingDirectory $workdir
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date) -RepetitionInterval (New-TimeSpan -Minutes 5) -RepetitionDuration (New-TimeSpan -Days 3650)
$settings = New-ScheduledTaskSettingsSet -MultipleInstances IgnoreNew `
    -ExecutionTimeLimit (New-TimeSpan -Seconds 0) `
    -StartWhenAvailable
$principal = New-ScheduledTaskPrincipal -UserId 'DUYTHANH-VNPT-H\Administrator' -LogonType Interactive -RunLevel Highest

Register-ScheduledTask -TaskName 'AutoclickBot' -Action $action -Trigger $trigger -Settings $settings -Principal $principal -Force
Write-Host "Scheduled task 'AutoclickBot' registered."
