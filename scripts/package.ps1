param(
    [ValidatePattern('^[A-Za-z0-9][A-Za-z0-9.+_-]*$')][string]$Version = '1.1.4',
    [string]$Go = 'go'
)
$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path -Parent $PSScriptRoot
Push-Location $projectRoot
try {
    foreach ($arch in @('amd64', 'arm64')) {
        & "$PSScriptRoot/build.ps1" -Arch $arch -Version $Version -Go $Go
        $stage = Join-Path $projectRoot "dist/Samuel-Finance-$Version-windows-$arch"
        if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
        New-Item -ItemType Directory -Force -Path $stage | Out-Null
        Copy-Item -LiteralPath "dist/Samuel-Finance-windows-$arch.exe" -Destination (Join-Path $stage 'Samuel Finance.exe')
        Copy-Item -LiteralPath README.md, LICENSE, .env.example -Destination $stage
        Copy-Item -LiteralPath docs -Destination $stage -Recurse -Force
        Copy-Item -LiteralPath assets/Samuel.ico -Destination $stage -Force
        $zip = "$stage.zip"
        Compress-Archive -Path "$stage/*" -DestinationPath $zip -Force
        Get-FileHash -LiteralPath $zip -Algorithm SHA256 | Select-Object Path, Hash
    }
} finally {
    Pop-Location
}
