# Tries the published packages on a real Windows. usage: test-windows.ps1 x64|arm64
param([string]$Arch)
$ErrorActionPreference = 'Stop'
$v = (Get-Content VERSION).Trim(); $dir = "v$v"; $base = "$dir\WolmutiNetworkScan_${v}_Windows_$Arch"
$key = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\UniversalNetworkScan'
$data = "$env:APPDATA\UniversalNetworkScan"
function Setup($file, $options) {
  $p = Start-Process (Get-Item $file) -ArgumentList $options -Wait -PassThru
  if ($p.ExitCode) { throw "$file : $($p.ExitCode)" }
}
function Uninstall($at) {
  Start-Process "$at\uninstall.exe" -ArgumentList '/S' -Wait
  for ($i = 0; (Test-Path "$at\WolmutiNetworkScan.exe") -and $i -lt 40; $i++) { Start-Sleep -Milliseconds 500 }
  if (Test-Path "$at\WolmutiNetworkScan.exe") { throw 'not removed' }
  Start-Sleep 2
}
function Check($exe) {
  $got = & $exe version; if ($got -ne $v) { throw "version: $got" }
  & $exe scan 127.0.0.1; if ($LASTEXITCODE) { throw 'scan' }
}

Write-Host "`n== clean installation"
Setup "$base-setup.exe" '/S'
$at = (Get-ItemProperty $key).InstallLocation
if ($at -ne "$env:ProgramFiles\Wolmuti Network Scan") { throw "installed in $at" }
Check "$at\wns-cli.exe"
foreach ($f in 'PuTTY\putty.exe', 'WinSCP\WinSCP.exe') { if (!(Test-Path "$at\strumenti-tools\$f")) { throw $f } }
Get-NetFirewallRule -DisplayName 'Wolmuti Network Scan' | Out-Null
if (!(Test-Path "$env:ProgramData\Microsoft\Windows\Start Menu\Programs\Wolmuti Network Scan.lnk")) { throw 'shortcut' }

Write-Host "`n== installation again while the program is open: refused, nothing changes"
$p = Start-Process "$at\WolmutiNetworkScan.exe" -ArgumentList '-no-window' -PassThru; Start-Sleep 3
$s = Start-Process (Get-Item "$base-setup.exe") -ArgumentList '/S' -Wait -PassThru
if ($s.ExitCode -ne 2) { throw "expected 2, got $($s.ExitCode)" }
Check "$at\wns-cli.exe"
Stop-Process $p; Start-Sleep 1

Write-Host "`n== uninstallation keeps the data"
New-Item -Force -ItemType Directory $data | Out-Null; Set-Content "$data\prova.txt" x
Uninstall $at
if (!(Test-Path "$data\prova.txt")) { throw 'data deleted without asking' }
if (Test-Path $key) { throw 'registry key left' }
Remove-Item -Recurse -Force $data

foreach ($name in (bash scripts/previous.sh)) {
  $old = Get-Item $name.Trim()
  Write-Host "`n== update button, installed, from $($old.Name)"
  $file = Get-ChildItem $old.FullName -Filter '*x64-setup.exe' | Select-Object -First 1
  Setup $file.FullName '/S'
  $was = (Get-ItemProperty $key).InstallLocation
  python scripts/test-update.py $dir $v "$was\UniversalNetworkScan.exe" -no-window
  if ($LASTEXITCODE) { Get-Content "$data\*.log" -ErrorAction SilentlyContinue; throw 'update' }
  $at = (Get-ItemProperty $key).InstallLocation
  if ($at -ne "$env:ProgramFiles\Wolmuti Network Scan") { throw "installed in $at" }
  if ((Test-Path "$at\UniversalNetworkScan.exe") -or (Test-Path "$at\uns-cli.exe") -or (Test-Path "$env:ProgramFiles\Universal Network Scan")) { throw 'old files left' }
  Check "$at\wns-cli.exe"
  if ((Get-ItemProperty $key).DisplayName -ne 'Wolmuti Network Scan BETA') { throw 'name' }
  Get-Process WolmutiNetworkScan -ErrorAction SilentlyContinue | Stop-Process; Start-Sleep 1
  Uninstall $at

  Write-Host "`n== update button, portable, from $($old.Name)"
  $zip = Get-ChildItem $old.FullName -Filter '*Windows*Portable.zip' | Where-Object Name -notmatch arm64 | Select-Object -First 1
  if (Test-Path old) { Remove-Item -Recurse -Force old }
  Expand-Archive $zip.FullName old
  python scripts/test-update.py $dir $v "$pwd\old\UniversalNetworkScan\UniversalNetworkScan.exe" -no-window
  if ($LASTEXITCODE) { throw 'portable update' }
  Check old\UniversalNetworkScan\wns-cli.exe
  if ((Test-Path old\UniversalNetworkScan\UniversalNetworkScan.exe) -or (Test-Path old\UniversalNetworkScan\uns-cli.exe)) { throw 'old files left' }
  Get-Process WolmutiNetworkScan -ErrorAction SilentlyContinue | Stop-Process; Start-Sleep 1
}
Write-Host "`n== portable"
Expand-Archive "${base}_Portable.zip" new
Check new\WolmutiNetworkScan\wns-cli.exe
Write-Host "`nok $Arch"
