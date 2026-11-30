# Gemtty

**English** | [Português (BR)](README.pt-BR.md)

![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)
![Raylib](https://img.shields.io/badge/Raylib--Go-OpenGL-E32636?style=flat-square)
![License](https://img.shields.io/badge/License-Apache%202.0-blue?style=flat-square)

A GPU-accelerated terminal emulator written in Go using `raylib-go`, `vt10x`, and `pty`, focused on productivity with native tiling, inline images, and hot-reloading GLSL shaders.

> `[INSERT GEMTTY SCREENSHOT OR GIF HERE]`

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

# Build the binary
go build -o gemtty ./cmd/gemtty
./gemtty

# Run tests
go test -v ./...
```

---

## ⌨️ Shortcuts

| Shortcut | Action |
| :--- | :--- |
| `Ctrl + ,` or `Ctrl + Shift + +` | Open / close settings (`Esc` closes) |
| `Ctrl + Shift + T` | New tab |
| `Ctrl + Shift + G` | New custom group (double-click in Sidebar to rename) |
| `Ctrl + Shift + L` | Toggle current group between Tabs and Tiling mode |
| `Ctrl + Shift + Enter` / `Ctrl + Shift + D` | Split pane (*dwindle*) |
| `Ctrl + Alt + Arrows` | Move focus between panes |
| `Ctrl + Alt + Shift + Arrows` | Resize panes (or drag the divider) |
| `Ctrl + Shift + E` | Toggle parent split axis (horizontal / vertical) |
| `Ctrl + Shift + Z` | Toggle zoom on focused pane |
| `Ctrl + Shift + W` | Close focused pane or tab |
| `Ctrl + Tab` / `Ctrl + Shift + Tab` | Next / previous tab |
| `Ctrl + 1..9` | Jump directly to tab |
| `Ctrl + Shift + V` | Paste from clipboard |
| `Ctrl + Shift + S` / `Ctrl + Shift + Alt + S` | Next / previous shader |
| `Ctrl + Shift + R` | Reload `config.json` and recompile active shader |
| `Ctrl + Shift + ↑` / `↓` | Increase / decrease background opacity |

---

## ⚙️ Configuration

Configuration is stored in `~/.config/gemtty/config.json`:

```json
{
  "font_size": 18,
  "background_opacity": 0.88,
  "session_ui": "sidebar",
  "pane_gap": 6,
  "pane_border_size": 2,
  "shaders": ["cursor_smear.fs"]
}
```

- `session_ui`: `"sidebar"`, `"topbar"`, or `"none"`.
- Custom shaders (`.glsl` or `.fs`) can be placed in `~/.config/gemtty/shaders/`. See [docs/SHADER_API.md](docs/SHADER_API.md) for full details.

---

## 🗺️ Roadmap

- [x] VT100/ANSI emulation with 256-color and TrueColor support
- [x] Inline images (`OSC 1337` and Kitty Graphics)
- [x] Tabs, automatic directory grouping, and Hyprland-style BSP tiling
- [x] Gemtty Shader API v1 with multi-pass pipeline and hot-reload
- [ ] Native SSH sessions (`internal/session`)
- [ ] Mouse text selection and scrollback search
- [ ] Custom color themes and font fallback (Nerd Fonts / emojis)
- [ ] Pre-built Linux releases

---

## 📄 License

Distributed under the [Apache-2.0](LICENSE) license.
