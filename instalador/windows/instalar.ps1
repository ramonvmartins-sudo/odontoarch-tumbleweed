# Instalador do OdontoArch para Windows.
#
# Instala as ferramentas de compilação (Go, Node.js e Wails CLI), baixa a
# última versão publicada no GitHub, compila nesta máquina e instala em
# C:\OdontoArch\app. As mesmas ferramentas são usadas depois pela
# atualização automática, que roda com o usuário comum: por isso a pasta
# C:\OdontoArch fica com permissão de escrita para o grupo Usuários.
#
# Uso (normalmente pelo instalar.bat, que pede permissão de administrador):
#   powershell -ExecutionPolicy Bypass -File instalar.ps1 [-Versao v1.2.0] [-Fonte C:\pasta\do\codigo]
#
# Binários prontos: se houver um odontoarch.exe ao lado deste script (é o
# caso do OdontoArch-Setup.exe), ou com -Binarios <pasta>, ele instala as
# mesmas ferramentas mas não compila: copia odontoarch.exe,
# odontoarch-whatsapp-sidecar.exe e odontoarch.ico dessa pasta. A versão
# vem do versao.txt da mesma pasta.
param(
    [string]$Versao = "",
    [string]$Fonte = "",
    [string]$Binarios = ""
)

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$Repo = "ramonvmartins-sudo/odontoarch-tumbleweed"
$WailsVersion = "v2.13.0"
$Raiz = "C:\OdontoArch"
$AppDir = Join-Path $Raiz "app"
$Tools = Join-Path $Raiz "ferramentas"
$ToolsBin = Join-Path $Tools "bin"
$LogDir = Join-Path $Raiz "logs"
$BuildDir = Join-Path $Raiz "instalacao"
# Toolchain do Go usado pelo wails build (aqui e na atualização automática).
# O Go 1.27 quebra a geração de bindings do Wails v2.13; "+auto" ainda deixa
# o Go subir de versão se um go.mod futuro pedir uma mais nova.
$GoToolchain = "go1.25.7+auto"

if (-not $Binarios -and -not $Fonte -and (Test-Path (Join-Path $PSScriptRoot "odontoarch.exe"))) {
    $Binarios = $PSScriptRoot
}

# --- administrador ------------------------------------------------------------
$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $isAdmin) {
    $argsList = @("-ExecutionPolicy", "Bypass", "-File", "`"$PSCommandPath`"")
    if ($Versao) { $argsList += @("-Versao", $Versao) }
    if ($Fonte) { $argsList += @("-Fonte", "`"$Fonte`"") }
    if ($Binarios) { $argsList += @("-Binarios", "`"$Binarios`"") }
    # -Wait: o OdontoArch-Setup.exe apaga a pasta temporária quando este
    # processo termina, e o processo elevado ainda precisa dela.
    Start-Process powershell -Verb RunAs -Wait -ArgumentList $argsList
    exit
}

New-Item -ItemType Directory -Force -Path $AppDir, $ToolsBin, $LogDir | Out-Null
# Grupo Usuários (S-1-5-32-545) com permissão de modificar: a atualização
# automática e o log rodam sem administrador.
& icacls $Raiz /grant "*S-1-5-32-545:(OI)(CI)M" /T /Q | Out-Null

$Log = Join-Path $LogDir ("instalacao-{0}.log" -f (Get-Date -Format "yyyyMMdd-HHmmss"))
Start-Transcript -Path $Log | Out-Null

function Passo($texto) { Write-Host ""; Write-Host "== $texto" -ForegroundColor Cyan }

function Atualizar-Path {
    $machine = [Environment]::GetEnvironmentVariable("Path", "Machine")
    $user = [Environment]::GetEnvironmentVariable("Path", "User")
    $env:Path = "$ToolsBin;$machine;$user"
}

function Tem($cmd) { return [bool](Get-Command $cmd -ErrorAction SilentlyContinue) }

function Instalar-Winget($id) {
    if (-not (Tem "winget")) { return $false }
    & winget install -e --id $id --scope machine --silent --accept-package-agreements --accept-source-agreements
    return ($LASTEXITCODE -eq 0 -or $LASTEXITCODE -eq -1978335189) # -1978335189 = já instalado
}

function Instalar-Msi($url) {
    $msi = Join-Path $env:TEMP ([IO.Path]::GetFileName($url))
    Invoke-WebRequest -Uri $url -OutFile $msi -UseBasicParsing
    $p = Start-Process msiexec.exe -ArgumentList @("/i", "`"$msi`"", "/qn", "/norestart") -Wait -PassThru
    Remove-Item $msi -Force -ErrorAction SilentlyContinue
    if ($p.ExitCode -ne 0 -and $p.ExitCode -ne 3010) { throw "msiexec falhou ($($p.ExitCode)) para $url" }
}

try {
    Write-Host "OdontoArch: instalação. Log em $Log"
    Atualizar-Path

    # --- 1. Go ----------------------------------------------------------------
    Passo "1/5 Go"
    $goOk = $false
    if (Tem "go") {
        $v = (& go env GOVERSION) -replace '^go', ''
        $parts = $v.Split('.')
        $goOk = ([int]$parts[0] -gt 1) -or ([int]$parts[0] -eq 1 -and [int]$parts[1] -ge 21)
    }
    if (-not $goOk) {
        if (-not (Instalar-Winget "GoLang.Go")) {
            $goVer = ((Invoke-WebRequest -Uri "https://go.dev/VERSION?m=text" -UseBasicParsing).Content -split "`n")[0].Trim()
            Instalar-Msi "https://go.dev/dl/$goVer.windows-amd64.msi"
        }
        Atualizar-Path
    }
    [Environment]::SetEnvironmentVariable("GOTOOLCHAIN", $GoToolchain, "Machine")
    $env:GOTOOLCHAIN = $GoToolchain
    & go version   # já baixa o toolchain agora, não na primeira atualização
    if ($LASTEXITCODE -ne 0) { throw "go não funcionou (toolchain $GoToolchain)" }

    # --- 2. Node.js -----------------------------------------------------------
    Passo "2/5 Node.js"
    $nodeOk = $false
    if ((Tem "node") -and (Tem "npm")) {
        $nodeOk = [int](& node -p "process.versions.node.split('.')[0]") -ge 20
    }
    if (-not $nodeOk) {
        if (-not (Instalar-Winget "OpenJS.NodeJS.LTS")) {
            $sums = (Invoke-WebRequest -Uri "https://nodejs.org/dist/latest-v22.x/SHASUMS256.txt" -UseBasicParsing).Content
            $file = ($sums -split "`n" | ForEach-Object { ($_ -split '\s+')[1] } | Where-Object { $_ -match '^node-v[\d.]+-x64\.msi$' } | Select-Object -First 1)
            Instalar-Msi "https://nodejs.org/dist/latest-v22.x/$file"
        }
        Atualizar-Path
    }
    & node --version

    # --- 3. WebView2 (necessário para abrir o app) -----------------------------
    Passo "3/5 WebView2"
    $wv = Get-ItemProperty -Path "HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" -ErrorAction SilentlyContinue
    if (-not $wv) {
        if (-not (Instalar-Winget "Microsoft.EdgeWebView2Runtime")) {
            Write-Host "AVISO: não consegui instalar o WebView2. Se o app não abrir, instale o WebView2 Runtime da Microsoft."
        }
    } else { Write-Host "WebView2 já instalado." }

    # --- 4. Wails CLI ---------------------------------------------------------
    Passo "4/5 Wails CLI $WailsVersion"
    $env:GOBIN = $ToolsBin
    & go install "github.com/wailsapp/wails/v2/cmd/wails@$WailsVersion"
    if ($LASTEXITCODE -ne 0) { throw "go install do Wails falhou" }
    Remove-Item Env:\GOBIN
    & (Join-Path $ToolsBin "wails.exe") version

    # --- 5. baixar, compilar e instalar ---------------------------------------
    if ($Binarios) {
    Passo "5/5 Instalando o OdontoArch (binários prontos)"
    $vf = Join-Path $Binarios "versao.txt"
    if (-not $Versao -and (Test-Path $vf)) { $Versao = (Get-Content $vf -TotalCount 1).Trim() }
    if (-not $Versao) { $Versao = "dev" }
    $newBin = Join-Path $Binarios "odontoarch.exe"
    $newSidecar = Join-Path $Binarios "odontoarch-whatsapp-sidecar.exe"
    $newIcon = Join-Path $Binarios "odontoarch.ico"
    } else {
    Passo "5/5 Compilando o OdontoArch"
    if (Test-Path $BuildDir) { Remove-Item $BuildDir -Recurse -Force }
    New-Item -ItemType Directory -Force -Path $BuildDir | Out-Null
    if ($Fonte) {
        Copy-Item -Path (Join-Path $Fonte "*") -Destination $BuildDir -Recurse -Force
        foreach ($d in @(".git", "build\bin", "frontend\node_modules", "whatsapp-sidecar\node_modules")) {
            $p = Join-Path $BuildDir $d
            if (Test-Path $p) { Remove-Item $p -Recurse -Force }
        }
        $Versao = "dev"
    } else {
        if (-not $Versao) {
            $rel = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -Headers @{ "User-Agent" = "OdontoArch-instalador" }
            $Versao = $rel.tag_name
        }
        if (-not $Versao) { throw "Nenhuma versão publicada em github.com/$Repo" }
        Write-Host "Baixando $Versao"
        $tgz = Join-Path $env:TEMP "odontoarch-$Versao.tar.gz"
        Invoke-WebRequest -Uri "https://api.github.com/repos/$Repo/tarball/$Versao" -OutFile $tgz -UseBasicParsing -Headers @{ "User-Agent" = "OdontoArch-instalador" }
        & tar -xzf $tgz -C $BuildDir --strip-components=1
        if ($LASTEXITCODE -ne 0) { throw "falha ao extrair o código" }
        Remove-Item $tgz -Force
    }

    Push-Location $BuildDir
    try {
        & (Join-Path $ToolsBin "wails.exe") build -clean -trimpath -skipbindings -ldflags "-X odontoarch/internal/updater.Version=$Versao"
        if ($LASTEXITCODE -ne 0) { throw "a compilação falhou (veja o log acima)" }
    } finally { Pop-Location }

    $newBin = Join-Path $BuildDir "build\bin\odontoarch.exe"
    $newSidecar = Join-Path $BuildDir "whatsapp-sidecar\dist\odontoarch-whatsapp-sidecar.exe"
    $newIcon = Join-Path $BuildDir "build\windows\icon.ico"
    }
    if (-not (Test-Path $newBin)) { throw "a compilação não gerou odontoarch.exe" }

    Get-Process odontoarch, odontoarch-whatsapp-sidecar -ErrorAction SilentlyContinue | Stop-Process -Force
    Copy-Item $newBin (Join-Path $AppDir "odontoarch.exe") -Force
    if (Test-Path $newSidecar) {
        Copy-Item $newSidecar (Join-Path $AppDir "odontoarch-whatsapp-sidecar.exe") -Force
    } else {
        Write-Host "AVISO: o sidecar do WhatsApp não foi gerado; a tela de Mensagens ficará desligada."
    }
    Copy-Item $newIcon (Join-Path $AppDir "odontoarch.ico") -Force

    $shell = New-Object -ComObject WScript.Shell
    $atalhos = @(
        (Join-Path ([Environment]::GetFolderPath("CommonDesktopDirectory")) "OdontoArch.lnk"),
        (Join-Path ([Environment]::GetFolderPath("CommonPrograms")) "OdontoArch.lnk")
    )
    foreach ($a in $atalhos) {
        $lnk = $shell.CreateShortcut($a)
        $lnk.TargetPath = Join-Path $AppDir "odontoarch.exe"
        $lnk.WorkingDirectory = $AppDir
        $lnk.IconLocation = Join-Path $AppDir "odontoarch.ico"
        $lnk.Save()
    }

    # Permissão de novo, para os arquivos criados agora.
    & icacls $Raiz /grant "*S-1-5-32-545:(OI)(CI)M" /T /Q | Out-Null
    Remove-Item $BuildDir -Recurse -Force -ErrorAction SilentlyContinue

    Write-Host ""
    Write-Host "== Pronto: OdontoArch $Versao instalado em $AppDir" -ForegroundColor Green
    Write-Host "   Atalhos criados na Área de Trabalho e no Menu Iniciar."
    Write-Host "   Logs: $LogDir"
} catch {
    Write-Host ""
    Write-Host "ERRO: $_" -ForegroundColor Red
    Write-Host "O log completo está em $Log"
} finally {
    Stop-Transcript | Out-Null
    Write-Host ""
    Read-Host "Pressione Enter para fechar"
}
