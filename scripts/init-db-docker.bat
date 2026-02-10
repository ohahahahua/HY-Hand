@echo off
chcp 65001 >nul
echo ====================================
echo HY-Hand 数据库初始化脚本
echo 使用 Docker 容器: keyworddb_postgres
echo ====================================
echo.

echo [1/3] 检查 Docker 容器状态...
docker ps | findstr keyworddb_postgres >nul
if errorlevel 1 (
    echo ❌ 容器未运行，正在启动...
    docker start keyworddb_postgres
    timeout /t 3 >nul
) else (
    echo ✅ 容器正在运行
)
echo.

echo [2/3] 创建数据库 hy_hand...
docker exec -it keyworddb_postgres psql -U postgres -c "CREATE DATABASE hy_hand;" 2>nul
if errorlevel 1 (
    echo ⚠️  数据库可能已存在，继续执行...
) else (
    echo ✅ 数据库创建成功
)
echo.

echo [3/3] 执行初始化脚本...
docker exec -i keyworddb_postgres psql -U postgres -d hy_hand < "%~dp0init-database.sql"
if errorlevel 1 (
    echo ❌ 初始化失败
    pause
    exit /b 1
) else (
    echo ✅ 数据库初始化完成
)
echo.

echo ====================================
echo 🎉 初始化成功！
echo ====================================
echo.
echo 下一步：
echo 1. 启动后端: cd hy-hand-backend ^&^& go run cmd/api/main.go
echo 2. 启动前端: cd hy-hand-frontend ^&^& npm run dev
echo.
pause
