package render

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareFragmentShaderRawPassthrough(t *testing.T) {
	raw := `#version 330
in vec2 fragTexCoord;
out vec4 finalColor;
uniform sampler2D texture0;
void main() {
    finalColor = texture(texture0, fragTexCoord);
}
`
	compiled, meta := PrepareFragmentShader("/tmp/crt.fs", raw)
	if meta.Mode != ShaderModeRaw {
		t.Fatalf("Mode = %v, esperado ShaderModeRaw", meta.Mode)
	}
	if meta.Name != "crt.fs" {
		t.Fatalf("Name = %q, esperado crt.fs", meta.Name)
	}
	if compiled != raw {
		t.Fatalf("ShaderModeRaw não deveria alterar o código-fonte")
	}

	rawWithHeader := "// @gemtty name: Meu CRT\n// @gemtty author: Geraldo\n" + raw
	compiled2, meta2 := PrepareFragmentShader("/tmp/crt.fs", rawWithHeader)
	if meta2.Mode != ShaderModeRaw {
		t.Fatalf("Mode com header = %v, esperado ShaderModeRaw", meta2.Mode)
	}
	if meta2.Name != "Meu CRT" || meta2.Author != "Geraldo" {
		t.Fatalf("Metadados inesperados: %+v", meta2)
	}
	if compiled2 != rawWithHeader {
		t.Fatalf("ShaderModeRaw com header não deveria alterar o código-fonte")
	}
}

func TestPrepareFragmentShaderGemttyAPIAndParams(t *testing.T) {
	src := `// @gemtty name: Neon Pulse
// @gemtty author: Gemtty Dev
// @gemtty param: u_strength float 0.4
// @gemtty param: u_offset vec2 1.0 -2.5
// @gemtty param: u_tint vec3 0.2 0.8 1.0
// @gemtty param: u_rect vec4 0.0 0.0 10.0 20.0
// @gemtty param: u_steps int 4
// @gemtty param: u_time float 9.9
// @gemtty param: 123invalid float 1.0
// @gemtty param: u_strength float 0.9

vec4 gemttyMain(vec2 uv, vec2 px, vec4 base) {
    vec4 s = gemttySample(uv + u_offset * 0.0001);
    float mask = gemttyBackgroundMask(base.rgb);
    float d = length(gemttyPixel() - gemttyCursorCenter());
    float steps = float(max(u_steps, 1));
    vec3 col = mix(base.rgb, s.rgb + u_tint * u_strength * mask / steps, clamp(u_rect.z * 0.01 + d * 0.0, 0.0, 1.0));
    return vec4(col, base.a);
}
`
	compiled, meta := PrepareFragmentShader("neon.glsl", src)
	if meta.Mode != ShaderModeGemttyAPI {
		t.Fatalf("Mode = %v, esperado ShaderModeGemttyAPI", meta.Mode)
	}
	if meta.Name != "Neon Pulse" || meta.Author != "Gemtty Dev" {
		t.Fatalf("Metadados inesperados: %+v", meta)
	}
	// Deve ignorar u_time (reservado), 123invalid (identificador inválido) e u_strength duplicado.
	if len(meta.Params) != 5 {
		t.Fatalf("Params len = %d (%+v), esperado 5", len(meta.Params), meta.Params)
	}
	if meta.Params[0].Name != "u_strength" || meta.Params[0].Default[0] != 0.4 {
		t.Fatalf("Primeiro param inesperado: %+v", meta.Params[0])
	}
	if !strings.Contains(compiled, "uniform float u_strength;") ||
		!strings.Contains(compiled, "uniform int u_steps;") ||
		!strings.Contains(compiled, "#line 1\n") {
		t.Fatalf("GLSL gerado incompleto:\n%s", compiled)
	}

	validateGLSLIfAvailable(t, "GemttyAPI", compiled)
}

func TestExampleShaderTemplateCompiles(t *testing.T) {
	compiled, meta := PrepareFragmentShader("exemplo_api.glsl", ExampleShaderTemplate)
	if meta.Mode != ShaderModeGemttyAPI {
		t.Fatalf("ExampleShaderTemplate Mode = %v, esperado ShaderModeGemttyAPI", meta.Mode)
	}
	if meta.Name != "Exemplo Neon Glow" {
		t.Fatalf("ExampleShaderTemplate Name = %q", meta.Name)
	}
	if len(meta.Params) != 2 {
		t.Fatalf("ExampleShaderTemplate Params = %+v, esperado 2", meta.Params)
	}
	validateGLSLIfAvailable(t, "ExampleShaderTemplate", compiled)
}

func TestPrepareFragmentShaderShadertoyMode(t *testing.T) {
	src := `// @gemtty name: Ghostty Cursor Wave
// @gemtty param: u_boost float 0.25

void mainImage(out vec4 fragColor, in vec2 fragCoord) {
    vec2 uv = fragCoord / iResolution.xy;
    vec4 tex = texture(iChannel0, uv);
    float d = length(fragCoord - iCurrentCursor.xy);
    float dt = max(iTime - iTimeCursorChange, 0.0);
    float wave = exp(-d * 0.02) * exp(-dt * 4.0) * u_boost;
    float mouseGlow = exp(-length(fragCoord - iMouse.xy) * 0.01) * 0.05;
    float prev = length(iPreviousCursor.xy) * 0.0;
    fragColor = vec4(tex.rgb + vec3(wave + mouseGlow + prev), tex.a);
}
`
	compiled, meta := PrepareFragmentShader("wave.glsl", src)
	if meta.Mode != ShaderModeShadertoy {
		t.Fatalf("Mode = %v, esperado ShaderModeShadertoy", meta.Mode)
	}
	if meta.Name != "Ghostty Cursor Wave" {
		t.Fatalf("Name = %q", meta.Name)
	}
	if !strings.Contains(compiled, "mainImage(outColor, fragTexCoord * u_resolution);") {
		t.Fatalf("Wrapper mainImage ausente no GLSL:\n%s", compiled)
	}
	validateGLSLIfAvailable(t, "Shadertoy", compiled)
}

func TestResolveParamValuesJSONOverridesAndFallback(t *testing.T) {
	meta := ShaderMeta{
		Params: []ShaderParamSpec{
			{Name: "u_strength", Type: ParamFloat, Default: []float32{0.5}},
			{Name: "u_tint", Type: ParamVec3, Default: []float32{0.1, 0.2, 0.3}},
			{Name: "u_steps", Type: ParamInt, Default: []float32{3}},
			{Name: "u_bad_vec", Type: ParamVec2, Default: []float32{1.0, 2.0}},
		},
	}

	var overrides map[string]any
	rawJSON := `{
		"u_strength": 0.85,
		"u_tint": [0.9, 0.4, 0.1],
		"u_steps": 7,
		"u_bad_vec": [1.0, 2.0, 3.0]
	}`
	if err := json.Unmarshal([]byte(rawJSON), &overrides); err != nil {
		t.Fatal(err)
	}

	resolved := ResolveParamValues(meta, overrides)
	if len(resolved) != 4 {
		t.Fatalf("len(resolved) = %d, esperado 4", len(resolved))
	}
	if resolved[0].Values[0] != 0.85 {
		t.Errorf("u_strength = %v, esperado 0.85", resolved[0].Values)
	}
	if resolved[1].Values[0] != 0.9 || resolved[1].Values[1] != 0.4 || resolved[1].Values[2] != 0.1 {
		t.Errorf("u_tint = %v, esperado [0.9 0.4 0.1]", resolved[1].Values)
	}
	if resolved[2].IntVal != 7 {
		t.Errorf("u_steps IntVal = %d, esperado 7", resolved[2].IntVal)
	}
	// Tamanho incompatível no JSON deve cair de volta para o valor padrão sem quebrar
	if resolved[3].Values[0] != 1.0 || resolved[3].Values[1] != 2.0 {
		t.Errorf("u_bad_vec = %v, esperado fallback [1 2]", resolved[3].Values)
	}
}

func validateGLSLIfAvailable(t *testing.T, label, glslSrc string) {
	t.Helper()
	bin, err := exec.LookPath("glslangValidator")
	if err != nil {
		t.Skip("glslangValidator não instalado no PATH")
	}
	tmpPath := filepath.Join(t.TempDir(), "shader.frag")
	if err := os.WriteFile(tmpPath, []byte(glslSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-S", "frag", tmpPath)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("glslangValidator falhou para %s: %v\nSaída:\n%s\nGLSL:\n%s", label, err, out.String(), glslSrc)
	}
}
