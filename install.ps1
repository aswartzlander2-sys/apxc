# apxc installer for Windows (PowerShell). apxc is the client for apx (Antiplex) servers.
# The repository is private, so pass a GitHub token that can read it:
#   $env:APXC_TOKEN = (gh auth token)
#   $h = @{ Authorization = "token $env:APXC_TOKEN" }
#   irm -Headers $h https://raw.githubusercontent.com/aswartzlander2-sys/apxc/main/install.ps1 | iex
$ErrorActionPreference = 'Stop'
$Repo = 'aswartzlander2-sys/apxc'
# The Antiplex logo, shaded grey to white
$axLogo = @(
'   ██████╗             ██╗     ██╗           ██╗',
'  ██╔═══██╗ ███████╗ ████████╗ ╚═╝ ███████╗  ██║   ████╗   ███╗ ███╗',
'  ████████║ ██╔═══██╗╚═██╔═══╝ ██╗ ██╔═══██╗ ██║ ████████╗ ╚██████╔╝',
'  ██╔═══██║ ██║   ██║  ██║     ██║ ██║   ██║ ██║ ██╔═════╝ ██╔═══██╗',
'  ██║   ██║ ██║   ██║  ╚█████╗ ██║ ███████╔╝ ██║ ╚███████╗ ██║   ██║',
'  ╚═╝   ╚═╝ ╚═╝   ╚═╝   ╚════╝ ╚═╝ ██╔════╝  ╚═╝  ╚══════╝ ╚═╝   ╚═╝',
'                                   ██║',
'                                   ╚═╝')
try { [Console]::OutputEncoding = [Text.Encoding]::UTF8 } catch {}
Write-Host ''
$axShade = @('DarkGray', 'DarkGray', 'DarkGray', 'Gray', 'Gray', 'Gray', 'White', 'White')
for ($i = 0; $i -lt $axLogo.Count; $i++) { Write-Host ('  ' + $axLogo[$i]) -ForegroundColor $axShade[$i] }
Write-Host "  apxc installer · the client for apx servers" -ForegroundColor DarkGray
Write-Host ""
$Token = $env:APXC_TOKEN; if (-not $Token) { $Token = $env:GH_TOKEN }; if (-not $Token) { $Token = $env:GITHUB_TOKEN }
if (-not $Token -and (Get-Command gh -ErrorAction SilentlyContinue)) { $Token = (gh auth token) }
# no token is fine while the repository is public
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$name = "apxc-windows-$arch.exe"
$h = @{ Accept = 'application/vnd.github+json' }; if ($Token) { $h.Authorization = "Bearer $Token" }
$rel = Invoke-RestMethod -Headers $h "https://api.github.com/repos/$Repo/releases/latest"
$asset = $rel.assets | Where-Object { $_.name -eq $name }
if (-not $asset) { throw "Release $($rel.tag_name) has no build for windows/$arch." }
$dest = Join-Path $env:LOCALAPPDATA 'Programs\apxc'
New-Item -ItemType Directory -Force -Path $dest | Out-Null
$tmp = Join-Path $env:TEMP "apxc-$([guid]::NewGuid()).exe"
$dl = @{ Accept = 'application/octet-stream' }; if ($Token) { $dl.Authorization = "Bearer $Token" }
Invoke-WebRequest -Headers $dl -Uri $asset.url -OutFile $tmp
$sums = $rel.assets | Where-Object { $_.name -eq 'SHA256SUMS' }
if ($sums) {
  $s = (Invoke-WebRequest -Headers $dl -Uri $sums.url).Content
  if ($s -is [byte[]]) { $s = [Text.Encoding]::UTF8.GetString($s) }
  $want = ($s -split "`n" | Where-Object { $_ -match " $name$" }) -replace ' .*', ''
  $got = (Get-FileHash -Algorithm SHA256 $tmp).Hash.ToLower()
  if ($want.Trim() -ne $got) { Remove-Item $tmp; throw 'Checksum mismatch.' }
  Write-Host "  ✔ downloaded and verified" -ForegroundColor Green
}
Move-Item -Force $tmp (Join-Path $dest 'apxc.exe')
Copy-Item -Force (Join-Path $dest 'apxc.exe') (Join-Path $dest 'axpc.exe')   # the easy typo works too
Unblock-File (Join-Path $dest 'apxc.exe') -ErrorAction SilentlyContinue
$home2 = Join-Path $env:USERPROFILE '.apxc'; New-Item -ItemType Directory -Force -Path $home2 | Out-Null
if ($Token) { Set-Content -NoNewline -Path (Join-Path $home2 'token') -Value $Token }
$p = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($p -split ';') -notcontains $dest) { [Environment]::SetEnvironmentVariable('Path', "$p;$dest", 'User'); Write-Host "  · added $dest to your PATH (open a new terminal)" }
Write-Host "  ✔ apxc $($rel.tag_name.TrimStart('v')) installed, auto-update on" -ForegroundColor Green
Write-Host ""
Write-Host "  Connect with:  apxc <server>   (or  apxc <server> -p <port>)"
Write-Host ""
