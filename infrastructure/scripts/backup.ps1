param(
    [string]$BackupDirectory = "./backups",
    [switch]$Prune,
    [int]$RetentionDays = 30
)

$ErrorActionPreference = "Stop"
$root = [System.IO.Path]::GetFullPath((Join-Path $PSScriptRoot "../.."))
$target = [System.IO.Path]::GetFullPath((Join-Path $root $BackupDirectory))
if (-not $target.StartsWith($root, [System.StringComparison]::OrdinalIgnoreCase)) {
    throw "Backup directory must remain inside the repository root."
}
[System.IO.Directory]::CreateDirectory($target) | Out-Null
$timestamp = [DateTime]::UtcNow.ToString("yyyyMMddTHHmmssZ")
$databaseFile = Join-Path $target "postgres-$timestamp.dump"
$storageFile = Join-Path $target "storage-$timestamp.tar"

function Invoke-DockerToFile {
    param([string[]]$Arguments, [string]$OutputPath)
    $processInfo = [System.Diagnostics.ProcessStartInfo]::new()
    $processInfo.FileName = "docker"
    $processInfo.UseShellExecute = $false
    $processInfo.RedirectStandardOutput = $true
    $processInfo.RedirectStandardError = $true
    foreach ($argument in $Arguments) { $processInfo.ArgumentList.Add($argument) }
    $process = [System.Diagnostics.Process]::Start($processInfo)
    $file = [System.IO.File]::Create($OutputPath)
    try { $process.StandardOutput.BaseStream.CopyTo($file) } finally { $file.Dispose() }
    $errorText = $process.StandardError.ReadToEnd()
    $process.WaitForExit()
    if ($process.ExitCode -ne 0) {
        Remove-Item -LiteralPath $OutputPath -Force -ErrorAction SilentlyContinue
        throw "Backup command failed: $errorText"
    }
}

Invoke-DockerToFile -Arguments @("compose", "exec", "-T", "postgres", "pg_dump", "--username", "personal_finance", "--dbname", "personal_finance", "--format=custom", "--no-owner") -OutputPath $databaseFile
Invoke-DockerToFile -Arguments @("compose", "exec", "-T", "api", "tar", "-C", "/data/storage", "-cf", "-", ".") -OutputPath $storageFile
Get-FileHash -Algorithm SHA256 -LiteralPath $databaseFile, $storageFile | ForEach-Object { "{0}  {1}" -f $_.Hash.ToLowerInvariant(), [System.IO.Path]::GetFileName($_.Path) } | Set-Content -LiteralPath (Join-Path $target "checksums-$timestamp.sha256")

Write-Output "Created database backup: $databaseFile"
Write-Output "Created storage backup: $storageFile"

if ($Prune) {
    if ($RetentionDays -lt 7) { throw "RetentionDays must be at least 7." }
    $cutoff = [DateTime]::UtcNow.AddDays(-$RetentionDays)
    $candidates = Get-ChildItem -LiteralPath $target -File | Where-Object { $_.LastWriteTimeUtc -lt $cutoff -and $_.Name -match '^(postgres|storage|checksums)-' }
    foreach ($candidate in $candidates) {
        Write-Output "Pruning expired backup: $($candidate.FullName)"
        Remove-Item -LiteralPath $candidate.FullName -Force
    }
}

