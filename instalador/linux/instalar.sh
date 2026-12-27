#!/usr/bin/env bash
# Instalador do OdontoArch para Linux.
#
# Instala as ferramentas de compilação (Go, Node.js/npm, gcc, pkg-config,
# GTK3 e WebKitGTK 4.1), o Wails CLI, baixa a última versão publicada no
# GitHub, compila nesta máquina e instala em ~/.local/share/odontoarch/app.
# As mesmas ferramentas são usadas depois pela atualização automática.
#
# Uso:
#   bash instalar.sh                 # última versão publicada
#   bash instalar.sh --versao v1.2.0 # uma versão específica
#   bash instalar.sh --fonte DIR     # compilar um código-fonte local (fica como "dev")
#
# Rode como seu usuário normal (não como root). O sudo é pedido só para
# instalar pacotes do sistema.
set -euo pipefail

REPO="ramonvmartins-sudo/odontoarch-tumbleweed"
WAILS_VERSION="v2.13.0"
NODE_MIN_MAJOR=20
NODE_TARBALL_MAJOR=22
GO_MIN_MINOR=21 # Go 1.21+ baixa sozinho a versão exigida pelo go.mod

BASE="$HOME/.local/share/odontoarch"
APP_DIR="$BASE/app"
TOOLS="$BASE/ferramentas"
LOG_DIR="$BASE/logs"
BUILD_DIR="$BASE/update/instalacao"

VERSAO=""
FONTE=""
while [ $# -gt 0 ]; do
    case "$1" in
        --versao) VERSAO="$2"; shift 2 ;;
        --fonte) FONTE="$(cd "$2" && pwd)"; shift 2 ;;
        -h|--help) sed -n '2,16p' "$0"; exit 0 ;;
        *) echo "opção desconhecida: $1" >&2; exit 1 ;;
    esac
done

if [ "$(id -u)" -eq 0 ]; then
    echo "Rode como seu usuário normal, não como root (o sudo é pedido quando precisar)." >&2
    exit 1
fi

mkdir -p "$LOG_DIR" "$TOOLS/bin" "$APP_DIR"
LOG="$LOG_DIR/instalacao-$(date +%Y%m%d-%H%M%S).log"
exec > >(tee -a "$LOG") 2>&1
echo "== OdontoArch: instalação ($(date)), log em $LOG"

export PATH="$TOOLS/bin:$TOOLS/go/bin:$TOOLS/node/bin:$HOME/go/bin:$PATH"

passo() { echo; echo "== $*"; }

# --- 1. pacotes do sistema ---------------------------------------------------
passo "1/5 Pacotes do sistema (gcc, pkg-config, GTK3, WebKitGTK 4.1)"
if command -v pacman >/dev/null; then
    sudo pacman -S --needed --noconfirm base-devel pkgconf gtk3 webkit2gtk-4.1 go nodejs npm curl tar
elif command -v apt-get >/dev/null; then
    sudo apt-get update
    sudo apt-get install -y build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev curl tar ca-certificates
    sudo apt-get install -y golang-go nodejs npm || true
elif command -v dnf >/dev/null; then
    sudo dnf install -y gcc gcc-c++ make pkgconf-pkg-config 'pkgconfig(gtk+-3.0)' 'pkgconfig(webkit2gtk-4.1)' curl tar golang nodejs npm
elif command -v zypper >/dev/null; then
    sudo zypper --non-interactive install gcc gcc-c++ make pkg-config 'pkgconfig(gtk+-3.0)' 'pkgconfig(webkit2gtk-4.1)' curl tar go nodejs npm
else
    echo "Gerenciador de pacotes não reconhecido. Instale à mão: gcc, pkg-config, GTK3 (dev), WebKitGTK 4.1 (dev), curl e tar, e rode de novo." >&2
    exit 1
fi
pkg-config --exists webkit2gtk-4.1 || { echo "WebKitGTK 4.1 (pacote de desenvolvimento) não encontrado." >&2; exit 1; }

ARCH="$(uname -m)"
case "$ARCH" in
    x86_64) GOARCH=amd64; NODEARCH=x64 ;;
    aarch64) GOARCH=arm64; NODEARCH=arm64 ;;
    *) echo "Arquitetura não suportada: $ARCH" >&2; exit 1 ;;
esac

# --- 2. Go -------------------------------------------------------------------
passo "2/5 Go"
go_ok() {
    command -v go >/dev/null || return 1
    local v major rest minor
    v="$(go env GOVERSION 2>/dev/null | sed 's/^go//')"
    major="${v%%.*}"; rest="${v#*.}"; minor="${rest%%.*}"
    [ "${major:-0}" -gt 1 ] || { [ "${major:-0}" -eq 1 ] && [ "${minor:-0}" -ge "$GO_MIN_MINOR" ]; }
}
if ! go_ok; then
    GO_VER="$(curl -fsSL 'https://go.dev/VERSION?m=text' | head -1)"
    echo "Instalando $GO_VER em $TOOLS/go"
    rm -rf "$TOOLS/go"
    curl -fsSL "https://go.dev/dl/${GO_VER}.linux-${GOARCH}.tar.gz" | tar -xz -C "$TOOLS"
    ln -sf "$TOOLS/go/bin/go" "$TOOLS/bin/go"
    ln -sf "$TOOLS/go/bin/gofmt" "$TOOLS/bin/gofmt"
fi
go version

# --- 3. Node.js --------------------------------------------------------------
passo "3/5 Node.js"
node_ok() {
    command -v node >/dev/null && command -v npm >/dev/null || return 1
    local major
    major="$(node -p 'process.versions.node.split(".")[0]')"
    [ "$major" -ge "$NODE_MIN_MAJOR" ]
}
if ! node_ok; then
    NODE_FILE="$(curl -fsSL "https://nodejs.org/dist/latest-v${NODE_TARBALL_MAJOR}.x/SHASUMS256.txt" | awk '{print $2}' | grep -E "^node-v[0-9.]+-linux-${NODEARCH}\.tar\.xz$" | head -1)"
    echo "Instalando ${NODE_FILE%.tar.xz} em $TOOLS/node"
    rm -rf "$TOOLS/node"; mkdir -p "$TOOLS/node"
    curl -fsSL "https://nodejs.org/dist/latest-v${NODE_TARBALL_MAJOR}.x/${NODE_FILE}" | tar -xJ -C "$TOOLS/node" --strip-components=1
    for b in node npm npx; do ln -sf "$TOOLS/node/bin/$b" "$TOOLS/bin/$b"; done
fi
node --version

# --- 4. Wails CLI ------------------------------------------------------------
passo "4/5 Wails CLI $WAILS_VERSION"
GOBIN="$TOOLS/bin" go install "github.com/wailsapp/wails/v2/cmd/wails@${WAILS_VERSION}"
wails version

# --- 5. baixar, compilar e instalar -----------------------------------------
passo "5/5 Compilando o OdontoArch"
rm -rf "$BUILD_DIR"; mkdir -p "$BUILD_DIR"
if [ -n "$FONTE" ]; then
    cp -a "$FONTE"/. "$BUILD_DIR"/
    rm -rf "$BUILD_DIR/.git" "$BUILD_DIR/build/bin" "$BUILD_DIR/frontend/node_modules" "$BUILD_DIR/whatsapp-sidecar/node_modules"
    VERSAO="dev"
else
    if [ -z "$VERSAO" ]; then
        VERSAO="$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -1)"
        [ -n "$VERSAO" ] || { echo "Nenhuma versão publicada em github.com/$REPO." >&2; exit 1; }
    fi
    echo "Baixando $VERSAO"
    curl -fsSL "https://api.github.com/repos/$REPO/tarball/$VERSAO" | tar -xz -C "$BUILD_DIR" --strip-components=1
fi

( cd "$BUILD_DIR" && wails build -clean -trimpath -skipbindings -tags webkit2_41 \
    -ldflags "-X odontoarch/internal/updater.Version=${VERSAO}" )

NEW_BIN="$BUILD_DIR/build/bin/odontoarch"
NEW_SIDECAR="$BUILD_DIR/whatsapp-sidecar/dist/odontoarch-whatsapp-sidecar"
[ -x "$NEW_BIN" ] || { echo "A compilação não gerou o binário." >&2; exit 1; }
"$NEW_BIN" --versao

install -m 755 "$NEW_BIN" "$APP_DIR/odontoarch"
if [ -f "$NEW_SIDECAR" ]; then
    install -m 755 "$NEW_SIDECAR" "$APP_DIR/odontoarch-whatsapp-sidecar"
else
    echo "AVISO: o sidecar do WhatsApp não foi gerado; a tela de Mensagens ficará desligada."
fi
install -m 644 "$BUILD_DIR/build/appicon.png" "$APP_DIR/odontoarch.png"

mkdir -p "$HOME/.local/bin" "$HOME/.local/share/applications"
cat > "$HOME/.local/bin/odontoarch" <<EOF
#!/bin/bash
# WebKitGTK com driver NVIDIA proprietário: sem isso a janela pode abrir em branco.
export WEBKIT_DISABLE_DMABUF_RENDERER=1
exec "$APP_DIR/odontoarch" "\$@"
EOF
chmod 755 "$HOME/.local/bin/odontoarch"

cat > "$HOME/.local/share/applications/odontoarch.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=OdontoArch
Comment=Gestão de consultório odontológico
Exec=$HOME/.local/bin/odontoarch
Icon=$APP_DIR/odontoarch.png
Terminal=false
Categories=Office;MedicalSoftware;
EOF
if command -v update-desktop-database >/dev/null; then
    update-desktop-database "$HOME/.local/share/applications" || true
fi

rm -rf "$BUILD_DIR"
echo
echo "== Pronto: OdontoArch $VERSAO instalado em $APP_DIR"
echo "   Abra pelo menu de aplicativos ou rodando: odontoarch"
echo "   Logs: $LOG_DIR"
