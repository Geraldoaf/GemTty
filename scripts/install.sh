#!/bin/sh
# Instala o Gemtty e registra o aplicativo no menu do sistema.
#
# Uso:
#   ./scripts/install.sh                 # instala em ~/.local (sem sudo)
#   sudo PREFIX=/usr/local ./scripts/install.sh
#   ./scripts/install.sh --uninstall     # remove a instalação de ~/.local
#
# Variáveis suportadas:
#   PREFIX, BINDIR, DATADIR, DESTDIR
set -eu

APP=gemtty
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
ROOT_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)

PREFIX=${PREFIX:-"$HOME/.local"}
# Normaliza barras finais para não gerar caminhos com "//".
while [ "${PREFIX%/}" != "$PREFIX" ]; do
	PREFIX=${PREFIX%/}
done

DESTDIR=${DESTDIR:-}
BINDIR=${BINDIR:-"$PREFIX/bin"}
DATADIR=${DATADIR:-"$PREFIX/share"}

APPDIR="$DATADIR/applications"
ICONTHEME="$DATADIR/icons/hicolor"
UNTHEMED_ICON_DIR="$DATADIR/icons"
PIXMAP_DIR="$DATADIR/pixmaps"

DEST_BINDIR="$DESTDIR$BINDIR"
DEST_APPDIR="$DESTDIR$APPDIR"
DEST_ICONTHEME="$DESTDIR$ICONTHEME"
DEST_UNTHEMED_ICON_DIR="$DESTDIR$UNTHEMED_ICON_DIR"
DEST_PIXMAP_DIR="$DESTDIR$PIXMAP_DIR"

DO_BUILD=1
DO_UNINSTALL=0

usage() {
	cat <<EOF
Uso: $0 [opções]

Instala o binário, o ícone e a entrada de menu do Gemtty.

Opções:
  --no-build     Não compila; usa o binário já existente em $ROOT_DIR/bin/$APP
  --uninstall    Remove os arquivos instalados
  -h, --help     Mostra esta ajuda

Variáveis:
  PREFIX   Prefijo de instalação (padrão: \$HOME/.local)
  BINDIR   Diretório do binário (padrão: \$PREFIX/bin)
  DATADIR  Diretório de dados (padrão: \$PREFIX/share)
  DESTDIR  Diretório de stage para empacotamento
EOF
}

for arg in "$@"; do
	case "$arg" in
	-h | --help)
		usage
		exit 0
		;;
	--no-build)
		DO_BUILD=0
		;;
	--uninstall)
		DO_UNINSTALL=1
		;;
	*)
		echo "Opção desconhecida: $arg" >&2
		usage >&2
		exit 2
		;;
	esac
done

refresh_caches() {
	# Não execute ferramentas do sistema ao instalar em um DESTDIR de pacote.
	[ -z "$DESTDIR" ] || return 0

	if command -v update-desktop-database >/dev/null 2>&1 && [ -d "$APPDIR" ]; then
		update-desktop-database "$APPDIR" >/dev/null 2>&1 || true
	fi

	if command -v gtk-update-icon-cache >/dev/null 2>&1 && [ -f "$ICONTHEME/index.theme" ]; then
		gtk-update-icon-cache -q -t "$ICONTHEME" >/dev/null 2>&1 || true
	fi

	# No KDE, atualiza o cache de menu para o atalho aparecer na hora.
	if command -v kbuildsycoca6 >/dev/null 2>&1; then
		kbuildsycoca6 --noincremental >/dev/null 2>&1 || true
	elif command -v kbuildsycoca5 >/dev/null 2>&1; then
		kbuildsycoca5 --noincremental >/dev/null 2>&1 || true
	fi
}

remove_file() {
	[ -e "$1" ] || [ -L "$1" ] || return 0
	rm -f -- "$1"
	printf 'removido: %s\n' "$1"
}

if [ "$DO_UNINSTALL" -eq 1 ]; then
	echo "==> Removendo o Gemtty de $PREFIX"
	remove_file "$DEST_BINDIR/$APP"
	remove_file "$DEST_APPDIR/$APP.desktop"
	remove_file "$DEST_ICONTHEME/scalable/apps/$APP.svg"
	for size in 16 32 48 64 128 256; do
		remove_file "$DEST_ICONTHEME/${size}x${size}/apps/$APP.png"
	done
	remove_file "$DEST_UNTHEMED_ICON_DIR/$APP.png"
	remove_file "$DEST_PIXMAP_DIR/$APP.png"

	# Remove diretórios que ficaram vazios; ignora os que ainda têm conteúdo.
	for dir in \
		"$DEST_APPDIR" \
		"$DEST_ICONTHEME/scalable/apps" \
		"$DEST_ICONTHEME/scalable" \
		"$DEST_ICONTHEME/16x16/apps" \
		"$DEST_ICONTHEME/16x16" \
		"$DEST_ICONTHEME/32x32/apps" \
		"$DEST_ICONTHEME/32x32" \
		"$DEST_ICONTHEME/48x48/apps" \
		"$DEST_ICONTHEME/48x48" \
		"$DEST_ICONTHEME/64x64/apps" \
		"$DEST_ICONTHEME/64x64" \
		"$DEST_ICONTHEME/128x128/apps" \
		"$DEST_ICONTHEME/128x128" \
		"$DEST_ICONTHEME/256x256/apps" \
		"$DEST_ICONTHEME/256x256" \
		"$DEST_PIXMAP_DIR"; do
		rmdir --ignore-fail-on-non-empty "$dir" 2>/dev/null || true
	done

	refresh_caches
	echo "Gemtty removido. O arquivo de configuração (~/.config/gemtty) foi preservado."
	exit 0
fi

if [ "$DO_BUILD" -eq 1 ]; then
	echo "==> Compilando $APP"
	mkdir -p "$ROOT_DIR/bin"
	(cd "$ROOT_DIR" && go build -trimpath -o "$ROOT_DIR/bin/$APP" ./cmd/gemtty)
fi

# Compatibilidade com builds antigos que deixavam o binário na raiz do projeto.
BIN_SRC="$ROOT_DIR/bin/$APP"
if [ ! -x "$BIN_SRC" ]; then
	BIN_SRC="$ROOT_DIR/$APP"
fi
if [ ! -x "$BIN_SRC" ]; then
	echo "Binário não encontrado em $ROOT_DIR/bin/$APP." >&2
	echo "Compile com 'make build' ou execute sem --no-build." >&2
	exit 1
fi

echo "==> Instalando binário em $DEST_BINDIR"
install -d "$DEST_BINDIR"
install -m 755 "$BIN_SRC" "$DEST_BINDIR/$APP"

echo "==> Criando entrada de menu em $DEST_APPDIR"
install -d "$DEST_APPDIR"
DESKTOP_TMP=$(mktemp "${TMPDIR:-/tmp}/gemtty-desktop.XXXXXX")
trap 'rm -f "$DESKTOP_TMP"' 0 1 2 15
sed -e "s|@EXEC@|$BINDIR/$APP|g" "$ROOT_DIR/packaging/gemtty.desktop.in" >"$DESKTOP_TMP"
install -m 644 "$DESKTOP_TMP" "$DEST_APPDIR/$APP.desktop"

echo "==> Instalando ícones em $DEST_ICONTHEME"
install -d "$DEST_ICONTHEME/scalable/apps"
install -m 644 "$ROOT_DIR/packaging/gemtty.svg" "$DEST_ICONTHEME/scalable/apps/$APP.svg"

for src in "$ROOT_DIR"/packaging/icons/hicolor/*/apps/"$APP".png; do
	[ -f "$src" ] || continue
	size_dir=$(basename "$(dirname "$(dirname "$src")")")
	dest_dir="$DEST_ICONTHEME/$size_dir/apps"
	install -d "$dest_dir"
	install -m 644 "$src" "$dest_dir/$APP.png"
done

# Fallbacks usados por ambientes que não procuram o tema hicolor.
install -d "$DEST_UNTHEMED_ICON_DIR"
install -m 644 "$ROOT_DIR/packaging/icons/hicolor/256x256/apps/$APP.png" "$DEST_UNTHEMED_ICON_DIR/$APP.png"
install -d "$DEST_PIXMAP_DIR"
install -m 644 "$ROOT_DIR/packaging/icons/hicolor/256x256/apps/$APP.png" "$DEST_PIXMAP_DIR/$APP.png"

if command -v desktop-file-validate >/dev/null 2>&1; then
	desktop-file-validate "$DEST_APPDIR/$APP.desktop" >/dev/null 2>&1 || \
		echo "Aviso: a entrada .desktop não passou na validação." >&2
fi

refresh_caches

cat <<EOF

Gemtty instalado com sucesso.
  binário: $BINDIR/$APP
  menu:    $APPDIR/$APP.desktop
  ícones:  $ICONTHEME

Abra o menu de aplicativos e procure por "Gemtty".
Se $BINDIR não estiver no PATH, a entrada de menu continua funcionando
porque usa o caminho absoluto do binário.
EOF
