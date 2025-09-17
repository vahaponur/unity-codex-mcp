Param(
    [string]$ExePath = "",
    [switch]$Uninstall
)

function Get-DefaultExePath {
    $repoRoot = Split-Path -Parent $MyInvocation.MyCommand.Path | Split-Path -Parent
    $default = Join-Path $repoRoot "go-server\unity-codex-mcp.exe"
    return $default
}

if ($Uninstall) {
    try {
        Unregister-ScheduledTask -TaskName "UnityCodexMCP" -Confirm:$false -ErrorAction Stop
        Write-Host "Scheduled task 'UnityCodexMCP' removed." -ForegroundColor Green
    } catch {
        Write-Warning "No scheduled task found or removal failed: $($_.Exception.Message)"
    }
    exit 0
}

if (-not $ExePath -or -not (Test-Path $ExePath)) {
    $ExePath = Get-DefaultExePath
}

if (-not (Test-Path $ExePath)) {
    Write-Error "Executable not found: $ExePath. Build it first (go build)."
    exit 1
}

$wd = Split-Path -Parent $ExePath
$action = New-ScheduledTaskAction -Execute $ExePath -WorkingDirectory $wd
$trigger = New-ScheduledTaskTrigger -AtLogOn
$principal = New-ScheduledTaskPrincipal -UserId $env:USERNAME -RunLevel Highest

try {
    Register-ScheduledTask -TaskName "UnityCodexMCP" -Action $action -Trigger $trigger -Principal $principal -Force | Out-Null
    Write-Host "Scheduled task 'UnityCodexMCP' installed. It will run at user logon with admin privileges." -ForegroundColor Green
} catch {
    Write-Error "Failed to register scheduled task: $($_.Exception.Message)"
    exit 1
}

