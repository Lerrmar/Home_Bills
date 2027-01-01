# Only in ephemeral Windows CI runner. Never touch a real user's profile.
param([string]$PreviousSetup = '', [string]$PreviousVersion = '')
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted') { throw 'Smoke test requires disposable GitHub-hosted CI' }
$runtimeKey = 'SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
$runtime = @("Registry::HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}", "Registry::HKEY_CURRENT_USER\$runtimeKey", "Registry::HKEY_CURRENT_USER\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}") | Where-Object { (Get-ItemProperty -LiteralPath $_ -Name pv -ErrorAction SilentlyContinue).pv -notin @($null,'','0.0.0.0') }
if (!$runtime) { throw 'WebView2 unavailable; installation must be verified before an artifact can be released' }
$profile = Join-Path $env:LOCALAPPDATA 'HomeBills'
if (Test-Path $profile) { throw 'Unexpected existing profile; refusing smoke' }
$target = Join-Path $env:RUNNER_TEMP 'HomeBills-Smoke'
if (Test-Path $target) { throw 'Unexpected existing installation' }
New-Item $profile -ItemType Directory | Out-Null
$sentinel = Join-Path $profile 'synthetic-sentinel.txt'
'CI only' | Set-Content $sentinel
$hash = (Get-FileHash $sentinel).Hash
$setup = (Get-ChildItem build/release/*-setup-win64.exe).FullName
function Install([string]$installer = $setup) {
  $p = Start-Process -FilePath $installer -ArgumentList @('/VERYSILENT','/SUPPRESSMSGBOXES','/NORESTART',"/DIR=`"$target`"") -PassThru -Wait
  if ($p.ExitCode -ne 0 -or !(Test-Path (Join-Path $target 'HomeBills.exe'))) { throw 'Install failed' }
  if ((Get-FileHash $sentinel).Hash -ne $hash) { throw 'Profile changed' }
  if ($installer -eq $setup) {
    python packaging/verify_release.py --installed $target
    if ($LASTEXITCODE) { throw 'Installed payload does not match the reviewed release stage' }
  }
}
try {
  if ($PreviousSetup) {
    if (!$PreviousVersion -or !(Test-Path -LiteralPath $PreviousSetup -PathType Leaf)) { throw 'Missing prior verified installer' }
    Install $PreviousSetup
    if ((Get-Item (Join-Path $target 'HomeBills.exe')).VersionInfo.ProductVersion -ne $PreviousVersion) { throw 'Wrong previous version' }
    Install
    $expected = [regex]::Match((Get-Content internal/domain/preferences.go -Raw), 'const Version = "([0-9.]+)"').Groups[1].Value
    if ((Get-Item (Join-Path $target 'HomeBills.exe')).VersionInfo.ProductVersion -ne $expected) { throw 'Wrong upgraded version' }
    Write-Output "PASS: upgrade $PreviousVersion to $expected; synthetic profile untouched"
  } else {
    Install
    Install
  }
  $uninstaller = (Get-ChildItem $target/unins*.exe | Select-Object -First 1).FullName
  $p = Start-Process $uninstaller -ArgumentList '/VERYSILENT','/SUPPRESSMSGBOXES','/NORESTART' -PassThru -Wait
  if ($p.ExitCode -ne 0 -or (Test-Path (Join-Path $target 'HomeBills.exe')) -or (Get-FileHash $sentinel).Hash -ne $hash) { throw 'Uninstall failed or profile changed' }
  Install
  Write-Output 'PASS: install, update, uninstall, reinstall; synthetic profile untouched'
} finally {
  # Sentinel is synthetic; never delete directory recursively.
  Remove-Item -LiteralPath $sentinel -ErrorAction SilentlyContinue
}
