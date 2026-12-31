package manager

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"strings"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

const installScriptTemplate = `#!/bin/sh
{
	set -eu
	ORIGIN=%q
	TOKEN=%q
	EXPECTED_ARCH=%q
	OS=$(uname -s)
	ARCH=$(uname -m)
	case "$ARCH" in
		x86_64|amd64) ARCH=amd64 ;;
		aarch64|arm64) ARCH=arm64 ;;
	esac
	if [ "$OS" != "Linux" ]; then
		echo "duq-node install: unsupported OS: $OS (Linux required)" >&2
		exit 1
	fi
	if [ "$ARCH" != "amd64" ] && [ "$ARCH" != "arm64" ]; then
		echo "duq-node install: unsupported architecture: $ARCH" >&2
		exit 1
	fi
	IS_ROOT=0
	if [ "$(id -u)" = "0" ]; then
		IS_ROOT=1
		BIN_DIR="/usr/local/bin"
		CFG_DIR="/etc/duq"
		DATA_DIR="/usr/local/share/duq-node"
	else
		BIN_DIR="${HOME}/.local/bin"
		CFG_DIR="${HOME}/.config/duq"
		DATA_DIR="${HOME}/.local/share/duq-node"
	fi
	mkdir -p "$BIN_DIR" "$CFG_DIR"
	TMP_BIN="${BIN_DIR}/duq-node.new"
	curl --noproxy '*' -fsSL "${ORIGIN}/node-install/${TOKEN}/duq-node?os=linux&arch=${ARCH}" -o "$TMP_BIN"
	chmod 0755 "$TMP_BIN"
	mv -f "$TMP_BIN" "${BIN_DIR}/duq-node"

	VOICE_READY=0
	if [ "$IS_ROOT" = "0" ] && [ "$ARCH" = "$EXPECTED_ARCH" ] && command -v pw-cli >/dev/null 2>&1 && ldconfig -p 2>/dev/null | grep -q 'libopus\.so\.0'; then
		mkdir -p "$DATA_DIR" "${HOME}/.config/pipewire/pipewire.conf.d"
		curl --noproxy '*' -fsSL "${ORIGIN}/node-install/${TOKEN}/voice-assets.tar.gz" | tar -xzf - -C "$DATA_DIR"
		rm -f "${HOME}/.config/pipewire/pipewire.conf.d/duq-echo-cancel.conf"
		cat > "${HOME}/.config/pipewire/pipewire.conf.d/duq-echo-cancel.conf" <<'PWEOF'
context.modules = [
    {   name = libpipewire-module-echo-cancel
        args = {
            library.name = aec/libspa-aec-webrtc
            aec.args = "analog_gain_control=false digital_gain_control=true"
            monitor.mode = true
            capture.props = {
                node.name = "duq-echo-cancel-capture"
            }
            source.props = {
                node.name = "duq-echo-cancel-source"
                node.description = "Duq Microphone (AEC)"
            }
        }
    }
]
PWEOF
		systemctl --user restart pipewire.service >/dev/null 2>&1 || true
		VOICE_READY=1
	fi

	CLAIM=$(curl --noproxy '*' -fsSL -X POST "${ORIGIN}/node-install/${TOKEN}/claim")
	NODE_NAME=$(printf '%%s\n' "$CLAIM" | sed -n '1p')
	CORE_ADDR=$(printf '%%s\n' "$CLAIM" | sed -n '2p')
	NODE_KEY=$(printf '%%s\n' "$CLAIM" | sed -n '3p')
	TLS_PIN=$(printf '%%s\n' "$CLAIM" | sed -n '4p')
	NODE_TITLE=$(printf '%%s\n' "$CLAIM" | sed -n '5p')
	CLIENT_ORIGIN=$(printf '%%s\n' "$CLAIM" | sed -n '6p')
	NODE_ID=$(printf '%%s\n' "$CLAIM" | sed -n '7p')

	ENV_FILE="${CFG_DIR}/${NODE_NAME}.env"
	TMP_ENV="${ENV_FILE}.tmp.$$"
	umask 077
	{
		printf 'DUQ_NODE_NAME=%%s\n' "$NODE_NAME"
		printf 'DUQ_NODE_CORE_ADDR=%%s\n' "$CORE_ADDR"
		printf 'DUQ_NODE_KEY=%%s\n' "$NODE_KEY"
		printf 'DUQ_NODE_TLS_PIN=%%s\n' "$TLS_PIN"
		if [ -n "$NODE_TITLE" ]; then
			printf 'DUQ_NODE_TITLE=%%s\n' "$NODE_TITLE"
		fi
		if [ -n "$CLIENT_ORIGIN" ]; then
			printf 'DUQ_CLIENT_ORIGIN=%%s\n' "$CLIENT_ORIGIN"
		fi
		if [ -n "$NODE_ID" ]; then
			printf 'DUQ_NODE_ID=%%s\n' "$NODE_ID"
		fi
		if [ "$VOICE_READY" = "1" ]; then
			printf 'DUQ_NODE_WAKE_DIR=%%s/wake\n' "$DATA_DIR"
			printf 'DUQ_NODE_WAKE_THRESHOLD=0.5\n'
			printf 'DUQ_NODE_ONNX_LIB=%%s/lib/libonnxruntime.so\n' "$DATA_DIR"
		fi
	} > "$TMP_ENV"
	chmod 0600 "$TMP_ENV"
	mv -f "$TMP_ENV" "$ENV_FILE"

	if [ "$IS_ROOT" = "1" ]; then
		"${BIN_DIR}/duq-node" install --env-file "$ENV_FILE"
	else
		"${BIN_DIR}/duq-node" install --user --env-file "$ENV_FILE"
	fi
	echo "duq-node installed: ${NODE_NAME} (voice=${VOICE_READY})"
}
`

// Script renders the one-command POSIX sh installer for an unexpired invite token without consuming it.
func (m *Manager) Script(ctx context.Context, rawToken string) (string, bool, error) {
	ok, err := m.ValidInvite(ctx, rawToken)
	if err != nil || !ok {
		return "", false, err
	}
	origin := strings.TrimRight(m.deps.ClientOrigin, "/")
	return fmt.Sprintf(installScriptTemplate, origin, rawToken, m.deps.Arch), true, nil
}

const windowsInstallScriptTemplate = `$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$Origin = %q
$Token = %q
$arch = $env:PROCESSOR_ARCHITECTURE
if ($env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }
if ($arch -ne 'AMD64') {
  throw "duq-node install: unsupported architecture: $arch (AMD64 required)"
}
$binDir = Join-Path $env:LOCALAPPDATA 'Duq\bin'
$cfgDir = Join-Path $env:APPDATA 'Duq'
$dataDir = Join-Path $env:LOCALAPPDATA 'Duq\voice'
$wakeDir = Join-Path $dataDir 'wake'
$libDir = Join-Path $dataDir 'lib'
$onnxDll = Join-Path $libDir 'onnxruntime.dll'
$opusDll = Join-Path $libDir 'opus.dll'
New-Item -ItemType Directory -Force -Path $binDir | Out-Null
New-Item -ItemType Directory -Force -Path $cfgDir | Out-Null
$bin = Join-Path $binDir 'duq-node.exe'
$tmpBin = Join-Path $binDir 'duq-node.exe.new'
$oldBin = Join-Path $binDir 'duq-node.exe.old'
Invoke-WebRequest -UseBasicParsing -Uri "$Origin/node-install/$Token/duq-node?os=windows&arch=amd64" -OutFile $tmpBin
cmd.exe /c "schtasks.exe /End /TN \Duq\duq-node >nul 2>nul"
Stop-Process -Name 'duq-node' -Force -ErrorAction SilentlyContinue
Start-Sleep -Milliseconds 300
Remove-Item -Force -ErrorAction SilentlyContinue $oldBin
if (Test-Path $bin) {
  Move-Item -Force $bin $oldBin
}
Move-Item -Force $tmpBin $bin
Add-Type -AssemblyName System.IO.Compression.FileSystem
function Install-DuqNativeDll($Url, $EntryPath, $DestPath, $ExpectedSha256) {
  if (Test-Path $DestPath) {
    if ((Get-FileHash -Algorithm SHA256 -Path $DestPath).Hash.ToLowerInvariant() -eq $ExpectedSha256) {
      return
    }
  }
  $tmpZip = "$DestPath.pkg.$PID.zip"
  $tmpDll = "$DestPath.tmp.$PID"
  try {
    Invoke-WebRequest -UseBasicParsing -Uri $Url -OutFile $tmpZip
    $za = [System.IO.Compression.ZipFile]::OpenRead($tmpZip)
    try {
      $entry = $za.GetEntry($EntryPath)
      if ($null -eq $entry) { throw "missing $EntryPath in $Url" }
      $inStream = $entry.Open()
      try {
        $outStream = [System.IO.File]::Create($tmpDll)
        try { $inStream.CopyTo($outStream) } finally { $outStream.Dispose() }
      } finally {
        $inStream.Dispose()
      }
    } finally {
      $za.Dispose()
    }
    $actual = (Get-FileHash -Algorithm SHA256 -Path $tmpDll).Hash.ToLowerInvariant()
    if ($actual -ne $ExpectedSha256) {
      throw "SHA-256 mismatch for $(Split-Path -Leaf $DestPath): got $actual, expected $ExpectedSha256"
    }
    Move-Item -Force $tmpDll $DestPath
  } finally {
    Remove-Item -Force -ErrorAction SilentlyContinue $tmpZip, $tmpDll
  }
}
$voiceReady = $false
$voiceTar = Join-Path $env:TEMP "duq-voice-assets-$PID.tar.gz"
try {
  New-Item -ItemType Directory -Force -Path $dataDir, $wakeDir, $libDir | Out-Null
  Invoke-WebRequest -UseBasicParsing -Uri "$Origin/node-install/$Token/voice-assets.tar.gz" -OutFile $voiceTar
  & tar.exe -xzf $voiceTar -C $dataDir wake
  if ($LASTEXITCODE -ne 0) { throw "tar.exe exited with code $LASTEXITCODE" }
  if (-not (Test-Path (Join-Path $wakeDir 'melspectrogram.onnx'))) {
    throw 'missing wake models in voice-assets.tar.gz'
  }
  Install-DuqNativeDll 'https://www.nuget.org/api/v2/package/Microsoft.ML.OnnxRuntime/1.20.1' 'runtimes/win-x64/native/onnxruntime.dll' $onnxDll '4cb41e89b8bf30578e1dd95e9c40292d61974a4bfcd666409302c4f0c5aa8ce0'
  Install-DuqNativeDll 'https://www.nuget.org/api/v2/package/DSharpPlus.Natives.Opus/1.6.1.34' 'runtimes/win-x64/native/opus.dll' $opusDll 'dbb2197d6bff666bf2c1ae24da8a028eefb74ce7b28e2a0abce27a4827ac82f4'
  $voiceReady = $true
} catch {
  if ($_.Exception.Message -like 'SHA-256 mismatch*') { throw }
  Write-Warning "duq-node voice setup skipped: $($_.Exception.Message)"
} finally {
  Remove-Item -Force -ErrorAction SilentlyContinue $voiceTar
}
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$parts = @()
if ($userPath) { $parts = $userPath -split ';' | Where-Object { $_ -ne '' } }
if ($parts -notcontains $binDir) {
  [Environment]::SetEnvironmentVariable('Path', (($parts + $binDir) -join ';'), 'User')
}
$claim = Invoke-RestMethod -UseBasicParsing -Method Post -Uri "$Origin/node-install/$Token/claim"
$lines = ($claim -replace "\r\n", "\n") -split "\n"
$nodeName = $lines[0].Trim()
$coreAddr = $lines[1].Trim()
$nodeKey = $lines[2].Trim()
$tlsPin = $lines[3].Trim()
$nodeTitle = if ($lines.Length -gt 4) { $lines[4].Trim() } else { '' }
$clientOrigin = if ($lines.Length -gt 5) { $lines[5].Trim() } else { '' }
$nodeId = if ($lines.Length -gt 6) { $lines[6].Trim() } else { '' }
$envLines = @(
  "DUQ_NODE_NAME=$nodeName",
  "DUQ_NODE_CORE_ADDR=$coreAddr",
  "DUQ_NODE_KEY=$nodeKey",
  "DUQ_NODE_TLS_PIN=$tlsPin"
)
if ($nodeTitle -ne '') { $envLines += "DUQ_NODE_TITLE=$nodeTitle" }
if ($clientOrigin -ne '') { $envLines += "DUQ_CLIENT_ORIGIN=$clientOrigin" }
if ($nodeId -ne '') { $envLines += "DUQ_NODE_ID=$nodeId" }
if ($voiceReady) {
  $envLines += "DUQ_NODE_WAKE_DIR=$wakeDir"
  $envLines += "DUQ_NODE_WAKE_THRESHOLD=0.5"
  $envLines += "DUQ_NODE_ONNX_LIB=$onnxDll"
}
$envFile = Join-Path $cfgDir "$nodeName.env"
$tmpEnv = Join-Path $cfgDir "$nodeName.env.tmp.$PID"
[System.IO.File]::WriteAllLines($tmpEnv, $envLines, [System.Text.UTF8Encoding]::new($false))
icacls.exe $tmpEnv /inheritance:r /grant:r "$($env:USERNAME):(R,W)" | Out-Null
Move-Item -Force $tmpEnv $envFile
$outFile = Join-Path $env:TEMP "duq-node-install-$PID.out"
$errFile = Join-Path $env:TEMP "duq-node-install-$PID.err"
try {
  $proc = Start-Process -FilePath $bin -ArgumentList @('install', '--env-file', $envFile) -Wait -PassThru -RedirectStandardOutput $outFile -RedirectStandardError $errFile
  if ($proc.ExitCode -ne 0) {
    $msg = if (Test-Path $errFile) { (Get-Content $errFile -Raw).Trim() } else { '' }
    if (-not $msg -and (Test-Path $outFile)) { $msg = (Get-Content $outFile -Raw).Trim() }
    if (-not $msg) { $msg = "duq-node install exited with code $($proc.ExitCode)" }
    throw $msg
  }
} finally {
  Remove-Item -Force -ErrorAction SilentlyContinue $outFile, $errFile
}
Write-Host "duq-node installed: $nodeName (voice=$voiceReady)"
`

// WindowsScript renders the one-command PowerShell installer for an unexpired invite token without consuming it.
func (m *Manager) WindowsScript(ctx context.Context, rawToken string) (string, bool, error) {
	ok, err := m.ValidInvite(ctx, rawToken)
	if err != nil || !ok {
		return "", false, err
	}
	origin := strings.TrimRight(m.deps.ClientOrigin, "/")
	return fmt.Sprintf(windowsInstallScriptTemplate, origin, rawToken), true, nil
}

const androidPageTemplate = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Pair Android Node — Duq</title>
<style>
body{margin:0;padding:24px 16px;background:#09090B;color:#F4F4F5;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;line-height:1.5}
.wrap{max-width:440px;margin:0 auto}
.card{background:#121215;border:1px solid rgba(255,255,255,.08);border-radius:14px;padding:18px;margin-bottom:14px}
h1{font-size:20px;margin:0 0 6px;letter-spacing:-.02em}
.muted{color:#8E8E98;font-size:14px;margin:0 0 14px}
.step{font-family:ui-monospace,Menlo,monospace;font-size:11px;letter-spacing:.08em;text-transform:uppercase;color:#8E8E98;margin-bottom:8px}
.btn{display:block;text-align:center;text-decoration:none;font-weight:600;font-size:15px;padding:12px 16px;border-radius:10px;background:#FACC15;color:#09090B}
.btn-ghost{background:#1A1A1F;color:#F4F4F5;border:1px solid rgba(255,255,255,.14)}
code{display:block;word-break:break-all;background:#09090B;border:1px solid rgba(255,255,255,.08);border-radius:8px;padding:10px;font-size:12px;color:#8E8E98;margin-top:10px}
</style>
</head>
<body>
<div class="wrap">
<div class="card">
<h1>Pair Android Node</h1>
<p class="muted">Install the Duq Node APK, then tap Pair to connect this phone to your Duq core.</p>
<div class="step">Step 1 · Install App</div>
<a class="btn btn-ghost" href="%s">Download Duq Node APK</a>
</div>
<div class="card">
<div class="step">Step 2 · Pair Device</div>
<a class="btn" href="%s">Pair this Android device</a>
<code>%s</code>
</div>
</div>
</body>
</html>
`

// AndroidPage renders a dark-themed onboarding page for an unexpired invite token without consuming it.
func (m *Manager) AndroidPage(ctx context.Context, rawToken string) (string, bool, error) {
	ok, err := m.ValidInvite(ctx, rawToken)
	if err != nil || !ok {
		return "", false, err
	}
	origin := strings.TrimRight(m.deps.ClientOrigin, "/")
	pairURL := fmt.Sprintf("duq://pair?origin=%s&token=%s", url.QueryEscape(origin), url.QueryEscape(rawToken))
	return fmt.Sprintf(
		androidPageTemplate,
		html.EscapeString(nodes.AndroidApkURL),
		html.EscapeString(pairURL),
		html.EscapeString(pairURL),
	), true, nil
}
