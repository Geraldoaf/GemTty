APP := gemtty
GO ?= go
PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
DESTDIR ?=
BUILD_DIR := bin
BUILD_BIN := $(BUILD_DIR)/$(APP)
ICON_SIZES := 16 32 48 64 128 256

.PHONY: all build install-bin install uninstall test clean icons check-desktop

# Por padrão compila e instala apenas o binário no diretório de binários
# (~/.local/bin). Use "make install" para instalar também ícones e menu.
all: install-bin

build:
	@mkdir -p $(BUILD_DIR)
	$(GO) build -trimpath -o $(BUILD_BIN) ./cmd/gemtty

# Compila e copia o binário para $(BINDIR) sem instalar ícones ou .desktop.
install-bin: build
	install -d "$(DESTDIR)$(BINDIR)"
	install -m 755 "$(BUILD_BIN)" "$(DESTDIR)$(BINDIR)/$(APP)"
	@echo "Binário instalado em $(BINDIR)/$(APP)"

# Instala em ~/.local por padrão. Para instalar no sistema:
#   sudo make install PREFIX=/usr/local
install: build
	PREFIX="$(PREFIX)" BINDIR="$(BINDIR)" DESTDIR="$(DESTDIR)" ./scripts/install.sh --no-build

uninstall:
	PREFIX="$(PREFIX)" BINDIR="$(BINDIR)" DESTDIR="$(DESTDIR)" ./scripts/install.sh --uninstall

test:
	$(GO) test ./...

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
	sed -e "s|@EXEC@|$(BINDIR)/$(APP)|g" packaging/gemtty.desktop.in > "$$tmpdir/$(APP).desktop"; \
	desktop-file-validate "$$tmpdir/$(APP).desktop"; \
	rm -rf "$$tmpdir"

clean:
	rm -rf $(BUILD_DIR) $(APP)
