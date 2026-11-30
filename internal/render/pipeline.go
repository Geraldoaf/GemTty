package render

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Constantes OpenGL para controle preciso de alpha em janelas transparentes.
const (
	glZero             int32 = 0x0000
	glOne              int32 = 0x0001
	glSrcAlpha         int32 = 0x0302
	glOneMinusSrcAlpha int32 = 0x0303
	glFuncAdd          int32 = 0x8006
)

const hotReloadInterval = 500 * time.Millisecond

// FrameUniforms carrega dados dinâmicos enviados a todas as shaders ativas no frame.
type FrameUniforms struct {
	Cursor         rl.Rectangle // posição/tamanho do cursor na área do terminal (origem topo-esquerdo)
	PrevCursor     rl.Rectangle
	CursorMoveTime float32
	Mouse          rl.Vector2 // posição do mouse relativa à área do terminal (origem topo-esquerdo)
	Opacity        float32
	PasswordMode   float32
}

type boundParam struct {
	loc    int32
	rlType rl.ShaderUniformDataType
	values []float32
}

type shaderPass struct {
	path          string
	modTime       time.Time
	meta          ShaderMeta
	shader        rl.Shader
	timeLoc       int32
	resLoc        int32
	cursorLoc     int32
	prevCursorLoc int32
	cursorTimeLoc int32
	mouseLoc      int32
	opacityLoc    int32
	passwordLoc   int32
	customParams  []boundParam
}

// Pipeline renderiza a área do terminal com suporte a transparência real,
// cadeia multi-pass de shaders (ping-pong FBO), Shader API e hot-reload automático.
type Pipeline struct {
	passes         []shaderPass
	targets        [2]rl.RenderTexture2D
	targetW        int32
	targetH        int32
	clearColor     rl.Color
	paramOverrides map[string]map[string]any
	lastReloadScan time.Time
}

func NewPipeline(clearColor rl.Color) *Pipeline {
	return &Pipeline{
		clearColor: clearColor,
	}
}

// SetClearColor atualiza a cor base (incluindo alpha/transparência) usada no fundo do terminal.
func (pipeline *Pipeline) SetClearColor(color rl.Color) {
	pipeline.clearColor = color
}

// SetParamOverrides define os overrides de `shader_params` vindos do config.json.
func (pipeline *Pipeline) SetParamOverrides(overrides map[string]map[string]any) {
	pipeline.paramOverrides = overrides
}

// LoadFragmentShader carrega uma única shader de fragmento (.fs/.glsl). String vazia desativa shaders.
func (pipeline *Pipeline) LoadFragmentShader(fsPath string) string {
	if fsPath == "" {
		return pipeline.LoadShaders(nil)
	}
	return pipeline.LoadShaders([]string{fsPath})
}

// LoadShaders carrega uma cadeia de shaders de fragmento executadas em sequência.
// Retorna uma mensagem de erro resumida caso alguma shader falhe ao carregar/compilar.
func (pipeline *Pipeline) LoadShaders(paths []string) string {
	pipeline.unloadShaders()

	var errs []string
	for _, path := range paths {
		if path == "" {
			continue
		}
		pass, err := pipeline.loadShaderPass(path)
		if err != nil {
			log.Println("Aviso: falha ao carregar shader:", err)
			errs = append(errs, err.Error())
			continue
		}
		pipeline.passes = append(pipeline.passes, pass)
	}
	pipeline.lastReloadScan = time.Now()
	return strings.Join(errs, "; ")
}

// ActiveSummary retorna os nomes amigáveis das shaders ativas (ou "Desligada").
func (pipeline *Pipeline) ActiveSummary() string {
	if len(pipeline.passes) == 0 {
		return "Desligada"
	}
	names := make([]string, len(pipeline.passes))
	for passIdx, pass := range pipeline.passes {
		if pass.meta.Name != "" {
			names[passIdx] = pass.meta.Name
		} else {
			names[passIdx] = filepath.Base(pass.path)
		}
	}
	return strings.Join(names, " -> ")
}

// HasShaders informa se há ao menos uma shader ativa.
func (pipeline *Pipeline) HasShaders() bool {
	return len(pipeline.passes) > 0
}

// CheckHotReload verifica periodicamente se algum arquivo de shader foi modificado no disco
// e recarrega com segurança, mantendo a versão válida anterior em caso de erro de compilação.
func (pipeline *Pipeline) CheckHotReload() (bool, string) {
	if len(pipeline.passes) == 0 || time.Since(pipeline.lastReloadScan) < hotReloadInterval {
		return false, ""
	}
	pipeline.lastReloadScan = time.Now()

	reloaded := false
	var errs []string
	for passIdx := range pipeline.passes {
		info, err := os.Stat(pipeline.passes[passIdx].path)
		if err != nil {
			continue
		}
		if info.ModTime().After(pipeline.passes[passIdx].modTime) {
			nextPass, loadErr := pipeline.loadShaderPass(pipeline.passes[passIdx].path)
			if loadErr == nil {
				rl.UnloadShader(pipeline.passes[passIdx].shader)
				pipeline.passes[passIdx] = nextPass
				reloaded = true
				log.Println("Shader recarregada (hot-reload):", nextPass.path)
			} else {
				pipeline.passes[passIdx].modTime = info.ModTime()
				log.Println("Erro no hot-reload da shader (mantendo anterior):", loadErr)
				errs = append(errs, loadErr.Error())
			}
		}
	}
	return reloaded, strings.Join(errs, "; ")
}

// ForceReload recarrega todas as shaders ativas do disco imediatamente.
// Em caso de erro, mantém a shader anterior em execução e retorna a mensagem de erro.
func (pipeline *Pipeline) ForceReload() (bool, string) {
	if len(pipeline.passes) == 0 {
		return false, ""
	}
	reloaded := false
	var errs []string
	for passIdx := range pipeline.passes {
		nextPass, err := pipeline.loadShaderPass(pipeline.passes[passIdx].path)
		if err == nil {
			rl.UnloadShader(pipeline.passes[passIdx].shader)
			pipeline.passes[passIdx] = nextPass
			reloaded = true
		} else {
			log.Println("Erro ao recarregar shader (mantendo anterior):", err)
			errs = append(errs, err.Error())
		}
	}
	return reloaded, strings.Join(errs, "; ")
}

func (pipeline *Pipeline) loadShaderPass(fsPath string) (shaderPass, error) {
	info, err := os.Stat(fsPath)
	if err != nil {
		return shaderPass{}, fmt.Errorf("%s não encontrada", filepath.Base(fsPath))
	}
	rawBytes, err := os.ReadFile(fsPath)
	if err != nil {
		return shaderPass{}, fmt.Errorf("erro ao ler %s", filepath.Base(fsPath))
	}

	compiled, meta := PrepareFragmentShader(fsPath, string(rawBytes))
	shader := rl.LoadShaderFromMemory("", compiled)
	if !rl.IsShaderValid(shader) {
		return shaderPass{}, fmt.Errorf("erro de compilação em %s", filepath.Base(fsPath))
	}

	resolved := ResolveParamValues(meta, pipeline.lookupParamOverrides(fsPath, meta))
	customParams := bindCustomParams(shader, resolved)

	return shaderPass{
		path:          fsPath,
		modTime:       info.ModTime(),
		meta:          meta,
		shader:        shader,
		timeLoc:       rl.GetShaderLocation(shader, "u_time"),
		resLoc:        rl.GetShaderLocation(shader, "u_resolution"),
		cursorLoc:     rl.GetShaderLocation(shader, "u_cursor"),
		prevCursorLoc: rl.GetShaderLocation(shader, "u_prev_cursor"),
		cursorTimeLoc: rl.GetShaderLocation(shader, "u_cursor_time"),
		mouseLoc:      rl.GetShaderLocation(shader, "u_mouse"),
		opacityLoc:    rl.GetShaderLocation(shader, "u_opacity"),
		passwordLoc:   rl.GetShaderLocation(shader, "u_password_mode"),
		customParams:  customParams,
	}, nil
}

func (pipeline *Pipeline) lookupParamOverrides(path string, meta ShaderMeta) map[string]any {
	if len(pipeline.paramOverrides) == 0 {
		return nil
	}
	if paramMap, ok := pipeline.paramOverrides[filepath.Base(path)]; ok {
		return paramMap
	}
	if paramMap, ok := pipeline.paramOverrides[path]; ok {
		return paramMap
	}
	if meta.Name != "" {
		if paramMap, ok := pipeline.paramOverrides[meta.Name]; ok {
			return paramMap
		}
	}
	return nil
}

func bindCustomParams(shader rl.Shader, resolved []ResolvedParam) []boundParam {
	if len(resolved) == 0 {
		return nil
	}
	bound := make([]boundParam, 0, len(resolved))
	for _, param := range resolved {
		loc := rl.GetShaderLocation(shader, param.Spec.Name)
		if loc < 0 {
			continue
		}
		var rlType rl.ShaderUniformDataType
		values := param.Values
		switch param.Spec.Type {
		case ParamFloat:
			rlType = rl.ShaderUniformFloat
		case ParamVec2:
			rlType = rl.ShaderUniformVec2
		case ParamVec3:
			rlType = rl.ShaderUniformVec3
		case ParamVec4:
			rlType = rl.ShaderUniformVec4
		case ParamInt:
			rlType = rl.ShaderUniformInt
			values = []float32{math.Float32frombits(uint32(param.IntVal))}
		default:
			continue
		}
		bound = append(bound, boundParam{
			loc:    loc,
			rlType: rlType,
			values: values,
		})
	}
	return bound
}

func (pipeline *Pipeline) ensureTargets(width, height int32, needSecond bool) {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}

	sizeChanged := pipeline.targetW != width || pipeline.targetH != height
	if sizeChanged {
		pipeline.unloadTargets()
		pipeline.targetW = width
		pipeline.targetH = height
	}

	if pipeline.targets[0].ID == 0 {
		pipeline.targets[0] = rl.LoadRenderTexture(width, height)
		rl.SetTextureFilter(pipeline.targets[0].Texture, rl.FilterBilinear)
	}
	if needSecond && pipeline.targets[1].ID == 0 {
		pipeline.targets[1] = rl.LoadRenderTexture(width, height)
		rl.SetTextureFilter(pipeline.targets[1].Texture, rl.FilterBilinear)
	}
}

// BeginOverlayBlend ativa blend separado que preserva o canal alpha já presente no destino
// ao desenhar bordas e destaques semitransparentes sobre janela transparente.
func BeginOverlayBlend() {
	rl.SetBlendFactorsSeparate(glSrcAlpha, glOneMinusSrcAlpha, glOne, glOneMinusSrcAlpha, glFuncAdd, glFuncAdd)
	rl.BeginBlendMode(rl.BlendCustomSeparate)
}

// PaneDraw descreve um painel individual dentro de uma área de terminal (usado no modo tiling).
type PaneDraw struct {
	Bounds rl.Rectangle
	Draw   func(drawOffsetX, drawOffsetY float32)
}

// RenderTerminalArea executa drawFn dentro de bounds, preservando transparência real
// e aplicando todas as shaders ativas em sequência.
func (pipeline *Pipeline) RenderTerminalArea(bounds rl.Rectangle, uniforms FrameUniforms, drawFn func(drawOffsetX, drawOffsetY float32)) {
	pipeline.RenderTerminalPanes(bounds, []PaneDraw{{Bounds: bounds, Draw: drawFn}}, uniforms)
}

// RenderTerminalPanes renderiza múltiplos painéis em tiling dentro de areaBounds no mesmo FBO,
// preservando gaps transparentes e aplicando as shaders ativas sobre o conjunto.
func (pipeline *Pipeline) RenderTerminalPanes(areaBounds rl.Rectangle, panes []PaneDraw, uniforms FrameUniforms) {
	offsetX := int32(areaBounds.X)
	offsetY := int32(areaBounds.Y)
	width := int32(areaBounds.Width)
	height := int32(areaBounds.Height)
	if width <= 0 || height <= 0 || len(panes) == 0 {
		return
	}

	gapColor := rl.NewColor(10, 12, 16, pipeline.clearColor.A)

	if len(pipeline.passes) == 0 {
		rl.BeginScissorMode(offsetX, offsetY, width, height)
		rl.SetBlendFactors(glOne, glZero, glFuncAdd)
		rl.BeginBlendMode(rl.BlendCustom)
		rl.DrawRectangle(offsetX, offsetY, width, height, gapColor)
		rl.EndBlendMode()
		rl.EndScissorMode()

		for _, pane := range panes {
			paneX := int32(pane.Bounds.X)
			paneY := int32(pane.Bounds.Y)
			paneW := int32(pane.Bounds.Width)
			paneH := int32(pane.Bounds.Height)
			if paneW <= 0 || paneH <= 0 {
				continue
			}
			rl.BeginScissorMode(paneX, paneY, paneW, paneH)
			rl.SetBlendFactors(glOne, glZero, glFuncAdd)
			rl.BeginBlendMode(rl.BlendCustom)
			rl.DrawRectangle(paneX, paneY, paneW, paneH, pipeline.clearColor)
			rl.EndBlendMode()

			rl.SetBlendFactorsSeparate(glSrcAlpha, glOneMinusSrcAlpha, glOne, glOneMinusSrcAlpha, glFuncAdd, glFuncAdd)
			rl.BeginBlendMode(rl.BlendCustomSeparate)
			pane.Draw(float32(paneX)+10, float32(paneY)+6)
			rl.EndBlendMode()
			rl.EndScissorMode()
		}
		return
	}

	pipeline.ensureTargets(width, height, len(pipeline.passes) > 1)

	// 1. Renderiza todos os painéis no RenderTexture[0] preenchendo os gaps com fundo escuro na opacidade do terminal
	rl.BeginTextureMode(pipeline.targets[0])
	rl.ClearBackground(gapColor)
	rl.SetBlendFactors(glOne, glZero, glFuncAdd)
	rl.BeginBlendMode(rl.BlendCustom)
	rl.DrawRectangle(0, 0, width, height, gapColor)
	rl.EndBlendMode()
	for _, pane := range panes {
		localX := int32(pane.Bounds.X - areaBounds.X)
		localY := int32(pane.Bounds.Y - areaBounds.Y)
		paneW := int32(pane.Bounds.Width)
		paneH := int32(pane.Bounds.Height)
		if paneW <= 0 || paneH <= 0 {
			continue
		}
		rl.BeginScissorMode(localX, localY, paneW, paneH)
		rl.SetBlendFactors(glOne, glZero, glFuncAdd)
		rl.BeginBlendMode(rl.BlendCustom)
		rl.DrawRectangle(localX, localY, paneW, paneH, pipeline.clearColor)
		rl.EndBlendMode()

		rl.SetBlendFactorsSeparate(glSrcAlpha, glOneMinusSrcAlpha, glOne, glOneMinusSrcAlpha, glFuncAdd, glFuncAdd)
		rl.BeginBlendMode(rl.BlendCustomSeparate)
		pane.Draw(float32(localX)+10, float32(localY)+6)
		rl.EndBlendMode()
		rl.EndScissorMode()
	}
	rl.EndTextureMode()

	now := float32(rl.GetTime())
	resVec := []float32{float32(width), float32(height)}
	curVec := []float32{uniforms.Cursor.X, uniforms.Cursor.Y, uniforms.Cursor.Width, uniforms.Cursor.Height}
	prevVec := []float32{uniforms.PrevCursor.X, uniforms.PrevCursor.Y, uniforms.PrevCursor.Width, uniforms.PrevCursor.Height}
	curTime := []float32{uniforms.CursorMoveTime}
	mouseVec := []float32{uniforms.Mouse.X, uniforms.Mouse.Y}
	opacityVal := []float32{uniforms.Opacity}
	pwdVal := []float32{uniforms.PasswordMode}
	timeVal := []float32{now}

	// 2. Executa passes intermediários em ping-pong (quando houver >1 shader)
	srcIdx := 0
	for passIdx := 0; passIdx < len(pipeline.passes)-1; passIdx++ {
		dstIdx := 1 - srcIdx
		pass := &pipeline.passes[passIdx]
		pipeline.applyUniforms(pass, timeVal, resVec, curVec, prevVec, curTime, mouseVec, opacityVal, pwdVal)

		rl.BeginTextureMode(pipeline.targets[dstIdx])
		rl.ClearBackground(rl.Blank)
		rl.SetBlendFactors(glOne, glZero, glFuncAdd)
		rl.BeginBlendMode(rl.BlendCustom)
		rl.BeginShaderMode(pass.shader)
		srcTex := pipeline.targets[srcIdx].Texture
		srcRect := rl.NewRectangle(0, 0, float32(srcTex.Width), -float32(srcTex.Height))
		rl.DrawTextureRec(srcTex, srcRect, rl.Vector2{}, rl.White)
		rl.EndShaderMode()
		rl.EndBlendMode()
		rl.EndTextureMode()

		srcIdx = dstIdx
	}

	// 3. Último passe vai direto para o framebuffer da janela com cópia exata de RGBA
	lastPass := &pipeline.passes[len(pipeline.passes)-1]
	pipeline.applyUniforms(lastPass, timeVal, resVec, curVec, prevVec, curTime, mouseVec, opacityVal, pwdVal)

	rl.SetBlendFactors(glOne, glZero, glFuncAdd)
	rl.BeginBlendMode(rl.BlendCustom)
	rl.BeginShaderMode(lastPass.shader)
	srcTex := pipeline.targets[srcIdx].Texture
	srcRect := rl.NewRectangle(0, 0, float32(srcTex.Width), -float32(srcTex.Height))
	rl.DrawTextureRec(srcTex, srcRect, rl.NewVector2(float32(offsetX), float32(offsetY)), rl.White)
	rl.EndShaderMode()
	rl.EndBlendMode()
}

func (pipeline *Pipeline) applyUniforms(pass *shaderPass, timeVal, resolution, cursor, prevCursor, cursorTime, mouse, opacity, passwordMode []float32) {
	if pass.timeLoc >= 0 {
		rl.SetShaderValue(pass.shader, pass.timeLoc, timeVal, rl.ShaderUniformFloat)
	}
	if pass.resLoc >= 0 {
		rl.SetShaderValue(pass.shader, pass.resLoc, resolution, rl.ShaderUniformVec2)
	}
	if pass.cursorLoc >= 0 {
		rl.SetShaderValue(pass.shader, pass.cursorLoc, cursor, rl.ShaderUniformVec4)
	}
	if pass.prevCursorLoc >= 0 {
		rl.SetShaderValue(pass.shader, pass.prevCursorLoc, prevCursor, rl.ShaderUniformVec4)
	}
	if pass.cursorTimeLoc >= 0 {
		rl.SetShaderValue(pass.shader, pass.cursorTimeLoc, cursorTime, rl.ShaderUniformFloat)
	}
	if pass.mouseLoc >= 0 {
		rl.SetShaderValue(pass.shader, pass.mouseLoc, mouse, rl.ShaderUniformVec2)
	}
	if pass.opacityLoc >= 0 {
		rl.SetShaderValue(pass.shader, pass.opacityLoc, opacity, rl.ShaderUniformFloat)
	}
	if pass.passwordLoc >= 0 {
		rl.SetShaderValue(pass.shader, pass.passwordLoc, passwordMode, rl.ShaderUniformFloat)
	}
	for _, param := range pass.customParams {
		rl.SetShaderValue(pass.shader, param.loc, param.values, param.rlType)
	}
}

func (pipeline *Pipeline) unloadShaders() {
	for _, pass := range pipeline.passes {
		rl.UnloadShader(pass.shader)
	}
	pipeline.passes = nil
}

func (pipeline *Pipeline) unloadTargets() {
	for targetIdx := range pipeline.targets {
		if pipeline.targets[targetIdx].ID != 0 {
			rl.UnloadRenderTexture(pipeline.targets[targetIdx])
			pipeline.targets[targetIdx] = rl.RenderTexture2D{}
		}
	}
}

func (pipeline *Pipeline) Close() {
	pipeline.unloadShaders()
	pipeline.unloadTargets()
}
