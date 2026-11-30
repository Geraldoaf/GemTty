package ui

import (
	"fmt"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type SettingsAction struct {
	Close        bool
	SetSessionUI string
	OpacityDelta float32
	ShaderStep   int
	GapDelta     float32
	BorderDelta  float32
	SaveConfig   bool
}

type SettingsModal struct {
	IsOpen bool
}

func NewSettingsModal() *SettingsModal {
	return &SettingsModal{}
}

func (modal *SettingsModal) Toggle() {
	modal.IsOpen = !modal.IsOpen
}

func (modal *SettingsModal) Draw(font rl.Font, currentUI string, opacity float32, shaderSummary string, paneGap, paneBorder float32) SettingsAction {
	var action SettingsAction
	if !modal.IsOpen {
		return action
	}

	screenWidth := float32(rl.GetScreenWidth())
	screenHeight := float32(rl.GetScreenHeight())
	mouse := rl.GetMousePosition()

	rl.DrawRectangle(0, 0, int32(screenWidth), int32(screenHeight), rl.NewColor(0, 0, 0, 140))

	boxWidth, boxHeight := float32(440), float32(372)
	boxRect := rl.NewRectangle((screenWidth-boxWidth)/2, (screenHeight-boxHeight)/2, boxWidth, boxHeight)
	rl.DrawRectangleRounded(boxRect, 0.06, 8, rl.NewColor(24, 27, 36, 248))
	rl.DrawRectangleRoundedLinesEx(boxRect, 0.06, 8, 1.5, rl.NewColor(97, 175, 239, 200))

	if rl.IsMouseButtonPressed(rl.MouseLeftButton) && !rl.CheckCollisionPointRec(mouse, boxRect) {
		action.Close = true
		return action
	}

	rl.DrawTextEx(font, "Configuracoes (Ctrl+,)", rl.NewVector2(boxRect.X+20, boxRect.Y+18), 18, 0, rl.RayWhite)

	drawSessionUISection(font, boxRect, currentUI, mouse, &action)
	drawOpacitySection(font, boxRect, opacity, mouse, &action)
	drawShaderSection(font, boxRect, shaderSummary, mouse, &action)
	drawPaneGapSection(font, boxRect, paneGap, mouse, &action)
	drawPaneBorderSection(font, boxRect, paneBorder, mouse, &action)
	drawSettingsFooter(font, boxRect, mouse, &action)

	return action
}

func drawSessionUISection(font rl.Font, boxRect rl.Rectangle, currentUI string, mouse rl.Vector2, action *SettingsAction) {
	rl.DrawTextEx(font, "Layout de sessoes:", rl.NewVector2(boxRect.X+20, boxRect.Y+58), 14, 0, rl.LightGray)

	modes := [3]struct {
		id    string
		label string
	}{
		{"sidebar", "Sidebar"},
		{"topbar", "Topbar"},
		{"none", "Oculto"},
	}

	posX := boxRect.X + 20
	for _, mode := range modes {
		btnRect := rl.NewRectangle(posX, boxRect.Y+82, 126, 32)
		if drawOptionButton(font, btnRect, mode.label, currentUI == mode.id, mouse) {
			action.SetSessionUI = mode.id
		}
		posX += 137
	}
}

func drawOpacitySection(font rl.Font, boxRect rl.Rectangle, opacity float32, mouse rl.Vector2, action *SettingsAction) {
	label := fmt.Sprintf("Opacidade: %d%%", int(math.Round(float64(opacity)*100)))
	rl.DrawTextEx(font, label, rl.NewVector2(boxRect.X+20, boxRect.Y+134), 14, 0, rl.LightGray)

	if drawOptionButton(font, rl.NewRectangle(boxRect.X+270, boxRect.Y+128, 70, 28), "- 5%", false, mouse) {
		action.OpacityDelta = -0.05
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+350, boxRect.Y+128, 70, 28), "+ 5%", false, mouse) {
		action.OpacityDelta = 0.05
	}
}

func drawShaderSection(font rl.Font, boxRect rl.Rectangle, shaderSummary string, mouse rl.Vector2, action *SettingsAction) {
	dispShader := shaderSummary
	if len(dispShader) > 20 {
		dispShader = dispShader[:17] + "..."
	}
	rl.DrawTextEx(font, "Shader: "+dispShader, rl.NewVector2(boxRect.X+20, boxRect.Y+178), 14, 0, rl.LightGray)

	if drawOptionButton(font, rl.NewRectangle(boxRect.X+270, boxRect.Y+172, 70, 28), "< Ant", false, mouse) {
		action.ShaderStep = -1
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+350, boxRect.Y+172, 70, 28), "Prox >", false, mouse) {
		action.ShaderStep = 1
	}
}

func drawPaneGapSection(font rl.Font, boxRect rl.Rectangle, paneGap float32, mouse rl.Vector2, action *SettingsAction) {
	label := fmt.Sprintf("Gap entre paineis: %dpx", int(math.Round(float64(paneGap))))
	rl.DrawTextEx(font, label, rl.NewVector2(boxRect.X+20, boxRect.Y+222), 14, 0, rl.LightGray)

	if drawOptionButton(font, rl.NewRectangle(boxRect.X+270, boxRect.Y+216, 70, 28), "- 2px", false, mouse) {
		action.GapDelta = -2
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+350, boxRect.Y+216, 70, 28), "+ 2px", false, mouse) {
		action.GapDelta = 2
	}
}

func drawPaneBorderSection(font rl.Font, boxRect rl.Rectangle, paneBorder float32, mouse rl.Vector2, action *SettingsAction) {
	label := fmt.Sprintf("Borda dos paineis: %.1fpx", paneBorder)
	rl.DrawTextEx(font, label, rl.NewVector2(boxRect.X+20, boxRect.Y+266), 14, 0, rl.LightGray)

	if drawOptionButton(font, rl.NewRectangle(boxRect.X+270, boxRect.Y+260, 70, 28), "- 0.5", false, mouse) {
		action.BorderDelta = -0.5
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+350, boxRect.Y+260, 70, 28), "+ 0.5", false, mouse) {
		action.BorderDelta = 0.5
	}
}

func drawSettingsFooter(font rl.Font, boxRect rl.Rectangle, mouse rl.Vector2, action *SettingsAction) {
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+20, boxRect.Y+316, 190, 34), "Salvar config.json", true, mouse) {
		action.SaveConfig = true
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+300, boxRect.Y+316, 120, 34), "Fechar (Esc)", false, mouse) {
		action.Close = true
	}
}

func drawOptionButton(font rl.Font, rect rl.Rectangle, label string, active bool, mouse rl.Vector2) bool {
	hovered := rl.CheckCollisionPointRec(mouse, rect)
	bgColor := rl.NewColor(38, 43, 56, 255)
	if active {
		bgColor = rl.NewColor(55, 90, 140, 255)
	} else if hovered {
		bgColor = rl.NewColor(50, 56, 74, 255)
	}
	rl.DrawRectangleRounded(rect, 0.2, 4, bgColor)
	rl.DrawTextEx(font, label, rl.NewVector2(rect.X+10, rect.Y+7), 14, 0, rl.RayWhite)
	return rl.IsMouseButtonPressed(rl.MouseLeftButton) && hovered
}
