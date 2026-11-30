package render

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ShaderMode define como o código-fonte da shader é compilado pelo Gemtty.
type ShaderMode int

const (
	// ShaderModeRaw passa shaders que já iniciam com #version diretamente ao OpenGL.
	ShaderModeRaw ShaderMode = iota
	// ShaderModeGemttyAPI envolve shaders que implementam gemttyMain(vec2 uv, vec2 px, vec4 base).
	ShaderModeGemttyAPI
	// ShaderModeShadertoy envolve shaders compatíveis com Shadertoy / Ghostty (mainImage).
	ShaderModeShadertoy
)

func (mode ShaderMode) String() string {
	switch mode {
	case ShaderModeRaw:
		return "raw"
	case ShaderModeGemttyAPI:
		return "gemtty_api"
	case ShaderModeShadertoy:
		return "shadertoy"
	default:
		return "unknown"
	}
}

// ParamType define os tipos suportados em diretivas `// @gemtty param:`.
type ParamType string

const (
	ParamFloat ParamType = "float"
	ParamVec2  ParamType = "vec2"
	ParamVec3  ParamType = "vec3"
	ParamVec4  ParamType = "vec4"
	ParamInt   ParamType = "int"
)

// ComponentCount retorna a quantidade de valores numéricos esperados pelo tipo.
func (paramType ParamType) ComponentCount() int {
	switch paramType {
	case ParamFloat, ParamInt:
		return 1
	case ParamVec2:
		return 2
	case ParamVec3:
		return 3
	case ParamVec4:
		return 4
	default:
		return 0
	}
}

// ShaderParamSpec descreve um parâmetro customizado declarado via `// @gemtty param:`.
type ShaderParamSpec struct {
	Name    string
	Type    ParamType
	Default []float32
}

// ShaderMeta guarda os metadados extraídos de uma shader antes da compilação.
type ShaderMeta struct {
	Name   string
	Author string
	Mode   ShaderMode
	Params []ShaderParamSpec
}

// ResolvedParam representa um parâmetro já resolvido (override do config.json ou default).
type ResolvedParam struct {
	Spec   ShaderParamSpec
	Values []float32
	IntVal int32
}

var (
	glslIdentRe      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	shadertoyEntryRe = regexp.MustCompile(`\bvoid\s+mainImage\s*\(`)
)

var reservedUniformNames = map[string]struct{}{
	"texture0":        {},
	"colDiffuse":      {},
	"fragTexCoord":    {},
	"fragColor":       {},
	"finalColor":      {},
	"u_time":          {},
	"u_resolution":    {},
	"u_cursor":        {},
	"u_prev_cursor":   {},
	"u_cursor_time":   {},
	"u_mouse":         {},
	"u_opacity":       {},
	"u_password_mode": {},
}

// ExampleShaderTemplate é o modelo criado por `gemtty --init-shaders`.
const ExampleShaderTemplate = `// @gemtty name: Exemplo Neon Glow
// @gemtty author: Usuario Gemtty
// @gemtty param: u_intensity float 0.16
// @gemtty param: u_tint vec3 0.25 0.72 1.0

// Shader de exemplo usando a Gemtty Shader API v1.
// Edite este arquivo e salve: o Gemtty recarrega automaticamente!
//
// Uniforms disponiveis automaticamente:
//   u_time, u_resolution, u_cursor, u_prev_cursor,
//   u_cursor_time, u_mouse, u_opacity, u_password_mode
//
// Helpers disponiveis:
//   gemttyUV(), gemttyPixel(), gemttySample(uv), gemttyBackgroundMask(rgb), gemttyCursorCenter()

vec4 gemttyMain(vec2 uv, vec2 px, vec4 base) {
    float bgMask = gemttyBackgroundMask(base.rgb);
    float dist = length(px - gemttyCursorCenter());
    float pulse = 0.85 + 0.15 * sin(u_time * 3.0);
    float glow = exp(-dist * 0.012) * u_intensity * pulse * bgMask;

    vec3 color = base.rgb + u_tint * glow;
    return vec4(color, base.a);
}
`

// ParseShaderMeta lê comentários `// @gemtty ...` (e suporta retrocompatibilidade com `// @gesh ...`) e detecta o modo da shader.
func ParseShaderMeta(path, src string) ShaderMeta {
	src = stripBOM(src)
	meta := ShaderMeta{
		Name: filepath.Base(path),
		Mode: detectShaderMode(src),
	}

	seenParams := make(map[string]struct{})
	lines := strings.Split(src, "\n")
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(line, "//") {
			continue
		}
		comment := strings.TrimSpace(strings.TrimPrefix(line, "//"))
		var directive string
		if strings.HasPrefix(comment, "@gemtty ") {
			directive = strings.TrimSpace(strings.TrimPrefix(comment, "@gemtty "))
		} else if strings.HasPrefix(comment, "@gesh ") {
			directive = strings.TrimSpace(strings.TrimPrefix(comment, "@gesh "))
		} else {
			continue
		}

		switch {
		case strings.HasPrefix(directive, "name:"):
			if name := strings.TrimSpace(strings.TrimPrefix(directive, "name:")); name != "" {
				meta.Name = name
			}
		case strings.HasPrefix(directive, "author:"):
			meta.Author = strings.TrimSpace(strings.TrimPrefix(directive, "author:"))
		case strings.HasPrefix(directive, "param:"):
			spec, ok := parseParamDirective(strings.TrimSpace(strings.TrimPrefix(directive, "param:")))
			if !ok {
				continue
			}
			if _, exists := seenParams[spec.Name]; exists {
				continue
			}
			seenParams[spec.Name] = struct{}{}
			meta.Params = append(meta.Params, spec)
		}
	}

	return meta
}

// PrepareFragmentShader analisa os metadados e gera o código GLSL 330 final pronto para OpenGL.
func PrepareFragmentShader(path, src string) (string, ShaderMeta) {
	cleanSrc := stripBOM(src)
	meta := ParseShaderMeta(path, cleanSrc)

	switch meta.Mode {
	case ShaderModeRaw:
		return cleanSrc, meta
	case ShaderModeShadertoy:
		return buildShadertoySource(cleanSrc, meta), meta
	default:
		return buildGemttyAPISource(cleanSrc, meta), meta
	}
}

// ResolveParamValues combina os valores padrão declarados na shader com os overrides do config.json.
func ResolveParamValues(meta ShaderMeta, overrides map[string]any) []ResolvedParam {
	if len(meta.Params) == 0 {
		return nil
	}

	resolved := make([]ResolvedParam, 0, len(meta.Params))
	for _, spec := range meta.Params {
		vals := make([]float32, len(spec.Default))
		copy(vals, spec.Default)

		if overrides != nil {
			if rawVal, exists := overrides[spec.Name]; exists {
				if parsed, ok := coerceParamOverride(spec.Type, rawVal); ok {
					vals = parsed
				}
			}
		}

		resolvedParam := ResolvedParam{
			Spec:   spec,
			Values: vals,
		}
		if spec.Type == ParamInt && len(vals) > 0 {
			resolvedParam.IntVal = int32(math.Round(float64(vals[0])))
		}
		resolved = append(resolved, resolvedParam)
	}
	return resolved
}

func detectShaderMode(src string) ShaderMode {
	lines := strings.Split(src, "\n")
	inBlockComment := false
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if inBlockComment {
			if endIdx := strings.Index(line, "*/"); endIdx >= 0 {
				line = strings.TrimSpace(line[endIdx+2:])
				inBlockComment = false
			} else {
				continue
			}
		}
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "/*") {
			if endIdx := strings.Index(line[2:], "*/"); endIdx >= 0 {
				rest := strings.TrimSpace(line[2+endIdx+2:])
				if rest == "" {
					continue
				}
				line = rest
			} else {
				inBlockComment = true
				continue
			}
		}
		if strings.HasPrefix(line, "#version") {
			return ShaderModeRaw
		}
		break
	}

	if shadertoyEntryRe.MatchString(stripLineComments(src)) {
		return ShaderModeShadertoy
	}
	return ShaderModeGemttyAPI
}

func parseParamDirective(body string) (ShaderParamSpec, bool) {
	fields := strings.Fields(body)
	if len(fields) < 3 {
		return ShaderParamSpec{}, false
	}

	name := fields[0]
	if !glslIdentRe.MatchString(name) {
		return ShaderParamSpec{}, false
	}
	if _, reserved := reservedUniformNames[name]; reserved {
		return ShaderParamSpec{}, false
	}

	ptype := ParamType(fields[1])
	count := ptype.ComponentCount()
	if count == 0 || len(fields) < 2+count {
		return ShaderParamSpec{}, false
	}

	defaults := make([]float32, count)
	for compIdx := 0; compIdx < count; compIdx++ {
		if ptype == ParamInt {
			intVal, err := strconv.ParseInt(fields[2+compIdx], 10, 32)
			if err != nil {
				return ShaderParamSpec{}, false
			}
			defaults[compIdx] = float32(intVal)
			continue
		}
		floatVal, err := strconv.ParseFloat(fields[2+compIdx], 32)
		if err != nil {
			return ShaderParamSpec{}, false
		}
		defaults[compIdx] = float32(floatVal)
	}

	return ShaderParamSpec{
		Name:    name,
		Type:    ptype,
		Default: defaults,
	}, true
}

func coerceParamOverride(ptype ParamType, raw any) ([]float32, bool) {
	count := ptype.ComponentCount()
	if count == 0 {
		return nil, false
	}

	if count == 1 {
		val, ok := toFloat32(raw)
		if !ok {
			return nil, false
		}
		if ptype == ParamInt {
			return []float32{float32(math.Round(float64(val)))}, true
		}
		return []float32{val}, true
	}

	switch arr := raw.(type) {
	case []any:
		if len(arr) != count {
			return nil, false
		}
		out := make([]float32, count)
		for compIdx, item := range arr {
			val, ok := toFloat32(item)
			if !ok {
				return nil, false
			}
			out[compIdx] = val
		}
		return out, true
	case []float64:
		if len(arr) != count {
			return nil, false
		}
		out := make([]float32, count)
		for compIdx, item := range arr {
			out[compIdx] = float32(item)
		}
		return out, true
	case []float32:
		if len(arr) != count {
			return nil, false
		}
		out := make([]float32, count)
		copy(out, arr)
		return out, true
	default:
		return nil, false
	}
}

func toFloat32(value any) (float32, bool) {
	switch num := value.(type) {
	case float64:
		return float32(num), true
	case float32:
		return num, true
	case int:
		return float32(num), true
	case int32:
		return float32(num), true
	case int64:
		return float32(num), true
	default:
		return 0, false
	}
}

func formatParamUniforms(params []ShaderParamSpec) string {
	if len(params) == 0 {
		return ""
	}
	var builder strings.Builder
	for _, param := range params {
		fmt.Fprintf(&builder, "uniform %s %s;\n", param.Type, param.Name)
	}
	return builder.String()
}

func buildGemttyAPISource(userSrc string, meta ShaderMeta) string {
	var builder strings.Builder
	builder.WriteString(`#version 330
in vec2 fragTexCoord;
in vec4 fragColor;
out vec4 finalColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform float u_time;
uniform vec2 u_resolution;
uniform vec4 u_cursor;
uniform vec4 u_prev_cursor;
uniform float u_cursor_time;
uniform vec2 u_mouse;
uniform float u_opacity;
uniform float u_password_mode;
`)
	builder.WriteString(formatParamUniforms(meta.Params))
	builder.WriteString(`
vec2 gemttyUV() {
    return vec2(fragTexCoord.x, 1.0 - fragTexCoord.y);
}

vec2 gemttyPixel() {
    return gemttyUV() * u_resolution;
}

vec4 gemttySample(vec2 uvTopLeft) {
    return texture(texture0, vec2(uvTopLeft.x, 1.0 - uvTopLeft.y));
}

float gemttyBackgroundMask(vec3 rgb) {
    vec3 defaultBG = vec3(18.0, 20.0, 26.0) / 255.0;
    return 1.0 - smoothstep(0.03, 0.16, length(rgb - defaultBG));
}

vec2 gemttyCursorCenter() {
    return u_cursor.xy + u_cursor.zw * 0.5;
}

// Aliases para compatibilidade
#define geshUV gemttyUV
#define geshPixel gemttyPixel
#define geshSample gemttySample
#define geshBackgroundMask gemttyBackgroundMask
#define geshCursorCenter gemttyCursorCenter

#line 1
`)
	builder.WriteString(userSrc)
	builder.WriteString(`

// Suporte tanto a gemttyMain quanto a geshMain legado
#ifdef GESH_MAIN_LEGACY
#else
vec4 callUserMain(vec2 uv, vec2 px, vec4 base) {
`)
	if strings.Contains(userSrc, "geshMain") && !strings.Contains(userSrc, "gemttyMain") {
		builder.WriteString("    return geshMain(uv, px, base);\n")
	} else {
		builder.WriteString("    return gemttyMain(uv, px, base);\n")
	}
	builder.WriteString(`}
#endif

void main() {
    vec2 uv = gemttyUV();
    vec2 px = uv * u_resolution;
    vec4 base = texture(texture0, fragTexCoord) * colDiffuse * fragColor;
    finalColor = callUserMain(uv, px, base);
}
`)
	return builder.String()
}

func buildShadertoySource(userSrc string, meta ShaderMeta) string {
	var builder strings.Builder
	builder.WriteString(`#version 330
in vec2 fragTexCoord;
in vec4 fragColor;
out vec4 finalColor;

uniform sampler2D texture0;
uniform vec4 colDiffuse;

uniform float u_time;
uniform vec2 u_resolution;
uniform vec4 u_cursor;
uniform vec4 u_prev_cursor;
uniform float u_cursor_time;
uniform vec2 u_mouse;
uniform float u_opacity;
uniform float u_password_mode;
`)
	builder.WriteString(formatParamUniforms(meta.Params))
	builder.WriteString(`
#define iChannel0 texture0
#define iTime u_time
#define iTimeCursorChange u_cursor_time

vec3 iResolution;
vec4 iMouse;
vec4 iCurrentCursor;
vec4 iPreviousCursor;
vec3 iChannelResolution[4];
float iTimeDelta = 0.016667;
int iFrame = 0;

#line 1
`)
	builder.WriteString(userSrc)
	builder.WriteString(`

void main() {
    iResolution = vec3(u_resolution, 1.0);
    iMouse = vec4(u_mouse.x, u_resolution.y - u_mouse.y, 0.0, 0.0);
    iCurrentCursor = vec4(u_cursor.x, u_resolution.y - u_cursor.y, u_cursor.z, u_cursor.w);
    iPreviousCursor = vec4(u_prev_cursor.x, u_resolution.y - u_prev_cursor.y, u_prev_cursor.z, u_prev_cursor.w);
    iChannelResolution[0] = iResolution;
    iChannelResolution[1] = iResolution;
    iChannelResolution[2] = iResolution;
    iChannelResolution[3] = iResolution;

    vec4 outColor = vec4(0.0);
    mainImage(outColor, fragTexCoord * u_resolution);
    finalColor = outColor * colDiffuse * fragColor;
}
`)
	return builder.String()
}

func stripBOM(source string) string {
	return strings.TrimPrefix(source, "\uFEFF")
}

func stripLineComments(source string) string {
	lines := strings.Split(source, "\n")
	for lineIdx, line := range lines {
		if commentIdx := strings.Index(line, "//"); commentIdx >= 0 {
			lines[lineIdx] = line[:commentIdx]
		}
	}
	return strings.Join(lines, "\n")
}
