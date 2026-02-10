@echo off
echo ====================================
echo Building Agent Docker Image
echo ====================================
echo.

cd /d %~dp0..

echo [INFO] Building hy-hand-agent:latest...
docker build -t hy-hand-agent:latest -f hy-hand-backend/Dockerfile.agent hy-hand-backend

if errorlevel 1 (
    echo [ERROR] Failed to build agent image
    pause
    exit /b 1
)

echo.
echo [SUCCESS] Agent image built successfully!
echo.
docker images hy-hand-agent

pause
