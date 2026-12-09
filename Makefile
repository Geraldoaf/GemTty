APP := gemtty
GO ?= go
PREFIX ?= $(HOME)/.local
DESTDIR ?=
ICON_SIZES := 16 32 48 64 128 256

.PHONY: all build test install uninstall clean icons check-desktop

all: build

build:
	$(GO) build -trimpath -o $(APP) ./cmd/gemtty

test:
	$(GO) test ./...

# Instala em ~/.local por padrão. Para instalar no sistema:
#   sudo make install PREFIX=/usr/local
install: build
	PREFIX="$(PREFIX)" DESTDIR="$(DESTDIR)" ./scripts/install.sh --no-build

uninstall:
	PREFIX="$(PREFIX)" DESTDIR="$(DESTDIR)" ./scripts/install.sh --uninstall

# Regenera os PNGs do ícone a partir de packaging/gemtty.svg.
icons:
	@command -v rsvg-convert >/dev/null 2>&1 || { \
		echo "rsvg-convert não encontrado (instale librsvg2-bin)." >&2; exit 1; \
	}
	@for size in $(ICON_SIZES); do \
		dir="packaging/icons/hicolor/$${size}x$${size}/apps"; \
		mkdir -p "$$dir"; \
		rsvg-convert -w $$size -h $$size packaging/gemtty.svg -o "$$dir/gemtty.png"; \
	done
	@cp packaging/icons/hicolor/256x256/apps/gemtty.png cmd/gemtty/assets/gemtty.png
	@echo "Ícones regenerados em packaging/icons e cmd/gemtty/assets/gemtty.png"

check-desktop:
	@command -v desktop-file-validate >/dev/null 2>&1 || { \
		echo "desktop-file-validate não encontrado (instale desktop-file-utils)." >&2; exit 1; \
	}
	@tmpdir=$$(mktemp -d); \
	sed -e "s|@EXEC@|$(PREFIX)/bin/$(APP)|g" packaging/gemtty.desktop.in > "$$tmpdir/$(APP).desktop"; \
	desktop-file-validate "$$tmpdir/$(APP).desktop"; \
	rm -rf "$$tmpdir"

clean:
	rm -f $(APP)
