$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    Push-Location frontend
    try {
        npm.cmd ci --ignore-scripts
        if ($LASTEXITCODE) { throw 'npm ci failed' }
        npm.cmd test
        if ($LASTEXITCODE) { throw 'Frontend build/tests failed' }
    } finally { Pop-Location }
    go test ./...
    if ($LASTEXITCODE) { throw 'Tests failed' }
    go vet ./...
    if ($LASTEXITCODE) { throw 'Vet failed' }
    New-Item -ItemType Directory -Force -Path build/bin | Out-Null
    go build -trimpath -tags production -ldflags '-H windowsgui' -o build/bin/HomeBills.exe .
    if ($LASTEXITCODE) { throw 'Build failed' }
    Write-Output 'Ready: build/bin/HomeBills.exe'
} finally { Pop-Location }
