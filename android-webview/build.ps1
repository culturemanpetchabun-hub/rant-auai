# สร้าง AUAI-MTTeacher-android.apk แบบ WebView (ไม่ใช้ Gradle ไม่ต้องดาวน์โหลดอะไร ใช้เครื่องมือที่มากับ Android Studio)
# รัน: powershell -ExecutionPolicy Bypass -File build.ps1
# เซ็นด้วยกุญแจเดิมใน ..\..\android-package (signing.keystore + signing-key-info.txt) จึงติดตั้งทับแอปเดิมได้
# อัปเดตแอปครั้งต่อไป: เพิ่มเลขใน version.txt ทีละ 1 แล้วรันใหม่
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$sdk = Join-Path $env:LOCALAPPDATA 'Android\Sdk'
$bt = (Get-ChildItem (Join-Path $sdk 'build-tools') | Sort-Object Name -Descending)[0].FullName
$plat = (Get-ChildItem (Join-Path $sdk 'platforms') | Sort-Object Name -Descending)[0].FullName
$jar = Join-Path $plat 'android.jar'
$env:JAVA_HOME = 'C:\Program Files\Android\Android Studio\jbr'
$env:Path = "$env:JAVA_HOME\bin;$env:Path"
$vc = [int](Get-Content version.txt)
$out = Join-Path $PSScriptRoot '..\..\AUAI-MTTeacher-android.apk'

Remove-Item -Recurse -Force build -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force build\compiled, build\gen, build\classes, build\dex, build\assets\web\icons | Out-Null
Copy-Item ..\index.html, ..\manifest.webmanifest, ..\privacy.html build\assets\web\
Copy-Item ..\icons\*.png build\assets\web\icons\

& "$bt\aapt2.exe" compile --dir res -o build\compiled\res.zip
if ($LASTEXITCODE) { throw 'aapt2 compile failed' }
& "$bt\aapt2.exe" link -o build\base.apk -I $jar --manifest AndroidManifest.xml -R build\compiled\res.zip --java build\gen --min-sdk-version 24 --target-sdk-version 35 --version-code $vc --version-name "2.$vc" --auto-add-overlay
if ($LASTEXITCODE) { throw 'aapt2 link failed' }
$srcs = Get-ChildItem -Recurse -Filter *.java src, build\gen | ForEach-Object { $_.FullName }
& javac --release 17 -encoding UTF-8 -nowarn -classpath $jar -d build\classes $srcs
if ($LASTEXITCODE) { throw 'javac failed' }
$classes = Get-ChildItem -Recurse -Filter *.class build\classes | ForEach-Object { $_.FullName }
& "$bt\d8.bat" --release --min-api 24 --lib $jar --output build\dex $classes
if ($LASTEXITCODE) { throw 'd8 failed' }
Copy-Item build\dex\classes.dex build\classes.dex
Push-Location build
# ใส่ไฟล์แอปเองด้วยทางแบบ / (ถ้าใช้ aapt2 -A บน Windows จะได้ \ ทำให้ Android หาไฟล์ไม่เจอ)
$assets = Get-ChildItem -Recurse -File assets | ForEach-Object { 'assets/' + $_.FullName.Substring((Resolve-Path assets).Path.Length + 1).Replace('\', '/') }
& "$bt\aapt.exe" add base.apk classes.dex @assets | Out-Null
if ($LASTEXITCODE) { throw 'aapt add failed' }
Pop-Location
& "$bt\zipalign.exe" -f -p 4 build\base.apk build\aligned.apk
if ($LASTEXITCODE) { throw 'zipalign failed' }

# อ่านรหัสกุญแจจากไฟล์ (ไม่แสดงบนจอ) แล้วส่งให้ apksigner ทางตัวแปรสภาพแวดล้อม
$keyDir = Join-Path $PSScriptRoot '..\..\android-package'
$info = Get-Content (Join-Path $keyDir 'signing-key-info.txt')
function Get-KeyField($label) { ($info | Where-Object { $_ -like "$label*" } | Select-Object -First 1) -replace "^$([regex]::Escape($label))\s*", '' }
$env:MT_KS_PASS = (Get-KeyField 'Key store password:').Trim()
$env:MT_KEY_PASS = (Get-KeyField 'Key password:').Trim()
$alias = (Get-KeyField 'Key alias:').Trim()
& "$bt\apksigner.bat" sign --ks (Join-Path $keyDir 'signing.keystore') --ks-key-alias $alias --ks-pass env:MT_KS_PASS --key-pass env:MT_KEY_PASS --out $out build\aligned.apk
$code = $LASTEXITCODE
Remove-Item Env:MT_KS_PASS, Env:MT_KEY_PASS
if ($code) { throw 'apksigner failed' }
& "$bt\apksigner.bat" verify $out
if ($LASTEXITCODE) { throw 'verify failed' }
Write-Host "Done: $out (versionCode $vc)"
