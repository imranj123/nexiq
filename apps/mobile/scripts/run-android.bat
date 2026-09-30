@echo off
setlocal enabledelayedexpansion
rem
rem NEXIQ Android build manager - windows.
rem
rem A menu rather than a one-shot script, because the things that go wrong here
rem are stateful: a stale Metro holding 8081, a squatter on 8787 that outranks
rem the cloud server, an `adb reverse` Expo overwrote during its own build.
rem Those are easier to see and end than to guess at.
rem
rem The ordering rule the "Run on device" option exists to enforce:
rem `expo run:android` adds its own `tcp:8787 -> tcp:8787` forward, which sends
rem the app to whatever is listening on 8787 on this machine rather than to the
rem cloud dev server. So the build runs with its bundler off, the forwards are
rem applied after it, and Metro is started last - on a port checked to be free,
rem since Metro silently moves to 8082 otherwise and the forward then points at
rem nothing.

cd /d "%~dp0.."

if "%METRO_PORT%"=="" set METRO_PORT=8081
if "%CLOUD_PORT%"=="" set CLOUD_PORT=8788
set APP_PORT=8787

:menu
cls
echo.
echo    _  _  ___ __  __ ___   ___
echo   ^| \^| ^|^| __^|\ \/ /^|_ _^| / _ \
echo   ^| .` ^|^| _^|  ^>  ^<  ^| ^| ^| (_) ^|
echo   ^|_^|\_^|^|___^|/_/\_\^|___^| \__\_\
echo             Android build manager
echo.

call :device_status
call :port_status Metro %METRO_PORT%
call :port_status Cloud %CLOUD_PORT%
echo   Forwards
for /f "tokens=2,3" %%a in ('adb reverse --list 2^>nul') do echo              %%a -^> %%b

echo.
echo   1  Run on device        build, install, forward, then Metro
echo   2  Metro only
echo   3  Cloud dev server     on %CLOUD_PORT%
echo   4  Re-apply forwards    %APP_PORT% -^> %CLOUD_PORT%, %METRO_PORT% -^> %METRO_PORT%
echo   5  Stop a process       free a held port
echo   6  Refresh
echo   q  Quit
echo.
set "choice="
set /p "choice=  > "

if /i "%choice%"=="1" goto run_on_device
if /i "%choice%"=="2" goto metro_only
if /i "%choice%"=="3" goto cloud
if /i "%choice%"=="4" goto forwards_only
if /i "%choice%"=="5" goto stop_menu
if /i "%choice%"=="6" goto menu
if /i "%choice%"=="q" exit /b 0
goto menu

rem --- status ------------------------------------------------------------------

:device_status
set DEVICES=0
set MODEL=
for /f "skip=1 tokens=1,2,*" %%a in ('adb devices -l 2^>nul') do (
  if "%%b"=="device" (
    set /a DEVICES+=1
    for %%t in (%%c) do (
      set "tok=%%t"
      if "!tok:~0,6!"=="model:" set "MODEL=!tok:~6!"
    )
  )
)
if %DEVICES%==0 (
  echo   Device     none
) else (
  if %DEVICES% GTR 1 (
    echo   Device     !MODEL!  ^(+more^)
  ) else (
    echo   Device     !MODEL!
  )
)
exit /b 0

:port_status
rem %1 label, %2 port
set "HOLDERS="
for /f "tokens=5" %%p in ('netstat -ano -p tcp ^| findstr /r /c:"LISTENING" ^| findstr /c:":%2 "') do (
  set "HOLDERS=!HOLDERS! %%p"
)
if "!HOLDERS!"=="" (
  echo   %~1      port %2  free
) else (
  echo   %~1      port %2  in use ^(pid!HOLDERS!^)
)
exit /b 0

rem --- actions -----------------------------------------------------------------

:require_device
set DEVICES=0
for /f "skip=1 tokens=1,2" %%a in ('adb devices 2^>nul') do if "%%b"=="device" set /a DEVICES+=1
if %DEVICES%==0 (
  echo.
  echo   No device. Plug one in, or pair over wireless debugging.
  exit /b 1
)
exit /b 0

:apply_forwards
adb reverse tcp:%METRO_PORT% tcp:%METRO_PORT% >nul && echo   -^> metro   %METRO_PORT% -^> %METRO_PORT%
adb reverse tcp:%APP_PORT% tcp:%CLOUD_PORT% >nul && echo   -^> cloud   %APP_PORT% -^> %CLOUD_PORT%
exit /b 0

:free_metro_port
set "HOLDERS="
for /f "tokens=5" %%p in ('netstat -ano -p tcp ^| findstr /r /c:"LISTENING" ^| findstr /c:":%METRO_PORT% "') do set "HOLDERS=!HOLDERS! %%p"
if "!HOLDERS!"=="" exit /b 0
echo.
echo   Port %METRO_PORT% is held by pid!HOLDERS!
echo   Metro would move to another port and the forward would point at nothing.
set "yn="
set /p "yn=  End it? [y/N] "
if /i not "!yn!"=="y" exit /b 1
for %%p in (!HOLDERS!) do taskkill /PID %%p /F >nul 2>&1
exit /b 0

:run_on_device
call :require_device || goto after
echo.
echo   ==^> Building and installing ^(bundler off; started last^)
call npx expo run:android --no-bundler
if errorlevel 1 goto after
echo.
echo   ==^> Port forwards
call :apply_forwards
call :free_metro_port
echo.
echo   ==^> Metro
call npx expo start --dev-client --port %METRO_PORT%
goto after

:metro_only
call :free_metro_port
call npx expo start --dev-client --port %METRO_PORT%
goto after

:cloud
echo.
echo   Starting the cloud dev server on %CLOUD_PORT% ^(Ctrl+C to stop^)
echo.
pushd ..\..
set NEXIQ_API_ADDR=:%CLOUD_PORT%
call node cloud/dev-server.mjs
popd
goto after

:forwards_only
call :require_device || goto after
echo.
call :apply_forwards
goto after

:stop_menu
echo.
echo   What is listening
set FOUND=0
for %%q in (%METRO_PORT% 8082 %APP_PORT% %CLOUD_PORT%) do (
  for /f "tokens=5" %%p in ('netstat -ano -p tcp ^| findstr /r /c:"LISTENING" ^| findstr /c:":%%q "') do (
    set FOUND=1
    for /f "tokens=1" %%n in ('tasklist /fi "PID eq %%p" /nh /fo table 2^>nul') do echo      %%q    %%p    %%n
  )
)
if %FOUND%==0 (
  echo      nothing on %METRO_PORT%, 8082, %APP_PORT%, %CLOUD_PORT%
  goto after
)
echo.
set "pid="
set /p "pid=  PID to end (or 'all', blank to cancel): "
if "!pid!"=="" goto after
if /i "!pid!"=="all" (
  for %%q in (%METRO_PORT% 8082 %APP_PORT% %CLOUD_PORT%) do (
    for /f "tokens=5" %%p in ('netstat -ano -p tcp ^| findstr /r /c:"LISTENING" ^| findstr /c:":%%q "') do (
      taskkill /PID %%p /F >nul 2>&1 && echo   ended %%p
    )
  )
) else (
  taskkill /PID !pid! /F >nul 2>&1 && echo   ended !pid! || echo   could not end !pid!
)
goto after

:after
echo.
pause
goto menu
