# build.ps1 - Office Space Node release builder for Windows PowerShell.
#
# Usage:
#   .\build.ps1            - cross-compile + package + checksums (full release)
#   .\build.ps1 -Target dist     - cross-compile binaries only
#   .\build.ps1 -Target package  - assemble distributable archives
#   .\build.ps1 -Target sign     - build the sign-license tool
#   .\build.ps1 -Target clean    - remove dist/
#
# Produces, in dist/archives/:
#   office-space-node-<ver>-windows-amd64.zip
#   office-space-node-<ver>-linux-amd64.tar.gz   (+ arm64)
#   office-space-node-<ver>-darwin-amd64.tar.gz  (+ arm64)
#   SHA256SUMS.txt        <- upload all of these to the GitHub release
#
param(
    [string]$Target = "all"
)

$ErrorActionPreference = "Stop"
$Binary  = "office-space-node"
$Signer  = "sign-license"
$Dist    = "dist"
$ArchDir = "dist\archives"

# Resolve version from the current git tag, fall back to "dev".
try   { $Version = (git describe --tags --always --dirty 2>$null) }
catch { $Version = "dev" }
if (-not $Version) { $Version = "dev" }

# Inject the version into the binary so --version and self-update report it.
$LdFlags = "-ldflags=-X main.Version=$Version -s -w"

$Platforms = @(
    @{ OS="windows"; Arch="amd64"; Ext=".exe"; Pkg="zip"    },
    @{ OS="linux";   Arch="amd64"; Ext="";     Pkg="tar.gz" },
    @{ OS="linux";   Arch="arm64"; Ext="";     Pkg="tar.gz" },
    @{ OS="darwin";  Arch="amd64"; Ext="";     Pkg="tar.gz" },
    @{ OS="darwin";  Arch="arm64"; Ext="";     Pkg="tar.gz" }
)

# Files bundled into EVERY archive (shared accessories).
$CommonFiles = @("README.md", ".env.example", "zlic_public.pem")

function Ensure-Dir($path) {
    if (-not (Test-Path $path)) { New-Item -ItemType Directory -Force $path | Out-Null }
}

function Build-Dist {
    Ensure-Dir $Dist
    Write-Host "Building $Binary $Version for all platforms..."
    foreach ($p in $Platforms) {
        $out = "$Dist\$Binary-$($p.OS)-$($p.Arch)$($p.Ext)"
        $env:GOOS = $p.OS; $env:GOARCH = $p.Arch; $env:CGO_ENABLED = "0"
        go build $LdFlags -o $out .
        Write-Host "  + $out"
    }
    $env:GOOS = $null; $env:GOARCH = $null; $env:CGO_ENABLED = $null
}

function Build-Sign {
    Ensure-Dir $Dist
    Write-Host "Building $Signer (license signing tool)..."
    foreach ($p in $Platforms) {
        $out = "$Dist\$Signer-$($p.OS)-$($p.Arch)$($p.Ext)"
        $env:GOOS = $p.OS; $env:GOARCH = $p.Arch; $env:CGO_ENABLED = "0"
        go build $LdFlags -o $out .\cmd\sign-license
        Write-Host "  + $out"
    }
    $env:GOOS = $null; $env:GOARCH = $null; $env:CGO_ENABLED = $null
}

function Build-Package {
    Ensure-Dir $ArchDir
    Write-Host "Assembling release archives..."

    foreach ($p in $Platforms) {
        $platform = "$($p.OS)-$($p.Arch)"
        $pkgName  = "$Binary-$Version-$platform"

        # Staging dir
        $tmp    = Join-Path ([System.IO.Path]::GetTempPath()) ([System.Guid]::NewGuid().ToString())
        $pkgDir = Join-Path $tmp $pkgName
        New-Item -ItemType Directory -Force $pkgDir | Out-Null

        # 1. Binary (named generically inside the archive)
        Copy-Item "$Dist\$Binary-$platform$($p.Ext)" "$pkgDir\$Binary$($p.Ext)"

        # 2. Shared accessories
        foreach ($f in $CommonFiles) {
            if (Test-Path $f) { Copy-Item $f (Join-Path $pkgDir (Split-Path $f -Leaf)) }
        }

        # 3. Platform-specific launcher + service installer
        if ($p.OS -eq "windows") {
            Copy-Item "packaging\run.ps1"             "$pkgDir\run.ps1"
            Copy-Item "packaging\install-service.ps1" "$pkgDir\install-service.ps1"
        } else {
            Copy-Item "packaging\run.sh"              "$pkgDir\run.sh"
            Copy-Item "packaging\install-service.sh"  "$pkgDir\install-service.sh"
        }

        # 4. Compress
        $archive = "$ArchDir\$pkgName.$($p.Pkg)"
        if (Test-Path $archive) { Remove-Item $archive -Force }
        if ($p.Pkg -eq "zip") {
            Compress-Archive -Path $pkgDir -DestinationPath $archive -Force
        } else {
            # bsdtar ships with Windows 10 1803+. -C sets the parent so the
            # archive contains the pkgName/ folder, and preserves unix perms.
            tar -czf $archive -C $tmp $pkgName
        }
        Remove-Item -Recurse -Force $tmp
        Write-Host "  + $archive"
    }

    Write-Sha256Sums
}

function Write-Sha256Sums {
    $sumsFile = "$ArchDir\SHA256SUMS.txt"
    if (Test-Path $sumsFile) { Remove-Item $sumsFile -Force }
    $lines = @()
    Get-ChildItem $ArchDir -File | Where-Object { $_.Name -ne "SHA256SUMS.txt" } |
        Sort-Object Name | ForEach-Object {
            $hash = (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower()
            $lines += "$hash  $($_.Name)"
        }
    $lines | Set-Content -Path $sumsFile -Encoding ascii
    Write-Host "  + $sumsFile"
}

switch ($Target) {
    "dist"    { Build-Dist }
    "sign"    { Build-Sign }
    "package" { Build-Package }
    "clean"   { Remove-Item -Recurse -Force $Dist -ErrorAction SilentlyContinue; Write-Host "Cleaned $Dist/" }
    "all"     {
        Build-Dist
        Build-Package
        Write-Host ""
        Write-Host "Release $Version ready in $ArchDir\ - upload every file there to the GitHub release."
    }
    default   { Write-Error "Unknown target '$Target'. Use: dist | package | sign | clean | all" }
}
