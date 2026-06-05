# run.ps1 - launch the Office Space Node, loading settings from .env if present.
#
#   .\run.ps1                   # uses .env + defaults
#   .\run.ps1 --mode branch ...   # extra flags are passed straight through
$ErrorActionPreference = "Stop"

$dir     = $PSScriptRoot
$envFile = Join-Path $dir ".env"

if (Test-Path $envFile) {
    Write-Host "[run] loading $envFile"
    Get-Content $envFile | ForEach-Object {
        $line = $_.Trim()
        if ($line -and -not $line.StartsWith("#") -and $line.Contains("=")) {
            $idx = $line.IndexOf("=")
            $key = $line.Substring(0, $idx).Trim()
            $val = $line.Substring($idx + 1).Trim()
            [System.Environment]::SetEnvironmentVariable($key, $val, "Process")
        }
    }
} else {
    Write-Host "[run] no .env found - relying on flags/defaults (copy .env.example -> .env to configure)"
}

$exe = Join-Path $dir "office-space-node.exe"
& $exe @args
