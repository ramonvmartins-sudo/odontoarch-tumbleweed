#!/bin/bash
# Gera o AppImage do OdontoArch para Linux a partir do binário já compilado.
# Rode antes: wails build -tags webkit2_41
#
# Uso: build/linux/build-appimage.sh
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
BIN_PATH="$ROOT_DIR/build/bin/odontoarch"
SIDECAR_BIN_PATH="$ROOT_DIR/whatsapp-sidecar/dist/odontoarch-whatsapp-sidecar"
APPDIR="$ROOT_DIR/build/appimage/OdontoArch.AppDir"
APPIMAGETOOL="$ROOT_DIR/build/appimage-tools/appimagetool"
OUTPUT_DIR="$ROOT_DIR/build/appimage"

if [ ! -f "$BIN_PATH" ]; then
    echo "Binário não encontrado em $BIN_PATH — rode 'wails build -tags webkit2_41' primeiro." >&2
    exit 1
fi

if [ ! -f "$SIDECAR_BIN_PATH" ]; then
    echo "Binário do sidecar WhatsApp não encontrado em $SIDECAR_BIN_PATH — rode 'npm run build' dentro de whatsapp-sidecar/ primeiro." >&2
    exit 1
fi

if [ ! -x "$APPIMAGETOOL" ]; then
    echo "Baixando appimagetool..."
    mkdir -p "$ROOT_DIR/build/appimage-tools"
    curl -sL -o "$APPIMAGETOOL" "https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage"
    chmod +x "$APPIMAGETOOL"
fi

rm -rf "$APPDIR"
mkdir -p "$APPDIR/usr/bin"

cp "$BIN_PATH" "$APPDIR/usr/bin/odontoarch"
cp "$SIDECAR_BIN_PATH" "$APPDIR/usr/bin/odontoarch-whatsapp-sidecar"
chmod +x "$APPDIR/usr/bin/odontoarch-whatsapp-sidecar"
cp "$ROOT_DIR/build/appicon.png" "$APPDIR/odontoarch.png"
cp "$ROOT_DIR/build/linux/odontoarch.desktop" "$APPDIR/odontoarch.desktop"

cat > "$APPDIR/AppRun" << 'EOF'
#!/bin/bash
HERE="$(dirname "$(readlink -f "${0}")")"
# WebKitGTK >= 2.42 usa DMA-BUF por padrão pra renderização acelerada, o que
# quebra silenciosamente com o driver proprietário da NVIDIA (a janela abre
# só com a cor de fundo, sem nunca pintar o conteúdo da webview). Forçar o
# caminho sem DMA-BUF resolve.
export WEBKIT_DISABLE_DMABUF_RENDERER=1
# GTK3/WebKitGTK rodando nativamente sob Wayland com driver NVIDIA proprietário
# tem o mesmo problema de tela em branco. Forçar XWayland (X11) evita o bug.
export GDK_BACKEND=x11
exec "$HERE/usr/bin/odontoarch" "$@"
EOF
chmod +x "$APPDIR/AppRun"

mkdir -p "$OUTPUT_DIR"
ARCH=x86_64 "$APPIMAGETOOL" "$APPDIR" "$OUTPUT_DIR/OdontoArch-x86_64.AppImage"

echo ""
echo "AppImage gerado em: $OUTPUT_DIR/OdontoArch-x86_64.AppImage"
