package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type ColorOverrides struct {
	Background string   `json:"background,omitempty"`
	Foreground string   `json:"foreground,omitempty"`
	Accent     string   `json:"accent,omitempty"`
	Cursor     string   `json:"cursor,omitempty"`
	Sidebar    string   `json:"sidebar,omitempty"`
	ANSI       []string `json:"ansi,omitempty"`
}

type Config struct {
	FontFamily        string                    `json:"font_family,omitempty"`
	FontSize          int                       `json:"font_size"`
	Shell             string                    `json:"shell"`
	BackgroundOpacity float32                   `json:"background_opacity"`
	TargetFPS         int                       `json:"target_fps"`
	SessionUI         string                    `json:"session_ui"`
	PaneGap           float32                   `json:"pane_gap"`
	PaneBorderSize    float32                   `json:"pane_border_size"`
	CursorStyle       string                    `json:"cursor_style"`
	CursorBlink       *bool                     `json:"cursor_blink,omitempty"`
	Theme             string                    `json:"theme,omitempty"`
	Colors            *ColorOverrides           `json:"colors,omitempty"`
	Shaders           []string                  `json:"shaders"`
	ShaderParams      map[string]map[string]any `json:"shader_params"`
}

const (
	defaultFontSize          = 18
	defaultBackgroundOpacity = float32(0.88)
	defaultTargetFPS         = 60
	defaultSessionUI         = "sidebar"
	defaultPaneGap           = float32(6)
	defaultPaneBorderSize    = float32(2)
	bundledShadersDir        = "shaders"
)

// ConfigPath retorna o caminho padrão ~/.config/gemtty/config.json.
func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gemtty", "config.json"), nil
}

// ShadersDir retorna o diretório de shaders do usuário (~/.config/gemtty/shaders).
func ShadersDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gemtty", "shaders"), nil
}

// EnsureShadersDir cria ~/.config/gemtty/shaders se ainda não existir e retorna o caminho.
func EnsureShadersDir() (string, error) {
	dir, err := ShadersDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// ResolveShaderPath resolve um nome ou caminho de shader na seguinte ordem de prioridade:
// 1. Caminho direto (absoluto, relativo ou com ~/);
// 2. Diretório de shaders do usuário (~/.config/gemtty/shaders/<entry>);
// 3. Diretório embutido do projeto (./shaders/<entry>).
func ResolveShaderPath(entry string) string {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return ""
	}

	expanded := expandHome(entry)
	if isRegularFile(expanded) {
		return expanded
	}

	if userDir, err := ShadersDir(); err == nil {
		candidate := filepath.Join(userDir, entry)
		if isRegularFile(candidate) {
			return candidate
		}
	}

	bundled := filepath.Join(bundledShadersDir, entry)
	if isRegularFile(bundled) {
		return bundled
	}

	return expanded
}

// DiscoverShaders encontra todas as shaders (*.fs e *.glsl) em ~/.config/gemtty/shaders
// e em ./shaders. Em caso de nomes iguais, a shader do usuário tem prioridade.
func DiscoverShaders() []string {
	seen := make(map[string]string)

	var dirs []string
	if userDir, err := ShadersDir(); err == nil {
		dirs = append(dirs, userDir)
	}
	dirs = append(dirs, bundledShadersDir)

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !isShaderFile(entry.Name()) {
				continue
			}
			base := entry.Name()
			if _, exists := seen[base]; exists {
				continue
			}
			seen[base] = filepath.Join(dir, base)
		}
	}

	names := make([]string, 0, len(seen))
	for base := range seen {
		names = append(names, base)
	}
	sort.Strings(names)

	result := make([]string, 0, len(names))
	for _, base := range names {
		result = append(result, seen[base])
	}
	return result
}

// ClampPaneGap garante um espaçamento válido entre painéis em tiling (0 a 32 px).
func ClampPaneGap(gap float32) float32 {
	if gap < 0 {
		return 0
	}
	if gap > 32 {
		return 32
	}
	return gap
}

// ClampPaneBorderSize garante uma espessura válida para as bordas dos painéis (0 a 10 px).
func ClampPaneBorderSize(size float32) float32 {
	if size < 0 {
		return 0
	}
	if size > 10 {
		return 10
	}
	return size
}

func NormalizeCursorStyle(style string) string {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "block", "bar", "underline":
		return strings.ToLower(strings.TrimSpace(style))
	default:
		return "block"
	}
}

func (c Config) IsCursorBlink() bool {
	if c.CursorBlink == nil {
		return true
	}
	return *c.CursorBlink
}

// NormalizeSessionUI garante um modo de UI válido ("sidebar", "topbar" ou "none").
func NormalizeSessionUI(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "sidebar", "topbar", "none":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return defaultSessionUI
	}
}

// Load lê a configuração do disco ou retorna os valores padrão caso o arquivo não exista.
func Load() Config {
	cfg := Config{
		FontSize:          defaultFontSize,
		Shell:             os.Getenv("SHELL"),
		BackgroundOpacity: defaultBackgroundOpacity,
		TargetFPS:         defaultTargetFPS,
		SessionUI:         defaultSessionUI,
		PaneGap:           defaultPaneGap,
		PaneBorderSize:    defaultPaneBorderSize,
	}

	path, err := ConfigPath()
	if err != nil {
		return cfg
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}

	_ = json.Unmarshal(data, &cfg)

	// Apenas garante valores válidos caso o JSON tenha números inválidos (ex.: negativos)
	if cfg.FontSize <= 0 {
		cfg.FontSize = defaultFontSize
	}
	if cfg.TargetFPS <= 0 {
		cfg.TargetFPS = defaultTargetFPS
	}

	if cfg.BackgroundOpacity <= 0 {
		cfg.BackgroundOpacity = defaultBackgroundOpacity
	} else if cfg.BackgroundOpacity > 1.0 {
		cfg.BackgroundOpacity = 1.0
	}
	if cfg.Shell == "" {
		cfg.Shell = os.Getenv("SHELL")
	}
	cfg.SessionUI = NormalizeSessionUI(cfg.SessionUI)
	cfg.CursorStyle = NormalizeCursorStyle(cfg.CursorStyle)
	if strings.TrimSpace(cfg.Theme) == "" {
		cfg.Theme = "canario"
	} else {
		cfg.Theme = strings.ToLower(strings.TrimSpace(cfg.Theme))
	}
	cfg.PaneGap = ClampPaneGap(cfg.PaneGap)
	cfg.PaneBorderSize = ClampPaneBorderSize(cfg.PaneBorderSize)

	if len(cfg.Shaders) > 0 {
		cleaned := cfg.Shaders[:0]
		for _, shaderEntry := range cfg.Shaders {
			if trimmed := strings.TrimSpace(shaderEntry); trimmed != "" {
				cleaned = append(cleaned, trimmed)
			}
		}
		cfg.Shaders = cleaned
	}

	return cfg
}

// Save persiste a configuração atual em ~/.config/gemtty/config.json.
func Save(cfg Config) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	cfg.SessionUI = NormalizeSessionUI(cfg.SessionUI)
	cfg.CursorStyle = NormalizeCursorStyle(cfg.CursorStyle)
	if strings.TrimSpace(cfg.Theme) == "" {
		cfg.Theme = "canario"
	} else {
		cfg.Theme = strings.ToLower(strings.TrimSpace(cfg.Theme))
	}
	cfg.PaneGap = ClampPaneGap(cfg.PaneGap)
	cfg.PaneBorderSize = ClampPaneBorderSize(cfg.PaneBorderSize)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func isShaderFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".fs" || ext == ".glsl"
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func expandHome(path string) string {
	if !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	return filepath.Join(home, path[2:])
}
