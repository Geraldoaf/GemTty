package app

import (
	"fmt"
	"gemtty/internal/config"
	"gemtty/internal/layout"
	"gemtty/internal/render"
	"gemtty/internal/session"
	"gemtty/internal/terminal"
	"gemtty/internal/ui"
	"gemtty/internal/vault"
	"gemtty/internal/vt"
	"log"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type shaderPreset struct {
	label string
	paths []string
}

type App struct {
	cfg             config.Config
	font            rl.Font
	fonts           terminal.FontSet
	reloadFont      func(string, int) terminal.FontSet
	availableFonts  []string
	defaultFontSize int
	charWidth       int
	charHeight      int

	sessionUI     ui.SessionUI
	settings      *ui.SettingsModal
	searchBar     *ui.SearchBar
	vault         *vault.Vault
	vaultModal    *ui.VaultModal
	vaultUnlockCh chan error
	pipeline      *render.Pipeline

	opacity       float32
	shaderPresets []shaderPreset
	presetIdx     int

	panes              []*paneState
	paneByID           map[int]*paneState
	groups             map[string]*groupState
	groupMembers       map[string][]int
	paneGroupKey       map[int]string
	activePaneID       int
	nextPaneID         int
	nextCustomGroupNum int
	draggingSplit      *layout.Node
	selectingPaneID    int
	lastClickTime      time.Time
	lastClickCol       int
	lastClickRow       int
	clickCount         int
	mouseReportPaneID  int
	mouseReportBtn     int
	notifiedPwdPrompt  bool
	shouldQuit         bool
	confirmClosePaneID int
	confirmQuit        bool

	renamingGroupKey string
	renameBuffer     string

	lastWinW int
	lastWinH int

	toastText  string
	toastUntil time.Time
}

func New(cfg config.Config, fonts terminal.FontSet, reloadFont func(string, int) terminal.FontSet, availableFonts []string) (*App, error) {
	if _, err := config.EnsureShadersDir(); err != nil {
		log.Println("Aviso: não foi possível criar diretório de shaders do usuário:", err)
	}

	font := fonts.Regular
	glyphSize := rl.MeasureTextEx(font, "M", float32(cfg.FontSize), 0)
	charWidth, charHeight := int(glyphSize.X), int(glyphSize.Y)
	if charWidth <= 0 {
		charWidth = 10
	}
	if charHeight <= 0 {
		charHeight = 20
	}

	ui.RegisterCustomThemes(config.LoadCustomThemes())
	ui.ApplyTheme(cfg.Theme, cfg.Colors)

	opacity := clampOpacity(cfg.BackgroundOpacity)
	bgColor := bgColorWithOpacity(opacity)
	pipeline := render.NewPipeline(bgColor)
	pipeline.SetParamOverrides(cfg.ShaderParams)

	presets := buildShaderPresets(cfg)
	presetIdx := 0
	var initialToast string
	if len(cfg.Shaders) > 0 && len(presets) > 1 {
		presetIdx = 1
		if errMsg := pipeline.LoadShaders(presets[presetIdx].paths); errMsg != "" {
			initialToast = "Erro shader: " + errMsg
		}
	}

	vaultPath, _ := vault.DefaultPath()

	application := &App{
		cfg:                cfg,
		font:               font,
		fonts:              fonts,
		reloadFont:         reloadFont,
		availableFonts:     availableFonts,
		defaultFontSize:    cfg.FontSize,
		charWidth:          charWidth,
		charHeight:         charHeight,
		sessionUI:          ui.NewSessionUI(cfg.SessionUI),
		settings:           ui.NewSettingsModal(),
		searchBar:          ui.NewSearchBar(),
		vault:              vault.New(vaultPath),
		vaultModal:         ui.NewVaultModal(),
		vaultUnlockCh:      make(chan error, 1),
		pipeline:           pipeline,
		opacity:            opacity,
		shaderPresets:      presets,
		presetIdx:          presetIdx,
		paneByID:           make(map[int]*paneState),
		groups:             make(map[string]*groupState),
		groupMembers:       make(map[string][]int),
		paneGroupKey:       make(map[int]string),
		nextPaneID:         1,
		nextCustomGroupNum: 1,
		lastWinW:           rl.GetRenderWidth(),
		lastWinH:           rl.GetRenderHeight(),
	}
	if initialToast != "" {
		application.showToast(initialToast)
	}

	if err := application.spawnPane("", "", false); err != nil {
		return nil, err
	}
	return application, nil
}

func buildShaderPresets(cfg config.Config) []shaderPreset {
	presets := []shaderPreset{
		{label: "Desligada", paths: nil},
	}

	if len(cfg.Shaders) > 0 {
		resolved := make([]string, 0, len(cfg.Shaders))
		for _, entry := range cfg.Shaders {
			if shaderPath := config.ResolveShaderPath(entry); shaderPath != "" {
				resolved = append(resolved, shaderPath)
			}
		}
		if len(resolved) > 0 {
			presets = append(presets, shaderPreset{
				label: "Config",
				paths: resolved,
			})
		}
	}

	// Descobre shaders do usuário (~/.config/gemtty/shaders) e embutidas (./shaders)
	for _, shaderPath := range config.DiscoverShaders() {
		presets = append(presets, shaderPreset{
			label: filepath.Base(shaderPath),
			paths: []string{shaderPath},
		})
	}

	return presets
}

func clampOpacity(opacity float32) float32 {
	if opacity < 0.20 {
		return 0.20
	}
	if opacity > 1.0 {
		return 1.0
	}
	return opacity
}

func bgColorWithOpacity(opacity float32) rl.Color {
	base := terminal.DefaultBGColor
	return rl.NewColor(base.R, base.G, base.B, uint8(math.Round(float64(opacity)*255)))
}

func (app *App) ShouldQuit() bool {
	return app.shouldQuit
}

func (app *App) showToast(msg string) {
	app.toastText = msg
	app.toastUntil = time.Now().Add(2500 * time.Millisecond)
}

func (app *App) copySelection(inst *terminal.Instance) bool {
	if inst == nil {
		return false
	}
	text := inst.SelectedText()
	if text == "" {
		return false
	}
	rl.SetClipboardText(text)
	app.showToast("Copiado")
	return true
}

func (app *App) terminalBounds() rl.Rectangle {
	return app.sessionUI.TerminalBounds(float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight()))
}

func (app *App) gridBounds() rl.Rectangle {
	return app.sessionUI.GridBounds(float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight()))
}

func (app *App) calcGrid(bounds rl.Rectangle) (int, int) {
	availW := bounds.Width - 18
	availH := bounds.Height - 12
	cols := int(availW) / app.charWidth
	rows := int(availH) / app.charHeight
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	return cols, rows
}

func (app *App) buildSessionItems() []ui.SessionItem {
	items := make([]ui.SessionItem, len(app.panes))
	for idx, pane := range app.panes {
		customName := ""
		if pane.customGroupID != "" {
			if group, ok := app.groups[pane.customGroupID]; ok {
				customName = group.customName
			}
		}
		items[idx] = ui.SessionItem{
			ID:              pane.id,
			Title:           pane.instance.Title(),
			WorkingDir:      pane.instance.WorkingDir(),
			CustomGroupID:   pane.customGroupID,
			CustomGroupName: customName,
			IsBusy:          pane.instance.IsBusy(),
		}
	}
	return items
}

func (app *App) syncGroups() bool {
	items := app.buildSessionItems()
	autoDirCounts := ui.CountAutoDirs(items)

	newMembers := make(map[string][]int, len(items))
	newPaneKeys := make(map[int]string, len(items))
	changed := false

	for idx, pane := range app.panes {
		groupKey := ui.ResolveGroupKey(items[idx], autoDirCounts)
		if groupKey == "" {
			groupKey = fmt.Sprintf("pane:%d", pane.id)
		}
		if app.paneGroupKey[pane.id] != groupKey {
			changed = true
		}
		newPaneKeys[pane.id] = groupKey
		newMembers[groupKey] = append(newMembers[groupKey], pane.id)
	}

	area := app.gridBounds()
	for groupKey, memberIDs := range newMembers {
		group, exists := app.groups[groupKey]
		if !exists {
			isCustom := strings.HasPrefix(groupKey, "custom:")
			group = &groupState{
				key:      groupKey,
				isCustom: isCustom,
			}
			app.groups[groupKey] = group
			changed = true
		}
		group.syncMembers(memberIDs, area, app.cfg.PaneGap)
	}

	for groupKey := range app.groups {
		if len(newMembers[groupKey]) == 0 {
			delete(app.groups, groupKey)
			if app.renamingGroupKey == groupKey {
				app.renamingGroupKey = ""
				app.renameBuffer = ""
			}
			changed = true
		}
	}

	app.groupMembers = newMembers
	app.paneGroupKey = newPaneKeys

	if activeGroup := app.activeGroup(); activeGroup != nil {
		activeGroup.focusedPaneID = app.activePaneID
	}
	return changed
}

func (app *App) activeGroup() *groupState {
	key := app.paneGroupKey[app.activePaneID]
	return app.groups[key]
}

func (app *App) activePane() *paneState {
	return app.paneByID[app.activePaneID]
}

func (app *App) resizeAllPanes() {
	area := app.gridBounds()
	for _, group := range app.groups {
		layouts, _ := group.computeLayout(area, app.cfg.PaneGap, group.focusedPaneID)
		if !group.tiled {
			for _, memberID := range app.groupMembers[group.key] {
				if pane := app.paneByID[memberID]; pane != nil {
					cols, rows := app.calcGrid(area)
					pane.instance.Resize(cols, rows)
				}
			}
			continue
		}
		for _, paneLayout := range layouts {
			if pane := app.paneByID[paneLayout.PaneID]; pane != nil {
				cols, rows := app.calcGrid(paneLayout.Rect)
				pane.instance.Resize(cols, rows)
			}
		}
	}
}

func (app *App) allocatePaneID() int {
	paneID := app.nextPaneID
	app.nextPaneID++
	return paneID
}

func (app *App) spawnPane(customGroupID, workDir string, enableTiling bool) error {
	area := app.gridBounds()
	cols, rows := app.calcGrid(area)
	sess, err := session.Open(session.Options{
		Kind:    session.KindLocal,
		Rows:    rows,
		Cols:    cols,
		Shell:   app.cfg.Shell,
		WorkDir: workDir,
	})
	if err != nil {
		return err
	}

	inst := terminal.NewInstance(sess, cols, rows)
	inst.SetCellSize(app.charWidth, app.charHeight)

	pane := &paneState{
		id:            app.allocatePaneID(),
		instance:      inst,
		customGroupID: customGroupID,
	}
	app.panes = append(app.panes, pane)
	app.paneByID[pane.id] = pane
	app.activePaneID = pane.id
	app.draggingSplit = nil

	app.syncGroups()
	if enableTiling {
		if group := app.activeGroup(); group != nil {
			group.tiled = true
			group.zoomed = false
		}
	}
	app.resizeAllPanes()
	return nil
}

func (app *App) createCustomGroup() {
	groupKey := fmt.Sprintf("custom:%d", app.nextCustomGroupNum)
	groupName := fmt.Sprintf("Grupo %d", app.nextCustomGroupNum)
	app.nextCustomGroupNum++

	app.groups[groupKey] = &groupState{
		key:        groupKey,
		isCustom:   true,
		customName: groupName,
	}

	workDir := ""
	if active := app.activePane(); active != nil {
		workDir = active.instance.WorkingDir()
	}
	if err := app.spawnPane(groupKey, workDir, false); err != nil {
		delete(app.groups, groupKey)
		log.Println("Erro ao criar grupo:", err)
		return
	}
	app.showToast(groupName + " criado (duplo clique para renomear)")
}

func (app *App) spawnInGroup(groupKey string, enableTiling bool) {
	var customGroupID string
	var workDir string

	if strings.HasPrefix(groupKey, "custom:") {
		customGroupID = groupKey
		if group, ok := app.groups[groupKey]; ok {
			if pane := app.paneByID[group.focusedPaneID]; pane != nil {
				workDir = pane.instance.WorkingDir()
			}
		}
	} else if strings.HasPrefix(groupKey, "dir:") {
		workDir = strings.TrimPrefix(groupKey, "dir:")
	} else if active := app.activePane(); active != nil {
		customGroupID = active.customGroupID
		workDir = active.instance.WorkingDir()
	}

	if err := app.spawnPane(customGroupID, workDir, enableTiling); err != nil {
		log.Println("Erro ao criar sessao no grupo:", err)
	}
}

func (app *App) splitActiveGroupDwindle() {
	groupKey := app.paneGroupKey[app.activePaneID]
	app.spawnInGroup(groupKey, true)
}

func (app *App) toggleGroupTiling(groupKey string) {
	if groupKey == "" {
		return
	}
	group, ok := app.groups[groupKey]
	if !ok {
		return
	}
	group.tiled = !group.tiled
	group.zoomed = false
	if group.focusedPaneID != 0 {
		app.focusPane(group.focusedPaneID)
	}
	app.resizeAllPanes()
	if group.tiled {
		app.showToast("Tiling ativado no grupo")
	} else {
		app.showToast("Modo abas ativado no grupo")
	}
}

func (app *App) focusPane(paneID int) {
	if _, ok := app.paneByID[paneID]; !ok {
		return
	}
	app.activePaneID = paneID
	app.draggingSplit = nil
	if group := app.activeGroup(); group != nil {
		group.focusedPaneID = paneID
	}
	if pane := app.activePane(); pane != nil {
		pane.hasLastCursor = false
	}
}

func (app *App) requestClosePane(paneID int) {
	if pane := app.paneByID[paneID]; pane != nil && pane.instance.IsBusy() {
		app.confirmClosePaneID = paneID
		app.confirmQuit = false
		return
	}
	app.closePaneByID(paneID)
}

func (app *App) RequestQuit() bool {
	for _, pane := range app.panes {
		if pane.instance.IsBusy() {
			app.confirmQuit = true
			app.confirmClosePaneID = 0
			return false
		}
	}
	app.shouldQuit = true
	return true
}

func (app *App) handleConfirmModalInput() bool {
	if app.confirmClosePaneID == 0 && !app.confirmQuit {
		return false
	}
	if rl.IsKeyPressed(rl.KeyEscape) || rl.IsKeyPressed(rl.KeyN) {
		app.confirmClosePaneID = 0
		app.confirmQuit = false
		return true
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) || rl.IsKeyPressed(rl.KeyY) {
		if app.confirmQuit {
			app.confirmQuit = false
			app.shouldQuit = true
		} else if app.confirmClosePaneID != 0 {
			id := app.confirmClosePaneID
			app.confirmClosePaneID = 0
			app.closePaneByID(id)
		}
		return true
	}
	return true
}

func (app *App) closePaneByID(paneID int) {
	if len(app.panes) <= 1 {
		return
	}

	targetIdx := -1
	for idx, pane := range app.panes {
		if pane.id == paneID {
			targetIdx = idx
			break
		}
	}
	if targetIdx < 0 {
		return
	}

	oldGroupKey := app.paneGroupKey[paneID]
	app.panes[targetIdx].instance.Close()
	app.panes = append(app.panes[:targetIdx], app.panes[targetIdx+1:]...)
	delete(app.paneByID, paneID)

	if app.activePaneID == paneID {
		nextID := 0
		for _, memberID := range app.groupMembers[oldGroupKey] {
			if memberID != paneID {
				nextID = memberID
				break
			}
		}
		if nextID == 0 {
			nextIdx := targetIdx
			if nextIdx >= len(app.panes) {
				nextIdx = len(app.panes) - 1
			}
			nextID = app.panes[nextIdx].id
		}
		app.activePaneID = nextID
	}

	app.draggingSplit = nil
	app.syncGroups()
	app.resizeAllPanes()
}

func (app *App) resetCursorAnimations() {
	for _, pane := range app.panes {
		pane.hasLastCursor = false
	}
}

func (app *App) applyFontSize(newSize int) {
	app.applyFont(app.cfg.FontFamily, newSize)
}

func (app *App) applyFont(family string, newSize int) {
	if app.reloadFont == nil {
		return
	}
	if newSize < 10 {
		newSize = 10
	}
	if newSize > 42 {
		newSize = 42
	}
	if family == app.cfg.FontFamily && newSize == app.cfg.FontSize {
		return
	}
	newFonts := app.reloadFont(family, newSize)
	app.fonts.Unload()
	app.fonts = newFonts
	app.font = newFonts.Regular
	app.cfg.FontFamily = family
	app.cfg.FontSize = newSize

	glyphSize := rl.MeasureTextEx(app.font, "M", float32(newSize), 0)
	if int(glyphSize.X) > 0 {
		app.charWidth = int(glyphSize.X)
	}
	if int(glyphSize.Y) > 0 {
		app.charHeight = int(glyphSize.Y)
	}
	app.resetCursorAnimations()
	app.resizeAllPanes()
	if family == "" {
		app.showToast(fmt.Sprintf("Fonte: JetBrains Mono (%dpx)", newSize))
	} else {
		app.showToast(fmt.Sprintf("Fonte: %s (%dpx)", family, newSize))
	}
}

func (app *App) adjustFontSize(delta int) {
	app.applyFontSize(app.cfg.FontSize + delta)
}

func (app *App) resetFontSize() {
	app.applyFontSize(app.defaultFontSize)
}

func (app *App) updateSearchHighlights(jumpToCurrent bool) {
	focused := app.activePane()
	if focused == nil || focused.instance == nil {
		return
	}
	if !app.searchBar.Open || app.searchBar.Query == "" {
		focused.instance.SetSearchHighlights(nil, 0)
		app.searchBar.MatchCount = 0
		app.searchBar.CurrentIdx = 0
		return
	}
	matches := focused.instance.FindMatches(app.searchBar.Query)
	app.searchBar.MatchCount = len(matches)
	if len(matches) == 0 {
		app.searchBar.CurrentIdx = 0
		focused.instance.SetSearchHighlights(nil, 0)
		return
	}
	if app.searchBar.CurrentIdx >= len(matches) {
		app.searchBar.CurrentIdx = 0
	}
	if app.searchBar.CurrentIdx < 0 {
		app.searchBar.CurrentIdx = len(matches) - 1
	}
	focused.instance.SetSearchHighlights(matches, app.searchBar.CurrentIdx)
	if jumpToCurrent {
		focused.instance.ScrollToAbsRow(matches[app.searchBar.CurrentIdx].AbsRow)
	}
}

func (app *App) adjustOpacity(delta float32) {
	app.opacity = clampOpacity(float32(math.Round(float64(app.opacity+delta)*20) / 20))
	app.pipeline.SetClearColor(bgColorWithOpacity(app.opacity))
	app.showToast(fmt.Sprintf("Opacidade: %d%%", int(math.Round(float64(app.opacity)*100))))
}

func (app *App) adjustPaneGap(delta float32) {
	app.cfg.PaneGap = config.ClampPaneGap(app.cfg.PaneGap + delta)
	app.resizeAllPanes()
	app.showToast(fmt.Sprintf("Gap: %dpx", int(math.Round(float64(app.cfg.PaneGap)))))
}

func (app *App) adjustPaneBorder(delta float32) {
	rounded := float32(math.Round(float64(app.cfg.PaneBorderSize+delta)*2) / 2)
	app.cfg.PaneBorderSize = config.ClampPaneBorderSize(rounded)
	app.showToast(fmt.Sprintf("Borda: %.1fpx", app.cfg.PaneBorderSize))
}

func (app *App) cycleShader(step int) {
	if len(app.shaderPresets) <= 1 {
		app.showToast("Nenhuma shader encontrada (~/.config/gemtty/shaders ou ./shaders)")
		return
	}
	totalPresets := len(app.shaderPresets)
	app.presetIdx = (app.presetIdx + step + totalPresets) % totalPresets
	preset := app.shaderPresets[app.presetIdx]
	errMsg := app.pipeline.LoadShaders(preset.paths)
	if errMsg != "" {
		app.showToast("Erro shader: " + errMsg)
		return
	}
	app.showToast(fmt.Sprintf("Shader (%d/%d): %s", app.presetIdx+1, totalPresets, app.pipeline.ActiveSummary()))
}

func (app *App) applySessionUI(mode string) {
	normalized := config.NormalizeSessionUI(mode)
	if normalized == app.cfg.SessionUI {
		return
	}
	app.cfg.SessionUI = normalized
	app.sessionUI = ui.NewSessionUI(normalized)
	app.resetCursorAnimations()
	app.resizeAllPanes()
}

// cycleSidebarState alterna entre sidebar automática, fixa aberta e fechada fixa.
func (app *App) cycleSidebarState() bool {
	sidebar, ok := app.sessionUI.(*ui.Sidebar)
	if !ok {
		return false
	}
	state := sidebar.CycleState()
	app.showToast(state.Label())
	app.resizeAllPanes()
	return true
}

func (app *App) saveCurrentConfig() {
	app.cfg.BackgroundOpacity = app.opacity
	if app.presetIdx == 0 {
		app.cfg.Shaders = nil
	} else if app.presetIdx > 0 && app.presetIdx < len(app.shaderPresets) {
		preset := app.shaderPresets[app.presetIdx]
		if preset.label != "Config" {
			app.cfg.Shaders = []string{preset.label}
		}
	}

	if err := config.Save(app.cfg); err != nil {
		app.showToast("Erro ao salvar config: " + err.Error())
		return
	}
	app.showToast("Config salva em ~/.config/gemtty/config.json")
}

func (app *App) handleSettingsAction(action ui.SettingsAction) {
	if action.Close {
		app.settings.IsOpen = false
		return
	}
	if action.SetSessionUI != "" {
		app.applySessionUI(action.SetSessionUI)
	}
	if action.OpacityDelta != 0 {
		app.adjustOpacity(action.OpacityDelta)
	}
	if action.ShaderStep != 0 {
		app.cycleShader(action.ShaderStep)
	}
	if action.SetFontFamily != nil {
		app.applyFont(*action.SetFontFamily, app.cfg.FontSize)
	}
	if action.ThemeStep != 0 {
		themes := ui.AvailableThemes()
		curr := 0
		for i, name := range themes {
			if name == app.cfg.Theme {
				curr = i
				break
			}
		}
		next := (curr + action.ThemeStep + len(themes)) % len(themes)
		app.cfg.Theme = themes[next]
		app.cfg.Colors = nil
		ui.ApplyTheme(app.cfg.Theme, nil)
		app.pipeline.SetClearColor(bgColorWithOpacity(app.opacity))
		app.showToast("Tema: " + app.cfg.Theme)
	}
	if action.ApplyColors != nil {
		app.cfg.Colors = action.ApplyColors
		ui.ApplyTheme(app.cfg.Theme, app.cfg.Colors)
		app.pipeline.SetClearColor(bgColorWithOpacity(app.opacity))
	}
	if action.SaveCustomTheme != "" {
		ov := ui.CurrentColorOverrides()
		if err := config.SaveCustomTheme(action.SaveCustomTheme, ov); err != nil {
			app.showToast("Erro tema: " + err.Error())
		} else {
			ui.RegisterCustomThemes(config.LoadCustomThemes())
			app.cfg.Theme = config.SanitizeThemeName(action.SaveCustomTheme)
			app.cfg.Colors = nil
			ui.ApplyTheme(app.cfg.Theme, nil)
			app.pipeline.SetClearColor(bgColorWithOpacity(app.opacity))
			app.showToast("Tema salvo: " + app.cfg.Theme)
		}
	}
	if action.GapDelta != 0 {
		app.adjustPaneGap(action.GapDelta)
	}
	if action.BorderDelta != 0 {
		app.adjustPaneBorder(action.BorderDelta)
	}
	if action.SaveConfig {
		app.saveCurrentConfig()
	}
}

func (app *App) reloadShadersAndConfig() {
	var prevLabel string
	if app.presetIdx >= 0 && app.presetIdx < len(app.shaderPresets) {
		prevLabel = app.shaderPresets[app.presetIdx].label
	}

	newCfg := config.Load()
	app.cfg.Shaders = newCfg.Shaders
	app.cfg.ShaderParams = newCfg.ShaderParams
	app.cfg.PaneGap = newCfg.PaneGap
	app.cfg.PaneBorderSize = newCfg.PaneBorderSize
	app.cfg.Theme = newCfg.Theme
	app.cfg.Colors = newCfg.Colors
	ui.RegisterCustomThemes(config.LoadCustomThemes())
	ui.ApplyTheme(app.cfg.Theme, app.cfg.Colors)
	app.pipeline.SetClearColor(bgColorWithOpacity(app.opacity))
	app.pipeline.SetParamOverrides(app.cfg.ShaderParams)
	if newCfg.FontFamily != app.cfg.FontFamily || newCfg.FontSize != app.cfg.FontSize {
		app.applyFont(newCfg.FontFamily, newCfg.FontSize)
	}
	if newCfg.SessionUI != app.cfg.SessionUI {
		app.applySessionUI(newCfg.SessionUI)
	} else {
		app.resizeAllPanes()
	}

	app.shaderPresets = buildShaderPresets(app.cfg)
	app.presetIdx = 0
	for presetIdx, preset := range app.shaderPresets {
		if preset.label == prevLabel {
			app.presetIdx = presetIdx
			break
		}
	}

	if prevLabel == "Config" && app.presetIdx < len(app.shaderPresets) && app.shaderPresets[app.presetIdx].label == "Config" {
		if errMsg := app.pipeline.LoadShaders(app.shaderPresets[app.presetIdx].paths); errMsg != "" {
			app.showToast("Erro shader: " + errMsg)
			return
		}
		app.showToast("Config recarregada: " + app.pipeline.ActiveSummary())
		return
	}

	if app.pipeline.HasShaders() {
		reloaded, errMsg := app.pipeline.ForceReload()
		if errMsg != "" {
			app.showToast("Erro shader: " + errMsg)
		} else if reloaded {
			app.showToast("Shader recarregada: " + app.pipeline.ActiveSummary())
		}
		return
	}

	app.showToast(fmt.Sprintf("Lista de shaders atualizada (%d disponíveis)", len(app.shaderPresets)-1))
}

func (app *App) handleGroupRenameInput() bool {
	if app.renamingGroupKey == "" {
		return false
	}

	for key := rl.GetCharPressed(); key > 0; key = rl.GetCharPressed() {
		if key >= 32 {
			app.renameBuffer += string(key)
		}
	}

	if rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace) {
		if len(app.renameBuffer) > 0 {
			_, lastSize := utf8.DecodeLastRuneInString(app.renameBuffer)
			app.renameBuffer = app.renameBuffer[:len(app.renameBuffer)-lastSize]
		}
	}

	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		trimmed := strings.TrimSpace(app.renameBuffer)
		if trimmed != "" {
			if group, ok := app.groups[app.renamingGroupKey]; ok {
				group.customName = trimmed
			}
		}
		app.renamingGroupKey = ""
		app.renameBuffer = ""
		return true
	}

	if rl.IsKeyPressed(rl.KeyEscape) {
		app.renamingGroupKey = ""
		app.renameBuffer = ""
		return true
	}

	return true
}

func (app *App) mouseToCell(paneRect rl.Rectangle, mouse rl.Vector2) (int, int) {
	col := int((mouse.X - (paneRect.X + 10)) / float32(app.charWidth))
	row := int((mouse.Y - (paneRect.Y + 6)) / float32(app.charHeight))
	return col, row
}

func (app *App) handlePaneMouseInteraction() bool {
	group := app.activeGroup()
	mouse := rl.GetMousePosition()
	termBounds := app.terminalBounds()

	if app.draggingSplit != nil {
		if group == nil || !group.tiled || group.zoomed || group.root == nil || group.root.IsLeaf() {
			app.draggingSplit = nil
			return false
		}
		if rl.IsMouseButtonDown(rl.MouseLeftButton) {
			splitArea, found := layout.FindSplitArea(group.root, app.draggingSplit, termBounds, app.cfg.PaneGap)
			if found && layout.SetSplitRatioFromPointer(layout.SplitGap{Node: app.draggingSplit, Axis: app.draggingSplit.Axis}, splitArea, mouse) {
				app.resizeAllPanes()
			}
			return true
		}
		app.draggingSplit = nil
	}

	var panes []layout.PaneBounds
	var gaps []layout.SplitGap
	if group != nil {
		panes, gaps = group.computeLayout(termBounds, app.cfg.PaneGap, app.activePaneID)
	} else if app.activePaneID != 0 {
		panes = []layout.PaneBounds{{PaneID: app.activePaneID, Rect: termBounds}}
	}

	if app.selectingPaneID != 0 {
		pane := app.paneByID[app.selectingPaneID]
		if pane == nil || pane.instance == nil {
			app.selectingPaneID = 0
			return false
		}
		if rl.IsMouseButtonDown(rl.MouseLeftButton) {
			for _, p := range panes {
				if p.PaneID == app.selectingPaneID {
					col, row := app.mouseToCell(p.Rect, mouse)
					pane.instance.UpdateSelection(col, row)
					break
				}
			}
			return true
		}
		pane.instance.FinishSelection()
		app.copySelection(pane.instance)
		app.selectingPaneID = 0
		return true
	}

	ctrlHeld := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	shiftHeld := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)

	if app.mouseReportPaneID != 0 {
		pane := app.paneByID[app.mouseReportPaneID]
		if pane != nil && pane.instance != nil && pane.instance.MouseReporting() {
			for _, p := range panes {
				if p.PaneID == app.mouseReportPaneID {
					col, row := app.mouseToCell(p.Rect, mouse)
					if rl.IsMouseButtonReleased(rl.MouseLeftButton) || rl.IsMouseButtonReleased(rl.MouseMiddleButton) || rl.IsMouseButtonReleased(rl.MouseRightButton) {
						pane.instance.SendMouseSGR(app.mouseReportBtn, col, row, true)
						app.mouseReportPaneID = 0
						return true
					}
					return true
				}
			}
		}
		app.mouseReportPaneID = 0
	}

	if wheel := rl.GetMouseWheelMove(); wheel != 0 && rl.CheckCollisionPointRec(mouse, termBounds) {
		for _, pane := range panes {
			if rl.CheckCollisionPointRec(mouse, pane.Rect) {
				if target := app.paneByID[pane.PaneID]; target != nil && target.instance != nil {
					if target.instance.MouseReporting() && !shiftHeld {
						col, row := app.mouseToCell(pane.Rect, mouse)
						btn := 64
						if wheel < 0 {
							btn = 65
						}
						target.instance.SendMouseSGR(btn, col, row, false)
					} else {
						target.instance.ScrollLines(int(wheel * 3))
					}
				}
				return true
			}
		}
	}

	if ctrlHeld && !shiftHeld && rl.CheckCollisionPointRec(mouse, termBounds) {
		for _, pane := range panes {
			if rl.CheckCollisionPointRec(mouse, pane.Rect) {
				if target := app.paneByID[pane.PaneID]; target != nil && target.instance != nil {
					col, row := app.mouseToCell(pane.Rect, mouse)
					if url, sCol, eCol := target.instance.URLAt(col, row); url != "" {
						target.instance.SetHoverLink(row, sCol, eCol)
					} else {
						target.instance.ClearHoverLink()
					}
				}
			}
		}
	} else {
		for _, p := range app.panes {
			if p.instance != nil {
				p.instance.ClearHoverLink()
			}
		}
	}

	if !rl.IsMouseButtonPressed(rl.MouseLeftButton) && !rl.IsMouseButtonPressed(rl.MouseMiddleButton) && !rl.IsMouseButtonPressed(rl.MouseRightButton) {
		return false
	}
	if !rl.CheckCollisionPointRec(mouse, termBounds) {
		return false
	}

	if group != nil && group.tiled && !group.zoomed && rl.IsMouseButtonPressed(rl.MouseLeftButton) {
		for _, gap := range gaps {
			if rl.CheckCollisionPointRec(mouse, gap.Rect) {
				app.draggingSplit = gap.Node
				return true
			}
		}
	}

	for _, pane := range panes {
		if rl.CheckCollisionPointRec(mouse, pane.Rect) {
			app.focusPane(pane.PaneID)
			target := app.paneByID[pane.PaneID]
			if target == nil || target.instance == nil {
				return false
			}
			col, row := app.mouseToCell(pane.Rect, mouse)

			if ctrlHeld && !shiftHeld && rl.IsMouseButtonPressed(rl.MouseLeftButton) {
				if url, _, _ := target.instance.URLAt(col, row); url != "" {
					_ = exec.Command("xdg-open", url).Start()
					return true
				}
			}

			if target.instance.MouseReporting() && !shiftHeld {
				btn := 0
				if rl.IsMouseButtonPressed(rl.MouseMiddleButton) {
					btn = 1
				} else if rl.IsMouseButtonPressed(rl.MouseRightButton) {
					btn = 2
				}
				target.instance.SendMouseSGR(btn, col, row, false)
				app.mouseReportPaneID = pane.PaneID
				app.mouseReportBtn = btn
				return true
			}

			if !rl.IsMouseButtonPressed(rl.MouseLeftButton) {
				return false
			}
			now := time.Now()
			if now.Sub(app.lastClickTime) <= 400*time.Millisecond && col == app.lastClickCol && row == app.lastClickRow {
				app.clickCount++
			} else {
				app.clickCount = 1
			}
			app.lastClickTime = now
			app.lastClickCol = col
			app.lastClickRow = row
			target.instance.StartSelection(col, row, app.clickCount)
			app.selectingPaneID = pane.PaneID
			return false
		}
	}
	return false
}

func (app *App) handleTilingShortcuts(ctrlHeld, shiftHeld, altHeld bool) bool {
	group := app.activeGroup()
	if group == nil {
		return false
	}
	area := app.gridBounds()

	if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyG) {
		app.createCustomGroup()
		return true
	}
	if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyL) {
		app.toggleGroupTiling(group.key)
		return true
	}
	if ctrlHeld && shiftHeld && !altHeld && (rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) || rl.IsKeyPressed(rl.KeyD)) {
		app.splitActiveGroupDwindle()
		return true
	}
	if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyE) {
		if group.tiled && !group.zoomed && layout.ToggleParentAxis(group.root, app.activePaneID) {
			app.resizeAllPanes()
		}
		return true
	}
	if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyX) {
		if group.tiled && !group.zoomed && layout.SwapParentChildren(group.root, app.activePaneID) {
			app.resizeAllPanes()
			app.showToast("Ordem do split invertida")
		}
		return true
	}
	if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyZ) {
		members := app.groupMembers[group.key]
		if group.tiled && len(members) > 1 {
			group.zoomed = !group.zoomed
			app.resizeAllPanes()
			if group.zoomed {
				app.showToast("Painel em zoom (Ctrl+Shift+Z para restaurar)")
			} else {
				app.showToast("Tiling restaurado")
			}
		}
		return true
	}

	dir, hasDir := pressedDirectionKey()
	if !hasDir {
		return false
	}
	if ctrlHeld && altHeld && !shiftHeld {
		if group.tiled && !group.zoomed {
			panes, _ := group.computeLayout(area, app.cfg.PaneGap, app.activePaneID)
			if nextID, found := layout.FindNeighbor(panes, app.activePaneID, dir); found {
				app.focusPane(nextID)
			}
		} else {
			app.cycleMemberInActiveGroup(dir == layout.DirRight || dir == layout.DirDown)
		}
		return true
	}
	if ctrlHeld && altHeld && shiftHeld {
		if group.tiled && !group.zoomed && layout.AdjustSplitRatio(group.root, app.activePaneID, dir, 0.05) {
			app.resizeAllPanes()
		}
		return true
	}
	if !ctrlHeld && altHeld && shiftHeld {
		if group.tiled && !group.zoomed {
			panes, _ := group.computeLayout(area, app.cfg.PaneGap, app.activePaneID)
			if neighborID, found := layout.FindNeighbor(panes, app.activePaneID, dir); found {
				if layout.SwapPanes(group.root, app.activePaneID, neighborID) {
					app.resizeAllPanes()
				}
			}
		}
		return true
	}
	return false
}

func (app *App) cycleMemberInActiveGroup(forward bool) {
	group := app.activeGroup()
	if group == nil {
		return
	}
	members := app.groupMembers[group.key]
	if len(members) <= 1 {
		return
	}
	currPos := 0
	for idx, memberID := range members {
		if memberID == app.activePaneID {
			currPos = idx
			break
		}
	}
	step := 1
	if !forward {
		step = -1
	}
	nextPos := (currPos + step + len(members)) % len(members)
	app.focusPane(members[nextPos])
}

// directionForKey mapeia teclas de direção (setas e vim motions) para uma
// direção de navegação entre painéis.
func directionForKey(key int32) (layout.Direction, bool) {
	switch key {
	case rl.KeyLeft, rl.KeyH:
		return layout.DirLeft, true
	case rl.KeyRight, rl.KeyL:
		return layout.DirRight, true
	case rl.KeyUp, rl.KeyK:
		return layout.DirUp, true
	case rl.KeyDown, rl.KeyJ:
		return layout.DirDown, true
	default:
		return 0, false
	}
}

func pressedDirectionKey() (layout.Direction, bool) {
	for _, key := range [...]int32{
		rl.KeyLeft, rl.KeyH,
		rl.KeyRight, rl.KeyL,
		rl.KeyUp, rl.KeyK,
		rl.KeyDown, rl.KeyJ,
	} {
		if rl.IsKeyPressed(key) {
			return directionForKey(key)
		}
	}
	return 0, false
}

func (app *App) handleVaultAction(act ui.VaultAction) {
	if act.UnlockMaster != "" && !app.vaultModal.Busy {
		app.vaultModal.Busy = true
		app.vaultModal.ErrorMsg = ""
		pwd := act.UnlockMaster
		go func() {
			app.vaultUnlockCh <- app.vault.Unlock(pwd)
		}()
	}
	if act.SaveEntry != nil {
		if err := app.vault.Upsert(*act.SaveEntry); err != nil {
			app.vaultModal.ErrorMsg = err.Error()
		} else {
			app.showToast("Perfil salvo: " + act.SaveEntry.Name)
		}
	}
	if act.DeleteName != "" {
		if err := app.vault.Delete(act.DeleteName); err != nil {
			app.showToast("Erro ao remover: " + err.Error())
		}
	}
	if act.LockVault {
		app.vault.Lock()
		app.showToast("Cofre trancado")
	}
	if act.FillEntry != nil {
		if focused := app.activePane(); focused != nil && focused.instance != nil && focused.instance.Session != nil {
			payload := act.FillEntry.Secret
			if act.FillEntry.SendEnter {
				payload += "\r"
			}
			_, _ = focused.instance.Session.Write([]byte(payload))
			focused.instance.ClearPasswordPrompt()
			app.notifiedPwdPrompt = false
		}
		app.vaultModal.Open = false
	}
}

func (app *App) Update() {
	if app.handleConfirmModalInput() {
		return
	}
	select {
	case err := <-app.vaultUnlockCh:
		app.vaultModal.Busy = false
		if err != nil {
			app.vaultModal.ErrorMsg = err.Error()
		} else {
			app.vaultModal.ErrorMsg = ""
		}
	default:
	}

	var exitedIDs []int
	for _, pane := range app.panes {
		if pane.instance != nil && pane.instance.Exited() {
			exitedIDs = append(exitedIDs, pane.id)
		}
	}
	if len(exitedIDs) > 0 {
		if len(app.panes)-len(exitedIDs) <= 0 {
			app.shouldQuit = true
			return
		}
		for _, id := range exitedIDs {
			app.closePaneByID(id)
		}
	}

	currWinW := rl.GetRenderWidth()
	currWinH := rl.GetRenderHeight()
	windowChanged := (currWinW != app.lastWinW) || (currWinH != app.lastWinH)
	app.lastWinW, app.lastWinH = currWinW, currWinH

	if reloaded, errMsg := app.pipeline.CheckHotReload(); errMsg != "" {
		app.showToast("Erro shader: " + errMsg)
	} else if reloaded {
		app.showToast("Hot-reload: " + app.pipeline.ActiveSummary())
	}

	groupsChanged := app.syncGroups()
	uiLayoutChanged := !app.settings.IsOpen && app.sessionUI.Update()
	if groupsChanged || uiLayoutChanged || windowChanged {
		app.resizeAllPanes()
	}

	if app.handleGroupRenameInput() {
		return
	}

	ctrlHeld := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl)
	shiftHeld := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
	altHeld := rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)
	uiShortcutUsed := uiLayoutChanged

	if !app.settings.IsOpen && app.handlePaneMouseInteraction() {
		uiShortcutUsed = true
	}

	openSettingsShortcut := ctrlHeld && !altHeld && (rl.IsKeyPressed(rl.KeyComma) ||
		(shiftHeld && (rl.IsKeyPressed(rl.KeyEqual) || rl.IsKeyPressed(rl.KeyKpAdd))))

	if openSettingsShortcut {
		app.settings.Toggle()
		uiShortcutUsed = true
	} else if app.settings.IsOpen {
		if app.settings.EditingField == "" && rl.IsKeyPressed(rl.KeyEscape) {
			app.settings.IsOpen = false
		} else {
			act := app.settings.HandleInput()
			app.handleSettingsAction(act)
		}
		uiShortcutUsed = true
	} else if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyP) {
		app.vaultModal.Toggle()
		uiShortcutUsed = true
	} else if app.vaultModal.Open {
		act := app.vaultModal.HandleInput(app.vault.IsUnlocked(), app.vault.Entries())
		app.handleVaultAction(act)
		uiShortcutUsed = true
	} else if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyF) {
		app.searchBar.Toggle()
		app.updateSearchHighlights(true)
		uiShortcutUsed = true
	} else if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyB) {
		if app.cycleSidebarState() {
			uiShortcutUsed = true
		}
	} else if app.searchBar.Open {
		act := app.searchBar.HandleInput()
		if act.Closed {
			app.updateSearchHighlights(false)
		} else if act.QueryChanged {
			app.searchBar.CurrentIdx = 0
			app.updateSearchHighlights(true)
		} else if act.Next && app.searchBar.MatchCount > 0 {
			app.searchBar.CurrentIdx = (app.searchBar.CurrentIdx + 1) % app.searchBar.MatchCount
			app.updateSearchHighlights(true)
		} else if act.Prev && app.searchBar.MatchCount > 0 {
			app.searchBar.CurrentIdx = (app.searchBar.CurrentIdx - 1 + app.searchBar.MatchCount) % app.searchBar.MatchCount
			app.updateSearchHighlights(true)
		}
		uiShortcutUsed = true
	} else if ctrlHeld && !shiftHeld && !altHeld && (rl.IsKeyPressed(rl.KeyEqual) || rl.IsKeyPressed(rl.KeyKpAdd)) {
		app.adjustFontSize(2)
		uiShortcutUsed = true
	} else if ctrlHeld && !shiftHeld && !altHeld && (rl.IsKeyPressed(rl.KeyMinus) || rl.IsKeyPressed(rl.KeyKpSubtract)) {
		app.adjustFontSize(-2)
		uiShortcutUsed = true
	} else if ctrlHeld && !shiftHeld && !altHeld && (rl.IsKeyPressed(rl.KeyZero) || rl.IsKeyPressed(rl.KeyKp0)) {
		app.resetFontSize()
		uiShortcutUsed = true
	} else if !ctrlHeld && shiftHeld && !altHeld && (rl.IsKeyPressed(rl.KeyPageUp) || rl.IsKeyPressedRepeat(rl.KeyPageUp)) {
		if focused := app.activePane(); focused != nil && focused.instance != nil {
			focused.instance.ScrollLines(max(1, focused.instance.Rows/2))
		}
		uiShortcutUsed = true
	} else if !ctrlHeld && shiftHeld && !altHeld && (rl.IsKeyPressed(rl.KeyPageDown) || rl.IsKeyPressedRepeat(rl.KeyPageDown)) {
		if focused := app.activePane(); focused != nil && focused.instance != nil {
			focused.instance.ScrollLines(-max(1, focused.instance.Rows/2))
		}
		uiShortcutUsed = true
	} else if app.handleTilingShortcuts(ctrlHeld, shiftHeld, altHeld) {
		uiShortcutUsed = true
	} else if ctrlHeld && shiftHeld && rl.IsKeyPressed(rl.KeyT) {
		if err := app.spawnPane("", "", false); err != nil {
			log.Println("Erro ao criar sessao:", err)
		}
		uiShortcutUsed = true
	} else if ctrlHeld && shiftHeld && !altHeld && rl.IsKeyPressed(rl.KeyC) {
		if focused := app.activePane(); focused != nil {
			app.copySelection(focused.instance)
		}
		uiShortcutUsed = true
	} else if ctrlHeld && shiftHeld && rl.IsKeyPressed(rl.KeyW) {
		app.requestClosePane(app.activePaneID)
		uiShortcutUsed = true
	} else if ctrlHeld && shiftHeld && rl.IsKeyPressed(rl.KeyS) {
		if altHeld {
			app.cycleShader(-1)
		} else {
			app.cycleShader(1)
		}
		uiShortcutUsed = true
	} else if ctrlHeld && shiftHeld && rl.IsKeyPressed(rl.KeyR) {
		app.reloadShadersAndConfig()
		uiShortcutUsed = true
	} else if ctrlHeld && shiftHeld && (rl.IsKeyPressed(rl.KeyUp) || rl.IsKeyPressedRepeat(rl.KeyUp)) {
		app.adjustOpacity(0.05)
		uiShortcutUsed = true
	} else if ctrlHeld && shiftHeld && (rl.IsKeyPressed(rl.KeyDown) || rl.IsKeyPressedRepeat(rl.KeyDown)) {
		app.adjustOpacity(-0.05)
		uiShortcutUsed = true
	} else if ctrlHeld && rl.IsKeyPressed(rl.KeyTab) && len(app.panes) > 1 {
		currIdx := app.indexOfPane(app.activePaneID)
		if shiftHeld {
			currIdx = (currIdx - 1 + len(app.panes)) % len(app.panes)
		} else {
			currIdx = (currIdx + 1) % len(app.panes)
		}
		app.focusPane(app.panes[currIdx].id)
		uiShortcutUsed = true
	} else if ctrlHeld && !shiftHeld {
		for keyCode := int32(rl.KeyOne); keyCode <= int32(rl.KeyNine); keyCode++ {
			if rl.IsKeyPressed(keyCode) {
				idx := int(keyCode - rl.KeyOne)
				if idx < len(app.panes) {
					app.focusPane(app.panes[idx].id)
				}
				uiShortcutUsed = true
				break
			}
		}
	}

	if focused := app.activePane(); focused != nil && focused.instance != nil {
		if focused.instance.PasswordPromptActive() {
			if !app.notifiedPwdPrompt && !app.settings.IsOpen {
				if !app.vaultModal.Open {
					app.vaultModal.Toggle()
				}
				app.notifiedPwdPrompt = true
			}
		} else {
			app.notifiedPwdPrompt = false
		}
	}

	if !uiShortcutUsed && !app.settings.IsOpen && !app.vaultModal.Open {
		focused := app.activePane()
		if focused != nil && focused.instance != nil {
			focused.instance.VT.Lock()
			appCursor := focused.instance.VT.Mode()&vt.ModeAppCursor != 0
			focused.instance.VT.Unlock()
			if terminal.HandleInput(focused.instance.Session, appCursor, focused.instance.BracketedPaste()) {
				focused.instance.ResetScroll()
				focused.instance.ClearPasswordPrompt()
			}
		}
	}
}

func (app *App) indexOfPane(paneID int) int {
	for idx, pane := range app.panes {
		if pane.id == paneID {
			return idx
		}
	}
	return 0
}

func (app *App) buildFrameUniforms(pane *paneState, paneRect, termBounds rl.Rectangle) render.FrameUniforms {
	var curRect rl.Rectangle
	if pane != nil && pane.instance != nil {
		pane.instance.VT.Lock()
		curVisible := pane.instance.VT.CursorVisible()
		curX, curY := pane.instance.VT.Cursor()
		pane.instance.VT.Unlock()

		if curVisible {
			curRect = rl.NewRectangle(
				(paneRect.X-termBounds.X)+10+float32(curX*app.charWidth),
				(paneRect.Y-termBounds.Y)+6+float32(curY*app.charHeight),
				float32(app.charWidth),
				float32(app.charHeight),
			)
			if !pane.hasLastCursor {
				pane.lastCursorRect = curRect
				pane.prevCursorRect = curRect
				pane.hasLastCursor = true
			} else if curRect != pane.lastCursorRect {
				pane.prevCursorRect = pane.lastCursorRect
				pane.lastCursorRect = curRect
				pane.cursorMoveTime = float32(rl.GetTime())
			}
		}
	}

	mouse := rl.GetMousePosition()
	termMouse := rl.NewVector2(mouse.X-termBounds.X, mouse.Y-termBounds.Y)

	var prevRect rl.Rectangle
	var moveTime float32
	if pane != nil {
		prevRect = pane.prevCursorRect
		moveTime = pane.cursorMoveTime
	}

	return render.FrameUniforms{
		Cursor:         curRect,
		PrevCursor:     prevRect,
		CursorMoveTime: moveTime,
		Mouse:          termMouse,
		Opacity:        app.opacity,
	}
}

func (app *App) drawPaneBorders(group *groupState, panes []layout.PaneBounds, gaps []layout.SplitGap) {
	if group == nil || (len(panes) <= 1 && !group.zoomed) {
		return
	}

	render.BeginOverlayBlend()
	defer rl.EndBlendMode()

	mouse := rl.GetMousePosition()
	for _, gap := range gaps {
		if app.draggingSplit == gap.Node || rl.CheckCollisionPointRec(mouse, gap.Rect) {
			rl.DrawRectangleRec(gap.Rect, rl.NewColor(97, 175, 239, 90))
		}
	}

	if app.cfg.PaneBorderSize <= 0 {
		return
	}

	unfocusedThickness := app.cfg.PaneBorderSize * 0.75
	if unfocusedThickness < 1 {
		unfocusedThickness = 1
	}

	for _, pane := range panes {
		isFocused := pane.PaneID == app.activePaneID
		borderColor := rl.NewColor(255, 255, 255, 22)
		thickness := unfocusedThickness
		if isFocused {
			thickness = app.cfg.PaneBorderSize
			if group.zoomed {
				borderColor = ui.Theme.Warning
			} else {
				borderColor = ui.Theme.Accent
			}
		}
		rl.DrawRectangleRoundedLinesEx(pane.Rect, 0.02, 8, thickness, borderColor)
	}
}

func (app *App) Draw() {
	rl.BeginDrawing()
	// Limpa com Blank (alpha 0) para que UI e terminal controlem o próprio alpha sem duplicação
	rl.ClearBackground(rl.Blank)

	tiledMap := make(map[string]bool, len(app.groups))
	for groupKey, group := range app.groups {
		if group.tiled {
			tiledMap[groupKey] = true
		}
	}

	state := ui.DrawState{
		Items:            app.buildSessionItems(),
		ActivePaneID:     app.activePaneID,
		Opacity:          app.opacity,
		TiledGroups:      tiledMap,
		RenamingGroupKey: app.renamingGroupKey,
		RenameBuffer:     app.renameBuffer,
	}

	openedSettingsThisFrame := false
	action := app.sessionUI.Draw(app.font, state)
	if !app.settings.IsOpen {
		if action.OpenSettings {
			app.settings.Toggle()
			openedSettingsThisFrame = true
		}
		if action.StartRenameKey != "" {
			if group, ok := app.groups[action.StartRenameKey]; ok && group.isCustom {
				app.renamingGroupKey = group.key
				app.renameBuffer = group.customName
			}
		}
		if action.ToggleTileGroup != "" {
			app.toggleGroupTiling(action.ToggleTileGroup)
		}
		if action.NewCustomGroup {
			app.createCustomGroup()
		}
		if action.NewSessionGroup != "" {
			app.spawnInGroup(action.NewSessionGroup, false)
		} else if action.NewSession {
			if err := app.spawnPane("", "", false); err != nil {
				log.Println("Erro ao criar sessao:", err)
			}
		}
		if action.SelectedPaneID != 0 && action.SelectedPaneID != app.activePaneID {
			app.focusPane(action.SelectedPaneID)
		}
		if action.ClosePaneID > 0 {
			app.requestClosePane(action.ClosePaneID)
		}
		if action.MovePaneID > 0 {
			if pane := app.paneByID[action.MovePaneID]; pane != nil {
				if action.MoveToGroupKey == "__ungroup__" {
					pane.customGroupID = ""
				} else if strings.HasPrefix(action.MoveToGroupKey, "custom:") {
					pane.customGroupID = action.MoveToGroupKey
				}
				app.syncGroups()
				app.resizeAllPanes()
				app.showToast("Sessao movida")
			}
		}
	}

	group := app.activeGroup()
	termBounds := app.terminalBounds()
	var paneLayouts []layout.PaneBounds
	var gaps []layout.SplitGap
	if group != nil {
		paneLayouts, gaps = group.computeLayout(termBounds, app.cfg.PaneGap, app.activePaneID)
	} else {
		paneLayouts = []layout.PaneBounds{{PaneID: app.activePaneID, Rect: termBounds}}
	}

	paneDraws := make([]render.PaneDraw, 0, len(paneLayouts))
	focusedRect := termBounds
	for _, paneLayout := range paneLayouts {
		pane := app.paneByID[paneLayout.PaneID]
		if pane == nil || pane.instance == nil {
			continue
		}
		if paneLayout.PaneID == app.activePaneID {
			focusedRect = paneLayout.Rect
		}
		targetInst := pane.instance
		isFocused := paneLayout.PaneID == app.activePaneID
		targetInst.SetCursorConfig(terminal.CursorConfig{
			Style:   app.cfg.CursorStyle,
			Blink:   app.cfg.IsCursorBlink(),
			Focused: isFocused,
		})
		paneDraws = append(paneDraws, render.PaneDraw{
			Bounds: paneLayout.Rect,
			Draw: func(offsetX, offsetY float32) {
				targetInst.Draw(app.fonts, app.cfg.FontSize, app.charWidth, app.charHeight, offsetX, offsetY)
			},
		})
	}

	uniforms := app.buildFrameUniforms(app.activePane(), focusedRect, termBounds)
	app.pipeline.RenderTerminalPanes(termBounds, paneDraws, uniforms)
	app.drawPaneBorders(group, paneLayouts, gaps)
	app.drawVisualBells(paneLayouts)

	render.BeginOverlayBlend()
	app.searchBar.Draw(app.font, focusedRect)

	if app.settings.IsOpen && !openedSettingsThisFrame {
		cfgAction := app.settings.Draw(app.font, app.cfg.SessionUI, app.opacity, app.pipeline.ActiveSummary(), app.cfg.Theme, app.cfg.FontFamily, app.availableFonts, app.cfg.PaneGap, app.cfg.PaneBorderSize)
		app.handleSettingsAction(cfgAction)
	}
	if app.vaultModal.Open {
		vAct := app.vaultModal.Draw(app.font, app.vault.Exists(), app.vault.IsUnlocked(), app.vault.Entries())
		app.handleVaultAction(vAct)
	}
	app.drawConfirmModal()
	if sb, ok := app.sessionUI.(*ui.Sidebar); ok && sb.IsPinned() {
		rl.DrawRectangleRoundedLinesEx(termBounds, 0.02, 10, 1.5, rl.NewColor(255, 250, 240, 36))
	}
	rl.EndBlendMode()

	app.drawToast()

	rl.EndDrawing()
}

func (app *App) drawVisualBells(panes []layout.PaneBounds) {
	const bellDuration = 220 * time.Millisecond
	render.BeginOverlayBlend()
	defer rl.EndBlendMode()
	for _, pb := range panes {
		pane := app.paneByID[pb.PaneID]
		if pane == nil || pane.instance == nil {
			continue
		}
		lastBell := pane.instance.LastBellTime()
		if lastBell.IsZero() {
			continue
		}
		elapsed := time.Since(lastBell)
		if elapsed < 0 || elapsed >= bellDuration {
			continue
		}
		decay := 1.0 - float32(elapsed)/float32(bellDuration)
		alpha := uint8(180 * decay)
		col := rl.NewColor(ui.Theme.Accent.R, ui.Theme.Accent.G, ui.Theme.Accent.B, alpha)
		rl.DrawRectangleLinesEx(pb.Rect, 2.5, col)
	}
}

func (app *App) drawConfirmModal() {
	if app.confirmClosePaneID == 0 && !app.confirmQuit {
		return
	}
	screenW := float32(rl.GetScreenWidth())
	screenH := float32(rl.GetScreenHeight())
	rl.DrawRectangle(0, 0, int32(screenW), int32(screenH), rl.NewColor(0, 0, 0, 140))

	boxW, boxH := float32(420), float32(150)
	boxRect := rl.NewRectangle((screenW-boxW)/2, (screenH-boxH)/2, boxW, boxH)
	ui.DrawShadow(boxRect, 0.55)
	rl.DrawRectangleRounded(boxRect, 0.08, 10, ui.Theme.Base)
	rl.DrawRectangleRoundedLinesEx(boxRect, 0.08, 10, 1.5, ui.Theme.BorderFocus)

	title := "Fechar painel?"
	msg := "Existe um processo em execucao neste painel."
	if app.confirmQuit {
		title = "Sair do Gemtty?"
		msg = "Existem processos em execucao em abas abertas."
	}
	rl.DrawTextEx(app.font, title, rl.NewVector2(boxRect.X+22, boxRect.Y+20), 18, 0, ui.Theme.TextPrimary)
	rl.DrawTextEx(app.font, msg, rl.NewVector2(boxRect.X+22, boxRect.Y+52), 14, 0, ui.Theme.TextMuted)

	mouse := rl.GetMousePosition()
	btnW, btnH := float32(110), float32(34)
	cancelRect := rl.NewRectangle(boxRect.X+boxW-btnW*2-34, boxRect.Y+boxH-btnH-18, btnW, btnH)
	confirmRect := rl.NewRectangle(boxRect.X+boxW-btnW-20, boxRect.Y+boxH-btnH-18, btnW, btnH)

	cancelBg := ui.Theme.Surface1
	if rl.CheckCollisionPointRec(mouse, cancelRect) {
		cancelBg = ui.Theme.Surface2
		if rl.IsMouseButtonPressed(rl.MouseLeftButton) {
			app.confirmClosePaneID = 0
			app.confirmQuit = false
		}
	}
	rl.DrawRectangleRounded(cancelRect, 0.2, 8, cancelBg)
	rl.DrawTextEx(app.font, "Cancelar (N)", rl.NewVector2(cancelRect.X+12, cancelRect.Y+9), 13, 0, ui.Theme.TextPrimary)

	confirmBg := ui.Theme.Danger
	if rl.CheckCollisionPointRec(mouse, confirmRect) {
		confirmBg.A = 220
		if rl.IsMouseButtonPressed(rl.MouseLeftButton) {
			if app.confirmQuit {
				app.confirmQuit = false
				app.shouldQuit = true
			} else if app.confirmClosePaneID != 0 {
				id := app.confirmClosePaneID
				app.confirmClosePaneID = 0
				app.closePaneByID(id)
			}
		}
	}
	rl.DrawRectangleRounded(confirmRect, 0.2, 8, confirmBg)
	rl.DrawTextEx(app.font, "Fechar (Y)", rl.NewVector2(confirmRect.X+18, confirmRect.Y+9), 13, 0, ui.Theme.Base)
}

func (app *App) drawToast() {
	if app.toastText == "" || time.Now().After(app.toastUntil) {
		return
	}
	alphaScale := float32(1.0)
	if rem := time.Until(app.toastUntil); rem < 300*time.Millisecond {
		alphaScale = float32(rem) / float32(300*time.Millisecond)
		if alphaScale < 0 {
			alphaScale = 0
		}
	}

	const fontSize = float32(14)
	size := rl.MeasureTextEx(app.font, app.toastText, fontSize, 0)
	padX, padY := float32(14), float32(8)
	boxW := size.X + padX*2
	boxH := size.Y + padY*2
	boxX := float32(rl.GetScreenWidth()) - boxW - 16
	boxY := float32(14)

	rect := rl.NewRectangle(boxX, boxY, boxW, boxH)
	render.BeginOverlayBlend()
	ui.DrawShadow(rect, 0.45)
	bg := ui.Theme.Surface0
	bg.A = uint8(float32(245) * alphaScale)
	border := ui.Theme.BorderSubtle
	border.A = uint8(float32(40) * alphaScale)
	fg := ui.Theme.TextPrimary
	fg.A = uint8(float32(255) * alphaScale)
	rl.DrawRectangleRounded(rect, 0.45, 10, bg)
	rl.DrawRectangleRoundedLinesEx(rect, 0.45, 10, 1, border)
	rl.DrawTextEx(app.font, app.toastText, rl.NewVector2(boxX+padX, boxY+padY), fontSize, 0, fg)
	rl.EndBlendMode()
}

func (app *App) Close() {
	for _, pane := range app.panes {
		pane.instance.Close()
	}
	app.pipeline.Close()
}
