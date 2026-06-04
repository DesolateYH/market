@echo off
setlocal enabledelayedexpansion

rem ============================================================
rem  AI Fund Analysis System - Windows launcher
rem  Mirrors start.sh for running natively on Windows (cmd).
rem ============================================================

rem --- Resolve project root (folder this script lives in) ---
set "ROOT_DIR=%~dp0"
if "%ROOT_DIR:~-1%"=="\" set "ROOT_DIR=%ROOT_DIR:~0,-1%"

rem --- Ports (override by setting PORT / FRONTEND_PORT beforehand) ---
if "%PORT%"=="" set "PORT=8000"
if "%FRONTEND_PORT%"=="" set "FRONTEND_PORT=5173"
set "BACKEND_PORT=%PORT%"

rem --- Require commands -----------------------------------------
call :require_command go || goto :fail
call :require_command npm || goto :fail
call :require_command node || goto :fail

rem --- Ensure ports are free ------------------------------------
call :ensure_port_free %BACKEND_PORT% || goto :fail
call :ensure_port_free %FRONTEND_PORT% || goto :fail

rem --- Ensure frontend dependencies -----------------------------
if not exist "%ROOT_DIR%\frontend\node_modules" (
  echo Installing frontend dependencies...
  pushd "%ROOT_DIR%\frontend"
  call npm ci || (popd & goto :fail)
  popd
)

rem rolldown is a native dep; reinstall if it can't be loaded on this arch
pushd "%ROOT_DIR%\frontend"
node -e "import('rolldown')" >nul 2>&1
if errorlevel 1 (
  echo Repairing frontend native dependencies for the current Node.js architecture...
  call npm install || (popd & goto :fail)
)
popd

echo ==================================
echo Starting AI Fund Analysis System
echo ==================================

echo ^>^>^> Starting Backend on http://localhost:%BACKEND_PORT%
start "AI Fund Backend" cmd /k "cd /d "%ROOT_DIR%\backend" && set PORT=%BACKEND_PORT% && go run main.go"

echo ^>^>^> Starting Frontend on http://localhost:%FRONTEND_PORT%
start "AI Fund Frontend" cmd /k "cd /d "%ROOT_DIR%\frontend" && npm run dev -- --host 127.0.0.1 --port %FRONTEND_PORT%"

echo ==================================
echo Backend  : http://localhost:%BACKEND_PORT%   (window: "AI Fund Backend")
echo Frontend : http://localhost:%FRONTEND_PORT%   (window: "AI Fund Frontend")
echo Close each window to stop that service.
echo ==================================

endlocal
exit /b 0

rem ============================================================
rem  Helpers
rem ============================================================

:require_command
where %1 >nul 2>&1
if errorlevel 1 (
  echo Missing required command: %1
  exit /b 1
)
exit /b 0

:ensure_port_free
netstat -ano -p tcp | findstr /r /c:":%1 .*LISTENING" >nul 2>&1
if not errorlevel 1 (
  echo Port %1 is already in use.
  exit /b 1
)
exit /b 0

:fail
echo.
echo Startup aborted.
endlocal
exit /b 1
