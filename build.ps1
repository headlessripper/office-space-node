# build.ps1 — Office Space Node cross-compilation script for Windows PowerShell
#
# Usage:
#   .\build.ps1              — build all platforms + archives
#   .\build.ps1 -Target dist — cross-compile binaries only
#   .\build.ps1 -Target sign — build sign-license tool only
#   .\build.ps1 -Target clean
#
param(
    [string]$Target = "all"
)

$ErrorActionPreference = "Stop"
$Binary  = "office-space-node"
$Signer  = "sign-license"
$Dist    = "dist"
$ArchDir = "dist\archives"

# Resolve version from git tag, fall back to "dev"
try   { $Version = (git describe --tags --always --dirty 2>$null) }
catch { $Version = "dev" }
if (-not $Version) { $Version = "dev" }

$LdFlags = "-ldflags=-X main.Version=$Version -s -w"

$Platforms = @(
    @{ OS="windows"; Arch="amd64"; Ext=".exe" },
    @{ OS="linux";   Arch="amd64"; Ext=""      },
    @{ OS="linux";   Arch="arm64"; Ext=""      },
    @{ OS="darwin";  Arch="amd64"; Ext=""      },
    @{ OS="darwin";  Arch="arm64"; Ext=""      }
)

function Ensure-Dir($path) {
    if (-not (Test-Path $path)) { New-Item -ItemType Directory -Force $path | Out-Null }
}

function Build-Dist {
    Ensure-Dir $Dist
    foreach ($p in $Platforms) {
        $out  = "$Dist\$Binary-$($p.OS)-$($p.Arch)$($p.Ext)"
        $env:GOOS   = $p.OS
        $env:GOARCH = $p.Arch
        go build $LdFlags -o $out .
        Write-Host "  + $out"
    }
    $env:GOOS = $null; $env:GOARCH = $null
}

function Build-Sign {
    Ensure-Dir $Dist
    foreach ($p in $Platforms) {
        $out  = "$Dist\$Signer-$($p.OS)-$($p.Arch)$($p.Ext)"
        $env:GOOS   = $p.OS
        $env:GOARCH = $p.Arch
        go build $LdFlags -o $out .\cmd\sign-license
        Write-Host "  + $out"
    }
    $env:GOOS = $null; $env:GOARCH = $null
}

function Build-Package {
    Ensure-Dir $ArchDir
    foreach ($p in $Platforms) {
        $platform = "$($p.OS)-$($p.Arch)"
        $pkgName  = "$Binary-$Version-$platform"
        $tmp      = New-TemporaryFile | ForEach-Object { Remove-Item $_; $_.FullName }
        $pkgDir   = Join-Path $tmp $pkgName
        New-Item -ItemType Directory -Force $pkgDir | Out-Null

        # Copy binary
        $src = "$Dist\$Binary-$platform$($p.Ext)"
        Copy-Item $src "$pkgDir\$Binary$($p.Ext)"
        # Copy support files
        if (Test-Path ".env.example") { Copy-Item ".env.example" "$pkgDir\.env.example" }
        if (Test-Path "SETUP.md")     { Copy-Item "SETUP.md"     "$pkgDir\README.md"    }

        # ZIP
        $archive = "$ArchDir\$pkgName.zip"
        Compress-Archive -Path "$pkgDir" -DestinationPath $archive -Force
        Remove-Item -Recurse -Force $tmp
        Write-Host "  + $archive"
    }
}

switch ($Target) {
    "dist"  { Build-Dist }
    "sign"  { Build-Sign }
    "clean" { Remove-Item -Recurse -Force $Dist -ErrorAction SilentlyContinue; Write-Host "Cleaned $Dist/" }
    "all"   { Build-Dist; Build-Sign; Build-Package; Write-Host "`nDone. Archives in $ArchDir\" }
    default { Write-Error "Unknown target '$Target'. Use: dist | sign | clean | all" }
}
