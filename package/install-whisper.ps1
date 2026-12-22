# ViceNet - installs the bundled local Whisper (whisper.cpp server, MIT) into larp\bin\plugins\ViceNet\whisper\
# Usage: powershell -ExecutionPolicy Bypass -File install-whisper.ps1 -ViceNetDir "...\larp\bin\plugins\ViceNet" [-Model ggml-base.en.bin] [-Gpu]
# The dashboard's Whisper page does the same with one click.
param(
  [Parameter(Mandatory=$true)][string]$ViceNetDir,
  [string]$Model = "ggml-base.en.bin",
  [switch]$Gpu
)
$ErrorActionPreference = "Stop"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$wd = Join-Path $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($ViceNetDir) "whisper"
$modelHashes = @{
  "ggml-tiny.en.bin" = "921e4cf8686fdd993dcd081a5da5b6c365bfde1162e72b08d75ac75289920b1f"
  "ggml-base.en.bin" = "a03779c86df3323075f5e796cb2ce5029f00ec8869eee3fdfb897afe36c6d002"
  "ggml-small.en.bin" = "c6138d6d58ecc8322097e0f987c32f1be8bb0a18532a3f88f734d1bbf9c41e5d"
  "ggml-base.bin" = "60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe"
  "ggml-small.bin" = "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b"
  "ggml-large-v3-turbo-q5_0.bin" = "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2"
}
$pinned = "https://github.com/ggml-org/whisper.cpp/releases/download/b5907/"
if ($Gpu) {
  $asset = [pscustomobject]@{ name = "whisper-bin-win-cuda-12.4.0-x64.zip"; browser_download_url = $pinned + "whisper-bin-win-cuda-12.4.0-x64.zip"; digest = "sha256:34f872ce724ca1ff0a4afca481853e5ee74250f8cb22153e499f953562846039" }
} else {
  $asset = [pscustomobject]@{ name = "whisper-bin-x64.zip"; browser_download_url = $pinned + "whisper-bin-x64.zip"; digest = "sha256:ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b" }
}

function Get-Verified($Url, $Dest, $Name, $Hash) {
  if ($Hash -notmatch "^[0-9a-f]{64}$") { throw "$Name has no known SHA-256, so it can't be checked and isn't installed." }
  (New-Object Net.WebClient).DownloadFile($Url, "$Dest.part")
  if ((Get-FileHash -LiteralPath "$Dest.part" -Algorithm SHA256).Hash -ne $Hash) { Remove-Item -LiteralPath "$Dest.part"; throw "The download of $Name is damaged (checksum mismatch)." }
  Move-Item -Force -LiteralPath "$Dest.part" $Dest
}

New-Item -ItemType Directory -Force -Path (Join-Path $wd "bin"), (Join-Path $wd "models") | Out-Null

Write-Host " Finding a whisper.cpp release with a Windows build..."
# Newer releases don't always ship the Windows zips, so walk the recent ones (newest first).
$found = $null
try {
  $rels = Invoke-RestMethod -Uri "https://api.github.com/repos/ggml-org/whisper.cpp/releases?per_page=30" -Headers @{ "User-Agent" = "ViceNet" }
  foreach ($rel in $rels) {
    if ($rel.draft) { continue }
    $zips = $rel.assets | Where-Object { $_.name -like "*bin*x64*.zip" }
    if ($Gpu) {
      $found = $zips | Where-Object { $_.name -match "(cuda|cublas)-12" } | Select-Object -First 1
      if (-not $found) { $found = $zips | Where-Object { $_.name -match "cuda|cublas" } | Select-Object -First 1 }
    } else {
      $found = $zips | Where-Object { $_.name -eq "whisper-bin-x64.zip" } | Select-Object -First 1
      if (-not $found) { $found = $zips | Where-Object { $_.name -notmatch "cuda|cublas|arm" } | Select-Object -First 1 }
    }
    if ($found) { Write-Host " whisper.cpp $($rel.tag_name): $($found.name)"; $asset = $found; break }
  }
} catch { Write-Host " (GitHub API not reachable, using the pinned build)" }
$bin = Join-Path $wd "bin"
$from = Join-Path $bin "build.url"
if (-not (Get-ChildItem -LiteralPath $bin -Recurse -Filter "whisper-server.exe") -or -not (Test-Path -LiteralPath $from) -or [IO.File]::ReadAllText($from) -ne $asset.browser_download_url) {
  $zip = Join-Path $wd "whisper-bin.zip"
  Write-Host " Downloading $($asset.browser_download_url)"
  Get-Verified $asset.browser_download_url $zip $asset.name ("$($asset.digest)" -replace "^sha256:", "")
  foreach ($d in "$bin.new", "$bin.old") { if (Test-Path -LiteralPath $d) { Remove-Item -Recurse -Force -LiteralPath $d } }
  Add-Type -AssemblyName System.IO.Compression.FileSystem
  [IO.Compression.ZipFile]::ExtractToDirectory($zip, "$bin.new")
  Remove-Item -LiteralPath $zip
  if (-not (Get-ChildItem -LiteralPath "$bin.new" -Recurse -Filter "whisper-server.exe")) { throw "whisper-server.exe isn't in the release zip." }
  [IO.File]::WriteAllText("$bin.new/build.url", $asset.browser_download_url)
  Rename-Item -LiteralPath $bin "bin.old"
  try { Rename-Item -LiteralPath "$bin.new" "bin" } catch { Rename-Item -LiteralPath "$bin.old" "bin"; throw }
  Remove-Item -Recurse -Force -LiteralPath "$bin.old" -ErrorAction SilentlyContinue
} else { Write-Host " This build is already installed." }
$exe = Get-ChildItem -LiteralPath (Join-Path $wd "bin") -Recurse -Filter "whisper-server.exe" | Select-Object -First 1

$mp = Join-Path (Join-Path $wd "models") $Model
if (-not (Test-Path -LiteralPath $mp) -or (Get-Item -LiteralPath $mp).Length -lt 10MB) {
  Write-Host " Downloading the $Model model (100-550 MB)..."
  Get-Verified "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/$Model" $mp $Model $modelHashes[$Model]
}
$vad = "ggml-silero-v6.2.0.bin"
$vp = Join-Path (Join-Path $wd "models") $vad
if (-not (Test-Path -LiteralPath $vp)) {
  try { Get-Verified "https://huggingface.co/ggml-org/whisper-vad/resolve/main/$vad" $vp $vad "2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987" }
  catch { Write-Host " (no speech detection: $($_.Exception.Message))" }
}
Write-Host " Local Whisper installed: $($exe.FullName)"
Write-Host " ViceNet starts it with the game. Pick 'ViceNet Whisper (bundled, local)' for push-to-talk if it isn't already."
