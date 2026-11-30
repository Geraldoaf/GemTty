# Gemtty

[English](README.md) | **Português (BR)**

![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)
![Raylib](https://img.shields.io/badge/Raylib--Go-OpenGL-E32636?style=flat-square)
![License](https://img.shields.io/badge/License-Apache%202.0-blue?style=flat-square)

Emulador de terminal em Go construído com `raylib-go`, `vt10x` e `pty`, focado em produtividade com tiling nativo, imagens inline e shaders GLSL com hot-reload.

> `[INSERIR SCREENSHOT OU GIF DO GEMTTY AQUI]`

---

## ✨ Principais Recursos

- **Abas, grupos e tiling BSP:** agrupamento automático por diretório e divisão de painéis estilo Hyprland (*dwindle*).
- **Interface configurável:** `sidebar`, `topbar` ou `none`, além de menu de configurações integrado (`Ctrl + ,`).
- **Cores e mídia:** suporte a ANSI/256/TrueColor, transparência real e imagens inline (`OSC 1337` e Kitty `\x1b_G`).
- **Shaders GLSL com hot-reload:** pipeline multi-pass com 13 shaders prontas em `shaders/` e suporte à Gemtty Shader API (`docs/SHADER_API.md`).

---

## 🚀 Como Compilar e Executar

### Pré-requisitos
- **Go 1.27+**
- **Linux** com suporte a **OpenGL 3.3+** (e compositor ativo para transparência real)

### Passo a passo

```bash
# Clonar o repositório
git clone https://github.com/Geraldoaf/GemTty.git
cd GemTty

# (Opcional) Criar ~/.config/gemtty/shaders com um template de shader
go run ./cmd/gemtty --init-shaders

# Executar direto em modo dev
go run ./cmd/gemtty

# Compilar o binário
go build -o gemtty ./cmd/gemtty
./gemtty

# Rodar os testes
go test -v ./...
```

---

## ⌨️ Atalhos

| Atalho | Ação |
| :--- | :--- |
| `Ctrl + ,` ou `Ctrl + Shift + +` | Abrir / fechar configurações (`Esc` fecha) |
| `Ctrl + Shift + T` | Nova aba |
| `Ctrl + Shift + G` | Novo grupo customizado (duplo clique na Sidebar para renomear) |
| `Ctrl + Shift + L` | Alternar grupo entre modo Abas e modo Tiling |
| `Ctrl + Shift + Enter` / `Ctrl + Shift + D` | Dividir painel (*dwindle*) |
| `Ctrl + Alt + Setas` | Mover foco entre painéis |
| `Ctrl + Alt + Shift + Setas` | Redimensionar painéis (ou arrastar a divisória) |
| `Ctrl + Shift + E` | Inverter eixo do split (horizontal / vertical) |
| `Ctrl + Shift + Z` | Zoom no painel focado |
| `Ctrl + Shift + W` | Fechar painel ou aba |
| `Ctrl + Tab` / `Ctrl + Shift + Tab` | Próxima aba / aba anterior |
| `Ctrl + 1..9` | Ir direto para a aba |
| `Ctrl + Shift + V` | Colar do clipboard |
| `Ctrl + Shift + S` / `Ctrl + Shift + Alt + S` | Avançar / voltar shader |
| `Ctrl + Shift + R` | Recarregar `config.json` e recompilar shader ativa |
| `Ctrl + Shift + ↑` / `↓` | Aumentar / diminuir opacidade do fundo |

---

## ⚙️ Configuração

O arquivo de configuração fica em `~/.config/gemtty/config.json`:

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

- `session_ui`: `"sidebar"`, `"topbar"` ou `"none"`.
- Shaders personalizadas (`.glsl` ou `.fs`) podem ser colocadas em `~/.config/gemtty/shaders/`. Veja detalhes em [docs/SHADER_API.md](docs/SHADER_API.md).

---

## 🗺️ Roadmap

- [x] Emulação VT100/ANSI com cores 256 e TrueColor
- [x] Imagens inline (`OSC 1337` e Kitty Graphics)
- [x] Abas, agrupamento por diretório e tiling BSP estilo Hyprland
- [x] Gemtty Shader API v1 com pipeline multi-pass e hot-reload
- [ ] Sessões SSH nativas (`internal/session`)
- [ ] Seleção de texto com mouse e busca no scrollback
- [ ] Temas de cores customizáveis e fallback de fontes (Nerd Fonts / emojis)
- [ ] Releases pré-compiladas para Linux

---

## 📄 Licença

Distribuído sob a licença [Apache-2.0](LICENSE).
