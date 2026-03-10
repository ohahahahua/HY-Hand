$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path -Parent $PSScriptRoot
$appHome = Join-Path $env:LOCALAPPDATA 'HY-Hand'
$runDir = Join-Path $appHome 'run'
$dbDataDir = Join-Path $appHome 'postgres-data'
$backendPidFile = Join-Path $runDir 'backend.pid'
$frontendPidFile = Join-Path $runDir 'frontend.pid'

function Write-Status {
    param([string]$Message)
    Write-Host "[HY-Hand] $Message"
}

function Resolve-PostgresExe {
    param([string]$Name)

    $command = Get-Command $Name -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($command) {
        return $command.Source
    }

    $postgresRoot = Join-Path $env:ProgramFiles 'PostgreSQL'
    if (Test-Path $postgresRoot) {
        $candidate = Get-ChildItem $postgresRoot -Directory |
            Sort-Object Name -Descending |
            ForEach-Object { Join-Path $_.FullName ("bin\" + $Name) } |
            Where-Object { Test-Path $_ } |
            Select-Object -First 1
        if ($candidate) {
            return $candidate
        }
    }

    return $null
}

function Get-ListeningProcessId {
    param([int]$Port)

    $connection = Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue |
        Select-Object -First 1
    if ($connection) {
        return [int]$connection.OwningProcess
    }
    return $null
}

function Get-PidFromFile {
    param([string]$Path)

    if (-not (Test-Path $Path)) {
        return $null
    }

    $value = (Get-Content $Path -ErrorAction SilentlyContinue | Select-Object -First 1).Trim()
    if ([string]::IsNullOrWhiteSpace($value)) {
        return $null
    }

    return [int]$value
}

function Remove-PidFile {
    param([string]$Path)

    if (Test-Path $Path) {
        Remove-Item $Path -Force
    }
}

function Stop-ServiceProcess {
    param(
        [string]$Name,
        [string]$PidFile,
        [int]$Port
    )

    $processId = Get-PidFromFile -Path $PidFile
    if (-not $processId) {
        $processId = Get-ListeningProcessId -Port $Port
    }

    if (-not $processId) {
        Write-Status "$Name is not running."
        Remove-PidFile -Path $PidFile
        return
    }

    Write-Status "Stopping $Name (PID $processId)..."
    & taskkill.exe /PID $processId /T /F | Out-Null
    Remove-PidFile -Path $PidFile
}

Stop-ServiceProcess -Name 'Frontend Vite' -PidFile $frontendPidFile -Port 3000
Stop-ServiceProcess -Name 'Backend API' -PidFile $backendPidFile -Port 8080

$pgCtlExe = Resolve-PostgresExe -Name 'pg_ctl.exe'
if ($pgCtlExe -and (Test-Path (Join-Path $dbDataDir 'PG_VERSION'))) {
    $dbPid = Get-ListeningProcessId -Port 5433
    if ($dbPid) {
        Write-Status 'Stopping local PostgreSQL on port 5433...'
        & $pgCtlExe -D $dbDataDir stop -m fast | Out-Host
    } else {
        Write-Status 'Local PostgreSQL is not running.'
    }
}

Write-Status 'Local development environment is stopped.'
