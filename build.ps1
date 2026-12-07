# ============================================================
#  StressForge — сборка
#  1) agent-template.exe  — агент БЕЗ окна консоли (фон)
#  2) dist\hub.exe        — главный софт (агент вшит внутрь)
#  3) dist\tsunami-free.exe — бесплатная урезанная версия (FREE)
#  4) тест-серверы fakemc / fakeweb / mcprobe
#  5) команда uf0rs.stres — запуск хаба из любого терминала
#  Запуск:  powershell -ExecutionPolicy Bypass -File build.ps1
# ============================================================
$ErrorActionPreference = "Stop"
$root = $PSScriptRoot

$go = "C:\Program Files\Go\bin\go.exe"
if (-not (Test-Path $go)) { $go = "go" }
$env:Path += ";C:\Program Files\Go\bin"
$env:CGO_ENABLED = "0"

Push-Location $root
try {
    Write-Host "[1/5] Сборка агента (фон, без окна)..." -ForegroundColor Cyan
    & $go build -trimpath -ldflags "-s -w -H=windowsgui" -o "$root\cmd\hub\agent-template.exe" ./cmd/agent
    if ($LASTEXITCODE -ne 0) { throw "Ошибка сборки агента" }

    Write-Host "[2/5] Сборка хаба (агент вшит внутрь)..." -ForegroundColor Cyan
    New-Item -ItemType Directory -Force -Path "$root\dist" | Out-Null
    & $go build -trimpath -ldflags "-s -w" -o "$root\dist\hub.exe" ./cmd/hub
    if ($LASTEXITCODE -ne 0) { throw "Ошибка сборки хаба" }

    Write-Host "[3/5] Бесплатная версия (FREE)..." -ForegroundColor Cyan
    & $go build -trimpath -ldflags "-s -w -X main.edition=free" -o "$root\dist\tsunami-free.exe" ./cmd/hub
    if ($LASTEXITCODE -ne 0) { throw "Ошибка сборки FREE-версии" }

    Write-Host "[4/5] Тест-серверы fakemc, fakeweb, mcprobe..." -ForegroundColor Cyan
    & $go build -trimpath -ldflags "-s -w" -o "$root\dist\fakemc.exe" ./cmd/fakemc
    if ($LASTEXITCODE -ne 0) { throw "Ошибка сборки fakemc" }
    & $go build -trimpath -ldflags "-s -w" -o "$root\dist\fakeweb.exe" ./cmd/fakeweb
    if ($LASTEXITCODE -ne 0) { throw "Ошибка сборки fakeweb" }
    & $go build -trimpath -ldflags "-s -w" -o "$root\dist\mcprobe.exe" ./cmd/mcprobe
    if ($LASTEXITCODE -ne 0) { throw "Ошибка сборки mcprobe" }

    Write-Host "[5/5] Установка команды uf0rs.stres..." -ForegroundColor Cyan
    $bin = "$env:LOCALAPPDATA\uf0rs\bin"
    New-Item -ItemType Directory -Force -Path $bin | Out-Null
    Copy-Item "$root\dist\hub.exe" "$bin\uf0rs.stres.exe" -Force
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if ($null -eq $userPath) { $userPath = "" } # свежий профиль: PATH ещё не существует
    if ($userPath -notlike "*$bin*") {
        $newPath = ($userPath.TrimEnd(";") + ";" + $bin).TrimStart(";")
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
        Write-Host "  PATH пользователя дополнен: $bin" -ForegroundColor DarkGray
    }

    $hub = Get-Item "$root\dist\hub.exe"
    $ag = Get-Item "$root\cmd\hub\agent-template.exe"
    Write-Host ""
    Write-Host "  dist\hub.exe            $([math]::Round($hub.Length/1MB,1)) МБ  — главный софт" -ForegroundColor Green
    Write-Host "  шаблон агента (фон)     $([math]::Round($ag.Length/1MB,1)) МБ  — вшит в hub.exe" -ForegroundColor Green
    Write-Host "  команда                 uf0rs.stres  — из ЛЮБОГО нового терминала" -ForegroundColor Green
    Write-Host ""
    Write-Host "  Запуск: uf0rs.stres   (или dist\hub.exe)" -ForegroundColor Yellow
    Write-Host "  Пункт [6] создаст agent.exe для другого ПК — он работает в фоне, без окна." -ForegroundColor Yellow
}
finally {
    Pop-Location
}
