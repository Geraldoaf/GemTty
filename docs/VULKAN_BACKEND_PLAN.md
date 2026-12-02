# Plano de Arquitetura e Implementação — Core Puro + Backend Vulkan

Este documento define o plano técnico para desacoplar completamente a lógica de negócio do **Gemtty** (emulação VT, sessões, layout BSP, UI e Shader API) da camada gráfica atual (`raylib-go`), preparando o projeto para receber um novo backend em **Vulkan** sem quebrar o funcionamento atual.

---

## 1. Objetivo e Arquitetura Alvo

A estratégia segue o princípio de **motor desacoplado + backends intercambiáveis** (no mesmo espírito de *librio + Sugarloaf*):

- O **Core** não conhece OpenGL, Raylib nem Vulkan — ele processa bytes do PTY, eventos agnósticos de teclado/mouse e produz uma descrição declarativa do frame (`gfx.FrameScene`).
- O **Backend** (`raylib` hoje, `vulkan` amanhã) gerencia janela, loop de eventos, fontes/atlas, texturas na VRAM, shaders e apresentação na tela.
- Durante toda a migração, o projeto pode suportar `--backend=raylib` (padrão atual) e `--backend=vulkan` em paralelo.

```text
cmd/gemtty/
  └── main.go                  # Seleciona backend (--backend=raylib|vulkan) e conecta Core <-> Backend

internal/
  ├── gfx/                     # Tipos puros e declarativos de cena (Rect, Color, Quad, TextRun, FrameScene)
  ├── platform/                # Eventos agnósticos de janela/input (KeyEvent, MouseEvent, Clipboard)
  ├── config/                  # (Já puro) config.json e descoberta de shaders
  ├── session/                 # (Já puro) PTY local + futuro SSH
  ├── layout/                  # (Passa a ser puro) Árvore BSP estilo Hyprland
  ├── terminal/                # (Passa a ser puro) vt10x + parser/decodificador RGBA + emissão de cena
  ├── ui/                      # (Passa a ser puro) Sidebar, TopBar, SettingsModal + hit-testing
  ├── app/                     # (Passa a ser puro) Workspaces, ações, atalhos e montagem de FrameScene
  ├── shaderapi/               # Evolução de internal/render/shader_api.go (alvos GLSL 330 e GLSL 450/SPIR-V)
  └── backend/
      ├── backend.go           # Contrato único (Backend / CoreApp)
      ├── raylib/              # Backend atual encapsulado
      └── vulkan/              # Novo backend Vulkan (em Go puro, CGO ou FFI)
```

> **Nota sobre FFI/CGO:** as estruturas de `internal/gfx` e `internal/platform` devem usar tipos planos (slices de structs simples com números, `uint64` e `[]byte` RGBA8). Isso permite implementar o backend Vulkan tanto diretamente em **Go** (`purego` ou `vkngwrapper`) quanto em **C / C++ / Rust** via CGO/FFI sem precisar redesenhar o Core.

---

## 2. Mapa Atual de Acoplamento com `raylib-go`

| Nível | Pacotes / Arquivos | Situação Atual | Ação Necessária |
| :--- | :--- | :--- | :--- |
| **Já 100% puros** | `internal/config`, `internal/session`, `internal/terminal/image_parser.go`, `internal/render/shader_api.go` | Sem imports de `raylib`. | Mover `shader_api.go` para `internal/shaderapi` e adicionar alvo GLSL 450. |
| **Acoplamento leve** | `internal/layout/tree.go` (+ `tree_test.go`), `internal/terminal/colors.go`, `internal/app/workspace.go`, `internal/ui/groups.go` | Usam apenas `rl.Rectangle`, `rl.Color`, `rl.Vector2`. | Substituir por `gfx.Rect`, `gfx.Color`, `gfx.Vec2`. |
| **Domínio + I/O imediato** | `internal/terminal/input.go`, `instance.go`, `glyphs.go`, `images.go`; `internal/ui/*`; `internal/app/app.go` | Misturam regras de negócio com `rl.IsKey*`, `rl.GetMouse*`, `rl.Draw*` e `rl.Texture2D`. | Consumir `platform.Event` e emitir `gfx.FrameScene` / `gfx.DrawList`. |
| **Backend gráfico** | `internal/render/pipeline.go`, `internal/render/texture_cache.go`, `cmd/gemtty/main.go` | Loop de janela, fontes, FBOs, OpenGL e VRAM. | Mover para `internal/backend/raylib`. |

---

## 3. Contratos Propostos (`gfx`, `platform`, `backend`)

### 3.1. `internal/gfx` — Primitivos e Cena Declarativa

```go
package gfx

type Vec2 struct {
	X, Y float32
}

type Rect struct {
	X, Y, Width, Height float32
}

type Color struct {
	R, G, B, A uint8
}

type Quad struct {
	Rect         Rect
	Color        Color
	BorderColor  Color
	BorderWidth  float32
	CornerRadius float32
}

type TextRun struct {
	X, Y     float32
	FontSize int
	Color    Color
	Text     string
}

type ImagePlacement struct {
	CacheKey uint64
	SrcRect  Rect // opcional para recorte
	DstRect  Rect
	Tint     Color
}

type TextureUpload struct {
	Key    uint64
	Width  int
	Height int
	Pixels []byte // RGBA8
}

type DrawList struct {
	ClipRect *Rect
	Quads    []Quad
	Texts    []TextRun
	Images   []ImagePlacement
}

type PaneScene struct {
	PaneID      int
	Bounds      Rect
	Backgrounds []Quad
	GlyphQuads  []Quad // glifos procedurais (Braille, return arrow, underline, cursor)
	Texts       []TextRun
	ImagesBack  []ImagePlacement // z < 0
	ImagesFront []ImagePlacement // z >= 0
	Cursor      *Quad
}

type FrameUniforms struct {
	Cursor         Rect
	PrevCursor     Rect
	CursorMoveTime float32
	Mouse          Vec2
	Opacity        float32
	PasswordMode   float32
}

type FrameScene struct {
	Width, Height  int
	ClearColor     Color
	TerminalArea   Rect
	Panes          []PaneScene
	UIOverlay      DrawList
	ShaderUniforms FrameUniforms
	TextureUploads []TextureUpload
	TextureFree    []uint64
}
```

### 3.2. `internal/platform` — Eventos e Clipboard

```go
package platform

import "gemtty/internal/gfx"

type Modifiers uint8

const (
	ModCtrl Modifiers = 1 << iota
	ModShift
	ModAlt
	ModSuper
)

type Key int32 // enum agnóstico cobrindo A-Z, 0-9, setas, F1-F12, Enter, Tab, Esc, Backspace, etc.

type KeyAction uint8

const (
	KeyPress KeyAction = iota
	KeyRepeat
	KeyRelease
)

type KeyEvent struct {
	Key    Key
	Action KeyAction
	Mods   Modifiers
}

type TextEvent struct {
	Rune rune
	Mods Modifiers
}

type MouseButton uint8

const (
	MouseLeft MouseButton = iota
	MouseMiddle
	MouseRight
)

type MouseEvent struct {
	Pos     gfx.Vec2
	Button  MouseButton
	Pressed bool
	WheelY  float32
	Mods    Modifiers
}

type ResizeEvent struct {
	Width  int
	Height int
}

type Event interface {
	isPlatformEvent()
}

type Clipboard interface {
	GetText() string
	SetText(text string)
}
```

### 3.3. `internal/backend` — Contrato entre Core e Backend

```go
package backend

import (
	"gemtty/internal/gfx"
	"gemtty/internal/platform"
)

type WindowOptions struct {
	Title       string
	Width       int
	Height      int
	TargetFPS   int
	Transparent bool
	FontData    []byte
	FontSize    int
}

type CoreApp interface {
	HandleEvent(ev platform.Event)
	Update(dt float32, now float64) (dirty bool)
	BuildFrame(width, height int) gfx.FrameScene
	Close()
}

type Backend interface {
	Init(opts WindowOptions) error
	Close()
	Run(app CoreApp) error
	MeasureCell(fontSize int) (width, height int)
	LoadShaders(paths []string, overrides map[string]map[string]any) string
	ReloadModifiedShaders() string
	Clipboard() platform.Clipboard
}
```

---

## 4. Fases de Isolamento do Core (Fases 0 a 2)

Cada fase mantém o binário compilando e todos os testes verdes.

### Fase 0 — Primitivos Agnósticos (`internal/gfx`)
- **Escopo:** criar `internal/gfx` (`Rect`, `Vec2`, `Color`, helpers geométricos).
- **Arquivos atualizados:** `internal/layout/tree.go`, `internal/layout/tree_test.go`, `internal/terminal/colors.go`, `internal/app/workspace.go`, `internal/ui/groups.go`.
- **Critério de pronto:** `go test ./...` verde; nenhum desses 4 pacotes importa `raylib`.

### Fase 1 — Camada de Plataforma e Ações (`internal/platform`)
- **Escopo:** criar `internal/platform` com tipos de eventos, `Key`, `Modifiers` e `Clipboard`.
- **Arquivos atualizados:**
  - `internal/terminal/input.go`: traduzir `platform.KeyEvent` / `platform.TextEvent` para sequências VT100 (sem chamar `rl.IsKeyDown` / `rl.GetCharPressed`).
  - `internal/app/app.go`: substituir verificações diretas de `rl.IsKeyPressed` por um mapa/registro centralizado de ações (`NewTab`, `SplitDwindle`, `ToggleTiling`, `NextShader`, etc.).
- **Critério de pronto:** testes unitários em Go puro validando tradução de teclas → bytes VT100 sem precisar de janela gráfica.

### Fase 2 — Core 100% Puro + Encapsulamento do Backend Raylib
- **Escopo:**
  - `internal/terminal/instance.go`, `glyphs.go`, `images.go`: `Instance.BuildScene(...)` emite `gfx.PaneScene` + `[]gfx.TextureUpload` + `[]uint64` (chaves liberadas).
  - `internal/ui/session_ui.go`, `sidebar.go`, `topbar.go`, `settings.go`: realizam hit-testing usando `platform.MouseEvent` / `gfx.Vec2` e emitem `gfx.DrawList`.
  - `internal/render/shader_api.go` → `internal/shaderapi` (100% puro).
  - `internal/render/pipeline.go`, `texture_cache.go` e loop de janela → `internal/backend/raylib` implementando `backend.Backend`.
- **Critério de pronto:** `grep -rn "raylib" internal/` retorna **exclusivamente** `internal/backend/raylib/`; o Gemtty roda identicamente ao estado atual.

---

## 5. Fases de Implementação do Backend Vulkan (Fases 3 a 6)

### Fase 3 — Bootstrap Vulkan e Swapchain Transparente (`internal/backend/vulkan`)
- **Janela e Surface:** criar janela com suporte a transparência e `VK_KHR_surface`.
- **Inicialização:** `VkInstance`, `VkDebugUtilsMessengerEXT` (ativável via flag `--vk-debug`), seleção de `VkPhysicalDevice` (fila gráfica + apresentação), `VkDevice` e `VkQueue`.
- **Swapchain:**
  - Formato `VK_FORMAT_B8G8R8A8_UNORM` (ou `R8G8B8A8_UNORM` alinhado ao blending do terminal).
  - `compositeAlpha`: priorizar `PRE_MULTIPLIED` ou `POST_MULTIPLIED` para transparência real no compositor Linux, com fallback para `OPAQUE`.
  - `presentMode`: `MAILBOX` (baixa latência) com fallback para `FIFO`.
- **Sincronização:** `MAX_FRAMES_IN_FLIGHT = 2` com `VkSemaphore`, `VkFence`, `VkCommandPool` e recriação segura de swapchain em `VK_ERROR_OUT_OF_DATE_KHR` / `VK_SUBOPTIMAL_KHR`.
- **Critério de pronto:** janela Vulkan abre, redimensiona continuamente, fecha sem leaks e apresenta **0 erros/warnings** nas Validation Layers.

### Fase 4 — Motor 2D: Quads, Glyph Atlas e Imagens Inline
- **Pipeline 1 — Quads Instanciados:**
  - Desenha backgrounds de células, glifos procedurais (Braille/`↵`), cursor, bordas de painéis e elementos da UI em um único buffer dinâmico por frame.
  - Respeita `vkCmdSetScissor` por `PaneScene.Bounds` no modo tiling BSP.
  - Configura blend separado (`srcColor=SRC_ALPHA, dstColor=ONE_MINUS_SRC_ALPHA, srcAlpha=ONE, dstAlpha=ONE_MINUS_SRC_ALPHA`) equivalente ao `BeginOverlayBlend()` atual para preservar o alpha da janela.
- **Pipeline 2 — Texto via Glyph Atlas:**
  - Carrega `JetBrainsMono.ttf` embutida (`go:embed`) + fallback do sistema; integração recomendada com `go-text/typesetting` para ligaduras e shaping.
  - Empacota glifos sob demanda em atlas `VkImage` (`R8_UNORM` para texto e `RGBA8` opcional para emojis coloridos) com upload incremental via *staging buffer*.
  - Desenha todos os `TextRun` em lote via quads instanciados mapeando UVs do atlas.
- **Pipeline 3 — Imagens Inline (`OSC 1337` / Kitty) + Cache LRU na VRAM:**
  - Reimplementa o `TextureCache` LRU (limite padrão 64 MB) gerenciando `VkImage`, `VkDeviceMemory`, `VkImageView` e `VkDescriptorSet`.
  - **Destruição diferida:** qualquer textura evictada/removida só é destruída após `MAX_FRAMES_IN_FLIGHT + 1` frames completos, evitando destruir recursos ainda referenciados por command buffers em voo.
- **Critério de pronto:** paridade visual completa com o backend Raylib (tiling, UI, transparência, `vim`/`htop`/`btop` e imagens inline).

### Fase 5 — Pipeline Multi-Pass de Shaders (`shaderapi` → SPIR-V)
- **Offscreen Ping-Pong:** manter 2 `VkImage`s offscreen (`target[0]`, `target[1]`) no tamanho de `TerminalArea` (recriadas no resize).
  - Passo 0: renderiza todos os `Panes` em `target[0]`.
  - Passos `1..N`: aplica cada shader ativa alternando `target[0] <-> target[1]` via triângulo fullscreen (`gl_VertexIndex`, sem vertex buffer).
  - Passo final: compõe a saída na swapchain e desenha `UIOverlay` (`Sidebar`/`TopBar`/`SettingsModal`/bordas) por cima.
- **Alvo `TargetVulkanGLSL450` em `internal/shaderapi`:**
  - Preâmbulo `#version 450` expondo:
    - `layout(set = 0, binding = 0) uniform sampler2D texture0;`
    - `layout(std140, set = 0, binding = 1) uniform GemttyUniforms` (`u_time`, `u_cursor_time`, `u_opacity`, `u_password_mode`, `u_resolution`, `u_mouse`, `u_cursor`, `u_prev_cursor`).
    - `layout(std140, set = 0, binding = 2) uniform CustomParams` para diretivas `// @gemtty param:` com empacotador `std140`.
  - **Convenção de eixo Y:** ajustar `gemttyUV()` / `gemttySample()` no preâmbulo GLSL 450 para que todas as 13 shaders de `shaders/` funcionem sem inversão vertical entre OpenGL e Vulkan.
- **Compilação e Hot-Reload:** compilar GLSL 450 → SPIR-V (com cache por hash em `~/.cache/gemtty/spirv/`). Ao editar um arquivo (scan a cada 500 ms), só troca o `VkPipeline` ativo se a compilação e criação do pipeline tiverem sucesso; o antigo vai para a fila de destruição diferida.
- **Critério de pronto:** todas as 13 shaders + `exemplo_api.glsl` compilam, renderizam corretamente e fazem hot-reload sem travar nem vazar memória.

### Fase 6 — Otimizações, Validação e Virada de Padrão
- **Damage Tracking + Loop orientado a eventos:** quando não houver shader ativa usando `u_time` nem animação de cursor em curso, aguardar eventos da janela/PTY em vez de redesenhar em loop fixo de 60 FPS.
- **Auditoria e Benchmarks:**
  - Rodar todos os fluxos críticos (resize contínuo, abrir/fechar abas com imagens, troca rápida de shaders, erro de sintaxe no hot-reload) com `VK_LAYER_KHRONOS_validation` ativa.
  - Comparar latência de input, uso de CPU em idle e consumo de VRAM entre `--backend=raylib` e `--backend=vulkan`.
- Definir `vulkan` como backend padrão mantendo `--backend=raylib` como fallback temporário.

---

## 6. Checklist de Riscos e Armadilhas Técnicas

- [ ] **Destruição em voo:** nunca chamar `vkDestroyImage` / `vkDestroyPipeline` / `vkDestroyBuffer` imediatamente durante o frame; usar fila de descarte diferido ligada às fences dos frames em voo.
- [ ] **Alinhamento `std140`:** em UBOs Vulkan, `vec3` ocupa 16 bytes de alinhamento (mesmo tendo 12 bytes de dados); cobrir o empacotador `CustomParams` com testes unitários em `internal/shaderapi`.
- [ ] **Shaders `ShaderModeRaw` (`#version 330`):** shaders raw antigas com uniforms soltos de OpenGL não compilam direto em GLSL 450 — manter recomendação explícita para `gemttyMain` / `mainImage` e migrar qualquer shader raw de `shaders/` para Gemtty API.
- [ ] **Alpha em compositores Linux (Wayland vs X11):** tratar corretamente `PRE_MULTIPLIED` vs `POST_MULTIPLIED` no passo final de composição para evitar bordas escurecidas em áreas semitransparentes.
- [ ] **Coordenadas de textura OpenGL vs Vulkan:** validar `gemttySample()` e orientação das imagens `OSC 1337`/Kitty para evitar inversão no eixo Y.

---

## 7. Decisões em Aberto (para definir antes da Fase 3)

1. **Biblioteca de Janela / Surface:** **SDL3** (`sdl3-go`, melhor suporte Wayland/X11 e transparência) ou **GLFW**.
2. **Como escrever a camada Vulkan:**
   - **Pure Go (`purego`)** carregando `libvulkan.so.1` dinamicamente;
   - **`vkngwrapper`** (CGO tipado);
   - **C / C++ / Rust** expondo uma pequena API C para `internal/backend/vulkan` via CGO.
