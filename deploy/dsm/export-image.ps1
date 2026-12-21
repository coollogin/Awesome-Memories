[CmdletBinding()]
param(
    [string]$Version = "1.0.1",
    [string]$OutputDir = "dist/dsm",
    [string]$CommitSha = "",
    [switch]$SkipMariadb,
    [switch]$NoCache
)

$ErrorActionPreference = "Stop"
$script:RepoRoot = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$script:MariadbTag = "mariadb:12.3.4"
$script:MariadbDigest = "sha256:b34e1f2b9d369e43e98f3345357ad009bbbe05ccba97c83f1ee616b6f614d021"
$script:ExpectedPlatform = "linux/amd64"

function Invoke-Docker {
    param([string[]]$DockerArgs)

    $previousErrorAction = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try {
        & docker @DockerArgs
    } finally {
        $ErrorActionPreference = $previousErrorAction
    }
    if ($LASTEXITCODE -ne 0) {
        throw "docker $($DockerArgs -join ' ') failed with exit code $LASTEXITCODE"
    }
}

function Get-DockerOutput {
    param([string[]]$DockerArgs)

    $previousErrorAction = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try {
        $output = & docker @DockerArgs
    } finally {
        $ErrorActionPreference = $previousErrorAction
    }
    if ($LASTEXITCODE -ne 0) {
        throw "docker $($DockerArgs -join ' ') failed with exit code $LASTEXITCODE"
    }
    return (@($output) -join "`n").Trim()
}

function Test-DockerImage {
    param([string]$ImageRef)

    $previousErrorAction = $ErrorActionPreference
    $ErrorActionPreference = "SilentlyContinue"
    try {
        & docker image inspect $ImageRef --format "{{.Id}}" 2>$null | Out-Null
        return ($LASTEXITCODE -eq 0)
    } finally {
        $ErrorActionPreference = $previousErrorAction
    }
}

function Assert-ImagePlatform {
    param([string]$ImageRef, [string]$ExpectedPlatform)

    $platform = Get-DockerOutput @("image", "inspect", $ImageRef, "--format", "{{.Os}}/{{.Architecture}}")
    if ($platform -ne $ExpectedPlatform) {
        throw "Image $ImageRef has platform '$platform', expected '$ExpectedPlatform'"
    }
    Write-Host "Verified platform for ${ImageRef}: $platform"
}

function Get-MariadbRepoDigests {
    param([string]$ImageRef)

    $output = Get-DockerOutput @("image", "inspect", $ImageRef, "--format", "{{range .RepoDigests}}{{println .}}{{end}}")
    return @($output -split "`r?`n" | ForEach-Object { $_.Trim() } | Where-Object { $_ })
}

function Save-DockerImage {
    param(
        [string]$ImageRef,
        [string]$TarPath,
        [string]$ShaPath
    )

    $tmpPath = "$TarPath.tmp"
    if (Test-Path -LiteralPath $tmpPath) {
        Remove-Item -LiteralPath $tmpPath -Force
    }

    try {
        Invoke-Docker @("save", "-o", $tmpPath, $ImageRef)
        if (-not (Test-Path -LiteralPath $tmpPath) -or (Get-Item -LiteralPath $tmpPath).Length -le 0) {
            throw "docker save did not produce a non-empty archive for $ImageRef"
        }

        Move-Item -LiteralPath $tmpPath -Destination $TarPath -Force
        $hash = (Get-FileHash -LiteralPath $TarPath -Algorithm SHA256).Hash.ToLowerInvariant()
        $line = "$hash  $([System.IO.Path]::GetFileName($TarPath))`n"
        [System.IO.File]::WriteAllText($ShaPath, $line, (New-Object System.Text.UTF8Encoding($false)))
        return $hash
    } catch {
        if (Test-Path -LiteralPath $tmpPath) {
            Remove-Item -LiteralPath $tmpPath -Force -ErrorAction SilentlyContinue
        }
        throw
    }
}

function Write-ExportSummary {
    param(
        [string]$ImageRef,
        [string]$TarPath,
        [string]$ShaPath,
        [string]$Hash
    )

    $sizeMb = [math]::Round((Get-Item -LiteralPath $TarPath).Length / 1MB, 1)
    Write-Host "Exported ${ImageRef}:"
    Write-Host "  archive: $TarPath ($sizeMb MB)"
    Write-Host "  sha256:  $Hash"
    Write-Host "  checksum file: $ShaPath"
}

try {
    if ([string]::IsNullOrWhiteSpace($Version) -or $Version -eq "latest") {
        throw "Use an explicit pinned version tag (not empty or 'latest')"
    }
    if ($Version -notmatch '^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$') {
        throw "Invalid Docker tag/version: '$Version'"
    }
    if (-not (Test-Path -LiteralPath (Join-Path $script:RepoRoot "Dockerfile"))) {
        throw "Repository root not found at '$($script:RepoRoot)' (Dockerfile missing)"
    }

    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
        throw "Docker CLI was not found in PATH"
    }
    $serverVersion = Get-DockerOutput @("version", "--format", "{{.Server.Version}}")
    if ([string]::IsNullOrWhiteSpace($serverVersion)) {
        throw "Docker daemon is not reachable"
    }

    if ([string]::IsNullOrWhiteSpace($CommitSha)) {
        if (-not (Get-Command git -ErrorAction SilentlyContinue)) {
            throw "git CLI was not found in PATH and -CommitSha was not provided"
        }
        $CommitSha = (& git -C $script:RepoRoot rev-parse --short HEAD)
        if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace(($CommitSha -join ""))) {
            throw "Could not determine commit SHA from git"
        }
        $CommitSha = ($CommitSha -join "").Trim()
    }
    if ($CommitSha -notmatch '^[A-Za-z0-9._-]+$') {
        throw "Invalid commit SHA: '$CommitSha'"
    }

    if ([System.IO.Path]::IsPathRooted($OutputDir)) {
        $resolvedOutputDir = [System.IO.Path]::GetFullPath($OutputDir)
    } else {
        $resolvedOutputDir = [System.IO.Path]::GetFullPath((Join-Path $script:RepoRoot $OutputDir))
    }
    New-Item -ItemType Directory -Force -Path $resolvedOutputDir | Out-Null

    $appTag = "awesome-memories:$Version"
    $appTar = Join-Path $resolvedOutputDir "awesome-memories-$Version-amd64.tar"
    $appSha = "$appTar.sha256"

    Write-Host "Repository root: $($script:RepoRoot)"
    Write-Host "Docker server:   $serverVersion"
    Write-Host "Version:         $Version"
    Write-Host "Commit SHA:      $CommitSha"
    Write-Host "App image:       $appTag"

    $buildArgs = @(
        "build",
        "--platform", $script:ExpectedPlatform,
        "--build-arg", "VERSION=$Version",
        "--build-arg", "COMMIT_SHA=$CommitSha"
    )
    if ($NoCache) {
        $buildArgs += "--no-cache"
    }
    $buildArgs += @("-t", $appTag, $script:RepoRoot)

    Push-Location $script:RepoRoot
    try {
        Invoke-Docker $buildArgs
    } finally {
        Pop-Location
    }

    Assert-ImagePlatform -ImageRef $appTag -ExpectedPlatform $script:ExpectedPlatform
    $appHash = Save-DockerImage -ImageRef $appTag -TarPath $appTar -ShaPath $appSha
    Write-ExportSummary -ImageRef $appTag -TarPath $appTar -ShaPath $appSha -Hash $appHash

    if ($SkipMariadb) {
        Write-Host "Skipped MariaDB export (-SkipMariadb)."
    } else {
        Write-Host "Preparing pinned MariaDB image: $($script:MariadbTag)"

        if (-not (Test-DockerImage -ImageRef $script:MariadbTag)) {
            Invoke-Docker @("pull", "--platform", $script:ExpectedPlatform, $script:MariadbTag)
        }

        Assert-ImagePlatform -ImageRef $script:MariadbTag -ExpectedPlatform $script:ExpectedPlatform
        $repoDigests = @(Get-MariadbRepoDigests -ImageRef $script:MariadbTag)
        $expectedRepoDigest = $script:MariadbDigest
        if (-not ($repoDigests | Where-Object { $_ -like "*@$expectedRepoDigest" })) {
            throw "MariaDB image $($script:MariadbTag) does not match expected digest $expectedRepoDigest (RepoDigests: $($repoDigests -join ', '))"
        }
        Write-Host "Verified pinned MariaDB digest: $expectedRepoDigest"

        $mariadbTar = Join-Path $resolvedOutputDir "mariadb-12.3.4-amd64.tar"
        $mariadbSha = "$mariadbTar.sha256"
        $mariadbHash = Save-DockerImage -ImageRef $script:MariadbTag -TarPath $mariadbTar -ShaPath $mariadbSha
        Write-ExportSummary -ImageRef $script:MariadbTag -TarPath $mariadbTar -ShaPath $mariadbSha -Hash $mariadbHash
    }

    Write-Host "DSM image export completed."
} catch {
    [Console]::Error.WriteLine("ERROR: $($_.Exception.Message)")
    exit 1
}
