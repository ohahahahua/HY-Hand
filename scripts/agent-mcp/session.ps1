param([switch]$Login, [PSCredential]$Credential)
$ErrorActionPreference = 'Stop'
$directory = Join-Path $env:LOCALAPPDATA 'HY-Hand'
$file = Join-Path $directory 'localhost-8081.xml'
function Invoke-HandAuth($MethodName, $Payload) {
    $response = Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:8081/api/auth/$MethodName" -Body ($Payload | ConvertTo-Json -Compress) -ContentType 'application/json; charset=utf-8' -MaximumRedirection 0 -TimeoutSec 10
    return $response.data
}
if ($Login) {
    if (!$Credential) { $Credential = Get-Credential -Message 'HY-Hand admin' }
    $session = Invoke-HandAuth login @{username=$Credential.UserName; password=$Credential.GetNetworkCredential().Password}
    if ($session.user.role -ne 'admin' -or !$session.refresh_token) { throw 'HY-Hand admin login required' }
    New-Item -ItemType Directory -Force -Path $directory | Out-Null
    ConvertTo-SecureString $session.refresh_token -AsPlainText -Force | Export-Clixml -LiteralPath $file
    Write-Output 'HY-Hand local session saved'
} else {
    $secret = Import-Clixml -LiteralPath $file
    $credentialValue = [PSCredential]::new('local', $secret)
    $session = Invoke-HandAuth refresh @{refresh_token=$credentialValue.GetNetworkCredential().Password}
    if (!$session.access_token) { throw 'Login required' }
    Write-Output $session.access_token
}
