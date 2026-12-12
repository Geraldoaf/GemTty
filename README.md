# Gemtty

**Português (BR)** | [English](README.en.md)

![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)
![Raylib](https://img.shields.io/badge/Raylib--Go-OpenGL-E32636?style=flat-square)
![License](https://img.shields.io/badge/License-Apache%202.0-blue?style=flat-square)

Emulador de terminal em Go construído com `raylib-go`, `vt10x` e `pty`, focado em produtividade com tiling nativo, imagens inline e shaders GLSL com hot-reload.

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

# Compilar o binário em bin/gemtty
go build -o bin/gemtty ./cmd/gemtty
./bin/gemtty

# Rodar os testes
go test -v ./...
```

### Instalar no menu de aplicativos

O projeto inclui um `Makefile` e o script `scripts/install.sh` para compilar,
instalar o binário, os ícones e a entrada `.desktop` no menu do sistema.

#### Alvos do Makefile

| Comando | O que faz |
| :--- | :--- |
| `make` ou `make all` | Compila e instala o binário em `~/.local/bin` (equivale a `make install-bin`) |
| `make build` | Compila o binário em `bin/gemtty` |
| `make install-bin` | Compila e instala apenas o binário em `$(BINDIR)` |
| `make test` | Executa `go test ./...` |
| `make install` | Compila e instala binário, ícones e entrada `.desktop` |
| `make uninstall` | Remove os arquivos instalados (preserva `~/.config/gemtty`) |
| `make icons` | Regenera os PNGs do ícone a partir de `packaging/gemtty.svg` |
| `make check-desktop` | Valida o arquivo `.desktop` gerado |
| `make clean` | Remove `bin/gemtty` e o binário legado na raiz |

Os alvos `icons` e `check-desktop` precisam, respectivamente, de `rsvg-convert`
e `desktop-file-validate`.

#### Destino da instalação

```bash
# Instalação por usuário em ~/.local (não precisa de sudo)
make install

# Instalação para todos os usuários
sudo make install PREFIX=/usr/local

# Prefixo customizado
make install PREFIX=/opt/gemtty

# Staging para empacotamento (não altera o sistema)
make install DESTDIR=/tmp/gemtty-pkg PREFIX=/usr/local
```

Variáveis aceitas pelo `Makefile`:

| Variável | Padrão | Descrição |
| :--- | :--- | :--- |
| `PREFIX` | `$(HOME)/.local` | Prefixo de instalação |
| `BINDIR` | `$(PREFIX)/bin` | Diretório onde o binário é instalado |
| `DESTDIR` | vazio | Diretório de staging para empacotamento |
| `GO` | `go` | Comando do Go usado na compilação |

O alvo padrão `make` já instala o binário em `~/.local/bin`. Use `make install`
quando também quiser ícones e a entrada no menu de aplicativos. Para escolher
outro diretório de binários:

```bash
make BINDIR="$HOME/bin"
make install BINDIR="$HOME/bin"
```

#### Script de instalação

O script pode ser usado diretamente, sem o `Makefile`:

```bash
./scripts/install.sh                 # compila e instala em ~/.local
./scripts/install.sh --no-build      # usa o binário já compilado
./scripts/install.sh --uninstall     # remove a instalação
./scripts/install.sh --help          # mostra todas as opções
```

Opções:

| Opção | Descrição |
| :--- | :--- |
| `--no-build` | Não compila; usa o `bin/gemtty` existente (ou `./gemtty` legado) |
| `--uninstall` | Remove binário, ícones e entrada `.desktop` |
| `-h`, `--help` | Mostra a ajuda |

Variáveis de ambiente aceitas pelo script:

| Variável | Padrão | Descrição |
| :--- | :--- | :--- |
| `PREFIX` | `$HOME/.local` | Prefixo de instalação |
| `BINDIR` | `$PREFIX/bin` | Diretório do binário |
| `DATADIR` | `$PREFIX/share` | Diretório de dados (ícones e `.desktop`) |
| `DESTDIR` | vazio | Diretório de staging para empacotamento |

Depois procure por **Gemtty** no menu de aplicativos. A entrada usa o caminho
absoluto do binário, então funciona mesmo quando `~/.local/bin` não está no
`PATH`. No KDE, o script também atualiza o cache do menu automaticamente.

---

## ⌨️ Atalhos

| Atalho | Ação |
| :--- | :--- |
| `Ctrl + ,` ou `Ctrl + Shift + +` | Abrir / fechar configurações (`Esc` fecha) |
| `Ctrl + Shift + T` | Nova aba |
| `Ctrl + Shift + G` | Novo grupo customizado (duplo clique na Sidebar para renomear) |
| `Ctrl + Shift + L` | Alternar grupo entre modo Abas e modo Tiling |
| `Ctrl + Shift + B` | Alternar sidebar: automática → fixa aberta → fechada fixa |
| `Ctrl + Shift + Enter` / `Ctrl + Shift + D` | Dividir painel (*dwindle*) |
| `Ctrl + Alt + Setas` ou `Ctrl + Alt + H/J/K/L` | Mover foco entre painéis (vim motions) |
| `Ctrl + Alt + Shift + Setas` ou `Ctrl + Alt + Shift + H/J/K/L` | Redimensionar painéis (ou arrastar a divisória) |
| `Ctrl + Shift + E` | Inverter eixo do split (horizontal / vertical) |
| `Ctrl + Shift + X` | Inverter a ordem dos painéis no split |
| `Alt + Shift + Setas` ou `Alt + Shift + H/J/K/L` | Trocar posição (*swap*) com o painel vizinho |
| `Ctrl + Shift + Z` | Zoom no painel focado |
| `Ctrl + Shift + W` | Fechar painel ou aba |
| `Ctrl + Tab` / `Ctrl + Shift + Tab` | Próxima aba / aba anterior |
| `Ctrl + 1..9` | Ir direto para a aba |
| `Ctrl + Shift + C` | Copiar texto selecionado para o clipboard |
| `Ctrl + Shift + V` | Colar do clipboard |
| `Ctrl + Shift + F` | Abrir / fechar busca no scrollback |
| `Ctrl + Shift + P` | Abrir / fechar cofre (*Vault*) |
| `Ctrl + =` / `Ctrl + -` / `Ctrl + 0` | Aumentar / diminuir / resetar tamanho da fonte |
| `Shift + PageUp` / `Shift + PageDown` | Rolar o scrollback para cima / baixo |
| `Ctrl + Shift + S` / `Ctrl + Shift + Alt + S` | Avançar / voltar shader |
| `Ctrl + Shift + R` | Recarregar `config.json` e recompilar shader ativa |
| `Ctrl + Shift + ↑` / `↓` | Aumentar / diminuir opacidade do fundo |

Ao soltar o botão esquerdo após selecionar texto com o mouse, o conteúdo é copiado automaticamente para o clipboard e um aviso aparece na tela.

---

## ⚙️ Configuração

O arquivo de configuração fica em `~/.config/gemtty/config.json`:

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

- `font_family`: nome da família no sistema (ex.: `"MesloLGS Nerd Font Mono"`) ou caminho para `.ttf`/`.otf` (vazio usa a fonte embutida).
- O menu `Ctrl+,` lista apenas as fontes monoespaçadas instaladas na máquina; a lista suspensa tem rolagem pelo mouse.
- Fallback automático: Nerd Fonts instaladas são descobertas e carregadas em blocos, priorizando ícones de distribuição, branch e linguagens (Arch Linux, Git, Go, Python, Rust etc.), mesmo que a fonte principal seja outra.
- `session_ui`: `"sidebar"`, `"topbar"` ou `"none"`.
- Shaders personalizadas (`.glsl` ou `.fs`) podem ser colocadas em `~/.config/gemtty/shaders/`. Veja detalhes em [docs/SHADER_API.md](docs/SHADER_API.md).

---

## 🗺️ Roadmap

- [x] Emulação VT100/ANSI com cores 256 e TrueColor
- [x] Imagens inline (`OSC 1337` e Kitty Graphics)
- [x] Abas, agrupamento por diretório e tiling BSP estilo Hyprland
- [x] Gemtty Shader API v1 com pipeline multi-pass e hot-reload
- [ ] Sessões SSH nativas (`internal/session`)
- [x] Seleção de texto com mouse e busca no scrollback
- [x] Temas de cores customizáveis e fallback de fontes (Nerd Fonts / emojis)
- [ ] Releases pré-compiladas para Linux

---

## 📄 Licença

Distribuído sob a licença [Apache-2.0](LICENSE).
