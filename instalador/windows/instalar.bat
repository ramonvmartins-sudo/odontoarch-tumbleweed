@echo off
rem Instalador do OdontoArch: abre o instalar.ps1 pedindo permissao de administrador.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0instalar.ps1" %*
