# Plano de Implementação v3 — Engine 2D/UI em C + SDL3 + Vulkan 1.3

Este documento descreve o plano fechado para construir uma **engine 2D/UI independente e reutilizável** em **C17 + SDL3 + Vulkan 1.3**, focada inicialmente em **Linux (Wayland + X11)** e projetada para ser consumida pelo **Gemtty (Go)** e por qualquer outro projeto futuro. Mídia (áudio/vídeo) fica isolada em uma biblioteca separada (`libgemmedia`).

---

## 1. Visão Geral, Stack e Decisões Arquiteturais

- **Plataforma-alvo inicial:** **Linux (Wayland + X11)**. Windows e macOS (MoltenVK) ficam fora do escopo inicial.
- **Linguagem:** C17 (`gcc`/`clang` com `-std=c17 -Wall -Wextra -Wpedantic`; em Debug adicionar `-fsanitize=address,undefined` + arquivo de supressão `lsan.supp` para falsos positivos de drivers Vulkan).
- **Build:** **CMake** + `pkg-config` gerando `libgemvk.so` / `libgemvk.a`.
- **Núcleo Gráfico & Plataforma:**
  - **Vulkan 1.3** (`VK_KHR_dynamic_rendering` + `VK_KHR_synchronization2`). Caso a GPU/driver não suporte Vulkan 1.3 (VMs ou drivers antigos), falhar com erro claro (`GE_ERR_UNSUPPORTED_VULKAN`), com possibilidade de fallback documentado para Vulkan 1.1/1.2 + extensões KHR.
  - **VMA (`vk_mem_alloc.h`):** adotado desde o dia 1 via 1 arquivo `vma_impl.cpp` (5 linhas) expondo a API C do VMA.
  - **SDL3:** janela transparente Wayland/X11, `SDL_Vulkan_CreateSurface`, eventos, IME (`TextInput` + `TextEditing` + `SDL_SetTextInputArea`), HiDPI, clipboard, `SDL_WaitEventTimeout` e `SDL_PushEvent` (para `ge_wake`).
  - **FreeType + HarfBuzz + Fontconfig:** rasterização bitmap com hinting leve (`FT_LOAD_TARGET_LIGHT`), *shaping* com cache e descoberta de fallback no sistema via Fontconfig.
  - **Shaders:** `ge_set_shaders_spirv` sempre disponível no núcleo (recebe SPIR-V pronto, zero dependência de compilador). Compilação GLSL 450 → SPIR-V em runtime (`ge_set_shaders_glsl`) disponível quando compilado com `-DGE_ENABLE_SHADER_HOTRELOAD=ON` (`glslang` ou `shaderc`). **`VkPipelineCache`** persistido em disco (`~/.cache/gemvk/pipeline.cache`) e validação de UBO via `SPIRV-Reflect`.
  - **`stb_ds.h`:** arrays dinâmicos e hash maps em C puro.
- **Mídia (`libgemmedia` — Projeto Separado):** áudio e vídeo ficam fora do núcleo da engine para evitar inchaço de escopo e isolamento de licença (FFmpeg LGPL/GPL).

---

## 2. Convenção de Alpha Premultiplicado e Plano B

Para evitar halos escuros nas bordas de glifos e imagens semitransparentes:

1. **Entrada da API (`ge_color_t` e texturas `rgba8`):** entram sempre em **straight alpha** (padrão de PNG e Go) e são convertidos para **premultiplied alpha** pela engine no upload/shader.
2. **Pipeline interno (quads, texto, imagens, pós-processamento):** usa sempre blend premultiplicado **`ONE` / `ONE_MINUS_SRC_ALPHA`** (para cor e alpha).
3. **Saída na Swapchain (fallback em cascata):**
   - **1ª opção:** `VK_COMPOSITE_ALPHA_PRE_MULTIPLIED_BIT_KHR` (saída direta).
   - **2ª opção:** `VK_COMPOSITE_ALPHA_POST_MULTIPLIED_BIT_KHR` (aplica *un-premultiply* no passe final de composição).
   - **3ª opção (X11 / drivers sem transparência):** `VK_COMPOSITE_ALPHA_OPAQUE_BIT_KHR` (compõe sobre `clear_color` opaco).

---

## 3. Estrutura de Pastas do Repositório da Engine

```text
<nome-da-engine>/
├── CMakeLists.txt               # Gera libgemvk.so/.a + -DGE_ENABLE_SHADER_HOTRELOAD=ON
├── lsan.supp                    # Supressões do LeakSanitizer para drivers Vulkan
├── include/
│   └── ge_engine.h              # ÚNICO header público (C puro, handles opacos, structs POD)
├── third_party/
│   ├── stb_ds.h                 # Dynamic arrays & hash maps em C
│   └── vk_mem_alloc.h           # VMA
├── shaders/                     # Shaders internos (compilados para .spv via glslc no build)
│   ├── quad.vert / quad.frag
│   ├── text.vert / text.frag
│   ├── image.vert / image.frag
│   └── fullscreen.vert
├── src/
│   ├── ge_api.c                 # Implementação da API pública, versão, erros e logs
│   ├── platform/
│   │   └── sdl3_window.c        # Janela, surface, ge_wake, IME, DPI, clipboard
│   ├── vk/
│   │   ├── vma_impl.cpp         # 5 linhas para instanciar o VMA expondo API C
│   │   ├── vk_ctx.c             # VkInstance, Validation Layers, VkDevice, VMA, VkPipelineCache
│   │   ├── vk_staging.c         # Staging ring buffer por frame em voo
│   │   ├── vk_swapchain.c       # Swapchain (PRE_MULTIPLIED -> POST_MULTIPLIED -> OPAQUE)
│   │   ├── vk_defer.c           # Fila de destruição diferida amarrada às fences
│   │   ├── vk_quad.c            # Quads instanciados (crescimento dinâmico via vk_defer)
│   │   ├── vk_text.c            # Texto instanciado (Glyph Atlas R8 + Emoji RGBA8)
│   │   ├── vk_image.c           # Texturas RGBA8 + cache LRU + update seguro por slot em voo
│   │   └── vk_post.c            # Ping-pong offscreen + histórico (iChannel) + shaders SPIR-V
│   ├── text/
│   │   ├── font_mgr.c           # FreeType + HarfBuzz + Fontconfig + cache de shaping
│   │   └── glyph_atlas.c        # Shelf packer multi-página (R8_UNORM / RGBA8)
│   └── shader/
│       └── shader_compiler.c    # Hot-reload opcional (glslang/shaderc) + SPIRV-Reflect
├── bindings/
│   └── go/                      # Wrapper Go (CGO/purego) usando arena única + offsets
└── tests/ & examples/
    ├── 01_window.c ... 05_shaders.c
    ├── 06_go_spike/main.go      # Spike de validação Go <-> C (já na Fase 2)
    └── golden/                  # Testes de regressão visual headless (lavapipe no CI)
```

---

## 4. Contrato da API Pública (`include/ge_engine.h`)

### Regras Fundamentais (CGO / `purego` Safe)
1. **Zero ponteiros dentro da descrição de cena:** `ge_submit_frame` recebe um único bloco contíguo (`const void *arena, uint32_t arena_size`) e um `ge_frame_desc_t` contendo **apenas offsets e contagens** (`uint32_t`). Nenhum ponteiro Go fica dentro de structs Go passadas ao C — 100% seguro para `cgocheck` no CGO e trivial para `purego`.
2. **Propriedade em `ge_submit_frame`:** a engine copia/consome todos os dados da arena durante a chamada; o chamador pode reutilizar a arena imediatamente após o retorno.
3. **Threading:** todas as funções da API devem ser chamadas na **main thread** (no Go, usar `runtime.LockOSThread()`). **Única exceção thread-safe:** `ge_wake(ctx)`, que pode ser chamada de qualquer thread/goroutine para acordar `ge_wait_event`.

```c
#define GE_VERSION_MAJOR 0
#define GE_VERSION_MINOR 1

typedef struct ge_ctx ge_ctx_t;

typedef enum {
    GE_OK = 0,
    GE_ERR_INVALID_ARG,
    GE_ERR_INIT_FAILED,
    GE_ERR_UNSUPPORTED_VULKAN,
    GE_ERR_SHADER_COMPILE,
    GE_ERR_OUT_OF_MEMORY,
} ge_result_t;

typedef void (*ge_log_fn)(int level, const char *msg, void *userdata);

typedef struct {
    const char *title;
    uint32_t    width, height;
    bool        transparent;
    bool        vk_validation;
    const char *pipeline_cache_path;
    ge_log_fn   log_fn;
    void       *log_userdata;
} ge_config_t;

typedef struct { float x, y, w, h; }   ge_rect_t;
typedef struct { uint8_t r, g, b, a; } ge_color_t; // straight alpha

typedef struct {
    ge_rect_t  rect;
    ge_rect_t  clip;
    ge_color_t color;
    ge_color_t border_color;
    float      border_width;
    float      corner_radius;
} ge_quad_t;

typedef struct {
    float       x, y;
    uint32_t    font_id;     // 0 = inválido
    uint32_t    font_size;
    ge_color_t  color;
    ge_rect_t   clip;
    uint32_t    utf8_offset; // offset relativo a text_buf_offset na arena
    uint32_t    utf8_len;
} ge_text_run_t;

typedef struct {
    uint64_t   texture_key;
    ge_rect_t  src;
    ge_rect_t  dst;
    ge_rect_t  clip;
    ge_color_t tint;
} ge_image_cmd_t;

/* Layout std140 explícito: em GLSL declarar vec2/vec4 (não float[2]) */
typedef struct {
    float u_time;
    float u_cursor_time;
    float u_opacity;
    float u_password_mode;
    float u_resolution[2];
    float u_mouse[2];
    float u_cursor[4];
    float u_prev_cursor[4];
} ge_shader_uniforms_t;

_Static_assert(sizeof(ge_shader_uniforms_t) == 64, "ge_shader_uniforms_t deve ter 64 bytes (std140)");
_Static_assert(offsetof(ge_shader_uniforms_t, u_resolution) == 16, "alinhamento vec2 std140");
_Static_assert(offsetof(ge_shader_uniforms_t, u_cursor) == 32, "alinhamento vec4 std140");

/* Descritor sem ponteiros: todos os offsets são em bytes dentro de `arena` */
typedef struct {
    uint32_t             width, height;
    ge_color_t           clear_color;
    ge_rect_t            layer_area;
    uint32_t             layer_quads_offset,  layer_quad_count;
    uint32_t             layer_texts_offset,  layer_text_count;
    uint32_t             layer_images_offset, layer_image_count;
    uint32_t             ui_quads_offset,     ui_quad_count;
    uint32_t             ui_texts_offset,     ui_text_count;
    uint32_t             text_buf_offset,     text_buf_len;
    ge_shader_uniforms_t uniforms;
    uint32_t             custom_ubo_offset,   custom_ubo_size;
} ge_frame_desc_t;

typedef enum {
    GE_EVENT_NONE = 0,
    GE_EVENT_QUIT,
    GE_EVENT_WAKE,         // disparado por ge_wake()
    GE_EVENT_RESIZE,
    GE_EVENT_DISPLAY_SCALE,
    GE_EVENT_KEY,
    GE_EVENT_TEXT_INPUT,
    GE_EVENT_TEXT_EDITING, // preedit IME
    GE_EVENT_MOUSE_BUTTON,
    GE_EVENT_MOUSE_MOVE,
    GE_EVENT_MOUSE_WHEEL,
} ge_event_type_t;

typedef struct {
    ge_event_type_t type;
    union {
        struct { uint32_t w, h; } resize;
        struct { float scale; } display_scale;
        struct { uint32_t key, mods; bool pressed, repeat; } key;
        struct { char utf8[64]; } text;
        struct { char utf8[64]; int32_t start, length; } editing;
        struct { float x, y, wheel_y; uint8_t button; bool pressed; uint32_t mods; } mouse;
    } data;
} ge_event_t;

typedef enum {
    GE_FONT_REGULAR = 0,
    GE_FONT_BOLD,
    GE_FONT_ITALIC,
    GE_FONT_BOLD_ITALIC,
} ge_font_style_t;

/* Ciclo de vida, eventos, wake e DPI */
ge_result_t ge_create(const ge_config_t *cfg, ge_ctx_t **out_ctx);
void        ge_destroy(ge_ctx_t *ctx);
bool        ge_poll_event(ge_ctx_t *ctx, ge_event_t *out_ev);
bool        ge_wait_event(ge_ctx_t *ctx, uint32_t timeout_ms, ge_event_t *out_ev);
void        ge_wake(ge_ctx_t *ctx); // THREAD-SAFE: acorda ge_wait_event de outra thread
ge_result_t ge_submit_frame(ge_ctx_t *ctx, const ge_frame_desc_t *desc,
                            const void *arena, uint32_t arena_size);
float       ge_get_display_scale(ge_ctx_t *ctx);
void        ge_set_text_input_area(ge_ctx_t *ctx, ge_rect_t rect, int cursor_x);

/* Clipboard (buffer do chamador) */
ge_result_t ge_clipboard_get(ge_ctx_t *ctx, char *out_buf, size_t cap, size_t *out_len);
ge_result_t ge_clipboard_set(ge_ctx_t *ctx, const char *utf8);

/* Famílias de fontes (font_id == 0 reservado para erro) */
uint32_t    ge_font_family_create(ge_ctx_t *ctx);
ge_result_t ge_font_family_add_face_memory(ge_ctx_t *ctx, uint32_t font_id, ge_font_style_t style,
                                           const uint8_t *ttf, size_t len);
ge_result_t ge_font_family_add_fallback(ge_ctx_t *ctx, uint32_t font_id, const char *family_name);
void        ge_font_family_destroy(ge_ctx_t *ctx, uint32_t font_id);
void        ge_measure_cell(ge_ctx_t *ctx, uint32_t font_id, uint32_t size, int *out_w, int *out_h);

/* Texturas dinâmicas (entrada straight alpha) */
ge_result_t ge_upload_texture(ge_ctx_t *ctx, uint64_t key, int w, int h, const uint8_t *rgba8);
ge_result_t ge_update_texture(ge_ctx_t *ctx, uint64_t key, int w, int h, const uint8_t *rgba8);
void        ge_release_texture(ge_ctx_t *ctx, uint64_t key);

/* Pós-processamento */
ge_result_t ge_set_shaders_spirv(ge_ctx_t *ctx, const uint32_t *const *spv_ptrs,
                                 const size_t *spv_sizes, uint32_t count);
#ifdef GE_ENABLE_SHADER_HOTRELOAD
ge_result_t ge_set_shaders_glsl(ge_ctx_t *ctx, const char *const *glsl450_list, uint32_t count,
                                char *err_buf, size_t err_cap);
#endif
```

---

## 5. Fases de Implementação

### Fase 1 — CMake + SDL3 + VMA + Bootstrap Vulkan 1.3 Transparente
- Configurar `CMakeLists.txt` compilando `libgemvk.so`, `vma_impl.cpp` e shaders `.spv` via `glslc`.
- Implementar `sdl3_window.c`: janela transparente, `SDL_Vulkan_CreateSurface`, `ge_wake` (`SDL_PushEvent`), escala HiDPI (`ge_get_display_scale`), eventos IME e clipboard. *(Nota: não usar `SDL_AddEventWatch` para live resize sem antes medir no Linux se há necessidade.)*
- Implementar `vk_ctx.c`: Vulkan 1.3 (`dynamicRendering`, `synchronization2`), Validation Layers, VMA e `VkPipelineCache` persistido em disco.
- Implementar `vk_swapchain.c`: cascata `PRE_MULTIPLIED` → `POST_MULTIPLIED` → `OPAQUE`, `MAILBOX` com fallback `FIFO`, `MAX_FRAMES_IN_FLIGHT = 2`.
- **Critério de pronto:** `examples/01_window.c` abre, redimensiona e fecha com **0 erros nas Validation Layers e 0 leaks no ASan** (usando `lsan.supp`).

### Fase 2 — Destruição Diferida, Quads Instanciados + Spike do Binding Go
- Implementar `vk_defer.c` (fila por `frame_index`) e `vk_staging.c` (*staging ring buffer* por frame em voo).
- Implementar `vk_quad.c` (`quad.vert`/`quad.frag` com SDF, `vkCmdSetScissor`, blend premultiplicado `ONE / ONE_MINUS_SRC_ALPHA` e crescimento dinâmico do buffer de instâncias via `vk_defer.c`).
- **Spike Go (`examples/06_go_spike/main.go`):** validar já nesta fase o binding CGO/`purego` com `runtime.LockOSThread()`, arena contígua + `ge_frame_desc_t` enviando milhares de quads do Go para C.
- **Critério de pronto:** `02_quads.c` e `06_go_spike` rodando a 120+ FPS (medido via GPU timestamp queries / overlay de profiling).

### Fase 3 — Motor de Texto (FreeType + HarfBuzz + Fontconfig + Glyph Atlas)
- **Decisão explícita:** rasterização **bitmap com hinting leve** (`FT_LOAD_TARGET_LIGHT`) para nitidez em terminal.
- Implementar `font_mgr.c`:
  - Famílias com variantes (`REGULAR`, `BOLD`, `ITALIC`, `BOLD_ITALIC`), fallback explícito + Fontconfig e caracteres largos (CJK *double-width*).
  - **Cache de shaping (HarfBuzz):** cachear runs por hash `(texto + font_id + style + font_size + dpi_scale)`.
- Implementar `glyph_atlas.c`:
  - Atlas separado: `R8_UNORM` para texto e `RGBA8` para emojis coloridos (**CBDT/CBLC** e **sbix**; COLRv1 fora do escopo inicial).
  - Chave do cache: `(font_id, style, glyph_id, font_size, dpi_scale)` — `subpixel_bin` opcional e **desligado** para texto alinhado à grade inteira do terminal.
  - Estratégia para atlas cheio: **múltiplas páginas**.
- *(Otimização futura pós-Fase 3: fast path de grade de células — 1 instância por célula com glifo, fg, bg.)*
- **Critério de pronto:** `03_text.c` renderizando grade 200x60 com ligaduras, negrito/itálico, emojis CBDT, CJK e HiDPI nítido.

### Fase 4 — Texturas Dinâmicas (`RGBA8`), Cache LRU e `ge_update_texture` Seguro
- Implementar `vk_image.c`: `ge_upload_texture`, `ge_release_texture` (convertendo straight → premultiplied no upload) e cache LRU na VRAM com destruição via `vk_defer.c`.
- **`ge_update_texture` seguro para frames em voo:** usar **staging buffer por slot em voo + `vkCmdCopyBufferToImage` + barreira `synchronization2`** na `VkImage` existente (evita duplicar `VkImage` por slot e economiza VRAM).
- **Critério de pronto:** `04_images.c` atualizando e descartando texturas em loop com 0 warnings das Validation Layers.

### Fase 5 — Camadas Offscreen + Multi-Pass Shaders (`SPIRV-Reflect`)
- Implementar `vk_post.c`: 2 `VkImage`s offscreen (`ping-pong`) no tamanho de `layer_area` (recriadas no resize via `vk_defer.c`) + **3ª imagem opcional de histórico (`iChannel`)** para shaders com feedback/trail.
- Validar o tamanho de `custom_ubo_size` contra o que o shader declara usando **`SPIRV-Reflect`**, retornando `GE_ERR_INVALID_ARG` em caso de mismatch.
- `ge_set_shaders_spirv` sempre ativo; `ge_set_shaders_glsl` atrás de `-DGE_ENABLE_SHADER_HOTRELOAD=ON` mantendo o pipeline anterior ativo em caso de erro.
- **Critério de pronto:** `05_shaders.c` encadeando 2+ shaders + histórico e fazendo hot-reload ao vivo.

### Fase 6 — Integração Completa com o Gemtty (Marcos)
1. **6.1 Core puro no Gemtty:** executar Fases 0–2 de [docs/VULKAN_BACKEND_PLAN.md](VULKAN_BACKEND_PLAN.md) (`internal/gfx`, `internal/platform`, `internal/backend/raylib`).
2. **6.2 Shaders:** adicionar `TargetVulkanGLSL450` em `internal/shaderapi` (com UBO `std140` + ajuste de eixo Y) e compilar/validar as 13 shaders.
3. **6.3 Backend Vulkan no Gemtty:** implementar `internal/backend/vulkan` usando `bindings/go` (arena + `ge_frame_desc_t`), plugar `ge_wake` na goroutine leitora do PTY e usar `ge_wait_event` em idle.
4. **6.4 Paridade e Benchmarks:** validar `vim`/`htop`/`btop`, imagens Kitty/iTerm2, tiling BSP, transparência no compositor e comparar latência/CPU/VRAM contra `--backend=raylib`.

---

## 6. Projeto Separado (Pós-Fase 6): `libgemmedia` (Áudio e Vídeo)

Biblioteca isolada que consome apenas `ge_upload_texture` / `ge_update_texture`:
- **Saída de áudio única:** **`SDL_AudioStream`** (alimentado por `ma_decoder` para formatos leves ou `libswresample` via FFmpeg — sem dois backends de áudio concorrentes).
- **Vídeo (FFmpeg):** thread dedicada + *ring buffer* de 3–4 frames.
- **Master clock e Seek:** relógio calculado pelas **amostras efetivamente consumidas** pelo callback; no `seek`, flush explícito das filas de vídeo e do `SDL_AudioStream`.
- **Pesquisa futura:** Vulkan Video / VAAPI `hwcontext` (importação de `VkImage` sem cópia CPU).

---

## 7. Qualidade, Testes Automatizados e CI

- **Regressão visual (*Golden Images*):** renderizar cenas de teste em modo *headless* (`VK_EXT_headless_surface` ou offscreen para PNG) e comparar **apenas dentro do `lavapipe`** com tolerância de pixel. *(Compositing transparente é validado manualmente em compositor real, não em headless.)*
- **CI (GitHub Actions):** rodar testes com **Mesa `lavapipe`** + **ASan/UBSan** + **Validation Layers** + `lsan.supp`.
- **Profiling:** métricas objetivas via `VK_EXT_calibrated_timestamps` e overlay interno opcional (tempo de frame em ms, draw calls, uso de VRAM).
- **Fuzzing:** `libFuzzer` nos caminhos de entrada externa (`ge_set_shaders_*` e carregamento de fontes).
