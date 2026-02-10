@echo off
echo ====================================
echo HY-Hand Development Environment
echo ====================================
echo.

REM 检查 Docker 是否运行
docker info > nul 2>&1
if errorlevel 1 (
    echo [ERROR] Docker is not running. Please start Docker first.
    pause
    exit /b 1
)

echo [INFO] Starting development environment...
echo.

REM 创建 agents.json 初始文件（如果不存在）
if not exist "..\traefik\dynamic\agents.json" (
    echo {"http":{"routers":{},"services":{}}} > ..\traefik\dynamic\agents.json
    echo [INFO] Created initial agents.json
)

REM 启动 docker-compose
cd ..
docker-compose -f docker-compose.dev.yml up --build

pause
