package ui

import (
	"math"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	sidebarWidth            = float32(220)
	sidebarPadX             = float32(12)
	sidebarListTopY         = float32(82)
	sidebarFooterHeight     = float32(52)
	sidebarItemHeight       = float32(34)
	sidebarItemSpacing      = float32(39)
	sidebarGroupHeaderH     = float32(32)
	sidebarChildItemHeight  = float32(32)
	sidebarChildItemSpacing = float32(36)
	sidebarNewBtnHeight     = float32(32)
	doubleClickWindow       = 380 * time.Millisecond
)

// SidebarState controla como a sidebar se comporta em relação ao mouse.
type SidebarState int

const (
	// SidebarAutoHide fica fechada e abre ao aproximar o mouse da borda esquerda.
	SidebarAutoHide SidebarState = iota
	// SidebarPinned fica sempre aberta, independente do mouse.
	SidebarPinned
	// SidebarClosed fica sempre fechada e ignora o mouse.
	SidebarClosed
)

func (state SidebarState) Label() string {
	switch state {
	case SidebarPinned:
		return "Sidebar fixa aberta"
	case SidebarClosed:
		return "Sidebar fechada"
	default:
		return "Sidebar automática (abre ao aproximar o mouse)"
	}
}

type Sidebar struct {
	State            SidebarState
	IsOpen           bool
	CurrentWidth     float32
	TargetWidth      float32
	AnimSpeed        float32
	collapsedGroups  map[string]bool
	scrollOffset     float32
	lastGroupClickAt time.Time
	lastGroupClickID string
	draggingPaneID   int
	dragStartPos     rl.Vector2
	dragActive       bool
	dragTitle        string
	dropTargetGroup  string
}

func NewSidebar() *Sidebar {
	return &Sidebar{
		State:           SidebarAutoHide,
		IsOpen:          true,
		CurrentWidth:    sidebarWidth,
		TargetWidth:     sidebarWidth,
		AnimSpeed:       16.0,
		collapsedGroups: make(map[string]bool),
	}
}

func (sidebar *Sidebar) IsPinned() bool {
	return sidebar.State == SidebarPinned
}

func (sidebar *Sidebar) IsClosedFixed() bool {
	return sidebar.State == SidebarClosed
}

func (sidebar *Sidebar) TerminalBounds(screenWidth, screenHeight float32) rl.Rectangle {
	if !sidebar.IsPinned() {
		return rl.NewRectangle(sidebar.CurrentWidth, 0, screenWidth-sidebar.CurrentWidth, screenHeight)
	}
	left := sidebar.CurrentWidth + 4
	return rl.NewRectangle(left, 8, screenWidth-left-8, screenHeight-16)
}

func (sidebar *Sidebar) GridBounds(screenWidth, screenHeight float32) rl.Rectangle {
	if !sidebar.IsPinned() {
		return rl.NewRectangle(sidebar.TargetWidth, 0, screenWidth-sidebar.TargetWidth, screenHeight)
	}
	left := sidebar.TargetWidth + 4
	return rl.NewRectangle(left, 8, screenWidth-left-8, screenHeight-16)
}

// TogglePin mantém o botão interno da sidebar: fixa aberta ou volta ao
// comportamento automático.
func (sidebar *Sidebar) TogglePin() {
	if sidebar.State == SidebarPinned {
		sidebar.State = SidebarAutoHide
		return
	}
	sidebar.State = SidebarPinned
	sidebar.IsOpen = true
	sidebar.TargetWidth = sidebarWidth
}

// CycleState alterna entre automática, fixa aberta e fechada fixa.
func (sidebar *Sidebar) CycleState() SidebarState {
	switch sidebar.State {
	case SidebarPinned:
		sidebar.State = SidebarClosed
		sidebar.IsOpen = false
		sidebar.TargetWidth = 0
	case SidebarClosed:
		sidebar.State = SidebarAutoHide
	default:
		sidebar.State = SidebarPinned
		sidebar.IsOpen = true
		sidebar.TargetWidth = sidebarWidth
	}
	return sidebar.State
}

func (sidebar *Sidebar) Update() bool {
	prevOpen, prevPinned, prevState := sidebar.IsOpen, sidebar.IsPinned(), sidebar.State
	mouse := rl.GetMousePosition()

	toggleBtn := rl.NewRectangle(sidebarPadX, 14, 30, 30)
	if sidebar.CurrentWidth > 30 && rl.IsMouseButtonPressed(rl.MouseLeftButton) && rl.CheckCollisionPointRec(mouse, toggleBtn) {
		sidebar.TogglePin()
	}

	switch sidebar.State {
	case SidebarPinned:
		sidebar.IsOpen = true
	case SidebarClosed:
		sidebar.IsOpen = false
	default:
		sidebar.IsOpen = (mouse.X >= 0 && mouse.X <= 8) || (sidebar.IsOpen && mouse.X <= sidebar.CurrentWidth+15)
	}

	if sidebar.IsOpen {
		sidebar.TargetWidth = sidebarWidth
	} else {
		sidebar.TargetWidth = 0
	}
	widthDiff := sidebar.TargetWidth - sidebar.CurrentWidth
	if widthDiff > -0.5 && widthDiff < 0.5 {
		sidebar.CurrentWidth = sidebar.TargetWidth
	} else {
		sidebar.CurrentWidth += widthDiff * sidebar.AnimSpeed * rl.GetFrameTime()
	}

	return sidebar.IsOpen != prevOpen || sidebar.IsPinned() != prevPinned || sidebar.State != prevState
}

func (sidebar *Sidebar) Draw(font rl.Font, state DrawState) UIAction {
	var action UIAction

	screenHeight := float32(rl.GetScreenHeight())

	bgAlpha := calcBgAlpha(state.Opacity)

	// No modo automático, uma linha sutil indica que a sidebar abre pela borda.
	// No modo fechado fixo não há dica, pois o mouse é ignorado.
	if sidebar.CurrentWidth < 1 {
		if !sidebar.IsClosedFixed() {
			rl.DrawRectangle(0, 0, 2, int32(screenHeight), rl.NewColor(Theme.Accent.R, Theme.Accent.G, Theme.Accent.B, 90))
		}
		return action
	}
	sidebar.drawBackground(screenHeight, bgAlpha)

	mouse := rl.GetMousePosition()
	entries := buildSessionEntries(state.Items, state.ActivePaneID, state.TiledGroups)
	pruneCollapsedGroups(sidebar.collapsedGroups, entries)

	if sidebar.draggingPaneID != 0 {
		if rl.IsMouseButtonDown(rl.MouseLeftButton) {
			dx := mouse.X - sidebar.dragStartPos.X
			dy := mouse.Y - sidebar.dragStartPos.Y
			if !sidebar.dragActive && (dx*dx+dy*dy) > 25 {
				sidebar.dragActive = true
			}
		} else {
			if sidebar.dragActive && mouse.X <= sidebar.CurrentWidth {
				target := sidebar.dropTargetGroup
				if target == "" {
					target = "__ungroup__"
				}
				action.MovePaneID = sidebar.draggingPaneID
				action.MoveToGroupKey = target
			}
			sidebar.draggingPaneID = 0
			sidebar.dragActive = false
			sidebar.dragTitle = ""
		}
	}
	sidebar.dropTargetGroup = ""

	maxListBottom := screenHeight - sidebarFooterHeight
	contentHeight := sidebar.calcListContentHeight(entries) + 8
	sidebar.updateScrollOffset(mouse, maxListBottom, contentHeight)

	// Corta tudo que ultrapassar sidebar.CurrentWidth durante a animação de abrir/fechar
	rl.BeginScissorMode(0, 0, int32(sidebar.CurrentWidth), int32(screenHeight))
	rl.SetBlendFactorsSeparate(0x0302, 0x0303, 0x0000, 0x0001, 0x8006, 0x8006)
	rl.BeginBlendMode(rl.BlendCustomSeparate)
	sidebar.drawHeader(font, mouse, bgAlpha)
	sidebar.drawFooterBar(screenHeight, mouse, bgAlpha, &action)
	rl.EndBlendMode()
	rl.EndScissorMode()

	if maxListBottom > sidebarListTopY {
		rl.BeginScissorMode(0, int32(sidebarListTopY), int32(sidebar.CurrentWidth), int32(maxListBottom-sidebarListTopY))
		rl.SetBlendFactorsSeparate(0x0302, 0x0303, 0x0000, 0x0001, 0x8006, 0x8006)
		rl.BeginBlendMode(rl.BlendCustomSeparate)
		listMouse := mouse
		if mouse.Y < sidebarListTopY || mouse.Y > maxListBottom || mouse.X > sidebar.CurrentWidth {
			listMouse = rl.NewVector2(-1000, -1000)
		}
		sidebar.drawSessionList(font, entries, state, listMouse, bgAlpha, &action)
		rl.EndBlendMode()
		rl.EndScissorMode()
	}

	if sidebar.dragActive && sidebar.dragTitle != "" {
		rl.SetBlendFactorsSeparate(0x0302, 0x0303, 0x0000, 0x0001, 0x8006, 0x8006)
		rl.BeginBlendMode(rl.BlendCustomSeparate)
		ghost := rl.NewRectangle(mouse.X+10, mouse.Y-14, 156, 28)
		rl.DrawRectangleRounded(ghost, 0.28, 6, Theme.Surface1)
		rl.DrawRectangleRoundedLinesEx(ghost, 0.28, 6, 1.2, Theme.Accent)
		drawTextVCentered(font, truncateLabel(sidebar.dragTitle, 16), ghost.X+10, ghost.Y, ghost.Height, 13, Theme.TextPrimary)
		rl.EndBlendMode()
	}

	return action
}

func calcBgAlpha(opacity float32) uint8 {
	a := math.Round(float64(opacity) * 255)
	if a < 0 {
		a = 0
	}
	if a > 255 {
		a = 255
	}
	return uint8(a)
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
	bg := Theme.Mantle
	bg.A = bgAlpha
	rl.DrawRectangle(0, 0, int32(rl.GetScreenWidth()), int32(screenHeight), bg)
}

func (sidebar *Sidebar) drawHeader(font rl.Font, mouse rl.Vector2, bgAlpha uint8) {
	toggleBtn := rl.NewRectangle(sidebarPadX, 14, 30, 30)
	btnHover := rl.CheckCollisionPointRec(mouse, toggleBtn)

	iconCol := Theme.TextMuted
	if sidebar.IsPinned() {
		rl.DrawRectangleRounded(toggleBtn, 0.28, 6, Theme.AccentSoft)
		iconCol = Theme.Accent
	} else if btnHover {
		rl.DrawRectangleRounded(toggleBtn, 0.28, 6, Theme.Surface1)
		iconCol = Theme.TextPrimary
	}
	DrawIconSidebar(toggleBtn.X+toggleBtn.Width/2, toggleBtn.Y+toggleBtn.Height/2, 15, sidebar.IsPinned(), iconCol)

	drawTextVCentered(font, "Gemtty", toggleBtn.X+toggleBtn.Width+10, toggleBtn.Y, toggleBtn.Height, 16, Theme.TextPrimary)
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
		itemRect := rl.NewRectangle(sidebarPadX, nextY, sidebarWidth-sidebarPadX*2, sidebarItemHeight)
		sidebar.drawSessionItem(font, entry.Item, state.ActivePaneID, totalSessions, itemRect, 16, mouse, bgAlpha, action)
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
	headerRect := rl.NewRectangle(sidebarPadX, posY, sidebarWidth-sidebarPadX*2, sidebarGroupHeaderH)
	hovered := rl.CheckCollisionPointRec(mouse, headerRect)

	if hovered || (collapsed && group.HasActive) {
		headerBg := Theme.Surface1
		headerBg.A = bgAlpha
		rl.DrawRectangleRounded(headerRect, 0.26, 6, headerBg)
	}
	if sidebar.dragActive && group.IsCustom && hovered {
		sidebar.dropTargetGroup = group.Key
		rl.DrawRectangleRoundedLinesEx(headerRect, 0.26, 6, 1.5, Theme.Accent)
	}

	iconX := headerRect.X + 14
	iconY := headerRect.Y + headerRect.Height/2
	if group.IsCustom {
		DrawIconLayers(iconX, iconY, 13, group.Color)
	} else {
		DrawIconFolder(iconX, iconY, 13, group.Color)
	}

	if state.RenamingGroupKey == group.Key {
		editRect := rl.NewRectangle(headerRect.X+26, headerRect.Y+4, headerRect.Width-30, headerRect.Height-8)
		DrawInputBox(font, editRect, state.RenameBuffer, "", true, false)
	} else {
		tileBtnRect := rl.NewRectangle(headerRect.X+headerRect.Width-46, headerRect.Y+5, 20, 22)
		addBtnRect := rl.NewRectangle(headerRect.X+headerRect.Width-24, headerRect.Y+5, 20, 22)
		tileHovered := rl.CheckCollisionPointRec(mouse, tileBtnRect)
		addHovered := rl.CheckCollisionPointRec(mouse, addBtnRect)

		textColor := Theme.TextMuted
		if group.HasActive || hovered {
			textColor = Theme.TextPrimary
		}
		labelText := truncateLabel(group.Label, 13)
		drawTextVCentered(font, labelText, headerRect.X+26, headerRect.Y, headerRect.Height, 13, textColor)

		if hovered || group.IsTiled {
			tileIconCol := Theme.TextMuted
			if group.IsTiled {
				rl.DrawRectangleRounded(tileBtnRect, 0.28, 6, Theme.AccentSoft)
				tileIconCol = Theme.Accent
			} else if tileHovered {
				rl.DrawRectangleRounded(tileBtnRect, 0.28, 6, Theme.Surface2)
				tileIconCol = Theme.TextPrimary
			}
			DrawIconTile(tileBtnRect.X+tileBtnRect.Width/2, tileBtnRect.Y+tileBtnRect.Height/2, 11, tileIconCol)
		}

		if hovered {
			if addHovered {
				rl.DrawRectangleRounded(addBtnRect, 0.28, 6, Theme.Surface2)
			}
			DrawIconPlus(addBtnRect.X+addBtnRect.Width/2, addBtnRect.Y+addBtnRect.Height/2, 11, Theme.Success)
		}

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

	for _, memberPos := range group.MemberPos {
		childRect := rl.NewRectangle(sidebarPadX+16, nextY, sidebarWidth-sidebarPadX*2-16, sidebarChildItemHeight)
		sidebar.drawSessionItem(font, state.Items[memberPos], state.ActivePaneID, totalSessions, childRect, 14, mouse, bgAlpha, action)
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

	if isActive {
		DrawShadow(itemRect, 0.28)
		rl.DrawRectangleRounded(itemRect, 0.28, 8, Theme.Surface2)
		rl.DrawRectangleRoundedLinesEx(itemRect, 0.28, 8, 1, Theme.BorderSubtle)
	} else if hovered {
		hoverBg := Theme.Surface1
		hoverBg.A = bgAlpha
		rl.DrawRectangleRounded(itemRect, 0.28, 8, hoverBg)
	}

	textColor := Theme.TextMuted
	iconColor := Theme.TextMuted
	if isActive {
		textColor = Theme.TextPrimary
		iconColor = Theme.Accent
	} else if hovered {
		textColor = Theme.TextPrimary
	}

	DrawIconTerminal(itemRect.X+15, itemRect.Y+itemRect.Height/2, 11, iconColor)
	dispTitle := truncateLabel(item.Title, maxRunes)
	drawTextVCentered(font, dispTitle, itemRect.X+27, itemRect.Y, itemRect.Height, 13, textColor)

	closeBtnRect := rl.NewRectangle(itemRect.X+itemRect.Width-24, itemRect.Y+(itemRect.Height-20)/2, 20, 20)
	closeHovered := rl.CheckCollisionPointRec(mouse, closeBtnRect)
	showClose := totalSessions > 1 && (hovered || isActive || closeHovered)

	if item.IsBusy && !showClose {
		pulse := float32((math.Sin(rl.GetTime()*5.0) + 1.0) * 0.5)
		cx := itemRect.X + itemRect.Width - 14
		cy := itemRect.Y + itemRect.Height/2
		ringCol := rl.NewColor(Theme.Success.R, Theme.Success.G, Theme.Success.B, uint8(40+110*pulse))
		rl.DrawCircleV(rl.NewVector2(cx, cy), 4.0+2.5*pulse, ringCol)
		rl.DrawCircleV(rl.NewVector2(cx, cy), 2.8, Theme.Success)
	}

	if showClose {
		closeColor := Theme.TextMuted
		if closeHovered {
			rl.DrawRectangleRounded(closeBtnRect, 0.35, 6, rl.NewColor(243, 139, 168, 45))
			closeColor = Theme.Danger
		}
		DrawIconClose(closeBtnRect.X+closeBtnRect.Width/2, closeBtnRect.Y+closeBtnRect.Height/2, 9, closeColor)
	}

	if rl.IsMouseButtonPressed(rl.MouseLeftButton) {
		if totalSessions > 1 && closeHovered {
			action.ClosePaneID = item.ID
		} else if hovered {
			action.SelectedPaneID = item.ID
			sidebar.draggingPaneID = item.ID
			sidebar.dragStartPos = mouse
			sidebar.dragActive = false
			sidebar.dragTitle = item.Title
		}
	}
}

func (sidebar *Sidebar) drawFooterBar(screenHeight float32, mouse rl.Vector2, bgAlpha uint8, action *UIAction) {
	gap := float32(8)
	btnW := (sidebarWidth - sidebarPadX*2 - gap*2) / 3
	btnH := float32(32)
	btnY := screenHeight - 40

	drawBtn := func(idx int, drawIcon func(cx, cy float32, col rl.Color), baseCol, hoverCol rl.Color) bool {
		r := rl.NewRectangle(sidebarPadX+float32(idx)*(btnW+gap), btnY, btnW, btnH)
		hovered := rl.CheckCollisionPointRec(mouse, r)
		ic := baseCol
		if hovered {
			rl.DrawRectangleRounded(r, 0.28, 6, Theme.Surface1)
			ic = hoverCol
		}
		drawIcon(r.X+r.Width/2, r.Y+r.Height/2, ic)
		return hovered && rl.IsMouseButtonPressed(rl.MouseLeftButton)
	}

	if drawBtn(0, func(cx, cy float32, col rl.Color) { DrawIconGear(cx, cy, 14, col) }, Theme.TextMuted, Theme.TextPrimary) {
		action.OpenSettings = true
	}
	if drawBtn(1, func(cx, cy float32, col rl.Color) { DrawIconFolder(cx, cy, 14, col) }, Theme.Accent, Theme.Accent) {
		action.NewCustomGroup = true
	}
	if drawBtn(2, func(cx, cy float32, col rl.Color) { DrawIconPlus(cx, cy, 13, col) }, Theme.Success, Theme.Success) {
		action.NewSession = true
	}
}
