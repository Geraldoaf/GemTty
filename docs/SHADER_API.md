# Gemtty Shader API v1

O Gemtty permite criar e compartilhar shaders de pós-processamento em GLSL sem precisar escrever boilerplate repetitivo de OpenGL/Raylib. Basta colocar seus arquivos `.glsl` ou `.fs` na pasta de shaders do usuário e ativá-los em tempo real.

## 1. Onde colocar suas shaders

- **Pasta do usuário:** `~/.config/gemtty/shaders/` (criada automaticamente ao abrir o Gemtty).
- **Pasta embutida:** `./shaders/` (shaders que acompanham o projeto).

Para inicializar a pasta do usuário com um arquivo de exemplo pronto para editar:

```bash
gemtty --init-shaders
```

### Ordem de resolução e prioridade

- Ao usar `Ctrl + Shift + S` (ou `Ctrl + Shift + Alt + S`), o Gemtty descobre automaticamente todos os arquivos `*.glsl` e `*.fs` nas duas pastas.
- Se existir um arquivo com o **mesmo nome** em `~/.config/gemtty/shaders/` e em `./shaders/`, **o arquivo do usuário tem prioridade**.
- No `config.json`, cada item do array `shaders` é resolvido nesta ordem:
  1. Caminho direto (absoluto, relativo ou começando com `~/`);
  2. `~/.config/gemtty/shaders/<nome>`;
  3. `./shaders/<nome>`.

## 2. Os 3 modos suportados (detecção automática)

O Gemtty detecta automaticamente o estilo da sua shader ao carregá-la:

| Modo | Como é detectado | Quando usar |
| :--- | :--- | :--- |
| **Gemtty API** | Sem `#version` e implementa `gemttyMain(...)` | Forma recomendada: menos boilerplate, coordenadas topo-esquerdo e helpers prontos. |
| **Shadertoy / Ghostty** | Sem `#version` e implementa `void mainImage(out vec4 fragColor, in vec2 fragCoord)` | Para reaproveitar shaders da comunidade Ghostty e Shadertoy. |
| **Raw GLSL** | Começa com `#version 330` | Controle total direto sobre o GLSL (100% compatível com shaders clássicas `.fs`). |

---

## 3. Escrevendo uma shader com a Gemtty API

Basta implementar `vec4 gemttyMain(vec2 uv, vec2 px, vec4 base)`:

```glsl
// @gemtty name: Neon Cursor Glow
// @gemtty author: Seu Nome
// @gemtty param: u_intensity float 0.18
// @gemtty param: u_tint vec3 0.25 0.72 1.0

vec4 gemttyMain(vec2 uv, vec2 px, vec4 base) {
    float bgMask = gemttyBackgroundMask(base.rgb);
    float dist = length(px - gemttyCursorCenter());
    float glow = exp(-dist * 0.012) * u_intensity * bgMask;
    return vec4(base.rgb + u_tint * glow, base.a);
}
```

### Parâmetros de `gemttyMain`

- `uv` (`vec2`): Coordenada normalizada `[0..1]` com origem no **canto superior esquerdo**.
- `px` (`vec2`): Coordenada em pixels com origem no **canto superior esquerdo** (mesma convenção de `u_cursor` e `u_mouse`).
- `base` (`vec4`): Cor RGBA já renderizada do terminal no pixel atual.

### Uniforms disponíveis automaticamente

| Uniform | Tipo | Descrição |
| :--- | :--- | :--- |
| `u_time` | `float` | Tempo decorrido em segundos desde a abertura do Gemtty. |
| `u_resolution` | `vec2` | Largura e altura da área do terminal em pixels. |
| `u_cursor` | `vec4` | Retângulo atual do cursor `(x, y, w, h)` em pixels (origem topo-esquerdo). |
| `u_prev_cursor` | `vec4` | Retângulo anterior do cursor `(x, y, w, h)` em pixels. |
| `u_cursor_time` | `float` | Instante (`u_time`) da última movimentação do cursor. |
| `u_mouse` | `vec2` | Posição do mouse relativa à área do terminal (origem topo-esquerdo). |
| `u_opacity` | `float` | Opacidade atual do fundo do terminal (`0.20` a `1.0`). |
| `u_password_mode` | `float` | `1.0` quando em modo senha, `0.0` caso contrário. |

### Funções auxiliares (helpers)

- `vec2 gemttyUV()` — Retorna a coordenada normalizada `[0..1]` com origem no topo-esquerdo.
- `vec2 gemttyPixel()` — Retorna a coordenada em pixels com origem no topo-esquerdo.
- `vec4 gemttySample(vec2 uvTopLeft)` — Faz amostragem da textura do terminal usando UV topo-esquerdo (faz o flip de Y automaticamente).
- `float gemttyBackgroundMask(vec3 rgb)` — Retorna `~1.0` no fundo padrão do terminal e `~0.0` sobre texto/elementos coloridos (ideal para efeitos que não atrapalham a leitura).
- `vec2 gemttyCursorCenter()` — Retorna o centro `(x, y)` do cursor atual em pixels.

*(Nota: helpers legados `geshUV()`, `geshPixel()`, `geshSample()`, etc., e funções `geshMain(...)` continuam funcionando automaticamente via aliases).*

---

## 4. Metadados e parâmetros configuráveis (`// @gemtty`)

Você pode declarar metadados e parâmetros customizados em comentários no topo do arquivo (funciona nos 3 modos):

```glsl
// @gemtty name: Nome exibido no HUD
// @gemtty author: Autor
// @gemtty param: u_strength float 0.5
// @gemtty param: u_offset vec2 1.0 -2.0
// @gemtty param: u_tint vec3 0.2 0.8 1.0
// @gemtty param: u_bounds vec4 0.0 0.0 1.0 1.0
// @gemtty param: u_steps int 4
```

Tipos aceitos em `@gemtty param:`: `float`, `vec2`, `vec3`, `vec4` e `int`.

### Sobrescrevendo parâmetros no `~/.config/gemtty/config.json`

Use o nome do arquivo da shader como chave em `shader_params`:

```json
{
  "font_size": 18,
  "background_opacity": 0.88,
  "shaders": [
    "exemplo_api.glsl",
    "cursor_smear.fs"
  ],
  "shader_params": {
    "exemplo_api.glsl": {
      "u_intensity": 0.28,
      "u_tint": [0.95, 0.45, 0.2]
    }
  }
}
```

Se algum parâmetro estiver ausente ou com formato incompatível no JSON, o Gemtty usa automaticamente o valor padrão definido no `@gemtty param:` da shader.

---

## 5. Compatibilidade com Shadertoy / Ghostty (`mainImage`)

Shaders que definem `void mainImage(out vec4 fragColor, in vec2 fragCoord)` são adaptadas automaticamente com as variáveis padrão do Shadertoy/Ghostty (origem no **canto inferior esquerdo**):

- `iChannel0` (textura atual do terminal)
- `iTime`, `iTimeDelta`, `iFrame`
- `iResolution`, `iChannelResolution[4]`
- `iMouse`
- `iCurrentCursor`, `iPreviousCursor`, `iTimeCursorChange`

Exemplo mínimo:

```glsl
// @gemtty name: Vinheta Simples

void mainImage(out vec4 fragColor, in vec2 fragCoord) {
    vec2 uv = fragCoord / iResolution.xy;
    vec4 col = texture(iChannel0, uv);
    float vig = smoothstep(0.95, 0.25, length(uv - 0.5));
    fragColor = vec4(col.rgb * mix(0.75, 1.0, vig), col.a);
}
```

---

## 6. Fluxo de desenvolvimento com Hot-Reload

1. Abra o Gemtty e selecione sua shader com `Ctrl + Shift + S`.
2. Edite o arquivo no seu editor favorito e salve.
3. O Gemtty detecta a alteração em até 500ms e recompila automaticamente.
   - Se houver erro de sintaxe GLSL, o Gemtty exibe um aviso no canto superior direito e **mantém a última versão válida rodando** (sem tela preta nem travamento).
   - Os números de linha nos logs de erro OpenGL correspondem exatamente às linhas do seu arquivo (`#line 1`).
4. Adicionou um arquivo novo em `~/.config/gemtty/shaders/` ou alterou `shader_params` no `config.json`? Pressione **`Ctrl + Shift + R`** para atualizar a lista de shaders, recarregar o `config.json` e recompilar na hora.
