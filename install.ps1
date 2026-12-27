# Jerformance installer for Windows. Created by Erdem Kocak, Weberd Agency, weberd.net. MIT License.
# Set JERFORMANCE_PACKAGES to a folder with the release files to install without a download.
& {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue'
  $version = '0.1.0-beta.1'
  $base = "https://github.com/weberdRA/jerformance/releases/download/v$version"
  $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
  $arch = if ($cpu -eq 'ARM64') { 'arm64' } elseif ($cpu -eq 'AMD64') { 'amd64' } else { throw "Unsupported processor: $cpu" }
  $file = "jerformance_${version}_windows_$arch.zip"
  $tmp = Join-Path ([IO.Path]::GetTempPath()) ('jerformance-' + [guid]::NewGuid())
  New-Item -ItemType Directory -Path $tmp | Out-Null
  try {
    foreach ($f in $file, 'SHA256SUMS') {
      if ($env:JERFORMANCE_PACKAGES) { Copy-Item -LiteralPath (Join-Path $env:JERFORMANCE_PACKAGES $f) -Destination $tmp }
      else {
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$f" -OutFile (Join-Path $tmp $f)
      }
    }
    $line = Get-Content -LiteralPath (Join-Path $tmp 'SHA256SUMS') | Where-Object { $_.EndsWith("  $file") }
    $stream = [IO.File]::OpenRead((Join-Path $tmp $file))
    try { $sum = [BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash($stream)).Replace('-', '').ToLower() } finally { $stream.Dispose() }
    if (-not $line -or $line.Split(' ')[0] -ne $sum) { throw 'The checksum does not match. Nothing was installed.' }
    Expand-Archive -LiteralPath (Join-Path $tmp $file) -DestinationPath (Join-Path $tmp 'x')
    & (Join-Path $tmp 'x\jerformance.exe') install --all-detected
    if ($LASTEXITCODE -ne 0) { Write-Warning 'Some tools could not be set up; see above.' }
  } finally { Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue }
}
