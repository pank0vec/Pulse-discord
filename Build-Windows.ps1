$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
Push-Location Source
try {
 go version
 if($LASTEXITCODE -ne 0){throw 'Go 1.24.12+ требуется'}
 go test -buildvcs=false -count=1 .
 if($LASTEXITCODE -ne 0){throw 'Тесты не прошли'}
 go run github.com/josephspurrier/goversioninfo/cmd/goversioninfo@v1.5.0 -64 -o pulse_windows_amd64.syso
 if($LASTEXITCODE -ne 0){throw 'Ошибка ресурсов Windows'}
 $env:GOOS='windows';$env:GOARCH='amd64';$env:CGO_ENABLED='0'
 go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o ..\Pulse.exe .
 if($LASTEXITCODE -ne 0){throw 'Ошибка сборки'}
}finally{Pop-Location}
python publish.py
if($LASTEXITCODE -ne 0){throw 'Ошибка списка SHA-256'}
