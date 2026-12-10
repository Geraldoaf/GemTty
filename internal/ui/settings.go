package ui

import (
	"fmt"
	"gemtty/internal/config"
	"math"
	"strconv"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type SettingsAction struct {
	Close           bool
	SetSessionUI    string
	OpacityDelta    float32
	ShaderStep      int
	SetFontFamily   *string
	ThemeStep       int
	GapDelta        float32
	BorderDelta     float32
	SaveConfig      bool
	ApplyColors     *config.ColorOverrides
	SaveCustomTheme string
}

type SettingsModal struct {
	IsOpen           bool
	ActiveTab        int // 0 = Geral, 1 = Cores & Temas
	EditingField     string
	HexInput         string
	ThemeNameInput   string
	SelectedANSI     int
	FontDropdownOpen bool
	FontScrollOffset int
}

func NewSettingsModal() *SettingsModal {
	return &SettingsModal{}
}

func (modal *SettingsModal) Toggle() {
	modal.IsOpen = !modal.IsOpen
	if !modal.IsOpen {
		modal.EditingField = ""
		modal.FontDropdownOpen = false
	}
}

func (modal *SettingsModal) HandleInput() SettingsAction {
	var action SettingsAction
	if !modal.IsOpen || modal.ActiveTab != 1 || modal.EditingField == "" {
		return action
	}

	if rl.IsKeyPressed(rl.KeyEscape) {
		modal.EditingField = ""
		return action
	}

	if modal.EditingField == "theme_name" {
		readTypedChars(&modal.ThemeNameInput)
		if rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace) {
			modal.ThemeNameInput = popLastRune(modal.ThemeNameInput)
		}
		if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
			if name := strings.TrimSpace(modal.ThemeNameInput); name != "" {
				action.SaveCustomTheme = name
				modal.ThemeNameInput = ""
				modal.EditingField = ""
			}
		}
		return action
	}

	changed := false
	for key := rl.GetCharPressed(); key > 0; key = rl.GetCharPressed() {
		ch := rune(key)
		if ch == '#' || (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F') {
			if len(modal.HexInput) < 7 {
				modal.HexInput += strings.ToUpper(string(ch))
				changed = true
			}
		}
	}
	if rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace) {
		if len(modal.HexInput) > 0 {
			modal.HexInput = popLastRune(modal.HexInput)
			changed = true
		}
	}

	if changed {
		if _, ok := ParseHexColor(modal.HexInput); ok {
			ov := CurrentColorOverrides()
			switch modal.EditingField {
			case "bg":
				ov.Background = modal.HexInput
			case "fg":
				ov.Foreground = modal.HexInput
			case "sidebar":
				ov.Sidebar = modal.HexInput
			case "accent":
				ov.Accent = modal.HexInput
			case "cursor":
				ov.Cursor = modal.HexInput
			default:
				if strings.HasPrefix(modal.EditingField, "ansi:") {
					if idx, err := strconv.Atoi(strings.TrimPrefix(modal.EditingField, "ansi:")); err == nil && idx >= 0 && idx < len(ov.ANSI) {
						ov.ANSI[idx] = modal.HexInput
					}
				}
			}
			action.ApplyColors = &ov
		}
	}

	return action
}

func (modal *SettingsModal) Draw(font rl.Font, currentUI string, opacity float32, shaderSummary, themeName, fontFamily string, availableFonts []string, paneGap, paneBorder float32) SettingsAction {
	var action SettingsAction
	if !modal.IsOpen {
		return action
	}

	screenWidth := float32(rl.GetScreenWidth())
	screenHeight := float32(rl.GetScreenHeight())
	mouse := rl.GetMousePosition()

	rl.DrawRectangle(0, 0, int32(screenWidth), int32(screenHeight), rl.NewColor(10, 10, 16, 160))

	boxWidth, boxHeight := float32(490), float32(510)
	boxRect := rl.NewRectangle((screenWidth-boxWidth)/2, (screenHeight-boxHeight)/2, boxWidth, boxHeight)
	DrawCard(boxRect, 0.06)

	if rl.IsMouseButtonPressed(rl.MouseLeftButton) && !rl.CheckCollisionPointRec(mouse, boxRect) {
		if modal.FontDropdownOpen {
			modal.FontDropdownOpen = false
			return action
		}
		action.Close = true
		return action
	}

	rl.DrawTextEx(font, "Configuracoes (Ctrl+,)", rl.NewVector2(boxRect.X+24, boxRect.Y+18), 19, 0, Theme.TextPrimary)

	tab0 := rl.NewRectangle(boxRect.X+24, boxRect.Y+48, 100, 28)
	tab1 := rl.NewRectangle(boxRect.X+132, boxRect.Y+48, 140, 28)
	if DrawButton(font, tab0, "Geral", modal.ActiveTab == 0, rl.CheckCollisionPointRec(mouse, tab0)) {
		modal.ActiveTab = 0
		modal.EditingField = ""
		modal.FontDropdownOpen = false
	}
	if DrawButton(font, tab1, "Cores & Temas", modal.ActiveTab == 1, rl.CheckCollisionPointRec(mouse, tab1)) {
		modal.ActiveTab = 1
		modal.EditingField = ""
		modal.FontDropdownOpen = false
	}

	if modal.ActiveTab == 0 {
		drawSessionUISection(font, boxRect, currentUI, mouse, &action)
		drawOpacitySection(font, boxRect, opacity, mouse, &action)
		drawShaderSection(font, boxRect, shaderSummary, mouse, &action)
		drawPaneGapSection(font, boxRect, paneGap, mouse, &action)
		drawPaneBorderSection(font, boxRect, paneBorder, mouse, &action)
		triggerRect := modal.drawFontSection(font, boxRect, fontFamily, availableFonts, mouse)
		drawSettingsFooter(font, boxRect, mouse, &action)
		if modal.FontDropdownOpen {
			modal.drawFontDropdown(font, triggerRect, fontFamily, availableFonts, mouse, &action)
		}
	} else {
		modal.drawColorsTab(font, boxRect, themeName, mouse, &action)
	}

	return action
}

func (modal *SettingsModal) drawColorsTab(font rl.Font, boxRect rl.Rectangle, themeName string, mouse rl.Vector2, action *SettingsAction) {
	pad := float32(24)
	y := boxRect.Y + 90
	rl.DrawTextEx(font, "Tema: "+themeName, rl.NewVector2(boxRect.X+pad, y+6), 14, 0, Theme.TextPrimary)
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-pad-150, y, 70, 28), "< Ant", false, mouse) {
		action.ThemeStep = -1
		modal.EditingField = ""
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-pad-70, y, 70, 28), "Prox >", false, mouse) {
		action.ThemeStep = 1
		modal.EditingField = ""
	}

	ov := CurrentColorOverrides()
	fields := []struct {
		id    string
		label string
		hex   string
	}{
		{"bg", "Fundo", ov.Background},
		{"fg", "Texto", ov.Foreground},
		{"sidebar", "Sidebar", ov.Sidebar},
		{"accent", "Destaque", ov.Accent},
		{"cursor", "Cursor", ov.Cursor},
	}

	y += 40
	for _, f := range fields {
		rl.DrawTextEx(font, f.label, rl.NewVector2(boxRect.X+pad, y+6), 13, 0, Theme.TextMuted)
		sw := rl.NewRectangle(boxRect.X+130, y+2, 24, 24)
		if c, ok := ParseHexColor(f.hex); ok {
			rl.DrawRectangleRounded(sw, 0.3, 4, c)
			rl.DrawRectangleRoundedLinesEx(sw, 0.3, 4, 1, Theme.BorderSubtle)
		}
		inp := rl.NewRectangle(boxRect.X+164, y, 120, 28)
		focused := modal.EditingField == f.id
		val := f.hex
		if focused {
			val = modal.HexInput
		}
		DrawInputBox(font, inp, val, "#RRGGBB", focused, false)
		if rl.IsMouseButtonPressed(rl.MouseLeftButton) && (rl.CheckCollisionPointRec(mouse, inp) || rl.CheckCollisionPointRec(mouse, sw)) {
			modal.EditingField = f.id
			modal.HexInput = f.hex
		}
		y += 34
	}

	y += 6
	rl.DrawTextEx(font, "Paleta ANSI (0-15):", rl.NewVector2(boxRect.X+pad, y), 13, 0, Theme.TextMuted)
	y += 20
	for i := 0; i < 16; i++ {
		col := i % 8
		row := i / 8
		sw := rl.NewRectangle(boxRect.X+pad+float32(col)*28, y+float32(row)*26, 22, 20)
		if c, ok := ParseHexColor(ov.ANSI[i]); ok {
			rl.DrawRectangleRounded(sw, 0.25, 4, c)
		}
		if modal.SelectedANSI == i {
			rl.DrawRectangleRoundedLinesEx(sw, 0.25, 4, 1.5, Theme.Accent)
		} else {
			rl.DrawRectangleRoundedLinesEx(sw, 0.25, 4, 1, Theme.BorderSubtle)
		}
		if rl.IsMouseButtonPressed(rl.MouseLeftButton) && rl.CheckCollisionPointRec(mouse, sw) {
			modal.SelectedANSI = i
			modal.EditingField = fmt.Sprintf("ansi:%d", i)
			modal.HexInput = ov.ANSI[i]
		}
	}

	ansiFieldID := fmt.Sprintf("ansi:%d", modal.SelectedANSI)
	ansiInp := rl.NewRectangle(boxRect.X+pad+8*28+10, y+10, 120, 28)
	ansiFocused := modal.EditingField == ansiFieldID
	ansiVal := ov.ANSI[modal.SelectedANSI]
	if ansiFocused {
		ansiVal = modal.HexInput
	}
	DrawInputBox(font, ansiInp, ansiVal, "#RRGGBB", ansiFocused, false)
	if rl.IsMouseButtonPressed(rl.MouseLeftButton) && rl.CheckCollisionPointRec(mouse, ansiInp) {
		modal.EditingField = ansiFieldID
		modal.HexInput = ov.ANSI[modal.SelectedANSI]
	}

	footerY := boxRect.Y + boxRect.Height - 48
	nameRect := rl.NewRectangle(boxRect.X+pad, footerY, 210, 32)
	DrawInputBox(font, nameRect, modal.ThemeNameInput, "Nome do novo tema...", modal.EditingField == "theme_name", false)
	if rl.IsMouseButtonPressed(rl.MouseLeftButton) && rl.CheckCollisionPointRec(mouse, nameRect) {
		modal.EditingField = "theme_name"
	}

	saveThemeBtn := rl.NewRectangle(boxRect.X+pad+220, footerY, 110, 32)
	if DrawButton(font, saveThemeBtn, "Salvar Tema", true, rl.CheckCollisionPointRec(mouse, saveThemeBtn)) {
		if name := strings.TrimSpace(modal.ThemeNameInput); name != "" {
			action.SaveCustomTheme = name
			modal.ThemeNameInput = ""
			modal.EditingField = ""
		}
	}

	saveCfgBtn := rl.NewRectangle(boxRect.X+boxRect.Width-pad-104, footerY, 104, 32)
	if DrawButton(font, saveCfgBtn, "Salvar Cfg", false, rl.CheckCollisionPointRec(mouse, saveCfgBtn)) {
		action.SaveConfig = true
	}
}

func drawSessionUISection(font rl.Font, boxRect rl.Rectangle, currentUI string, mouse rl.Vector2, action *SettingsAction) {
	y := boxRect.Y + 92
	rl.DrawTextEx(font, "Layout de sessoes:", rl.NewVector2(boxRect.X+24, y), 14, 0, Theme.TextMuted)

	modes := [3]struct {
		id    string
		label string
	}{
		{"sidebar", "Sidebar"},
		{"topbar", "Topbar"},
		{"none", "Oculto"},
	}

	posX := boxRect.X + 24
	for _, mode := range modes {
		btnRect := rl.NewRectangle(posX, boxRect.Y+116, 136, 32)
		if drawOptionButton(font, btnRect, mode.label, currentUI == mode.id, mouse) {
			action.SetSessionUI = mode.id
		}
		posX += 148
	}
}

func drawOpacitySection(font rl.Font, boxRect rl.Rectangle, opacity float32, mouse rl.Vector2, action *SettingsAction) {
	label := fmt.Sprintf("Opacidade: %d%%", int(math.Round(float64(opacity)*100)))
	rl.DrawTextEx(font, label, rl.NewVector2(boxRect.X+24, boxRect.Y+178), 14, 0, Theme.TextPrimary)

	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-174, boxRect.Y+172, 70, 28), "- 5%", false, mouse) {
		action.OpacityDelta = -0.05
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-94, boxRect.Y+172, 70, 28), "+ 5%", false, mouse) {
		action.OpacityDelta = 0.05
	}
}

func drawShaderSection(font rl.Font, boxRect rl.Rectangle, shaderSummary string, mouse rl.Vector2, action *SettingsAction) {
	dispShader := shaderSummary
	if len(dispShader) > 20 {
		dispShader = dispShader[:17] + "..."
	}
	rl.DrawTextEx(font, "Shader: "+dispShader, rl.NewVector2(boxRect.X+24, boxRect.Y+222), 14, 0, Theme.TextPrimary)

	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-174, boxRect.Y+216, 70, 28), "< Ant", false, mouse) {
		action.ShaderStep = -1
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-94, boxRect.Y+216, 70, 28), "Prox >", false, mouse) {
		action.ShaderStep = 1
	}
}

func drawPaneGapSection(font rl.Font, boxRect rl.Rectangle, paneGap float32, mouse rl.Vector2, action *SettingsAction) {
	label := fmt.Sprintf("Gap entre paineis: %dpx", int(math.Round(float64(paneGap))))
	rl.DrawTextEx(font, label, rl.NewVector2(boxRect.X+24, boxRect.Y+266), 14, 0, Theme.TextPrimary)

	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-174, boxRect.Y+260, 70, 28), "- 2px", false, mouse) {
		action.GapDelta = -2
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-94, boxRect.Y+260, 70, 28), "+ 2px", false, mouse) {
		action.GapDelta = 2
	}
}

func drawPaneBorderSection(font rl.Font, boxRect rl.Rectangle, paneBorder float32, mouse rl.Vector2, action *SettingsAction) {
	label := fmt.Sprintf("Borda dos paineis: %.1fpx", paneBorder)
	rl.DrawTextEx(font, label, rl.NewVector2(boxRect.X+24, boxRect.Y+310), 14, 0, Theme.TextPrimary)

	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-174, boxRect.Y+304, 70, 28), "- 0.5", false, mouse) {
		action.BorderDelta = -0.5
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-94, boxRect.Y+304, 70, 28), "+ 0.5", false, mouse) {
		action.BorderDelta = 0.5
	}
}

func fontDisplayName(family string, maxLen int) string {
	disp := family
	if disp == "" {
		disp = "JetBrains Mono (embutida)"
	}
	runes := []rune(disp)
	if maxLen > 3 && len(runes) > maxLen {
		disp = string(runes[:maxLen-3]) + "..."
	}
	return disp
}

func (modal *SettingsModal) drawFontSection(font rl.Font, boxRect rl.Rectangle, fontFamily string, availableFonts []string, mouse rl.Vector2) rl.Rectangle {
	rl.DrawTextEx(font, "Fonte:", rl.NewVector2(boxRect.X+24, boxRect.Y+354), 14, 0, Theme.TextPrimary)

	triggerRect := rl.NewRectangle(boxRect.X+90, boxRect.Y+348, boxRect.Width-114, 28)
	indicator := "v"
	if modal.FontDropdownOpen {
		indicator = "^"
	}
	label := fontDisplayName(fontFamily, 34) + "  " + indicator
	if drawOptionButton(font, triggerRect, label, modal.FontDropdownOpen, mouse) {
		modal.FontDropdownOpen = !modal.FontDropdownOpen
		if modal.FontDropdownOpen {
			for i, name := range availableFonts {
				if name == fontFamily {
					modal.FontScrollOffset = i
					break
				}
			}
			maxOffset := len(availableFonts) - fontDropdownMaxVisible
			if maxOffset < 0 {
				maxOffset = 0
			}
			if modal.FontScrollOffset > maxOffset {
				modal.FontScrollOffset = maxOffset
			}
		}
	}
	return triggerRect
}

const (
	fontDropdownItemHeight = float32(28)
	fontDropdownMaxVisible = 8
)

func (modal *SettingsModal) drawFontDropdown(font rl.Font, triggerRect rl.Rectangle, fontFamily string, availableFonts []string, mouse rl.Vector2, action *SettingsAction) {
	if len(availableFonts) == 0 {
		return
	}

	visibleCount := len(availableFonts)
	if visibleCount > fontDropdownMaxVisible {
		visibleCount = fontDropdownMaxVisible
	}
	listHeight := float32(visibleCount) * fontDropdownItemHeight
	listRect := rl.NewRectangle(triggerRect.X, triggerRect.Y+triggerRect.Height+4, triggerRect.Width, listHeight)

	// Quando não há espaço abaixo, abre para cima para não sair da tela.
	if screenHeight := float32(rl.GetScreenHeight()); listRect.Y+listRect.Height > screenHeight-8 {
		listRect.Y = triggerRect.Y - listRect.Height - 4
	}

	if rl.CheckCollisionPointRec(mouse, listRect) {
		if wheel := rl.GetMouseWheelMove(); wheel != 0 {
			modal.FontScrollOffset -= int(wheel)
		}
	}
	maxOffset := len(availableFonts) - visibleCount
	if maxOffset < 0 {
		maxOffset = 0
	}
	if modal.FontScrollOffset < 0 {
		modal.FontScrollOffset = 0
	}
	if modal.FontScrollOffset > maxOffset {
		modal.FontScrollOffset = maxOffset
	}

	DrawCard(listRect, 0.04)

	scrollable := len(availableFonts) > visibleCount
	textMaxLen := 36
	if scrollable {
		textMaxLen = 31
	}
	for i := 0; i < visibleCount; i++ {
		idx := modal.FontScrollOffset + i
		if idx >= len(availableFonts) {
			break
		}
		item := availableFonts[idx]
		itemRect := rl.NewRectangle(listRect.X+2, listRect.Y+float32(i)*fontDropdownItemHeight, listRect.Width-4, fontDropdownItemHeight)
		hovered := rl.CheckCollisionPointRec(mouse, itemRect)
		selected := item == fontFamily
		if selected {
			rl.DrawRectangleRec(itemRect, rl.ColorAlpha(Theme.Accent, 0.35))
		} else if hovered {
			rl.DrawRectangleRec(itemRect, rl.ColorAlpha(Theme.TextPrimary, 0.12))
		}
		rl.DrawTextEx(font, fontDisplayName(item, textMaxLen), rl.NewVector2(itemRect.X+10, itemRect.Y+6), 13, 0, Theme.TextPrimary)

		if hovered && rl.IsMouseButtonPressed(rl.MouseLeftButton) {
			chosen := item
			action.SetFontFamily = &chosen
			modal.FontDropdownOpen = false
			return
		}
	}

	if scrollable {
		trackWidth := float32(6)
		track := rl.NewRectangle(listRect.X+listRect.Width-trackWidth-4, listRect.Y+6, trackWidth, listRect.Height-12)
		rl.DrawRectangleRounded(track, 0.5, 4, rl.ColorAlpha(Theme.TextPrimary, 0.10))

		thumbHeight := track.Height * float32(visibleCount) / float32(len(availableFonts))
		if thumbHeight < 20 {
			thumbHeight = 20
		}
		progress := float32(0)
		if maxOffset > 0 {
			progress = float32(modal.FontScrollOffset) / float32(maxOffset)
		}
		thumb := rl.NewRectangle(track.X, track.Y+(track.Height-thumbHeight)*progress, trackWidth, thumbHeight)
		rl.DrawRectangleRounded(thumb, 0.5, 4, rl.ColorAlpha(Theme.Accent, 0.75))
	}

	if rl.IsMouseButtonPressed(rl.MouseLeftButton) && !rl.CheckCollisionPointRec(mouse, listRect) && !rl.CheckCollisionPointRec(mouse, triggerRect) {
		modal.FontDropdownOpen = false
	}
}

func drawSettingsFooter(font rl.Font, boxRect rl.Rectangle, mouse rl.Vector2, action *SettingsAction) {
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+24, boxRect.Y+boxRect.Height-48, 190, 34), "Salvar config.json", true, mouse) {
		action.SaveConfig = true
	}
	if drawOptionButton(font, rl.NewRectangle(boxRect.X+boxRect.Width-144, boxRect.Y+boxRect.Height-48, 120, 34), "Fechar (Esc)", false, mouse) {
		action.Close = true
	}
}

func drawOptionButton(font rl.Font, rect rl.Rectangle, label string, active bool, mouse rl.Vector2) bool {
	hovered := rl.CheckCollisionPointRec(mouse, rect)
	return DrawButton(font, rect, label, active, hovered)
}
