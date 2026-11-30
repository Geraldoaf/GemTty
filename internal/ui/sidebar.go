package ui

import (
	"fmt"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	sidebarListTopY         = float32(78)
	sidebarFooterHeight     = float32(54)
	sidebarItemHeight       = float32(32)
	sidebarItemSpacing      = float32(38)
	sidebarGroupHeaderH     = float32(30)
	sidebarChildItemHeight  = float32(30)
	sidebarChildItemSpacing = float32(34)
	sidebarNewBtnHeight     = float32(30)
	doubleClickWindow       = 380 * time.Millisecond
)

type Sidebar struct {
	IsOpen           bool
	IsPinned         bool
	CurrentWidth     float32
	TargetWidth      float32
	AnimSpeed        float32
	collapsedGroups  map[string]bool
	scrollOffset     float32
	lastGroupClickAt time.Time
	lastGroupClickID string
}

func NewSidebar() *Sidebar {
	return &Sidebar{
		IsOpen:          true,
		IsPinned:        false,
		CurrentWidth:    200,
		TargetWidth:     200,
		AnimSpeed:       16.0,
		collapsedGroups: make(map[string]bool),
	}
}

func (sidebar *Sidebar) TerminalBounds(screenWidth, screenHeight float32) rl.Rectangle {
	return rl.NewRectangle(sidebar.CurrentWidth, 0, screenWidth-sidebar.CurrentWidth, screenHeight)
}

func (sidebar *Sidebar) GridBounds(screenWidth, screenHeight float32) rl.Rectangle {
	return rl.NewRectangle(sidebar.TargetWidth, 0, screenWidth-sidebar.TargetWidth, screenHeight)
}

func (sidebar *Sidebar) TogglePin() {
	sidebar.IsPinned = !sidebar.IsPinned
	if sidebar.IsPinned {
		sidebar.IsOpen = true
		sidebar.TargetWidth = 200
	}
}

func (sidebar *Sidebar) Update() bool {
	prevOpen, prevPinned := sidebar.IsOpen, sidebar.IsPinned
	mouse := rl.GetMousePosition()

	toggleBtn := rl.NewRectangle(8, 10, 32, 32)
	if sidebar.CurrentWidth > 30 && rl.IsMouseButtonPressed(rl.MouseLeftButton) && rl.CheckCollisionPointRec(mouse, toggleBtn) {
		sidebar.TogglePin()
	}
	sidebar.IsOpen = sidebar.IsPinned || (mouse.X >= 0 && mouse.X <= 8) || (sidebar.IsOpen && mouse.X <= sidebar.CurrentWidth+15)
	if sidebar.IsOpen {
		sidebar.TargetWidth = 200
	} else {
		sidebar.TargetWidth = 0
	}
	widthDiff := sidebar.TargetWidth - sidebar.CurrentWidth
	if widthDiff > -0.5 && widthDiff < 0.5 {
		sidebar.CurrentWidth = sidebar.TargetWidth
	} else {
		sidebar.CurrentWidth += widthDiff * sidebar.AnimSpeed * rl.GetFrameTime()
	}

	return sidebar.IsOpen != prevOpen || sidebar.IsPinned != prevPinned
}

func (sidebar *Sidebar) Draw(font rl.Font, state DrawState) UIAction {
	var action UIAction

	screenHeight := float32(rl.GetScreenHeight())

	// Se estiver totalmente fechada, desenha apenas uma linha sutil na borda esquerda como dica visual
	if sidebar.CurrentWidth < 1 {
		rl.DrawRectangle(0, 0, 2, int32(screenHeight), rl.NewColor(97, 175, 239, 90))
		return action
	}

	mouse := rl.GetMousePosition()
	bgAlpha := calcBgAlpha(state.Opacity)
	entries := buildSessionEntries(state.Items, state.ActivePaneID, state.TiledGroups)
	pruneCollapsedGroups(sidebar.collapsedGroups, entries)

	maxListBottom := screenHeight - sidebarFooterHeight
	contentHeight := sidebar.calcListContentHeight(entries) + sidebarNewBtnHeight + 12
	sidebar.updateScrollOffset(mouse, maxListBottom, contentHeight)

	// Corta tudo que ultrapassar sidebar.CurrentWidth durante a animação de abrir/fechar
	rl.BeginScissorMode(0, 0, int32(sidebar.CurrentWidth), int32(screenHeight))
	sidebar.drawBackground(screenHeight, bgAlpha)
	sidebar.drawHeader(font, mouse, bgAlpha)
	sidebar.drawSettingsButton(font, screenHeight, mouse, bgAlpha, &action)
	rl.EndScissorMode()

	if maxListBottom > sidebarListTopY {
		rl.BeginScissorMode(0, int32(sidebarListTopY), int32(sidebar.CurrentWidth), int32(maxListBottom-sidebarListTopY))
		listMouse := mouse
		if mouse.Y < sidebarListTopY || mouse.Y > maxListBottom || mouse.X > sidebar.CurrentWidth {
			listMouse = rl.NewVector2(-1000, -1000)
		}
		nextY := sidebar.drawSessionList(font, entries, state, listMouse, bgAlpha, &action)
		sidebar.drawActionButtons(font, nextY, listMouse, bgAlpha, &action)
		rl.EndScissorMode()
	}

	return action
}

func calcBgAlpha(opacity float32) uint8 {
	bgAlpha := uint8(float32(235) * opacity)
	if bgAlpha < 50 {
		return 50
	}
	return bgAlpha
}

func (sidebar *Sidebar) calcListContentHeight(entries []SessionEntry) float32 {
	totalHeight := float32(0)
	for _, entry := range entries {
		if entry.IsGroup {
			totalHeight += sidebarGroupHeaderH + 4
			if !sidebar.collapsedGroups[entry.Group.Key] {
				totalHeight += float32(len(entry.Group.MemberPos))*sidebarChildItemSpacing + 4
			}
		} else {
			totalHeight += sidebarItemSpacing
		}
	}
	return totalHeight
}

func (sidebar *Sidebar) updateScrollOffset(mouse rl.Vector2, maxListBottom, contentHeight float32) {
	visibleHeight := maxListBottom - sidebarListTopY
	maxScroll := contentHeight - visibleHeight
	if maxScroll < 0 {
		maxScroll = 0
	}
	if mouse.X >= 0 && mouse.X <= sidebar.CurrentWidth && mouse.Y >= sidebarListTopY && mouse.Y <= maxListBottom {
		wheel := rl.GetMouseWheelMove()
		if wheel != 0 {
			sidebar.scrollOffset -= wheel * 28
		}
	}
	if sidebar.scrollOffset < 0 {
		sidebar.scrollOffset = 0
	}
	if sidebar.scrollOffset > maxScroll {
		sidebar.scrollOffset = maxScroll
	}
}

func (sidebar *Sidebar) drawBackground(screenHeight float32, bgAlpha uint8) {
	rl.DrawRectangle(0, 0, int32(sidebar.CurrentWidth), int32(screenHeight), rl.NewColor(20, 22, 28, bgAlpha))
	rl.DrawLineEx(rl.NewVector2(sidebar.CurrentWidth, 0), rl.NewVector2(sidebar.CurrentWidth, screenHeight), 1, rl.NewColor(45, 50, 65, bgAlpha))
}

func (sidebar *Sidebar) drawHeader(font rl.Font, mouse rl.Vector2, bgAlpha uint8) {
	// Botão de Pino (Travar / Auto-ocultar)
	toggleBtn := rl.NewRectangle(8, 10, 32, 32)
	btnHover := rl.CheckCollisionPointRec(mouse, toggleBtn)

	btnColor := rl.NewColor(35, 40, 52, bgAlpha)
	if btnHover || sidebar.IsPinned {
		btnColor = rl.NewColor(55, 62, 80, bgAlpha)
	}
	rl.DrawRectangleRounded(toggleBtn, 0.25, 6, btnColor)

	btnIcon := ">>" // Destravado (auto-hide ativo)
	if sidebar.IsPinned {
		btnIcon = "<<" // Travado aberto
	}
	rl.DrawTextEx(font, btnIcon, rl.NewVector2(14, 17), 16, 0, rl.RayWhite)

	rl.DrawTextEx(font, "GEMTTY", rl.NewVector2(50, 18), 16, 0, rl.NewColor(120, 180, 255, 255))
	rl.DrawTextEx(font, "GRUPOS & JANELAS", rl.NewVector2(14, 56), 12, 0, rl.Gray)
}

func (sidebar *Sidebar) drawSessionList(
	font rl.Font,
	entries []SessionEntry,
	state DrawState,
	mouse rl.Vector2,
	bgAlpha uint8,
	action *UIAction,
) float32 {
	nextY := sidebarListTopY - sidebar.scrollOffset
	totalSessions := len(state.Items)

	for _, entry := range entries {
		if entry.IsGroup {
			nextY = sidebar.drawSessionGroup(font, entry.Group, state, totalSessions, nextY, mouse, bgAlpha, action)
			continue
		}
		itemRect := rl.NewRectangle(10, nextY, 180, sidebarItemHeight)
		sidebar.drawSessionItem(font, entry.Item, state.ActivePaneID, totalSessions, itemRect, 15, mouse, bgAlpha, action)
		nextY += sidebarItemSpacing
	}
	return nextY
}

func (sidebar *Sidebar) drawSessionGroup(
	font rl.Font,
	group SessionGroup,
	state DrawState,
	totalSessions int,
	posY float32,
	mouse rl.Vector2,
	bgAlpha uint8,
	action *UIAction,
) float32 {
	collapsed := sidebar.collapsedGroups[group.Key]
	headerRect := rl.NewRectangle(10, posY, 180, sidebarGroupHeaderH)
	hovered := rl.CheckCollisionPointRec(mouse, headerRect)

	headerBg := rl.NewColor(28, 32, 42, bgAlpha)
	if collapsed && group.HasActive {
		headerBg = rl.NewColor(42, 50, 68, bgAlpha)
	} else if hovered {
		headerBg = rl.NewColor(38, 43, 56, bgAlpha)
	}

	rl.DrawRectangleRounded(headerRect, 0.2, 4, headerBg)
	rl.DrawRectangle(int32(headerRect.X), int32(headerRect.Y+4), 3, int32(headerRect.Height-8), group.Color)

	if state.RenamingGroupKey == group.Key {
		editRect := rl.NewRectangle(headerRect.X+8, headerRect.Y+4, headerRect.Width-14, headerRect.Height-8)
		rl.DrawRectangleRounded(editRect, 0.2, 4, rl.NewColor(20, 24, 34, 255))
		rl.DrawRectangleRoundedLinesEx(editRect, 0.2, 4, 1, rl.NewColor(97, 175, 239, 230))
		editText := truncateLabel(state.RenameBuffer+"|", 16)
		rl.DrawTextEx(font, editText, rl.NewVector2(editRect.X+6, editRect.Y+4), 13, 0, rl.RayWhite)
	} else {
		tileBtnRect := rl.NewRectangle(headerRect.X+headerRect.Width-44, headerRect.Y+5, 19, 20)
		addBtnRect := rl.NewRectangle(headerRect.X+headerRect.Width-22, headerRect.Y+5, 19, 20)
		tileHovered := rl.CheckCollisionPointRec(mouse, tileBtnRect)
		addHovered := rl.CheckCollisionPointRec(mouse, addBtnRect)

		arrowIcon := "v"
		if collapsed {
			arrowIcon = ">"
		}
		labelText := fmt.Sprintf("%s %s (%d)", arrowIcon, truncateLabel(group.Label, 10), len(group.MemberPos))
		textColor := rl.LightGray
		if group.HasActive {
			textColor = rl.RayWhite
		}
		rl.DrawTextEx(font, labelText, rl.NewVector2(headerRect.X+9, headerRect.Y+7), 13, 0, textColor)

		tileBg := rl.NewColor(36, 42, 54, bgAlpha)
		tileTextColor := rl.Gray
		if group.IsTiled {
			tileBg = rl.NewColor(48, 86, 132, 255)
			tileTextColor = rl.RayWhite
		} else if tileHovered {
			tileBg = rl.NewColor(50, 58, 74, bgAlpha)
			tileTextColor = rl.RayWhite
		}
		rl.DrawRectangleRounded(tileBtnRect, 0.25, 4, tileBg)
		rl.DrawTextEx(font, "T", rl.NewVector2(tileBtnRect.X+6, tileBtnRect.Y+3), 12, 0, tileTextColor)

		addBg := rl.NewColor(36, 42, 54, bgAlpha)
		addTextColor := rl.NewColor(152, 195, 121, 255)
		if addHovered {
			addBg = rl.NewColor(50, 58, 74, bgAlpha)
		}
		rl.DrawRectangleRounded(addBtnRect, 0.25, 4, addBg)
		rl.DrawTextEx(font, "+", rl.NewVector2(addBtnRect.X+5, addBtnRect.Y+2), 14, 0, addTextColor)

		if rl.IsMouseButtonPressed(rl.MouseLeftButton) {
			if tileHovered {
				action.ToggleTileGroup = group.Key
			} else if addHovered {
				action.NewSessionGroup = group.Key
				sidebar.collapsedGroups[group.Key] = false
			} else if hovered {
				now := time.Now()
				if group.IsCustom && sidebar.lastGroupClickID == group.Key && now.Sub(sidebar.lastGroupClickAt) <= doubleClickWindow {
					action.StartRenameKey = group.Key
					sidebar.lastGroupClickID = ""
				} else {
					sidebar.collapsedGroups[group.Key] = !collapsed
					sidebar.lastGroupClickAt = now
					sidebar.lastGroupClickID = group.Key
				}
			}
		}
	}

	nextY := posY + sidebarGroupHeaderH + 4
	if collapsed {
		return nextY
	}

	childrenHeight := float32(len(group.MemberPos))*sidebarChildItemSpacing - 4
	guideColor := rl.NewColor(group.Color.R, group.Color.G, group.Color.B, 115)
	rl.DrawLineEx(rl.NewVector2(16, nextY), rl.NewVector2(16, nextY+childrenHeight), 1.5, guideColor)

	for _, memberPos := range group.MemberPos {
		childRect := rl.NewRectangle(22, nextY, 168, sidebarChildItemHeight)
		sidebar.drawSessionItem(font, state.Items[memberPos], state.ActivePaneID, totalSessions, childRect, 13, mouse, bgAlpha, action)
		nextY += sidebarChildItemSpacing
	}

	return nextY + 4
}

func (sidebar *Sidebar) drawSessionItem(
	font rl.Font,
	item SessionItem,
	activePaneID int,
	totalSessions int,
	itemRect rl.Rectangle,
	maxRunes int,
	mouse rl.Vector2,
	bgAlpha uint8,
	action *UIAction,
) {
	hovered := rl.CheckCollisionPointRec(mouse, itemRect)
	isActive := item.ID == activePaneID

	bgColor := rl.NewColor(35, 39, 50, bgAlpha)
	if isActive {
		bgColor = rl.NewColor(45, 52, 68, bgAlpha)
	} else if hovered {
		bgColor = rl.NewColor(40, 45, 58, bgAlpha)
	}

	rl.DrawRectangleRounded(itemRect, 0.2, 4, bgColor)
	if isActive {
		rl.DrawRectangle(int32(itemRect.X), int32(itemRect.Y+4), 3, int32(itemRect.Height-8), rl.NewColor(97, 175, 239, 255))
	}

	textColor := rl.LightGray
	if isActive {
		textColor = rl.RayWhite
	}

	dispTitle := truncateLabel(item.Title, maxRunes)
	rl.DrawTextEx(font, dispTitle, rl.NewVector2(itemRect.X+10, itemRect.Y+7), 14, 0, textColor)

	closeBtnRect := rl.NewRectangle(itemRect.X+itemRect.Width-24, itemRect.Y+5, 20, 20)
	closeHovered := rl.CheckCollisionPointRec(mouse, closeBtnRect)

	if totalSessions > 1 {
		closeColor := rl.Gray
		if closeHovered {
			closeColor = rl.NewColor(224, 108, 117, 255)
		}
		rl.DrawTextEx(font, "x", rl.NewVector2(closeBtnRect.X+5, closeBtnRect.Y+1), 14, 0, closeColor)
	}

	if rl.IsMouseButtonPressed(rl.MouseLeftButton) {
		if totalSessions > 1 && closeHovered {
			action.ClosePaneID = item.ID
		} else if hovered {
			action.SelectedPaneID = item.ID
		}
	}
}

func (sidebar *Sidebar) drawActionButtons(font rl.Font, posY float32, mouse rl.Vector2, bgAlpha uint8, action *UIAction) {
	sessionRect := rl.NewRectangle(10, posY+4, 87, sidebarNewBtnHeight)
	sessionHover := rl.CheckCollisionPointRec(mouse, sessionRect)
	sessionColor := rl.NewColor(30, 34, 44, bgAlpha)
	if sessionHover {
		sessionColor = rl.NewColor(45, 52, 68, bgAlpha)
	}
	rl.DrawRectangleRounded(sessionRect, 0.2, 4, sessionColor)
	rl.DrawTextEx(font, "+ Sessao", rl.NewVector2(sessionRect.X+9, sessionRect.Y+7), 13, 0, rl.NewColor(152, 195, 121, 255))
	if rl.IsMouseButtonPressed(rl.MouseLeftButton) && sessionHover {
		action.NewSession = true
	}

	groupRect := rl.NewRectangle(103, posY+4, 87, sidebarNewBtnHeight)
	groupHover := rl.CheckCollisionPointRec(mouse, groupRect)
	groupColor := rl.NewColor(30, 34, 44, bgAlpha)
	if groupHover {
		groupColor = rl.NewColor(45, 52, 68, bgAlpha)
	}
	rl.DrawRectangleRounded(groupRect, 0.2, 4, groupColor)
	rl.DrawTextEx(font, "+ Grupo", rl.NewVector2(groupRect.X+11, groupRect.Y+7), 13, 0, rl.NewColor(97, 175, 239, 255))
	if rl.IsMouseButtonPressed(rl.MouseLeftButton) && groupHover {
		action.NewCustomGroup = true
	}
}

func (sidebar *Sidebar) drawSettingsButton(font rl.Font, screenHeight float32, mouse rl.Vector2, bgAlpha uint8, action *UIAction) {
	settingsRect := rl.NewRectangle(10, screenHeight-44, 180, 32)
	hovered := rl.CheckCollisionPointRec(mouse, settingsRect)

	bgColor := rl.NewColor(30, 34, 44, bgAlpha)
	if hovered {
		bgColor = rl.NewColor(45, 52, 68, bgAlpha)
	}
	rl.DrawRectangleRounded(settingsRect, 0.2, 4, bgColor)
	rl.DrawTextEx(font, "* Configuracoes", rl.NewVector2(settingsRect.X+10, settingsRect.Y+8), 14, 0, rl.LightGray)

	if rl.IsMouseButtonPressed(rl.MouseLeftButton) && hovered {
		action.OpenSettings = true
	}
}
