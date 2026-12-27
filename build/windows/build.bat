@echo off
setlocal enabledelayedexpansion
chcp 65001 >nul
rem este script fica em build\windows\ - a build precisa rodar a partir da
rem raiz do repositorio, onde esta o wails.json
cd /d "%~dp0..\.."

echo ============================================================
echo  OdontoArch - build Windows
echo ============================================================
echo.

set FALHOU=0

echo [1/5] Verificando Go...
where go >nul 2>nul
if errorlevel 1 (
    echo   ERRO: Go nao encontrado no PATH.
    echo   Instale em https://go.dev/dl/ ^(versao 1.24 ou mais nova^) e rode este script de novo.
    set FALHOU=1
    goto :fim
) else (
    for /f "tokens=*" %%v in ('go version') do echo   OK: %%v
)

echo [2/5] Verificando Node.js...
where node >nul 2>nul
if errorlevel 1 (
    echo   ERRO: Node.js nao encontrado no PATH.
    echo   Instale em https://nodejs.org/ ^(versao 20 ou mais nova^) e rode este script de novo.
    set FALHOU=1
    goto :fim
) else (
    for /f "tokens=*" %%v in ('node --version') do echo   OK: node %%v
)

echo [3/5] Verificando Wails CLI...
where wails >nul 2>nul
if errorlevel 1 (
    echo   Wails CLI nao encontrado no PATH. Instalando via "go install"...
    go install github.com/wailsapp/wails/v2/cmd/wails@latest
    where wails >nul 2>nul
    if errorlevel 1 (
        echo   ERRO: instalei o Wails mas ele nao apareceu no PATH.
        echo   Normalmente fica em "%%USERPROFILE%%\go\bin" - adicione essa pasta
        echo   na variavel de ambiente PATH do Windows, feche este terminal, abra
        echo   um novo e rode este script de novo.
        set FALHOU=1
        goto :fim
    )
)
for /f "tokens=*" %%v in ('wails version') do echo   OK: wails %%v

echo [4/5] Verificando NSIS ^(opcional - so gera o instalador^)...
where makensis >nul 2>nul
if errorlevel 1 (
    echo   AVISO: makensis nao encontrado no PATH. O build vai gerar o .exe do
    echo   programa normalmente, mas SEM o instalador. Se quiser o instalador,
    echo   instale o NSIS em https://nsis.sourceforge.io/Download e garanta que
    echo   a pasta dele esta no PATH, depois rode este script de novo.
    set TEM_NSIS=0
) else (
    echo   OK: NSIS encontrado.
    set TEM_NSIS=1
)

echo.
echo [5/5] Rodando "wails build -nsis"...
echo   ^(isso baixa dependencias do frontend e do sidecar de WhatsApp e
echo   compila tudo - pode demorar alguns minutos na primeira vez^)
echo.
call wails build -nsis
set WAILS_EXIT=%errorlevel%

echo.
echo ============================================================
echo  Resultado
echo ============================================================

if not "%WAILS_EXIT%"=="0" (
    echo   FALHOU: "wails build" terminou com erro ^(codigo %WAILS_EXIT%^).
    echo   Role o log acima ate achar a primeira linha com "ERROR" e me
    echo   mande esse trecho.
    set FALHOU=1
    goto :fim
)

if exist "whatsapp-sidecar\dist\odontoarch-whatsapp-sidecar.exe" (
    echo   OK: sidecar de WhatsApp compilado ^(whatsapp-sidecar\dist\odontoarch-whatsapp-sidecar.exe^)
    if not exist "build\bin" mkdir "build\bin"
    copy /y "whatsapp-sidecar\dist\odontoarch-whatsapp-sidecar.exe" "build\bin\odontoarch-whatsapp-sidecar.exe" >nul
    echo   OK: sidecar copiado tambem para build\bin\ - pode zipar so essa pasta
    echo       e mandar pra outro computador que funciona sem precisar instalar.
) else (
    echo   ERRO: sidecar de WhatsApp NAO foi encontrado apos o build.
    echo   O programa vai funcionar, mas a feature de Mensagens/WhatsApp
    echo   ficara desabilitada. Me avise se isso acontecer.
    set FALHOU=1
)

if exist "build\bin\odontoarch.exe" (
    echo   OK: programa compilado ^(build\bin\odontoarch.exe^)
) else (
    echo   ERRO: build\bin\odontoarch.exe nao foi gerado.
    set FALHOU=1
)

if "%TEM_NSIS%"=="1" (
    set INSTALLER_ACHADO=0
    for %%f in (build\bin\*installer*.exe) do set INSTALLER_ACHADO=1
    if "!INSTALLER_ACHADO!"=="1" (
        echo   OK: instalador gerado em build\bin\
    ) else (
        echo   AVISO: NSIS estava disponivel mas nao achei o instalador em build\bin\
    )
)

:fim
echo.
if "%FALHOU%"=="1" (
    echo ============================================================
    echo  Build terminou COM PROBLEMAS - veja as linhas ERRO acima.
    echo ============================================================
) else (
    echo ============================================================
    echo  Build concluido com sucesso.
    echo ============================================================
)
echo.
pause
