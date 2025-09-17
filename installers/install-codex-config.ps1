Param(
  [string]$RepoRoot = "",
  [switch]$DryRun
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

if (-not $RepoRoot) {
  $RepoRoot = Split-Path -Parent $MyInvocation.MyCommand.Path | Split-Path -Parent
}

$proxy = Join-Path $RepoRoot 'stdio-proxy\unity-codex-mcp-proxy.exe'
if (-not (Test-Path $proxy)) {
  Write-Error "Proxy not found at $proxy. Build it first (run setup-server-dev.ps1)"
  exit 1
}

# Candidate Codex CLI config destinations (TOML)
$candidates = @(
  Join-Path $env:APPDATA 'Codex\config.toml'),
  (Join-Path $env:APPDATA 'codex\config.toml'),
  (Join-Path $HOME '.codex\config.toml'),
  (Join-Path $HOME '.config\codex\config.toml')

# Ensure directory exists and write config
foreach ($dest in $candidates) {
  $dir = Split-Path -Parent $dest
  try {
    if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Path $dir -Force | Out-Null }
    $toml = @"
[mcpServers.unity-codex-mcp]
command = ""$proxy""
args = []
env = {}

[servers.unity-codex-mcp]
command = ""$proxy""
args = []
env = {}
"@
    if ($DryRun) {
      Write-Host "Would write config to: $dest" -ForegroundColor Yellow
      Write-Host $toml
    } else {
      Set-Content -Path $dest -Value $toml -Encoding UTF8
      Write-Host "Wrote Codex MCP config to: $dest" -ForegroundColor Green
    }
  } catch {
    Write-Warning "Failed to write $dest: $($_.Exception.Message)"
  }
}

