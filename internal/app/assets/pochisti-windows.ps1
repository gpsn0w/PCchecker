# PCchecker — почистване на Windows 10/11
# Пуска се от "POCHISTI-WINDOWS.bat" (като администратор). Пита за всяка стъпка.
$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

function Ask($q) {
    Write-Host ""
    Write-Host $q -ForegroundColor Cyan
    $a = Read-Host "  [d] да / [n] не"
    return ($a -match '^(d|da|y|yes|д|да)$')
}
function Ok($m)   { Write-Host "  [ДОБРЕ] $m" -ForegroundColor Green }
function Info($m) { Write-Host "  $m" -ForegroundColor Gray }

$id = [Security.Principal.WindowsIdentity]::GetCurrent()
if (-not (New-Object Security.Principal.WindowsPrincipal($id)).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    Write-Host "Пусни POCHISTI-WINDOWS.bat с десен бутон > Изпълни като администратор." -ForegroundColor Yellow
    Read-Host "Enter за изход"; exit 1
}

Write-Host "=== PCchecker: почистване на Windows ===" -ForegroundColor Green
Write-Host "Нищо не се прави без да те питам. Всяка стъпка може да се пропусне."

# 1. Точка за възстановяване
if (Ask "1. Да направя ли точка за възстановяване (за да можеш да върнеш всичко)? (препоръчително)") {
    Enable-ComputerRestore -Drive "$env:SystemDrive\"
    Checkpoint-Computer -Description "PCchecker преди почистване" -RestorePointType MODIFY_SETTINGS
    if ($?) { Ok "Точката е направена." } else { Info "Не стана (Windows позволява 1 точка на 24 часа)." }
}

# 2. Предварително инсталирани ненужни приложения
$bloat = @(
  'king.com.CandyCrush*','king.com.*','*BubbleWitch*','*Disney*','*Spotify*','*TikTok*','*Instagram*','*Facebook*',
  '*Netflix*','*AmazonPrime*','*Clipchamp*','Microsoft.BingNews','Microsoft.BingWeather','Microsoft.BingSports',
  'Microsoft.BingFinance','Microsoft.GetHelp','Microsoft.Getstarted','Microsoft.MicrosoftSolitaireCollection',
  'Microsoft.MicrosoftOfficeHub','Microsoft.People','Microsoft.WindowsFeedbackHub','Microsoft.ZuneVideo',
  'Microsoft.MixedReality.Portal','Microsoft.SkypeApp','Microsoft.Todos','Microsoft.PowerAutomateDesktop',
  '*LinkedIn*','*McAfee*','*Norton*','*ExpressVPN*','*Booking*','*CyberLink*','*Dolby*Access*'
)
$found = @()
foreach ($b in $bloat) { $found += Get-AppxPackage -AllUsers -Name $b }
$found = $found | Sort-Object Name -Unique
if ($found.Count -gt 0) {
    Write-Host ""
    Write-Host "2. Намерих тези предварително инсталирани приложения:" -ForegroundColor Cyan
    $found | ForEach-Object { Info $_.Name }
    if (Ask "   Да ги махна ли? (магазинът, снимките, калкулаторът и др. важни НЕ са в списъка)") {
        foreach ($p in $found) {
            Remove-AppxPackage -Package $p.PackageFullName -AllUsers
            Get-AppxProvisionedPackage -Online | Where-Object DisplayName -eq $p.Name | Remove-AppxProvisionedPackage -Online | Out-Null
            Ok $p.Name
        }
    }
} else { Info "2. Няма ненужни предварително инсталирани приложения." }

# 3. Реклами и предложения
if (Ask "3. Да изключа ли рекламите и \"предложенията\" в Start, заключения екран и Settings?") {
    $cdm = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'
    foreach ($v in 'SilentInstalledAppsEnabled','SystemPaneSuggestionsEnabled','SubscribedContent-338388Enabled',
                   'SubscribedContent-338389Enabled','SubscribedContent-353694Enabled','SubscribedContent-353696Enabled',
                   'SubscribedContent-310093Enabled','SubscribedContent-338393Enabled','RotatingLockScreenOverlayEnabled',
                   'SoftLandingEnabled','PreInstalledAppsEnabled','OemPreInstalledAppsEnabled') {
        Set-ItemProperty -Path $cdm -Name $v -Value 0 -Type DWord
    }
    $adv = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'
    Set-ItemProperty -Path $adv -Name 'Start_IrisRecommendations' -Value 0 -Type DWord
    Set-ItemProperty -Path $adv -Name 'ShowSyncProviderNotifications' -Value 0 -Type DWord
    New-Item -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo' -Force | Out-Null
    Set-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo' -Name Enabled -Value 0 -Type DWord
    Ok "Рекламите са изключени."
}

# 4. Търсене в интернет от Start
if (Ask "4. Да спра ли търсенето в Bing от менюто Start (търси само в компютъра)?") {
    New-Item -Path 'HKCU:\Software\Policies\Microsoft\Windows\Explorer' -Force | Out-Null
    Set-ItemProperty -Path 'HKCU:\Software\Policies\Microsoft\Windows\Explorer' -Name 'DisableSearchBoxSuggestions' -Value 1 -Type DWord
    Ok "Start търси само в компютъра."
}

# 5. Телеметрия
if (Ask "5. Да намаля ли изпращането на данни към Microsoft (телеметрия) до минимум?") {
    New-Item -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection' -Force | Out-Null
    Set-ItemProperty -Path 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection' -Name 'AllowTelemetry' -Value 0 -Type DWord
    Set-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Privacy' -Name 'TailoredExperiencesWithDiagnosticDataEnabled' -Value 0 -Type DWord
    Stop-Service DiagTrack; Set-Service DiagTrack -StartupType Disabled
    Ok "Телеметрията е на минимум."
}

# 6. Програми при стартиране
Write-Host ""
Write-Host "6. Програми, които тръгват с Windows:" -ForegroundColor Cyan
Get-CimInstance Win32_StartupCommand | ForEach-Object { Info ("{0}  —  {1}" -f $_.Name, $_.Command) }
Info "Изключват се от: Ctrl+Shift+Esc > Стартиране (Startup apps) > десен бутон > Забрани."
if (Ask "   Да отворя ли Диспечера на задачите сега?") { Start-Process taskmgr }

# 7. Временни файлове
if (Ask "7. Да изтрия ли временните файлове (безопасно)?") {
    $before = (Get-PSDrive C).Free
    Remove-Item "$env:TEMP\*" -Recurse -Force
    Remove-Item "$env:SystemRoot\Temp\*" -Recurse -Force
    Start-Process cleanmgr -ArgumentList '/autoclean' -Wait
    $freed = [math]::Round(((Get-PSDrive C).Free - $before) / 1GB, 2)
    Ok "Освободени около $freed GB."
}

Write-Host ""
Write-Host "Готово! Рестартирай компютъра, за да влязат промените в сила." -ForegroundColor Green
Read-Host "Enter за изход"
