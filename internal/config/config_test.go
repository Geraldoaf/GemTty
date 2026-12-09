package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureShadersDirAndResolvePriority(t *testing.T) {
	xdgDir := t.TempDir()
	workDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgDir)
	t.Chdir(workDir)

	userDir, err := EnsureShadersDir()
	if err != nil {
		t.Fatalf("EnsureShadersDir falhou: %v", err)
	}
	wantUserDir := filepath.Join(xdgDir, "gemtty", "shaders")
	if userDir != wantUserDir {
		t.Fatalf("ShadersDir = %q, esperado %q", userDir, wantUserDir)
	}

	bundledDir := filepath.Join(workDir, "shaders")
	if err := os.MkdirAll(bundledDir, 0o755); err != nil {
		t.Fatal(err)
	}

	userShared := filepath.Join(userDir, "shared.glsl")
	bundledShared := filepath.Join(bundledDir, "shared.glsl")
	bundledOnly := filepath.Join(bundledDir, "crt.fs")
	directFile := filepath.Join(workDir, "custom_direct.glsl")

	for _, f := range []string{userShared, bundledShared, bundledOnly, directFile} {
		if err := os.WriteFile(f, []byte("// shader"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Caminho direto vence
	if got := ResolveShaderPath(directFile); got != directFile {
		t.Errorf("ResolveShaderPath(direct) = %q, esperado %q", got, directFile)
	}
	// 2. Diretório do usuário vence sobre ./shaders
	if got := ResolveShaderPath("shared.glsl"); got != userShared {
		t.Errorf("ResolveShaderPath(shared.glsl) = %q, esperado %q", got, userShared)
	}
	// 3. Fallback para ./shaders
	wantBundled := filepath.Join("shaders", "crt.fs")
	if got := ResolveShaderPath("crt.fs"); got != wantBundled {
		t.Errorf("ResolveShaderPath(crt.fs) = %q, esperado %q", got, wantBundled)
	}
}

func TestDiscoverShadersDeduplicatesAndSorts(t *testing.T) {
	xdgDir := t.TempDir()
	workDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgDir)
	t.Chdir(workDir)

	userDir, err := EnsureShadersDir()
	if err != nil {
		t.Fatal(err)
	}
	bundledDir := filepath.Join(workDir, "shaders")
	if err := os.MkdirAll(bundledDir, 0o755); err != nil {
		t.Fatal(err)
	}

	files := []string{
		filepath.Join(userDir, "crt.fs"),
		filepath.Join(userDir, "meu_efeito.glsl"),
		filepath.Join(userDir, "README.txt"),
		filepath.Join(bundledDir, "crt.fs"),
		filepath.Join(bundledDir, "aurora.fs"),
	}
	for _, f := range files {
		if err := os.WriteFile(f, []byte("// test"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got := DiscoverShaders()
	want := []string{
		filepath.Join("shaders", "aurora.fs"),
		filepath.Join(userDir, "crt.fs"),
		filepath.Join(userDir, "meu_efeito.glsl"),
	}
	if len(got) != len(want) {
		t.Fatalf("DiscoverShaders retornou %d itens (%v), esperado %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("DiscoverShaders[%d] = %q, esperado %q", i, got[i], want[i])
		}
	}
}

func TestLoadParsesShaderParamsAndCleansShaders(t *testing.T) {
	xdgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgDir)

	cfgDir := filepath.Join(xdgDir, "gemtty")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := `{
		"font_size": 20,
		"background_opacity": 0.9,
		"session_ui": "TOPBAR",
		"shaders": ["", "  crt.fs  ", "meu_efeito.glsl"],
		"shader_params": {
			"meu_efeito.glsl": {
				"u_strength": 0.45,
				"u_tint": [0.2, 0.8, 1.0]
			}
		}
	}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := Load()
	if cfg.FontSize != 20 {
		t.Errorf("FontSize = %d, esperado 20", cfg.FontSize)
	}
	if cfg.SessionUI != "topbar" {
		t.Errorf("SessionUI = %q, esperado topbar", cfg.SessionUI)
	}
	if cfg.PaneGap != defaultPaneGap || cfg.PaneBorderSize != defaultPaneBorderSize {
		t.Errorf("PaneGap/Border padrão incorretos: %v / %v", cfg.PaneGap, cfg.PaneBorderSize)
	}
	if len(cfg.Shaders) != 2 || cfg.Shaders[0] != "crt.fs" || cfg.Shaders[1] != "meu_efeito.glsl" {
		t.Errorf("Shaders = %v, esperado [crt.fs meu_efeito.glsl]", cfg.Shaders)
	}
	params := cfg.ShaderParams["meu_efeito.glsl"]
	if params == nil || params["u_strength"] != 0.45 {
		t.Errorf("ShaderParams inesperados: %#v", cfg.ShaderParams)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	xdgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgDir)

	orig := Config{
		FontFamily:        "MesloLGS Nerd Font Mono",
		FontSize:          22,
		Shell:             "/bin/zsh",
		BackgroundOpacity: 0.75,
		TargetFPS:         120,
		SessionUI:         "none",
		PaneGap:           0,
		PaneBorderSize:    3.5,
		Shaders:           []string{"crt.fs"},
	}
	if err := Save(orig); err != nil {
		t.Fatalf("Save falhou: %v", err)
	}

	loaded := Load()
	if loaded.FontFamily != "MesloLGS Nerd Font Mono" || loaded.FontSize != 22 || loaded.TargetFPS != 120 || loaded.SessionUI != "none" || loaded.BackgroundOpacity != 0.75 || loaded.PaneGap != 0 || loaded.PaneBorderSize != 3.5 {
		t.Fatalf("Config carregada diverge da salva: %+v", loaded)
	}
	if len(loaded.Shaders) != 1 || loaded.Shaders[0] != "crt.fs" {
		t.Fatalf("Shaders carregadas divergem: %v", loaded.Shaders)
	}
}
