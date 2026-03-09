$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path -Parent $PSScriptRoot
$backendDir = Join-Path $repoRoot 'hy-hand-backend'
$frontendDir = Join-Path $repoRoot 'hy-hand-frontend'
$appHome = Join-Path $env:LOCALAPPDATA 'HY-Hand'
$logDir = Join-Path $appHome 'logs'
$runDir = Join-Path $appHome 'run'
$dbDataDir = Join-Path $appHome 'postgres-data'
$dbLogPath = Join-Path $logDir 'postgres.log'
$backendOutLog = Join-Path $logDir 'backend.out.log'
$backendErrLog = Join-Path $logDir 'backend.err.log'
$frontendOutLog = Join-Path $logDir 'frontend.out.log'
$frontendErrLog = Join-Path $logDir 'frontend.err.log'
$backendPidFile = Join-Path $runDir 'backend.pid'
$frontendPidFile = Join-Path $runDir 'frontend.pid'

function Write-Status {
    param([string]$Message)
    Write-Host "[HY-Hand] $Message"
}

function Ensure-Directory {
    param([string]$Path)
    if (-not (Test-Path $Path)) {
        New-Item -ItemType Directory -Force -Path $Path | Out-Null
    }
}

function Quote-PowerShellString {
    param([string]$Value)
    return "'" + $Value.Replace("'", "''") + "'"
}

function Resolve-GoExe {
    $command = Get-Command go.exe -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($command) {
        return $command.Source
    }

    $fallback = Join-Path $env:ProgramFiles 'Go\bin\go.exe'
    if (Test-Path $fallback) {
        return $fallback
    }

    throw 'go.exe was not found. Install Go first.'
}

function Resolve-NpmExe {
    $command = Get-Command npm.cmd -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($command) {
        return $command.Source
    }

    $command = Get-Command npm.exe -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($command) {
        return $command.Source
    }

    throw 'npm was not found. Install Node.js first.'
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

    throw "$Name was not found. Install PostgreSQL first."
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

function Wait-ForPort {
    param(
        [int]$Port,
        [int]$TimeoutSeconds
    )

    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        if (Get-ListeningProcessId -Port $Port) {
            return $true
        }
        Start-Sleep -Milliseconds 500
    }

    return $false
}

function Set-PidFile {
    param(
        [string]$Path,
        [int]$ProcessId
    )

    Set-Content -Path $Path -Value $ProcessId -Encoding ASCII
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

function Ensure-FrontendDependencies {
    $nodeModulesDir = Join-Path $frontendDir 'node_modules'
    if (Test-Path $nodeModulesDir) {
        return
    }

    $npmExe = Resolve-NpmExe
    Write-Status 'Installing frontend dependencies (npm install)...'
    & $npmExe install --prefix $frontendDir
}

function Ensure-Database {
    param(
        [string]$InitDbExe,
        [string]$PgCtlExe,
        [string]$PsqlExe,
        [string]$CreateDbExe
    )

    if (-not (Test-Path (Join-Path $dbDataDir 'PG_VERSION'))) {
        Write-Status 'Initializing local PostgreSQL data directory...'
        & $InitDbExe -D $dbDataDir -U postgres --auth=trust | Out-Host
    }

    if (-not (Get-ListeningProcessId -Port 5433)) {
        Write-Status 'Starting local PostgreSQL on 127.0.0.1:5433...'
        & $PgCtlExe -D $dbDataDir -l $dbLogPath -o ' -p 5433 -h 127.0.0.1 ' start -w | Out-Host
    } else {
        Write-Status 'PostgreSQL already listening on 127.0.0.1:5433.'
    }

    if (-not (Wait-ForPort -Port 5433 -TimeoutSeconds 20)) {
        throw "PostgreSQL did not start. Check $dbLogPath"
    }

    & $PsqlExe -h 127.0.0.1 -p 5433 -U postgres -d postgres -c "ALTER USER postgres WITH PASSWORD 'postgres';" | Out-Null

    $dbExists = & $PsqlExe -h 127.0.0.1 -p 5433 -U postgres -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='hy_hand';"
    if ($dbExists.Trim() -ne '1') {
        Write-Status 'Creating database hy_hand...'
        & $CreateDbExe -h 127.0.0.1 -p 5433 -U postgres hy_hand | Out-Host
    }
}

function Ensure-BackendEnvFile {
    $envPath = Join-Path $backendDir '.env'
    if (Test-Path $envPath) {
        return
    }

    @'
DB_HOST=127.0.0.1
DB_PORT=5433
DB_USER=postgres
DB_PASSWORD=postgres
DB_NAME=hy_hand

API_PORT=8080
AGENT_PORT=8081
REGISTRY_PORT=8082

LOG_LEVEL=info
'@ | Set-Content -Path $envPath -Encoding ASCII
}

function Start-ServiceProcess {
    param(
        [string]$Name,
        [int]$Port,
        [string]$PidFile,
        [string]$WorkingDirectory,
        [string]$StdOutPath,
        [string]$StdErrPath,
        [string]$Command
    )

    $existingPortPid = Get-ListeningProcessId -Port $Port
    if ($existingPortPid) {
        Write-Status "$Name is already running on port $Port (PID $existingPortPid)."
        Set-PidFile -Path $PidFile -Pid $existingPortPid
        return
    }

    Remove-PidFile -Path $PidFile

    $wrapperArgs = @(
        '-NoProfile',
        '-ExecutionPolicy', 'Bypass',
        '-Command', $Command
    )

    $process = Start-Process `
        -FilePath 'powershell.exe' `
        -ArgumentList $wrapperArgs `
        -WorkingDirectory $WorkingDirectory `
        -RedirectStandardOutput $StdOutPath `
        -RedirectStandardError $StdErrPath `
        -PassThru `
        -WindowStyle Hidden

    Set-PidFile -Path $PidFile -Pid $process.Id
    Write-Status "Started $Name wrapper process (PID $($process.Id)). Waiting for port $Port..."

    if (-not (Wait-ForPort -Port $Port -TimeoutSeconds 40)) {
        Remove-PidFile -Path $PidFile
        throw "$Name did not open port $Port. Check logs in $logDir"
    }

    $actualPid = Get-ListeningProcessId -Port $Port
    if ($actualPid) {
        Set-PidFile -Path $PidFile -Pid $actualPid
        Write-Status "$Name is ready on port $Port (PID $actualPid)."
    }
}

Ensure-Directory -Path $appHome
Ensure-Directory -Path $logDir
Ensure-Directory -Path $runDir

$goExe = Resolve-GoExe
$npmExe = Resolve-NpmExe
$initDbExe = Resolve-PostgresExe -Name 'initdb.exe'
$pgCtlExe = Resolve-PostgresExe -Name 'pg_ctl.exe'
$psqlExe = Resolve-PostgresExe -Name 'psql.exe'
$createDbExe = Resolve-PostgresExe -Name 'createdb.exe'

Ensure-Database -InitDbExe $initDbExe -PgCtlExe $pgCtlExe -PsqlExe $psqlExe -CreateDbExe $createDbExe
Ensure-BackendEnvFile
Ensure-FrontendDependencies

$goQuoted = Quote-PowerShellString -Value $goExe
$backendDirQuoted = Quote-PowerShellString -Value $backendDir
$npmQuoted = Quote-PowerShellString -Value $npmExe
$frontendDirQuoted = Quote-PowerShellString -Value $frontendDir

$backendCommand = @(
    "& {",
    "Set-Location $backendDirQuoted",
    '$env:DB_HOST = ''127.0.0.1''',
    '$env:DB_PORT = ''5433''',
    '$env:DB_USER = ''postgres''',
    '$env:DB_PASSWORD = ''postgres''',
    '$env:DB_NAME = ''hy_hand''',
    '$env:API_PORT = ''8080''',
    '$env:AGENT_PORT = ''8081''',
    '$env:REGISTRY_PORT = ''8082''',
    '$env:LOG_LEVEL = ''info''',
    '$env:GOPROXY = ''https://goproxy.cn,direct''',
    '$env:GOSUMDB = ''sum.golang.google.cn''',
    "& $goQuoted run cmd/api/main.go",
    "}"
) -join '; '

$frontendCommand = @(
    "& {",
    "Set-Location $frontendDirQuoted",
    '$env:VITE_API_BASE_URL = ''/api''',
    "& $npmQuoted run dev -- --host 127.0.0.1",
    "}"
) -join '; '

Start-ServiceProcess `
    -Name 'Backend API' `
    -Port 8080 `
    -PidFile $backendPidFile `
    -WorkingDirectory $backendDir `
    -StdOutPath $backendOutLog `
    -StdErrPath $backendErrLog `
    -Command $backendCommand

Start-ServiceProcess `
    -Name 'Frontend Vite' `
    -Port 3000 `
    -PidFile $frontendPidFile `
    -WorkingDirectory $frontendDir `
    -StdOutPath $frontendOutLog `
    -StdErrPath $frontendErrLog `
    -Command $frontendCommand

Write-Host ''
Write-Status 'Local development environment is ready.'
Write-Host "  Frontend: http://127.0.0.1:3000"
Write-Host "  Backend:  http://127.0.0.1:8080"
Write-Host "  Logs:     $logDir"
