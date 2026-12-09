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

//go:embed assets/gemtty.png
var iconData []byte

func init() {
	runtime.LockOSThread()
}

// setWindowIcon usa o mesmo ícone instalado no menu de aplicativos.
func setWindowIcon() {
	// No Wayland o ícone é associado pelo app_id/.desktop e o GLFW não
	// suporta definir o ícone da janela (apenas emite um aviso).
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return
	}

	icon := rl.LoadImageFromMemory(".png", iconData, int32(len(iconData)))
	if icon == nil || icon.Data == nil {
		return
	}
	rl.SetWindowIcon(*icon)
	rl.UnloadImage(icon)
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
	setWindowIcon()
	rl.SetExitKey(rl.KeyNull)
	defer rl.CloseWindow()
	rl.SetTargetFPS(int32(cfg.TargetFPS))

	fonts := loadFontSet(cfg.FontFamily, cfg.FontSize)
	defer func() {
		fonts.Unload()
	}()

	application, err := app.New(cfg, fonts, loadFontSet, listAvailableFonts())
	if err != nil {
		log.Fatal("Falha ao iniciar Gemtty:", err)
	}
	defer application.Close()

	for !application.ShouldQuit() {
		if rl.WindowShouldClose() {
			application.RequestQuit()
		}
		application.Update()
		application.Draw()
	}
}
