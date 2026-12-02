package main

import (
	_ "embed"
	"flag"
	"fmt"
	"gemtty/internal/app"
	"gemtty/internal/config"
	"gemtty/internal/render"
	"log"
	"os"
	"path/filepath"
	"runtime"

	rl "github.com/gen2brain/raylib-go/raylib"
)

//go:embed assets/JetBrainsMono.ttf
var fontData []byte

func init() {
	runtime.LockOSThread()
}

func runInitShaders() error {
	dir, err := config.EnsureShadersDir()
	if err != nil {
		return err
	}

	examplePath := filepath.Join(dir, "exemplo_api.glsl")
	if _, statErr := os.Stat(examplePath); os.IsNotExist(statErr) {
		if err := os.WriteFile(examplePath, []byte(render.ExampleShaderTemplate), 0o644); err != nil {
			return err
		}
		fmt.Printf("Pasta de shaders inicializada: %s\n", dir)
		fmt.Printf("Template criado: %s\n", examplePath)
	} else {
		fmt.Printf("Pasta de shaders já existe: %s\n", dir)
		fmt.Printf("Template preservado (já existente): %s\n", examplePath)
	}

	fmt.Println("Abra o Gemtty e use Ctrl+Shift+S para alternar shaders ou adicione o nome no config.json.")
	return nil
}

func main() {
	initShaders := flag.Bool("init-shaders", false, "Cria ~/.config/gemtty/shaders com um template de shader e sai")
	flag.Parse()

	if *initShaders {
		if err := runInitShaders(); err != nil {
			log.Fatal("Falha ao inicializar pasta de shaders:", err)
		}
		return
	}

	cfg := config.Load()

	rl.SetConfigFlags(rl.FlagWindowResizable | rl.FlagWindowTransparent)
	rl.InitWindow(1000, 600, "Gemtty")
	rl.SetExitKey(rl.KeyNull)
	defer rl.CloseWindow()
	rl.SetTargetFPS(int32(cfg.TargetFPS))

	loadFont := func(size int) rl.Font {
		f := rl.LoadFontFromMemory(".ttf", fontData, int32(size), getTerminalCodepoints(fontData))
		rl.SetTextureFilter(f.Texture, rl.FilterBilinear)
		return f
	}
	font := loadFont(cfg.FontSize)
	defer func() {
		rl.UnloadFont(font)
	}()

	application, err := app.New(cfg, font, loadFont)
	if err != nil {
		log.Fatal("Falha ao iniciar Gemtty:", err)
	}
	defer application.Close()

	for !rl.WindowShouldClose() && !application.ShouldQuit() {
		application.Update()
		application.Draw()
	}
}
