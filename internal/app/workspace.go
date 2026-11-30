package app

import (
	"gemtty/internal/layout"
	"gemtty/internal/terminal"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type paneState struct {
	id             int
	instance       *terminal.Instance
	customGroupID  string
	lastCursorRect rl.Rectangle
	prevCursorRect rl.Rectangle
	cursorMoveTime float32
	hasLastCursor  bool
}

type groupState struct {
	key           string
	isCustom      bool
	customName    string
	tiled         bool
	zoomed        bool
	root          *layout.Node
	focusedPaneID int
}

func (group *groupState) syncMembers(memberIDs []int, area rl.Rectangle, gap float32) {
	if len(memberIDs) == 0 {
		group.root = nil
		group.focusedPaneID = 0
		group.zoomed = false
		return
	}

	memberSet := make(map[int]bool, len(memberIDs))
	for _, paneID := range memberIDs {
		memberSet[paneID] = true
	}

	// Remove folhas que saíram do grupo (por cd ou fechamento)
	existingLeaves := collectLeafIDs(group.root)
	for _, leafID := range existingLeaves {
		if !memberSet[leafID] {
			var nextFocus int
			group.root, nextFocus, _ = layout.RemovePane(group.root, leafID)
			if group.focusedPaneID == leafID {
				group.focusedPaneID = nextFocus
			}
		}
	}

	// Garante foco válido dentro do grupo
	if !memberSet[group.focusedPaneID] {
		group.focusedPaneID = memberIDs[0]
	}

	// Adiciona novos membros à árvore BSP via split dwindle
	presentSet := make(map[int]bool, len(memberIDs))
	for _, leafID := range collectLeafIDs(group.root) {
		presentSet[leafID] = true
	}
	for _, paneID := range memberIDs {
		if presentSet[paneID] {
			continue
		}
		if group.root == nil {
			group.root = layout.NewLeaf(paneID)
		} else {
			targetID := group.focusedPaneID
			if !presentSet[targetID] {
				targetID = layout.FirstPaneID(group.root)
			}
			group.root, _ = layout.SplitDwindle(group.root, targetID, paneID, area, gap)
		}
		presentSet[paneID] = true
	}

	if len(memberIDs) <= 1 {
		group.zoomed = false
	}
}

func (group *groupState) computeLayout(area rl.Rectangle, gap float32, activePaneID int) ([]layout.PaneBounds, []layout.SplitGap) {
	if !group.tiled || group.zoomed || group.root == nil || group.root.IsLeaf() {
		targetID := activePaneID
		if targetID == 0 {
			targetID = group.focusedPaneID
		}
		return []layout.PaneBounds{{
			PaneID: targetID,
			Rect:   area,
		}}, nil
	}
	return layout.ComputeLayout(group.root, area, gap)
}

func (group *groupState) paneRect(area rl.Rectangle, gap float32, targetPaneID int) rl.Rectangle {
	panes, _ := group.computeLayout(area, gap, targetPaneID)
	for _, pane := range panes {
		if pane.PaneID == targetPaneID {
			return pane.Rect
		}
	}
	return area
}

func collectLeafIDs(node *layout.Node) []int {
	if node == nil {
		return nil
	}
	if node.IsLeaf() {
		return []int{node.PaneID}
	}
	left := collectLeafIDs(node.First)
	right := collectLeafIDs(node.Second)
	return append(left, right...)
}
