param([string]$Iscc = "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe")
$ErrorActionPreference = 'Stop'
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    $version = [regex]::Match((Get-Content internal/domain/preferences.go -Raw), 'const Version = "([0-9]+\.[0-9]+\.[0-9]+(?:\.[0-9]+)?)"').Groups[1].Value
    if (!$version) { throw 'Invalid version' }
    if ($env:GITHUB_REF_TYPE -eq 'tag' -and $env:GITHUB_REF_NAME -ne "v$version") { throw 'Tag/version mismatch' }
    if (!(Test-Path $Iscc)) { throw 'Inno Setup 6 compiler required' }
    python packaging/resources.py
    if ($LASTEXITCODE) { throw 'Resource generation failed' }
    & ./build.ps1
    if ($LASTEXITCODE) { throw 'Build failed' }
    $exe = Get-Item build/bin/HomeBills.exe
    if ($exe.VersionInfo.ProductVersion -ne $version) { throw 'EXE version mismatch' }
    $out = New-Item -ItemType Directory -Force build/release
    $stage = New-Item -ItemType Directory -Force build/release-stage
    $license = New-Item -ItemType Directory -Force build/release-stage/licenses
    # Notices from the exact selected Go module tree and PDF.js shipped in this build.
    go mod download
    if ($LASTEXITCODE) { throw 'Go mod download failed' }
    $modules = go list -m -f '{{.Path}}|{{.Dir}}' all
    if ($LASTEXITCODE) { throw 'Module list failed' }
    foreach ($line in $modules) {
        $parts = $line.Split('|', 2)
        if ($parts.Length -ne 2 -or $parts[0] -eq 'github.com/Lerrmar/Home_Bills' -or !$parts[1]) { continue }
        $prefix = $parts[0] -replace '[^a-zA-Z0-9._-]', '_'
        Get-ChildItem -LiteralPath $parts[1] -File | Where-Object { $_.Name -match '^(LICENSE|COPYING|NOTICE)' } | ForEach-Object { Copy-Item $_.FullName (Join-Path $license.FullName "$prefix-$($_.Name)") }
    }
    $goroot = go env GOROOT
    Copy-Item (Join-Path $goroot 'LICENSE') (Join-Path $license.FullName 'Go-LICENSE.txt')
    Copy-Item frontend/node_modules/pdfjs-dist/LICENSE (Join-Path $license.FullName 'PDFjs-LICENSE.txt')
    Get-ChildItem frontend/node_modules/pdfjs-dist/cmaps,frontend/node_modules/pdfjs-dist/standard_fonts -File | Where-Object { $_.Name -match '^LICENSE' } | ForEach-Object { Copy-Item $_.FullName (Join-Path $license.FullName $_.Name) }
    Copy-Item $exe.FullName $stage.FullName
    Copy-Item README.md $stage.FullName
    "$((Get-FileHash $exe.FullName -Algorithm SHA256).Hash.ToLowerInvariant())  HomeBills.exe" | Set-Content (Join-Path $stage.FullName 'SHA256SUMS.txt') -Encoding ascii
    $zip = Join-Path $out.FullName "HomeBills-$version-win64.zip"
    if (Test-Path $zip) { throw 'Existing ZIP: remove manually or build in clean workspace' }
    Compress-Archive -Path "$($stage.FullName)\*" -DestinationPath $zip
    & $Iscc "/DAppVersion=$version" packaging/HomeBills.iss
    if ($LASTEXITCODE) { throw 'Inno Setup failed' }
    $setup = Join-Path $out.FullName "HomeBills-$version-setup-win64.exe"
    if (!(Test-Path $setup)) { throw 'Missing setup artifact' }
    Get-FileHash $zip,$setup -Algorithm SHA256 | ForEach-Object { "$($_.Hash.ToLowerInvariant())  $(Split-Path $_.Path -Leaf)" } | Set-Content (Join-Path $out.FullName 'SHA256SUMS.txt') -Encoding ascii
} finally { Pop-Location }
