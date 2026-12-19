# สร้าง AUAI-MTTeacher.exe (ต้องมี Go) · รันจากโฟลเดอร์ desktop: powershell -File build.ps1
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
Remove-Item -Recurse -Force web -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force web\icons | Out-Null
Copy-Item ..\index.html, ..\manifest.webmanifest, ..\sw.js, ..\privacy.html web\
Copy-Item ..\icons\*.png web\icons\
Copy-Item -Recurse fonts web\fonts
go build -trimpath -ldflags "-s -w -H windowsgui" -o ..\..\AUAI-MTTeacher.exe .
Write-Host "Done: ..\..\AUAI-MTTeacher.exe"
