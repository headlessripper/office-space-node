# install-service.ps1 - install the Office Space Node as a Windows service via NSSM.
#
# Run from the extracted release folder in an ELEVATED PowerShell:
#   .\install-service.ps1
#
# Requires NSSM (https://nssm.cc). If missing and Chocolatey is present, it is
# installed automatically. Configure .env (copy from .env.example) first.
$ErrorActionPreference = "Stop"

# -- Admin check --------------------------------------------------------------
$isAdmin = ([Security.Principal.WindowsPrincipal] `
    [Security.Principal.WindowsIdentity]::GetCurrent()
    ).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $isAdmin) {
    Write-Error "Please run this script in an elevated (Administrator) PowerShell."
    exit 1
}

$dir         = $PSScriptRoot
$serviceName = "OfficeSpaceNode"
$exe         = Join-Path $dir "office-space-node.exe"
$envFile     = Join-Path $dir ".env"

# -- Ensure NSSM --------------------------------------------------------------
$nssm = (Get-Command nssm -ErrorAction SilentlyContinue)
if (-not $nssm) {
    if (Get-Command choco -ErrorAction SilentlyContinue) {
        Write-Host "[install] installing NSSM via Chocolatey..."
        choco install nssm -y
    } else {
        Write-Error "NSSM not found. Install it from https://nssm.cc or run: choco install nssm"
        exit 1
    }
}

# -- (Re)install the service --------------------------------------------------
Write-Host "[install] configuring service '$serviceName'"
& nssm stop    $serviceName 2>$null
& nssm remove  $serviceName confirm 2>$null
& nssm install $serviceName $exe
& nssm set     $serviceName AppDirectory $dir
& nssm set     $serviceName AppExit Default Restart
& nssm set     $serviceName Start SERVICE_AUTO_START

# -- Load .env into the service environment -----------------------------------
if (Test-Path $envFile) {
    $pairs = @()
    Get-Content $envFile | ForEach-Object {
        $line = $_.Trim()
        if ($line -and -not $line.StartsWith("#") -and $line.Contains("=")) {
            $pairs += $line
        }
    }
    if ($pairs.Count -gt 0) {
        & nssm set $serviceName AppEnvironmentExtra @pairs
    }
    & nssm start $serviceName
    Write-Host "[install] service '$serviceName' installed and started."
    Write-Host "          Manage with: nssm restart/stop/status $serviceName"
} else {
    Write-Host "[install] service installed but NOT started - create .env first:"
    Write-Host "          Copy-Item .env.example .env ; notepad .env"
    Write-Host "          (re-run this script, or: nssm start $serviceName after setting env)"
}
