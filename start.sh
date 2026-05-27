#!/bin/bash

echo "=================================="
echo "Starting AI Fund Analysis System"
echo "=================================="

# 启动后端服务
echo ">>> Starting Backend (Go/Gin)..."
cd backend
go run main.go &
BACKEND_PID=$!
cd ..

# 启动前端服务
echo ">>> Starting Frontend (Vite/React)..."
cd frontend
npm run dev &
FRONTEND_PID=$!
cd ..

echo "=================================="
echo "Backend is running (PID: $BACKEND_PID) on http://localhost:8000"
echo "Frontend is running (PID: $FRONTEND_PID) on http://localhost:5173"
echo "Press [Ctrl+C] to stop both services."
echo "=================================="

# 捕获 Ctrl+C (SIGINT) 和终止信号 (SIGTERM)
trap "echo -e '\nStopping services...'; kill $BACKEND_PID $FRONTEND_PID; exit" INT TERM

# 等待后台进程执行
wait $BACKEND_PID $FRONTEND_PID
