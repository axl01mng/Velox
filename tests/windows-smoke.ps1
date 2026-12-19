# Run the actual release binary in an isolated directory. Do not start QoS.
$ErrorActionPreference = 'Stop'
$root = Join-Path ([System.IO.Path]::GetTempPath()) ("Velox-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $root | Out-Null
$exe = Join-Path $root "Velox.exe"
Copy-Item -LiteralPath ".\dist\Velox.exe" -Destination $exe
if ((Get-FileHash $exe -Algorithm SHA256).Hash -ne $env:SHA256) {
    throw 'Unexpected binary'
}
function Test-VeloxWindow([string]$Expected) {
    $app = Start-Process -FilePath $exe -WorkingDirectory $root -PassThru
    try {
        $limit = (Get-Date).AddSeconds(65)
        while ((Get-Date) -lt $limit) {
            $app.Refresh()
            if ($app.HasExited) { throw "Early exit ($($app.ExitCode))" }
            if ($app.MainWindowHandle -ne 0 -and $app.MainWindowTitle -like "Velox*$Expected") { break }
            Start-Sleep -Milliseconds 400
        }
        if ($app.MainWindowTitle -notlike "Velox*$Expected") {
            throw "Desktop interface did not respond. Window title was '$($app.MainWindowTitle)'"
        }
        Write-Output "Ready: $($app.MainWindowTitle)"
        $listeners = @(Get-NetTCPConnection -State Listen | Where-Object OwningProcess -EQ $app.Id)
        if ($listeners.Count) { throw 'Unexpected TCP server in Velox' }
        $second = Start-Process -FilePath $exe -WorkingDirectory $root -PassThru
        if (-not $second.WaitForExit(12000)) { throw 'Second instance did not exit' }
        if ($second.ExitCode -ne 0 -or $app.HasExited) { throw 'Single instance check failed' }
        if ($Expected -eq 'Mode Focus') {
            # Exercise the portable update swap on the isolated running copy.
            $next = Join-Path $root 'next.tmp'
            Copy-Item -LiteralPath $exe -Destination $next
            Set-Content -LiteralPath $next -Stream Zone.Identifier -Value "[ZoneTransfer]`r`nZoneId=3" -Encoding ascii
            [System.IO.File]::Move($exe, "$exe.bak")
            [System.IO.File]::Move($next, $exe)
            if ((Get-FileHash $exe -Algorithm SHA256).Hash -ne $env:SHA256) { throw 'Replacement failed' }
            if ((Get-Content -LiteralPath $exe -Stream Zone.Identifier -Raw) -notmatch 'ZoneId=3') { throw 'Lost Windows security marker' }
        }
        if (-not $app.CloseMainWindow() -or -not $app.WaitForExit(15000)) { throw 'Window did not close' }
        if ($app.ExitCode -ne 0) { throw "Exit code $($app.ExitCode)" }
        Write-Output 'Single instance, no web listener and clean shutdown confirmed.'
    } finally {
        if (-not $app.HasExited) { $app.Kill() }
    }
}
# Started with Windows: no window until the user asks for one.
function Test-HiddenStart {
    $app = Start-Process -FilePath $exe -ArgumentList '--hidden' -WorkingDirectory $root -PassThru
    try {
        $limit = (Get-Date).AddSeconds(15)
        while ((Get-Date) -lt $limit) {
            $app.Refresh()
            if ($app.HasExited) { throw "Early exit ($($app.ExitCode))" }
            if ($app.MainWindowHandle -ne 0) { throw 'The window must stay hidden' }
            Start-Sleep -Milliseconds 300
        }
        $second = Start-Process -FilePath $exe -WorkingDirectory $root -PassThru
        if (-not $second.WaitForExit(12000) -or $second.ExitCode -ne 0) { throw 'Second instance did not exit' }
        $limit = (Get-Date).AddSeconds(30)
        while ((Get-Date) -lt $limit -and $app.MainWindowHandle -eq 0) {
            Start-Sleep -Milliseconds 400
            $app.Refresh()
        }
        if ($app.MainWindowHandle -eq 0) { throw 'The window did not open on request' }
        if (-not $app.CloseMainWindow() -or -not $app.WaitForExit(15000)) { throw 'Window did not close' }
        Write-Output 'Hidden start and opening on request confirmed.'
    } finally {
        if (-not $app.HasExited) { $app.Kill() }
    }
}
# Without a saved choice, Velox follows the language of Windows: English here.
$first = if ((Get-UICulture).TwoLetterISOLanguageName -eq 'fr') { 'Tableau de bord' } else { 'Dashboard' }
Test-VeloxWindow $first
# The saved choice wins at the next start.
$data = Join-Path $env:LOCALAPPDATA 'Velox'
New-Item -ItemType Directory -Force -Path $data | Out-Null
Set-Content -LiteralPath (Join-Path $data 'langue.txt') -Value 'fr' -Encoding ascii -NoNewline
Test-HiddenStart
# Last: it leaves a copy marked as downloaded, and Windows would ask before
# opening it again.
Set-Content -LiteralPath (Join-Path $root 'focus.json') -Value '{"preset":0,"minutes":30,"limit":true}' -Encoding ascii
Test-VeloxWindow 'Mode Focus'
