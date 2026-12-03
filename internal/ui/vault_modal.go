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

func (m *VaultModal) Draw(font rl.Font, exists, unlocked bool, entries []vault.Entry) VaultAction {
	var act VaultAction
	if !m.Open {
		return act
	}

	winW := float32(rl.GetScreenWidth())
	winH := float32(rl.GetScreenHeight())
	rl.DrawRectangle(0, 0, int32(winW), int32(winH), rl.NewColor(10, 10, 16, 160))

	modalW := float32(450)
	modalH := float32(300)
	x := (winW - modalW) / 2
	y := (winH - modalH) / 2
	panel := rl.NewRectangle(x, y, modalW, modalH)
	DrawCard(panel, 0.08)

	pad := float32(24)
	mouse := rl.GetMousePosition()

	if !unlocked {
		title := "Desbloquear Cofre"
		if !exists {
			title = "Criar Cofre de Senhas"
		}
		rl.DrawTextEx(font, title, rl.NewVector2(x+pad, y+22), 19, 0, Theme.TextPrimary)
		rl.DrawTextEx(font, "Senha mestra", rl.NewVector2(x+pad, y+68), 13, 0, Theme.TextMuted)

		inputBox := rl.NewRectangle(x+pad, y+90, modalW-pad*2, 38)
		DrawInputBox(font, inputBox, m.MasterInput, "Digite a senha mestra...", !m.Busy, true)

		if m.Busy {
			rl.DrawTextEx(font, "Desbloqueando...", rl.NewVector2(x+pad, y+140), 13, 0, Theme.Accent)
		} else if m.ErrorMsg != "" {
			rl.DrawTextEx(font, m.ErrorMsg, rl.NewVector2(x+pad, y+140), 13, 0, Theme.Danger)
		}

		kx := DrawKeycap(font, x+pad, y+modalH-36, "Enter", "confirmar")
		DrawKeycap(font, kx, y+modalH-36, "Esc", "fechar")
		return act
	}

	if m.Adding {
		rl.DrawTextEx(font, "Novo Perfil de Senha", rl.NewVector2(x+pad, y+22), 19, 0, Theme.TextPrimary)

		rl.DrawTextEx(font, "Nome (ex: sudo local)", rl.NewVector2(x+pad, y+58), 13, 0, Theme.TextMuted)
		box1 := rl.NewRectangle(x+pad, y+78, modalW-pad*2, 36)
		DrawInputBox(font, box1, m.NameInput, "Nome do perfil...", m.FocusField == 0, false)

		rl.DrawTextEx(font, "Senha", rl.NewVector2(x+pad, y+126), 13, 0, Theme.TextMuted)
		box2 := rl.NewRectangle(x+pad, y+146, modalW-pad*2, 36)
		DrawInputBox(font, box2, m.SecretInput, "Senha...", m.FocusField == 1, true)

		if m.ErrorMsg != "" {
			rl.DrawTextEx(font, m.ErrorMsg, rl.NewVector2(x+pad, y+192), 13, 0, Theme.Danger)
		}

		kx := DrawKeycap(font, x+pad, y+modalH-36, "Tab", "alternar")
		kx = DrawKeycap(font, kx, y+modalH-36, "Enter", "salvar")
		DrawKeycap(font, kx, y+modalH-36, "Esc", "voltar")
		return act
	}

	rl.DrawTextEx(font, fmt.Sprintf("Cofre de Senhas (%d)", len(entries)), rl.NewVector2(x+pad, y+22), 19, 0, Theme.TextPrimary)

	addBtn := rl.NewRectangle(x+modalW-pad-152, y+19, 72, 26)
	lockBtn := rl.NewRectangle(x+modalW-pad-72, y+19, 72, 26)
	if DrawButton(font, addBtn, "+ Novo", true, rl.CheckCollisionPointRec(mouse, addBtn)) {
		m.Adding = true
		m.FocusField = 0
		return act
	}
	if DrawButton(font, lockBtn, "Trancar", false, rl.CheckCollisionPointRec(mouse, lockBtn)) {
		act.LockVault = true
		return act
	}

	if len(entries) == 0 {
		rl.DrawTextEx(font, "Nenhum perfil salvo. Pressione N ou + Novo.", rl.NewVector2(x+pad, y+74), 14, 0, Theme.TextMuted)
	} else {
		rowY := y + 62
		for idx, e := range entries {
			if rowY+34 > y+modalH-46 {
				break
			}
			rowRect := rl.NewRectangle(x+pad, rowY, modalW-pad*2, 32)
			hovered := rl.CheckCollisionPointRec(mouse, rowRect)
			bg := Theme.Surface1
			if idx == m.SelectedIdx {
				bg = Theme.AccentSoft
			} else if hovered {
				bg = Theme.Surface2
			}
			rl.DrawRectangleRounded(rowRect, 0.24, 8, bg)
			if idx == m.SelectedIdx {
				ind := rl.NewRectangle(rowRect.X+4, rowRect.Y+6, 3, rowRect.Height-12)
				rl.DrawRectangleRounded(ind, 0.5, 4, Theme.Accent)
			}
			rl.DrawTextEx(font, e.Name, rl.NewVector2(rowRect.X+14, rowRect.Y+8), 15, 0, Theme.TextPrimary)
			if hovered && rl.IsMouseButtonPressed(rl.MouseLeftButton) {
				entryCopy := e
				act.FillEntry = &entryCopy
				return act
			}
			rowY += 38
		}
	}

	kx := DrawKeycap(font, x+pad, y+modalH-36, "Enter", "preencher")
	kx = DrawKeycap(font, kx, y+modalH-36, "N", "novo")
	kx = DrawKeycap(font, kx, y+modalH-36, "Del", "remover")
	DrawKeycap(font, kx, y+modalH-36, "Esc", "fechar")
	return act
}
