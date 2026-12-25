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
