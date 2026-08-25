param(
    [Parameter(Mandatory = $true)][string]$Backup,
    [string]$StorageBackup = "",
    [switch]$ConfirmRestore
)

$ErrorActionPreference = "Stop"
if (-not $ConfirmRestore) {
    throw "Restore replaces objects in the personal_finance database. Re-run with -ConfirmRestore after verifying the target and backup."
}
$databaseFile = [System.IO.Path]::GetFullPath($Backup)
if (-not (Test-Path -LiteralPath $databaseFile -PathType Leaf)) { throw "Database backup does not exist: $databaseFile" }
if ([System.IO.Path]::GetExtension($databaseFile) -ne ".dump") { throw "Database backup must be a .dump file created by backup.ps1." }

function Invoke-FileToDocker {
    param([string]$InputPath, [string[]]$Arguments)
    $processInfo = [System.Diagnostics.ProcessStartInfo]::new()
    $processInfo.FileName = "docker"
    $processInfo.UseShellExecute = $false
    $processInfo.RedirectStandardInput = $true
    $processInfo.RedirectStandardError = $true
    foreach ($argument in $Arguments) { $processInfo.ArgumentList.Add($argument) }
    $process = [System.Diagnostics.Process]::Start($processInfo)
    $file = [System.IO.File]::OpenRead($InputPath)
    try { $file.CopyTo($process.StandardInput.BaseStream) } finally { $file.Dispose(); $process.StandardInput.Close() }
    $errorText = $process.StandardError.ReadToEnd()
    $process.WaitForExit()
    if ($process.ExitCode -ne 0) { throw "Restore command failed: $errorText" }
}

Invoke-FileToDocker -InputPath $databaseFile -Arguments @("compose", "exec", "-T", "postgres", "pg_restore", "--username", "personal_finance", "--dbname", "personal_finance", "--clean", "--if-exists", "--no-owner", "--exit-on-error")
Write-Output "Restored database from: $databaseFile"

if ($StorageBackup) {
    $storageFile = [System.IO.Path]::GetFullPath($StorageBackup)
    if (-not (Test-Path -LiteralPath $storageFile -PathType Leaf)) { throw "Storage backup does not exist: $storageFile" }
    if ([System.IO.Path]::GetExtension($storageFile) -ne ".tar") { throw "Storage backup must be a .tar file created by backup.ps1." }
    Invoke-FileToDocker -InputPath $storageFile -Arguments @("compose", "exec", "-T", "api", "tar", "-C", "/data/storage", "-xf", "-")
    Write-Output "Restored object storage from: $storageFile"
}

Write-Output "Run health checks and reconcile account balances before reopening traffic."

