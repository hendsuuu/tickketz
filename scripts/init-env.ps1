# Membuat .env dari .env.example dan mengisi setiap rahasia dengan nilai acak.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$target = Join-Path $root '.env'

if (Test-Path -LiteralPath $target) {
    Write-Error '.env sudah ada, tidak diubah.'
}

$random = [System.Security.Cryptography.RandomNumberGenerator]::Create()
$lines = foreach ($line in [System.IO.File]::ReadAllLines((Join-Path $root '.env.example'))) {
    if ($line -cmatch '^[A-Z_]+_(SECRET|TOKEN|PASSWORD)=$') {
        $bytes = New-Object byte[] 24
        $random.GetBytes($bytes)
        $line + 'w' + [System.BitConverter]::ToString($bytes).Replace('-', '').ToLowerInvariant()
    }
    else {
        $line
    }
}
# UTF-8 tanpa BOM, karena Docker Compose membaca BOM sebagai bagian dari nama variabel pertama.
[System.IO.File]::WriteAllText($target, ($lines -join "`n") + "`n", (New-Object System.Text.UTF8Encoding $false))

Write-Output 'Berkas .env dibuat. Password admin ada di baris ADMIN_PASSWORD.'
