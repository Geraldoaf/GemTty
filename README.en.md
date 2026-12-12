# Gemtty

[Português (BR)](README.md) | **English**

![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)
![Raylib](https://img.shields.io/badge/Raylib--Go-OpenGL-E32636?style=flat-square)
![License](https://img.shields.io/badge/License-Apache%202.0-blue?style=flat-square)

A GPU-accelerated terminal emulator written in Go using `raylib-go`, `vt10x`, and `pty`, focused on productivity with native tiling, inline images, and hot-reloading GLSL shaders.

---

## ✨ Key Features

- **Tabs, groups, and BSP tiling:** automatic grouping by working directory and Hyprland-style (*dwindle*) pane splitting.
- **Configurable UI:** choose between `sidebar`, `topbar`, or `none`, plus a built-in settings modal (`Ctrl + ,`).
- **Colors and media:** ANSI/256/TrueColor support, true background transparency, and inline images (`OSC 1337` and Kitty `\x1b_G`).
- **Hot-reloading GLSL shaders:** multi-pass pipeline with 13 built-in shaders in `shaders/` and support for the Gemtty Shader API (`docs/SHADER_API.md`).

---

## 🚀 Build & Run

### Prerequisites
- **Go 1.27+**
- **Linux** with **OpenGL 3.3+** support (and an active compositor for true transparency)

### Quick Start

```bash
# Clone the repository
git clone https://github.com/Geraldoaf/GemTty.git
cd GemTty

# (Optional) Initialize ~/.config/gemtty/shaders with a starter shader template
go run ./cmd/gemtty --init-shaders

# Run in development mode
go run ./cmd/gemtty

# Build the binary into bin/gemtty
go build -o bin/gemtty ./cmd/gemtty
./bin/gemtty

# Run tests
go test -v ./...
```

### Install the desktop entry

The project ships a `Makefile` and the `scripts/install.sh` script to build the
binary and install it together with the icons and the `.desktop` entry.

#### Makefile targets

| Command | What it does |
| :--- | :--- |
| `make` or `make all` | Build and install the binary into `~/.local/bin` (same as `make install-bin`) |
| `make build` | Build the binary at `bin/gemtty` |
| `make install-bin` | Build and install only the binary into `$(BINDIR)` |
| `make test` | Run `go test ./...` |
| `make install` | Build and install the binary, icons, and `.desktop` entry |
| `make uninstall` | Remove the installed files (keeps `~/.config/gemtty`) |
| `make icons` | Regenerate the PNG icons from `packaging/gemtty.svg` |
| `make check-desktop` | Validate the generated `.desktop` file |
| `make clean` | Remove `bin/gemtty` and the legacy root binary |

The `icons` and `check-desktop` targets require `rsvg-convert` and
`desktop-file-validate`, respectively.

#### Install location

```bash
# Per-user install in ~/.local (no sudo required)
make install

# System-wide install
sudo make install PREFIX=/usr/local

# Custom prefix
make install PREFIX=/opt/gemtty

# Staging for packaging (does not touch the system)
make install DESTDIR=/tmp/gemtty-pkg PREFIX=/usr/local
```

Makefile variables:

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PREFIX` | `$(HOME)/.local` | Installation prefix |
| `BINDIR` | `$(PREFIX)/bin` | Directory where the binary is installed |
| `DESTDIR` | empty | Staging directory for packaging |
| `GO` | `go` | Go command used for building |

The default `make` target already installs the binary into `~/.local/bin`. Use
`make install` when you also want the icons and application menu entry. To pick
another binary directory:

```bash
make BINDIR="$HOME/bin"
make install BINDIR="$HOME/bin"
```

#### Installer script

The script can also be used directly, without the `Makefile`:

```bash
./scripts/install.sh                 # build and install into ~/.local
./scripts/install.sh --no-build      # use the already-built binary
./scripts/install.sh --uninstall     # remove the installation
./scripts/install.sh --help          # show all options
```

Options:

| Option | Description |
| :--- | :--- |
| `--no-build` | Do not build; use the existing `bin/gemtty` (or legacy `./gemtty`) |
| `--uninstall` | Remove the binary, icons, and `.desktop` entry |
| `-h`, `--help` | Show the help |

Environment variables accepted by the script:

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PREFIX` | `$HOME/.local` | Installation prefix |
| `BINDIR` | `$PREFIX/bin` | Binary directory |
| `DATADIR` | `$PREFIX/share` | Data directory (icons and `.desktop`) |
| `DESTDIR` | empty | Staging directory for packaging |

Then look for **Gemtty** in the application menu. The entry uses the absolute
binary path, so it works even when `~/.local/bin` is not in `PATH`. On KDE the
script also refreshes the application menu cache automatically.

---

## ⌨️ Shortcuts

| Shortcut | Action |
| :--- | :--- |
| `Ctrl + ,` or `Ctrl + Shift + +` | Open / close settings (`Esc` closes) |
| `Ctrl + Shift + T` | New tab |
| `Ctrl + Shift + G` | New custom group (double-click in Sidebar to rename) |
| `Ctrl + Shift + L` | Toggle current group between Tabs and Tiling mode |
| `Ctrl + Shift + B` | Cycle sidebar: auto-hide → pinned open → closed fixed |
| `Ctrl + Shift + Enter` / `Ctrl + Shift + D` | Split pane (*dwindle*) |
| `Ctrl + Alt + Arrows` or `Ctrl + Alt + H/J/K/L` | Move focus between panes (vim motions) |
| `Ctrl + Alt + Shift + Arrows` or `Ctrl + Alt + Shift + H/J/K/L` | Resize panes (or drag the divider) |
| `Ctrl + Shift + E` | Toggle parent split axis (horizontal / vertical) |
| `Ctrl + Shift + X` | Swap child order in split |
| `Alt + Shift + Arrows` or `Alt + Shift + H/J/K/L` | Swap focused pane with neighbor |
| `Ctrl + Shift + Z` | Toggle zoom on focused pane |
| `Ctrl + Shift + W` | Close focused pane or tab |
| `Ctrl + Tab` / `Ctrl + Shift + Tab` | Next / previous tab |
| `Ctrl + 1..9` | Jump directly to tab |
| `Ctrl + Shift + C` | Copy selected text to clipboard |
| `Ctrl + Shift + V` | Paste from clipboard |
| `Ctrl + Shift + F` | Open / close scrollback search |
| `Ctrl + Shift + P` | Open / close Vault |
| `Ctrl + =` / `Ctrl + -` / `Ctrl + 0` | Increase / decrease / reset font size |
| `Shift + PageUp` / `Shift + PageDown` | Scroll scrollback up / down |
| `Ctrl + Shift + S` / `Ctrl + Shift + Alt + S` | Next / previous shader |
| `Ctrl + Shift + R` | Reload `config.json` and recompile active shader |
| `Ctrl + Shift + ↑` / `↓` | Increase / decrease background opacity |

When you release the left mouse button after selecting text, the content is automatically copied to the clipboard and a notice appears on screen.

---

## ⚙️ Configuration

Configuration is stored in `~/.config/gemtty/config.json`:

```json
{
  "font_family": "",
  "font_size": 18,
  "background_opacity": 0.88,
  "session_ui": "sidebar",
  "pane_gap": 6,
  "pane_border_size": 2,
  "shaders": ["cursor_smear.fs"]
}
```

- `font_family`: system font family name (e.g. `"MesloLGS Nerd Font Mono"`) or path to a `.ttf`/`.otf` file (empty uses the built-in font).
- The `Ctrl+,` menu lists only monospaced fonts installed on the machine; the dropdown is mouse-scrollable.
- Automatic fallback: installed Nerd Fonts are discovered and loaded in chunks, prioritizing distribution, branch, and language icons (Arch Linux, Git, Go, Python, Rust, etc.), even when the primary font is something else.
- `session_ui`: `"sidebar"`, `"topbar"`, or `"none"`.
- Custom shaders (`.glsl` or `.fs`) can be placed in `~/.config/gemtty/shaders/`. See [docs/SHADER_API.md](docs/SHADER_API.md) for full details.

---

## 🗺️ Roadmap

- [x] VT100/ANSI emulation with 256-color and TrueColor support
- [x] Inline images (`OSC 1337` and Kitty Graphics)
- [x] Tabs, automatic directory grouping, and Hyprland-style BSP tiling
- [x] Gemtty Shader API v1 with multi-pass pipeline and hot-reload
- [ ] Native SSH sessions (`internal/session`)
- [x] Mouse text selection and scrollback search
- [x] Custom color themes and font fallback (Nerd Fonts / emojis)
- [ ] Pre-built Linux releases

---

## 📄 License

Distributed under the [Apache-2.0](LICENSE) license.
