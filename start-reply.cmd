@echo off
setlocal EnableExtensions DisableDelayedExpansion
pushd "%~dp0" || exit /b 1

set "REPLY_CONFIG=config\config.yaml"
set "REPLY_BIN=dist\reply.exe"
set "REPLY_BUILD_BIN=dist\reply-build-%RANDOM%-%RANDOM%.exe"
set "REPLY_PORT=8083"
set "REPLY_URL=http://127.0.0.1:%REPLY_PORT%"

if not exist "%REPLY_CONFIG%" (
    echo Missing "%REPLY_CONFIG%".
    goto :failed
)
for %%T in (go docker) do (
    where %%T >nul 2>&1
    if errorlevel 1 (
        echo Required command %%T was not found on PATH.
        goto :failed
    )
)

call :findPnpm
if errorlevel 1 goto :failed

call :checkReplyPort check
if errorlevel 1 goto :failed

docker info --format "{{.ServerVersion}}" >nul 2>&1
if errorlevel 1 (
    echo Starting Docker Desktop...
    docker desktop start --detach
    if errorlevel 1 (
        echo Open Docker Desktop manually, then run this script again.
        goto :failed
    )
    call :waitForDocker
    if errorlevel 1 (
        echo Docker did not become ready within 90 seconds.
        goto :failed
    )
)

echo Starting Reply MySQL and Qdrant containers...
docker start reply-mysql reply-qdrant
if errorlevel 1 goto :failed

echo Waiting for MySQL and Qdrant...
call :waitForServices
if errorlevel 1 (
    echo MySQL or Qdrant did not become ready. Check Docker Desktop.
    goto :failed
)

call :buildReply
if errorlevel 1 (
    echo Reply build failed. See the output above.
    goto :failed
)

call :checkReplyPort restart
if errorlevel 1 goto :failed
move /y "%REPLY_BUILD_BIN%" "%REPLY_BIN%" >nul
if errorlevel 1 (
    echo Could not replace "%REPLY_BIN%".
    goto :failed
)

echo Starting "%REPLY_BIN%". Dashboard: %REPLY_URL%/dashboard/login
echo Keep this window open while using Reply. Press Ctrl+C to stop Reply.
"%REPLY_BIN%" -config "%REPLY_CONFIG%"
if errorlevel 1 goto :failed
echo Reply has exited. See the output above for startup errors.

pause
popd
exit /b 0

:failed
if exist "%REPLY_BUILD_BIN%" del /q "%REPLY_BUILD_BIN%"
pause
popd
exit /b 1

:findPnpm
if defined PNPM_HOME set "PATH=%PATH%;%PNPM_HOME%"
set "PATH=%PATH%;%APPDATA%\npm;%LOCALAPPDATA%\pnpm"
where pnpm >nul 2>&1
if not errorlevel 1 (
    set "REPLY_PNPM=pnpm"
    exit /b 0
)
where corepack >nul 2>&1
if not errorlevel 1 (
    set "REPLY_PNPM=corepack pnpm"
    exit /b 0
)
echo Could not find pnpm or Node.js Corepack. Check the Node.js installation and PATH.
exit /b 1

:buildReply
echo Building the workflow editor...
call %REPLY_PNPM% --dir flowgram-editor install --frozen-lockfile
if errorlevel 1 exit /b 1
call %REPLY_PNPM% --dir flowgram-editor build
if errorlevel 1 exit /b 1

echo Building the frontend and widget SDK...
call %REPLY_PNPM% --dir web install --frozen-lockfile
if errorlevel 1 exit /b 1
call %REPLY_PNPM% --dir web build
if errorlevel 1 exit /b 1

echo Building the Go server...
if not exist "dist\" mkdir "dist"
go build -o "%REPLY_BUILD_BIN%" ./cmd/server
exit /b %ERRORLEVEL%

:checkReplyPort
powershell.exe -NoLogo -NoProfile -Command ^
    "$ErrorActionPreference = 'Stop';" ^
    "$expected = [IO.Path]::GetFullPath($env:REPLY_BIN);" ^
    "$owners = Get-NetTCPConnection -LocalPort ([int]$env:REPLY_PORT) -State Listen -ErrorAction SilentlyContinue | Select-Object -ExpandProperty OwningProcess -Unique;" ^
    "$running = foreach ($owner in $owners) { $process = Get-Process -Id $owner -ErrorAction SilentlyContinue; if ($process) { if ($process.Path -ne $expected) { throw ('Port ' + $env:REPLY_PORT + ' is in use by another process (PID ' + $owner + ').') }; $process } };" ^
    "if ('%~1' -eq 'restart') { foreach ($process in $running) { if (!$process.HasExited) { Write-Host 'Stopping the previous Reply instance...'; Stop-Process -InputObject $process; if (!$process.WaitForExit(10000)) { throw 'The previous Reply instance did not exit.' } } } }"
exit /b %ERRORLEVEL%

:waitForDocker
powershell.exe -NoLogo -NoProfile -Command ^
    "$deadline = (Get-Date).AddSeconds(90); do { docker info --format '{{.ServerVersion}}' 2>$null | Out-Null; if ($LASTEXITCODE -eq 0) { exit 0 }; Start-Sleep -Seconds 2 } while ((Get-Date) -lt $deadline); exit 1"
exit /b %ERRORLEVEL%

:waitForServices
powershell.exe -NoLogo -NoProfile -Command ^
    "$deadline = (Get-Date).AddSeconds(90); do { $mysql = docker inspect --format '{{.State.Health.Status}}' reply-mysql 2>$null; if ($mysql -eq 'healthy') { try { if ((Invoke-WebRequest 'http://127.0.0.1:6333/readyz' -UseBasicParsing -TimeoutSec 3 -ErrorAction Stop).StatusCode -eq 200) { exit 0 } } catch {} }; Start-Sleep -Seconds 2 } while ((Get-Date) -lt $deadline); exit 1"
exit /b %ERRORLEVEL%
