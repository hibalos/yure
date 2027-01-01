$ErrorActionPreference = 'Stop'

$repo = 'hibalos/yure'
$installDir = if ($env:YURE_INSTALL_DIR) { $env:YURE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'yure\bin' }
$noModifyPath = ($env:YURE_NO_MODIFY_PATH -eq '1')
$requestedVersion = $env:YURE_VERSION
$baseUrl = $env:YURE_BASE_URL

try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
} catch {
    # Ignore on runtimes where TLS 1.2+ is already enforced or ServicePointManager is restricted.
}

function Get-YureArch {
    $raw = ''
    try {
        $raw = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
    } catch {
        $raw = ''
    }
    if (-not $raw) {
        if ($env:PROCESSOR_ARCHITEW6432) {
            $raw = $env:PROCESSOR_ARCHITEW6432.ToLowerInvariant()
        } elseif ($env:PROCESSOR_ARCHITECTURE) {
            $raw = $env:PROCESSOR_ARCHITECTURE.ToLowerInvariant()
        }
    }
    switch ($raw) {
        'x64'   { return 'amd64' }
        'amd64' { return 'amd64' }
        'arm64' { return 'arm64' }
        default { throw "Unsupported Windows architecture: $raw (supported: amd64, arm64)" }
    }
}

function Resolve-YureLatestVersion {
    $latestUrl = "https://github.com/$repo/releases/latest"
    $tag = ''
    try {
        $req = [System.Net.HttpWebRequest]::Create($latestUrl)
        $req.Method = 'HEAD'
        $req.AllowAutoRedirect = $false
        $req.Timeout = 15000
        $resp = $req.GetResponse()
        try {
            $loc = $resp.Headers['Location']
            if ($loc -and $loc -match '/releases/tag/([^?#]+)') {
                $tag = $Matches[1]
            }
        } finally {
            $resp.Close()
        }
    } catch [System.Net.WebException] {
        if ($_.Exception.Response) {
            try {
                $loc = $_.Exception.Response.Headers['Location']
                if ($loc -and $loc -match '/releases/tag/([^?#]+)') {
                    $tag = $Matches[1]
                }
            } finally {
                $_.Exception.Response.Close()
            }
        }
    } catch {
        $tag = ''
    }

    if (-not $tag) {
        $apiUrl = "https://api.github.com/repos/$repo/releases/latest"
        $headers = @{ 'User-Agent' = 'yure-installer' }
        $release = Invoke-RestMethod -Uri $apiUrl -Headers $headers -TimeoutSec 15
        if ($release -and $release.tag_name) {
            $tag = [string]$release.tag_name
        }
    }

    if (-not $tag) {
        throw "Failed to resolve latest release tag for $repo. Set `$env:YURE_VERSION explicitly."
    }
    return $tag
}

function Normalize-YureVersion([string]$v) {
    if ($v.StartsWith('v')) {
        return $v
    }
    return "v$v"
}

$arch = Get-YureArch
if (-not $requestedVersion -or $requestedVersion -eq 'latest') {
    $ver = Resolve-YureLatestVersion
} else {
    $ver = Normalize-YureVersion $requestedVersion
}

$archive = "yure_${ver}_windows_${arch}.zip"
$dlBase = if ($baseUrl) { $baseUrl.TrimEnd('/') } else { "https://github.com/$repo/releases/download/$ver" }
$archiveUrl = "$dlBase/$archive"
$checksumsUrl = "$dlBase/checksums.txt"

$tempDir = Join-Path ([System.IO.Path]::GetTempPath()) ("yure-install-" + [System.Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tempDir -Force | Out-Null

try {
    $archivePath = Join-Path $tempDir $archive
    $checksumsPath = Join-Path $tempDir 'checksums.txt'
    $extractDir = Join-Path $tempDir 'extract'

    Write-Host "Downloading yure $ver (windows/$arch)..."
    Invoke-WebRequest -Uri $archiveUrl -OutFile $archivePath -UseBasicParsing
    Invoke-WebRequest -Uri $checksumsUrl -OutFile $checksumsPath -UseBasicParsing

    $expected = ''
    foreach ($line in Get-Content -Path $checksumsPath) {
        $trimmed = $line.Trim()
        if (-not $trimmed) { continue }
        $parts = $trimmed -split '\s+', 2
        if ($parts.Length -lt 2) { continue }
        $name = $parts[1].TrimStart('*')
        if ($name.StartsWith('./')) {
            $name = $name.Substring(2)
        }
        if ($name -eq $archive) {
            $expected = $parts[0].ToLowerInvariant()
            break
        }
    }

    if (-not $expected) {
        throw "Checksum entry for $archive not found in checksums.txt"
    }
    if ($expected -notmatch '^[0-9a-f]{64}$') {
        throw "Invalid SHA-256 entry for $archive in checksums.txt"
    }

    $actual = (Get-FileHash -Path $archivePath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actual -ne $expected) {
        throw "SHA-256 mismatch for $archive (expected $expected, got $actual)"
    }
    Write-Host "Verified SHA-256 for $archive"

    Expand-Archive -Path $archivePath -DestinationPath $extractDir -Force
    $srcExe = Join-Path $extractDir 'yure.exe'
    if (-not (Test-Path -Path $srcExe -PathType Leaf)) {
        throw 'Extracted archive does not contain yure.exe'
    }

    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    $dstExe = Join-Path $installDir 'yure.exe'
    Copy-Item -Path $srcExe -Destination $dstExe -Force

    $pathNote = ''
    if (-not $noModifyPath) {
        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        $normInstall = $installDir.TrimEnd('\')
        $userEntries = @()
        if ($userPath) {
            $userEntries = $userPath -split ';' | Where-Object { $_ -and $_.Trim() -ne '' }
        }
        $hasUserEntry = $false
        foreach ($e in $userEntries) {
            if ($e.Trim().TrimEnd('\').Equals($normInstall, [System.StringComparison]::OrdinalIgnoreCase)) {
                $hasUserEntry = $true
                break
            }
        }
        if (-not $hasUserEntry) {
            $newUserPath = if ($userPath -and $userPath.Trim() -ne '') {
                "$($userPath.TrimEnd(';'));$installDir"
            } else {
                $installDir
            }
            [Environment]::SetEnvironmentVariable('Path', $newUserPath, 'User')
            $pathNote = "Added $installDir to User PATH"
        }

        $sessEntries = @()
        if ($env:Path) {
            $sessEntries = $env:Path -split ';' | Where-Object { $_ -and $_.Trim() -ne '' }
        }
        $hasSessEntry = $false
        foreach ($e in $sessEntries) {
            if ($e.Trim().TrimEnd('\').Equals($normInstall, [System.StringComparison]::OrdinalIgnoreCase)) {
                $hasSessEntry = $true
                break
            }
        }
        if (-not $hasSessEntry) {
            $env:Path = if ($env:Path -and $env:Path.Trim() -ne '') {
                "$installDir;$env:Path"
            } else {
                $installDir
            }
        }
    } else {
        $pathNote = "Add $installDir to your PATH to run 'yure' directly"
    }

    Write-Host ''
    Write-Host "Installed yure $ver -> $dstExe"
    if ($pathNote) {
        Write-Host $pathNote
    }
    Write-Host ''
    Write-Host 'Quick start:'
    Write-Host '  yure --version'
    Write-Host '  yure lab'
    Write-Host '  yure model status'
} finally {
    if (Test-Path -Path $tempDir) {
        Remove-Item -Path $tempDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}
