# Makes the key that launcher updates are signed with and puts it in the GitHub repository. Run it once, yourself:
#   powershell -ExecutionPolicy Bypass -File scripts/update-key.ps1
# The private key and its password stay on this computer and in GitHub's secrets. Copy the key file and the
# password somewhere safe: launchers that are out there accept updates of no other key.
$ErrorActionPreference = 'Stop'
$repo = 'SkyTeamExec/modkitsu'
$key = Join-Path $HOME '.modkitsu\update.key'
$tauri = Join-Path $PSScriptRoot '..\launcher\ui\node_modules\.bin\tauri.exe'
if (-not (Test-Path $tauri)) { throw 'Run "bun install" in launcher/ui first.' }

function Assert-Done($what) { if ($LASTEXITCODE -ne 0) { throw "$what failed." } }

# A second run must not replace a key that launchers already trust: it only uploads the one that is there.
if (-not (Test-Path $key)) {
    New-Item -ItemType Directory -Force (Split-Path $key) | Out-Null
    Write-Host 'Choose a password for the key (you will be asked for it again below).'
    & $tauri signer generate -w $key
    Assert-Done 'Making the key'
}

# cmd passes the file byte for byte; a PowerShell pipe would add a line break.
cmd /c "gh secret set TAURI_SIGNING_PRIVATE_KEY --repo $repo < `"$key`""
Assert-Done 'Storing the private key'
Write-Host 'Type the same password once more, so that the release can use the key.'
gh secret set TAURI_SIGNING_PRIVATE_KEY_PASSWORD --repo $repo
Assert-Done 'Storing the password'
gh variable set MODKITSU_UPDATE_PUBKEY --repo $repo --body (Get-Content -Raw "$key.pub").Trim()
Assert-Done 'Storing the public key'
Write-Host "Done. Keep a copy of $key and its password outside this computer."
