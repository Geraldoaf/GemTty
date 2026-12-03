package ui

import rl "github.com/gen2brain/raylib-go/raylib"

type SessionItem struct {
	ID              int
	Title           string
	WorkingDir      string
	CustomGroupID   string
	CustomGroupName string
	IsBusy          bool
}

type DrawState struct {
	Items            []SessionItem
	ActivePaneID     int
	Opacity          float32
	TiledGroups      map[string]bool
	RenamingGroupKey string
	RenameBuffer     string
}

type UIAction struct {
	SelectedPaneID  int
	NewSession      bool
	NewSessionGroup string
	NewCustomGroup  bool
	ToggleTileGroup string
	StartRenameKey  string
	ClosePaneID     int
	OpenSettings    bool
	MovePaneID      int
	MoveToGroupKey  string
}

type SessionUI interface {
	Update() bool
	TerminalBounds(screenWidth, screenHeight float32) rl.Rectangle
	GridBounds(screenWidth, screenHeight float32) rl.Rectangle
	Draw(font rl.Font, state DrawState) UIAction
}

func NewSessionUI(mode string) SessionUI {
	switch mode {
	case "topbar":
		return NewTopBar()
	case "none":
		return &HiddenUI{}
	default:
		return NewSidebar()
	}
}

// HiddenUI representa o modo sem barra visível (controle 100% por atalhos).
type HiddenUI struct{}

func (hiddenUI *HiddenUI) Update() bool { return false }

func (hiddenUI *HiddenUI) TerminalBounds(screenWidth, screenHeight float32) rl.Rectangle {
	return rl.NewRectangle(0, 0, screenWidth, screenHeight)
}

func (hiddenUI *HiddenUI) GridBounds(screenWidth, screenHeight float32) rl.Rectangle {
	return rl.NewRectangle(0, 0, screenWidth, screenHeight)
}

func (hiddenUI *HiddenUI) Draw(_ rl.Font, state DrawState) UIAction {
	return UIAction{}
}
