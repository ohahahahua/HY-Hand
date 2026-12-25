param(
    [Parameter(Mandatory)][uri]$Platform,
    [Parameter(Mandatory)][string]$Token,
    [string]$InstallRoot = (Join-Path $env:LOCALAPPDATA 'HY-Hand/builder-clients'),
    [string]$SkillsDirectory = (Join-Path $env:USERPROFILE '.codex/skills'),
    [switch]$NoCodex
)
$ErrorActionPreference = 'Stop'
if (!$Platform.IsAbsoluteUri -or $Platform.UserInfo -or $Platform.AbsolutePath -ne '/' -or
    $Platform.Query -or $Platform.Fragment -or
    ($Platform.Scheme -ne 'https' -and !($Platform.Scheme -eq 'http' -and $Platform.IsLoopback))) {
    throw '请使用 HTTPS 地址或本机 HTTP 地址，不附带路径。'
}
if ($Token -cnotmatch '^hy_skill_[A-Za-z0-9_-]{43}$') {
    throw '请使用 HY-Hand 生成的 Skill Token。'
}
$origin = $Platform.GetLeftPart([UriPartial]::Authority)
try {
    Invoke-RestMethod -Uri "$origin/api/schedules" -Headers @{Authorization="Bearer $Token"} -MaximumRedirection 0 -TimeoutSec 15 | Out-Null
} catch {
    throw '无法验证 Skill Token，请检查网络、有效期和平台地址。'
}
$profile = "$($Platform.DnsSafeHost)-$($Platform.Port)" -replace '[^A-Za-z0-9_-]', '-'
$clientDir = Join-Path $InstallRoot $profile
$runtime = Join-Path $clientDir 'runtime'
$bridge = Join-Path $runtime 'scripts/agent-mcp'
$skillSource = Join-Path $runtime 'skills/hy-hand-builder'
New-Item -ItemType Directory -Force -Path $bridge, $skillSource, $SkillsDirectory | Out-Null
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'server.py'), (Join-Path $PSScriptRoot 'workflow.py'), (Join-Path $PSScriptRoot 'requirements.txt') -Destination $bridge -Force
$skill = Join-Path $PSScriptRoot '../../skills/hy-hand-builder'
Copy-Item -LiteralPath (Join-Path $skill 'SKILL.md'), (Join-Path $skill 'example.json') -Destination $skillSource -Force
Copy-Item -LiteralPath $skillSource -Destination $SkillsDirectory -Recurse -Force
$venv = Join-Path $clientDir '.venv'
$python = Join-Path $venv 'Scripts/python.exe'
if (!(Test-Path -LiteralPath $python)) {
    python -m venv $venv
    if ($LASTEXITCODE -ne 0) { throw '创建 Python 环境失败，需要 Python 3.11 或更新版本。' }
}
& $python -m pip install --disable-pip-version-check -q -r (Join-Path $bridge 'requirements.txt')
if ($LASTEXITCODE -ne 0) { throw '安装 MCP 依赖失败。' }
$credential = Join-Path $clientDir 'skill-token.xml'
ConvertTo-SecureString $Token -AsPlainText -Force | Export-Clixml -LiteralPath $credential
$Token = $null
$serverName = "hy_hand_builder_$profile"
$serverArgs = @('-I', '-X', 'utf8', (Join-Path $bridge 'server.py'))
$variables = @{
    HY_HAND_URL = $origin
    HY_HAND_SKILL_CREDENTIAL_FILE = $credential
    HY_HAND_STATE = (Join-Path $clientDir 'workflows')
}
$connector = @{mcpServers=@{$serverName=@{command=$python; args=$serverArgs; env=$variables}}}
$connectorPath = Join-Path $clientDir 'mcp.json'
$connector | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $connectorPath -Encoding UTF8
if (!$NoCodex -and (Get-Command codex -ErrorAction SilentlyContinue)) {
    $envOptions = foreach ($entry in $variables.GetEnumerator()) { '--env'; "$($entry.Key)=$($entry.Value)" }
    & codex mcp add $serverName @envOptions -- $python @serverArgs
    if ($LASTEXITCODE -ne 0) { Write-Warning 'Codex 自动注册失败，请按生成的 MCP 配置手动添加。' }
}
Write-Output "已安装 hy-hand-builder。MCP 配置位于 $connectorPath。请重开会话并调用 list_resources 验证。"
