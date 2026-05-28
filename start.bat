@echo off
echo ==================================
echo Starting AI Fund Analysis System
echo ==================================

echo ^>^>^> Starting Backend (Go/Gin)...
start "Backend Server" cmd /k "cd backend && go run main.go"

echo ^>^>^> Starting Frontend (Vite/React)...
start "Frontend Server" cmd /k "cd frontend && if not exist node_modules npm ci && npm run dev -- --host 127.0.0.1 --port 5173"

echo ==================================
echo Backend and Frontend are running in separate terminal windows.
echo - Backend: http://localhost:8000
echo - Frontend: http://localhost:5173
echo.
echo To stop the services, simply close the new terminal windows.
echo ==================================
pause
