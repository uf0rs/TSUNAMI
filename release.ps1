# release.ps1 — сборка релиза TSUNAMI: RU/EN архивы для GitHub Releases.
# Запуск:  powershell -ExecutionPolicy Bypass -File release.ps1
# Результат: dist\TSUNAMI-win64-ru.zip, dist\TSUNAMI-win64-en.zip
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $MyInvocation.MyCommand.Path

# 1) сборка всех бинарей
& powershell -ExecutionPolicy Bypass -File "$root\build.ps1"
if ($LASTEXITCODE -ne 0) { throw "build.ps1 failed" }

$stage = Join-Path $root 'dist\_stage'
Remove-Item $stage -Recurse -Force -ErrorAction SilentlyContinue

function Make-Zip($lang, $readme) {
    Remove-Item $stage -Recurse -Force -ErrorAction SilentlyContinue
    New-Item -ItemType Directory $stage | Out-Null
    Copy-Item "$root\dist\hub.exe" "$stage\uf0rs.stres.exe"
    Copy-Item "$root\LICENSE" "$stage\LICENSE"
    Copy-Item "$root\$readme" "$stage\$readme"
    if ($lang) { [IO.File]::WriteAllText("$stage\lang", $lang, (New-Object Text.UTF8Encoding($false))) }
    $zip = "$root\dist\TSUNAMI-win64-$lang.zip"
    Remove-Item $zip -Force -ErrorAction SilentlyContinue
    Compress-Archive -Path "$stage\*" -DestinationPath $zip -Force
    Write-Host ("{0}: {1:N1} MB" -f $zip, ((Get-Item $zip).Length / 1MB))
}

Make-Zip 'ru' 'README.ru.md'
Make-Zip 'en' 'README.md'

# FREE-версия: урезанный exe, оба README, без файла lang — первый запуск
# предлагает выбор языка, и каждый запуск открывает канал @uf0rs
Remove-Item $stage -Recurse -Force -ErrorAction SilentlyContinue
New-Item -ItemType Directory $stage | Out-Null
Copy-Item "$root\dist\tsunami-free.exe" "$stage\uf0rs.stres.exe"
Copy-Item "$root\LICENSE" "$stage\LICENSE"
Copy-Item "$root\README.md" "$stage\README.md"
Copy-Item "$root\README.ru.md" "$stage\README.ru.md"
$zipFree = "$root\dist\TSUNAMI-free-win64.zip"
Remove-Item $zipFree -Force -ErrorAction SilentlyContinue
Compress-Archive -Path "$stage\*" -DestinationPath $zipFree -Force
Write-Host ("{0}: {1:N1} MB" -f $zipFree, ((Get-Item $zipFree).Length / 1MB))

Remove-Item $stage -Recurse -Force -ErrorAction SilentlyContinue
Write-Host "RELEASE ASSETS READY"
