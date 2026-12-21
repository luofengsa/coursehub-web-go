@echo off
setlocal
cd /d "%~dp0"
title CourseHub Web

if not exist "%~dp0coursehub-web.exe" (
    echo CourseHub executable was not found:
    echo %~dp0coursehub-web.exe
    pause
    exit /b 1
)

echo.
echo Starting CourseHub in this window...
echo Keep this window open while using CourseHub.
echo Closing this window stops the service.
echo.

"%~dp0coursehub-web.exe"

echo.
echo CourseHub service has stopped.
pause
