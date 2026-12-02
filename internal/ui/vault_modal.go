package ui

import (
	"fmt"
	"gemtty/internal/vault"
	"strings"
	"unicode/utf8"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type VaultModal struct {
	Open         bool
	Adding       bool
	Busy         bool
	MasterInput  string
	NameInput    string
	SecretInput  string
	FocusField   int // 0 = name, 1 = secret
	SelectedIdx  int
	ErrorMsg     string
}

type VaultAction struct {
	UnlockMaster string
	SaveEntry    *vault.Entry
	DeleteName   string
	FillEntry    *vault.Entry
	LockVault    bool
	Close        bool
}

func NewVaultModal() *VaultModal {
	return &VaultModal{}
}

func (m *VaultModal) Toggle() {
	m.Open = !m.Open
	m.ErrorMsg = ""
	m.Adding = false
	m.MasterInput = ""
	m.NameInput = ""
	m.SecretInput = ""
}

func popLastRune(s string) string {
	if len(s) == 0 {
		return s
	}
	_, size := utf8.DecodeLastRuneInString(s)
	return s[:len(s)-size]
}

func readTypedChars(target *string) {
	for key := rl.GetCharPressed(); key > 0; key = rl.GetCharPressed() {
		if key >= 32 {
			*target += string(key)
		}
	}
}

func (m *VaultModal) HandleInput(unlocked bool, entries []vault.Entry) VaultAction {
	var act VaultAction
	if !m.Open {
		return act
	}

	if rl.IsKeyPressed(rl.KeyEscape) {
		if m.Adding {
			m.Adding = false
			m.NameInput = ""
			m.SecretInput = ""
			m.ErrorMsg = ""
			return act
		}
		m.Open = false
		m.MasterInput = ""
		m.ErrorMsg = ""
		act.Close = true
		return act
	}

	if !unlocked {
		if m.Busy {
			return act
		}
		readTypedChars(&m.MasterInput)
		if rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace) {
			m.MasterInput = popLastRune(m.MasterInput)
		}
		if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
			act.UnlockMaster = m.MasterInput
			m.MasterInput = ""
		}
		return act
	}

	if m.Adding {
		if rl.IsKeyPressed(rl.KeyTab) {
			m.FocusField = (m.FocusField + 1) % 2
		}
		if m.FocusField == 0 {
			readTypedChars(&m.NameInput)
			if rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace) {
				m.NameInput = popLastRune(m.NameInput)
			}
		} else {
			readTypedChars(&m.SecretInput)
			if rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace) {
				m.SecretInput = popLastRune(m.SecretInput)
			}
		}
		if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
			name := strings.TrimSpace(m.NameInput)
			if name != "" && m.SecretInput != "" {
				act.SaveEntry = &vault.Entry{
					Name:      name,
					Secret:    m.SecretInput,
					SendEnter: true,
				}
				m.Adding = false
				m.NameInput = ""
				m.SecretInput = ""
			} else {
				m.ErrorMsg = "Preencha nome e senha"
			}
		}
		return act
	}

	if len(entries) > 0 {
		if rl.IsKeyPressed(rl.KeyDown) {
			m.SelectedIdx = (m.SelectedIdx + 1) % len(entries)
		}
		if rl.IsKeyPressed(rl.KeyUp) {
			m.SelectedIdx = (m.SelectedIdx - 1 + len(entries)) % len(entries)
		}
		if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
			idx := m.SelectedIdx
			if idx >= 0 && idx < len(entries) {
				e := entries[idx]
				act.FillEntry = &e
				return act
			}
		}
		if rl.IsKeyPressed(rl.KeyDelete) {
			idx := m.SelectedIdx
			if idx >= 0 && idx < len(entries) {
				act.DeleteName = entries[idx].Name
				if m.SelectedIdx > 0 && m.SelectedIdx >= len(entries)-1 {
					m.SelectedIdx--
				}
				return act
			}
		}
	}

	if rl.IsKeyPressed(rl.KeyN) || rl.IsKeyPressed(rl.KeyEqual) || rl.IsKeyPressed(rl.KeyKpAdd) {
		m.Adding = true
		m.FocusField = 0
		m.ErrorMsg = ""
	}

	return act
}

func drawInputCaret(font rl.Font, text string, textX, textY, fontSize float32) {
	if int(rl.GetTime()*1000/500)%2 != 0 {
		return
	}
	caretX := textX
	if text != "" {
		sz := rl.MeasureTextEx(font, text, fontSize, 0)
		caretX += sz.X + 1
	}
	rl.DrawRectangle(int32(caretX), int32(textY), 2, int32(fontSize)+2, rl.NewColor(97, 175, 239, 255))
}

func (m *VaultModal) Draw(font rl.Font, exists, unlocked bool, entries []vault.Entry) VaultAction {
	var act VaultAction
	if !m.Open {
		return act
	}

	winW := float32(rl.GetScreenWidth())
	winH := float32(rl.GetScreenHeight())
	rl.DrawRectangle(0, 0, int32(winW), int32(winH), rl.NewColor(8, 10, 14, 165))

	modalW := float32(430)
	modalH := float32(280)
	x := (winW - modalW) / 2
	y := (winH - modalH) / 2
	panel := rl.NewRectangle(x, y, modalW, modalH)

	rl.DrawRectangleRounded(panel, 0.08, 8, rl.NewColor(26, 30, 40, 255))
	rl.DrawRectangleRoundedLinesEx(panel, 0.08, 8, 1.5, rl.NewColor(97, 175, 239, 255))

	if !unlocked {
		title := "Desbloquear Cofre de Senhas"
		if !exists {
			title = "Criar Cofre de Senhas (Mestra)"
		}
		rl.DrawTextEx(font, title, rl.NewVector2(x+20, y+18), 18, 0, rl.RayWhite)
		rl.DrawTextEx(font, "Senha mestra:", rl.NewVector2(x+20, y+68), 14, 0, rl.NewColor(171, 178, 191, 255))

		inputBox := rl.NewRectangle(x+20, y+92, modalW-40, 34)
		rl.DrawRectangleRounded(inputBox, 0.2, 4, rl.NewColor(18, 20, 26, 255))
		rl.DrawRectangleRoundedLinesEx(inputBox, 0.2, 4, 2, rl.NewColor(97, 175, 239, 255))
		masked := strings.Repeat("*", len([]rune(m.MasterInput)))
		if masked == "" && !m.Busy {
			rl.DrawTextEx(font, "Digite a senha mestra...", rl.NewVector2(x+30, y+101), 15, 0, rl.NewColor(105, 112, 128, 255))
		} else {
			rl.DrawTextEx(font, masked, rl.NewVector2(x+30, y+101), 16, 0, rl.RayWhite)
		}
		if !m.Busy {
			drawInputCaret(font, masked, x+30, y+100, 16)
		}

		if m.Busy {
			rl.DrawTextEx(font, "Desbloqueando...", rl.NewVector2(x+20, y+138), 14, 0, rl.NewColor(97, 175, 239, 255))
		} else if m.ErrorMsg != "" {
			rl.DrawTextEx(font, m.ErrorMsg, rl.NewVector2(x+20, y+138), 14, 0, rl.NewColor(224, 108, 117, 255))
		}
		rl.DrawTextEx(font, "Enter: confirmar  |  Esc: fechar", rl.NewVector2(x+20, y+modalH-32), 13, 0, rl.NewColor(130, 138, 155, 255))
		return act
	}

	if m.Adding {
		rl.DrawTextEx(font, "Novo Perfil de Senha", rl.NewVector2(x+20, y+18), 18, 0, rl.RayWhite)

		rl.DrawTextEx(font, "Nome (ex: sudo local):", rl.NewVector2(x+20, y+56), 14, 0, rl.NewColor(171, 178, 191, 255))
		box1 := rl.NewRectangle(x+20, y+78, modalW-40, 32)
		b1Col := rl.NewColor(65, 72, 90, 255)
		b1Thick := float32(1)
		if m.FocusField == 0 {
			b1Col = rl.NewColor(97, 175, 239, 255)
			b1Thick = 2
		}
		rl.DrawRectangleRounded(box1, 0.2, 4, rl.NewColor(18, 20, 26, 255))
		rl.DrawRectangleRoundedLinesEx(box1, 0.2, 4, b1Thick, b1Col)
		rl.DrawTextEx(font, m.NameInput, rl.NewVector2(x+30, y+86), 15, 0, rl.RayWhite)
		if m.FocusField == 0 {
			drawInputCaret(font, m.NameInput, x+30, y+85, 15)
		}

		rl.DrawTextEx(font, "Senha:", rl.NewVector2(x+20, y+124), 14, 0, rl.NewColor(171, 178, 191, 255))
		box2 := rl.NewRectangle(x+20, y+146, modalW-40, 32)
		b2Col := rl.NewColor(65, 72, 90, 255)
		b2Thick := float32(1)
		if m.FocusField == 1 {
			b2Col = rl.NewColor(97, 175, 239, 255)
			b2Thick = 2
		}
		rl.DrawRectangleRounded(box2, 0.2, 4, rl.NewColor(18, 20, 26, 255))
		rl.DrawRectangleRoundedLinesEx(box2, 0.2, 4, b2Thick, b2Col)
		masked := strings.Repeat("*", len([]rune(m.SecretInput)))
		rl.DrawTextEx(font, masked, rl.NewVector2(x+30, y+154), 15, 0, rl.RayWhite)
		if m.FocusField == 1 {
			drawInputCaret(font, masked, x+30, y+153, 15)
		}

		if m.ErrorMsg != "" {
			rl.DrawTextEx(font, m.ErrorMsg, rl.NewVector2(x+20, y+190), 14, 0, rl.NewColor(224, 108, 117, 255))
		}
		rl.DrawTextEx(font, "Tab: alternar  |  Enter: salvar  |  Esc: voltar", rl.NewVector2(x+20, y+modalH-32), 13, 0, rl.NewColor(130, 138, 155, 255))
		return act
	}

	rl.DrawTextEx(font, fmt.Sprintf("Cofre de Senhas (%d)", len(entries)), rl.NewVector2(x+20, y+18), 18, 0, rl.RayWhite)

	mouse := rl.GetMousePosition()
	addBtn := rl.NewRectangle(x+modalW-165, y+16, 65, 24)
	lockBtn := rl.NewRectangle(x+modalW-90, y+16, 70, 24)
	rl.DrawRectangleRounded(addBtn, 0.3, 4, rl.NewColor(62, 135, 95, 220))
	rl.DrawTextEx(font, "+ Novo", rl.NewVector2(addBtn.X+9, addBtn.Y+5), 13, 0, rl.RayWhite)
	rl.DrawRectangleRounded(lockBtn, 0.3, 4, rl.NewColor(80, 88, 105, 220))
	rl.DrawTextEx(font, "Trancar", rl.NewVector2(lockBtn.X+10, lockBtn.Y+5), 13, 0, rl.RayWhite)

	if rl.IsMouseButtonPressed(rl.MouseLeftButton) {
		if rl.CheckCollisionPointRec(mouse, addBtn) {
			m.Adding = true
			m.FocusField = 0
			return act
		}
		if rl.CheckCollisionPointRec(mouse, lockBtn) {
			act.LockVault = true
			return act
		}
	}

	if len(entries) == 0 {
		rl.DrawTextEx(font, "Nenhum perfil salvo. Pressione N ou + Novo.", rl.NewVector2(x+20, y+70), 14, 0, rl.NewColor(150, 158, 175, 255))
	} else {
		rowY := y + 58
		for idx, e := range entries {
			if rowY+30 > y+modalH-40 {
				break
			}
			rowRect := rl.NewRectangle(x+20, rowY, modalW-40, 28)
			bg := rl.NewColor(34, 39, 50, 200)
			if idx == m.SelectedIdx {
				bg = rl.NewColor(97, 175, 239, 95)
			}
			rl.DrawRectangleRounded(rowRect, 0.2, 4, bg)
			rl.DrawTextEx(font, e.Name, rl.NewVector2(rowRect.X+10, rowRect.Y+6), 15, 0, rl.RayWhite)
			if rl.IsMouseButtonPressed(rl.MouseLeftButton) && rl.CheckCollisionPointRec(mouse, rowRect) {
				entryCopy := e
				act.FillEntry = &entryCopy
				return act
			}
			rowY += 34
		}
	}

	rl.DrawTextEx(font, "Enter: preencher  |  N: novo  |  Del: remover  |  Esc: fechar", rl.NewVector2(x+20, y+modalH-30), 12, 0, rl.NewColor(130, 138, 155, 255))
	return act
}
