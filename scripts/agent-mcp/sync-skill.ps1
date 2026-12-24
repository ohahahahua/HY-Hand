# Publish the portable skill and its install guide to the frontend's public directory.
$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$skill = Join-Path $repo 'skills/hy-hand-builder'
$public = Join-Path $repo 'hy-hand-frontend/public/skills'
$files = Join-Path $public 'hy-hand-builder'
New-Item -ItemType Directory -Path $files -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $skill 'SKILL.md'), (Join-Path $skill 'example.json') -Destination $files -Force
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'INSTALL.txt') -Destination $files -Force
Compress-Archive -LiteralPath $skill -DestinationPath (Join-Path $public 'hy-hand-builder.zip') -Force
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'install.ps1') -Destination $files -Force
$stage = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
$bridge = Join-Path $stage 'scripts/agent-mcp'
New-Item -ItemType Directory -Path (Join-Path $stage 'skills'), $bridge -Force | Out-Null
try {
    Copy-Item -LiteralPath $skill -Destination (Join-Path $stage 'skills') -Recurse
    $bridgeFiles = 'server.py', 'workflow.py', 'requirements.txt', 'README.md' | ForEach-Object { Join-Path $PSScriptRoot $_ }
    Copy-Item -LiteralPath $bridgeFiles -Destination $bridge
    Compress-Archive -Path (Join-Path $stage 'scripts'), (Join-Path $stage 'skills') -DestinationPath (Join-Path $public 'hy-hand-builder-client.zip') -Force
} finally {
    $stageRoot = (Resolve-Path -LiteralPath $stage).Path
    if ($stageRoot -eq $stage) {
        Remove-Item -LiteralPath $stageRoot -Recurse -Force
    }
}
