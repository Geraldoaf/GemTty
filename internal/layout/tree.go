package layout

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type Axis int

const (
	AxisVertical Axis = iota
	AxisHorizontal
)

type Direction int

const (
	DirLeft Direction = iota
	DirRight
	DirUp
	DirDown
)

const (
	minSplitRatio = float32(0.15)
	maxSplitRatio = float32(0.85)
)

type Node struct {
	PaneID int
	Axis   Axis
	Ratio  float32
	First  *Node
	Second *Node
}

type PaneBounds struct {
	PaneID int
	Rect   rl.Rectangle
}

type SplitGap struct {
	Node *Node
	Axis Axis
	Rect rl.Rectangle
}

func NewLeaf(paneID int) *Node {
	return &Node{
		PaneID: paneID,
		Ratio:  0.5,
	}
}

func (node *Node) IsLeaf() bool {
	return node != nil && node.First == nil && node.Second == nil
}

// SplitDwindle divide o painel alvo seguindo a heurística dwindle (estilo Hyprland):
// largura >= altura -> divisão vertical (lado a lado); caso contrário -> horizontal (cima/baixo).
func SplitDwindle(root *Node, targetPaneID int, newPaneID int, area rl.Rectangle, gap float32) (*Node, bool) {
	if root == nil {
		return NewLeaf(newPaneID), true
	}

	panes, _ := ComputeLayout(root, area, gap)
	axis := AxisVertical
	for _, pane := range panes {
		if pane.PaneID == targetPaneID {
			if pane.Rect.Width < pane.Rect.Height {
				axis = AxisHorizontal
			}
			break
		}
	}

	return SplitAxis(root, targetPaneID, newPaneID, axis)
}

func SplitAxis(root *Node, targetPaneID int, newPaneID int, axis Axis) (*Node, bool) {
	if root == nil {
		return NewLeaf(newPaneID), true
	}
	if root.IsLeaf() {
		if root.PaneID != targetPaneID {
			return root, false
		}
		return &Node{
			Axis:   axis,
			Ratio:  0.5,
			First:  NewLeaf(targetPaneID),
			Second: NewLeaf(newPaneID),
		}, true
	}

	if nextFirst, splitDone := SplitAxis(root.First, targetPaneID, newPaneID, axis); splitDone {
		root.First = nextFirst
		return root, true
	}
	if nextSecond, splitDone := SplitAxis(root.Second, targetPaneID, newPaneID, axis); splitDone {
		root.Second = nextSecond
		return root, true
	}
	return root, false
}

// RemovePane remove o painel alvo e promove o nó irmão, retornando a nova raiz e o próximo PaneID para foco.
func RemovePane(root *Node, targetPaneID int) (*Node, int, bool) {
	if root == nil {
		return nil, 0, false
	}
	if root.IsLeaf() {
		if root.PaneID == targetPaneID {
			return nil, 0, true
		}
		return root, 0, false
	}

	if root.First != nil && root.First.IsLeaf() && root.First.PaneID == targetPaneID {
		return root.Second, FirstPaneID(root.Second), true
	}
	if root.Second != nil && root.Second.IsLeaf() && root.Second.PaneID == targetPaneID {
		return root.First, FirstPaneID(root.First), true
	}

	if nextFirst, nextFocus, removed := RemovePane(root.First, targetPaneID); removed {
		root.First = nextFirst
		return root, nextFocus, true
	}
	if nextSecond, nextFocus, removed := RemovePane(root.Second, targetPaneID); removed {
		root.Second = nextSecond
		return root, nextFocus, true
	}
	return root, 0, false
}

func FirstPaneID(root *Node) int {
	if root == nil {
		return 0
	}
	if root.IsLeaf() {
		return root.PaneID
	}
	if root.First != nil {
		return FirstPaneID(root.First)
	}
	return FirstPaneID(root.Second)
}

func ComputeLayout(root *Node, area rl.Rectangle, gap float32) ([]PaneBounds, []SplitGap) {
	if root == nil {
		return nil, nil
	}
	var panes []PaneBounds
	var gaps []SplitGap
	collectLayout(root, area, gap, &panes, &gaps)
	return panes, gaps
}

func collectLayout(node *Node, area rl.Rectangle, gap float32, panes *[]PaneBounds, gaps *[]SplitGap) {
	if node == nil {
		return
	}
	if node.IsLeaf() {
		*panes = append(*panes, PaneBounds{
			PaneID: node.PaneID,
			Rect:   clampRect(area),
		})
		return
	}

	ratio := clampRatio(node.Ratio)
	halfGap := gap / 2

	if node.Axis == AxisVertical {
		splitX := area.X + area.Width*ratio
		firstW := splitX - area.X - halfGap
		secondX := splitX + halfGap
		secondW := area.X + area.Width - secondX

		firstRect := clampRect(rl.NewRectangle(area.X, area.Y, firstW, area.Height))
		secondRect := clampRect(rl.NewRectangle(secondX, area.Y, secondW, area.Height))

		handleW := gap
		if handleW < 8 {
			handleW = 8
		}
		*gaps = append(*gaps, SplitGap{
			Node: node,
			Axis: AxisVertical,
			Rect: rl.NewRectangle(splitX-handleW/2, area.Y, handleW, area.Height),
		})

		collectLayout(node.First, firstRect, gap, panes, gaps)
		collectLayout(node.Second, secondRect, gap, panes, gaps)
		return
	}

	splitY := area.Y + area.Height*ratio
	firstH := splitY - area.Y - halfGap
	secondY := splitY + halfGap
	secondH := area.Y + area.Height - secondY

	firstRect := clampRect(rl.NewRectangle(area.X, area.Y, area.Width, firstH))
	secondRect := clampRect(rl.NewRectangle(area.X, secondY, area.Width, secondH))

	handleH := gap
	if handleH < 8 {
		handleH = 8
	}
	*gaps = append(*gaps, SplitGap{
		Node: node,
		Axis: AxisHorizontal,
		Rect: rl.NewRectangle(area.X, splitY-handleH/2, area.Width, handleH),
	})

	collectLayout(node.First, firstRect, gap, panes, gaps)
	collectLayout(node.Second, secondRect, gap, panes, gaps)
}

func FindNeighbor(panes []PaneBounds, currentPaneID int, dir Direction) (int, bool) {
	var currentRect rl.Rectangle
	foundCurrent := false
	for _, pane := range panes {
		if pane.PaneID == currentPaneID {
			currentRect = pane.Rect
			foundCurrent = true
			break
		}
	}
	if !foundCurrent {
		return 0, false
	}

	currCenterX := currentRect.X + currentRect.Width/2
	currCenterY := currentRect.Y + currentRect.Height/2

	bestPaneID := 0
	bestScore := math.MaxFloat64

	for _, candidate := range panes {
		if candidate.PaneID == currentPaneID {
			continue
		}
		candCenterX := candidate.Rect.X + candidate.Rect.Width/2
		candCenterY := candidate.Rect.Y + candidate.Rect.Height/2

		deltaX := float64(candCenterX - currCenterX)
		deltaY := float64(candCenterY - currCenterY)

		var primaryDist float64
		var secondaryDist float64
		var alignedOverlap float32

		switch dir {
		case DirLeft:
			if deltaX >= -1 {
				continue
			}
			primaryDist = -deltaX
			secondaryDist = math.Abs(deltaY)
			alignedOverlap = axisOverlap(currentRect.Y, currentRect.Y+currentRect.Height, candidate.Rect.Y, candidate.Rect.Y+candidate.Rect.Height)
		case DirRight:
			if deltaX <= 1 {
				continue
			}
			primaryDist = deltaX
			secondaryDist = math.Abs(deltaY)
			alignedOverlap = axisOverlap(currentRect.Y, currentRect.Y+currentRect.Height, candidate.Rect.Y, candidate.Rect.Y+candidate.Rect.Height)
		case DirUp:
			if deltaY >= -1 {
				continue
			}
			primaryDist = -deltaY
			secondaryDist = math.Abs(deltaX)
			alignedOverlap = axisOverlap(currentRect.X, currentRect.X+currentRect.Width, candidate.Rect.X, candidate.Rect.X+candidate.Rect.Width)
		case DirDown:
			if deltaY <= 1 {
				continue
			}
			primaryDist = deltaY
			secondaryDist = math.Abs(deltaX)
			alignedOverlap = axisOverlap(currentRect.X, currentRect.X+currentRect.Width, candidate.Rect.X, candidate.Rect.X+candidate.Rect.Width)
		}

		// Prioriza painéis que realmente compartilham projeção no eixo perpendicular
		overlapPenalty := 0.0
		if alignedOverlap <= 0 {
			overlapPenalty = 10000.0
		}
		score := overlapPenalty + primaryDist + secondaryDist*0.35
		if score < bestScore {
			bestScore = score
			bestPaneID = candidate.PaneID
		}
	}

	return bestPaneID, bestPaneID != 0
}

// ToggleParentAxis alterna o eixo do split pai (vertical <-> horizontal) estilo Hyprland togglesplit.
func ToggleParentAxis(root *Node, targetPaneID int) bool {
	parent := findParentNode(root, targetPaneID)
	if parent == nil {
		return false
	}
	if parent.Axis == AxisVertical {
		parent.Axis = AxisHorizontal
	} else {
		parent.Axis = AxisVertical
	}
	return true
}

// SwapParentChildren inverte a ordem dos filhos (First <-> Second) do split pai de targetPaneID.
func SwapParentChildren(root *Node, targetPaneID int) bool {
	parent := findParentNode(root, targetPaneID)
	if parent == nil {
		return false
	}
	parent.First, parent.Second = parent.Second, parent.First
	parent.Ratio = clampRatio(1 - parent.Ratio)
	return true
}

// SwapPanes troca as posições de dois painéis folha na árvore BSP.
func SwapPanes(root *Node, paneA, paneB int) bool {
	if root == nil || paneA == paneB {
		return false
	}
	leafA := findLeafNode(root, paneA)
	leafB := findLeafNode(root, paneB)
	if leafA == nil || leafB == nil {
		return false
	}
	leafA.PaneID, leafB.PaneID = leafB.PaneID, leafA.PaneID
	return true
}

func findLeafNode(node *Node, targetPaneID int) *Node {
	if node == nil {
		return nil
	}
	if node.IsLeaf() {
		if node.PaneID == targetPaneID {
			return node
		}
		return nil
	}
	if found := findLeafNode(node.First, targetPaneID); found != nil {
		return found
	}
	return findLeafNode(node.Second, targetPaneID)
}

// AdjustSplitRatio ajusta a proporção do split ancestral correspondente à direção pedida.
func AdjustSplitRatio(root *Node, targetPaneID int, dir Direction, step float32) bool {
	desiredAxis := AxisVertical
	if dir == DirUp || dir == DirDown {
		desiredAxis = AxisHorizontal
	}

	ancestors := collectAncestors(root, targetPaneID)
	if len(ancestors) == 0 {
		return false
	}

	for idx := len(ancestors) - 1; idx >= 0; idx-- {
		ancestor := ancestors[idx]
		if ancestor.node.Axis != desiredAxis {
			continue
		}
		delta := step
		if dir == DirLeft || dir == DirUp {
			delta = -step
		}
		// Se o painel estiver no ramo Second e quisermos crescer na direção do ramo, inverte quando apropriado
		_ = ancestor.inSecond
		ancestor.node.Ratio = clampRatio(ancestor.node.Ratio + delta)
		return true
	}
	return false
}

func SetSplitRatioFromPointer(gap SplitGap, area rl.Rectangle, pointer rl.Vector2) bool {
	if gap.Node == nil {
		return false
	}
	if gap.Axis == AxisVertical {
		if area.Width <= 0 {
			return false
		}
		gap.Node.Ratio = clampRatio((pointer.X - area.X) / area.Width)
		return true
	}
	if area.Height <= 0 {
		return false
	}
	gap.Node.Ratio = clampRatio((pointer.Y - area.Y) / area.Height)
	return true
}

// FindNodeBounds retorna o retângulo total da subárvore do nó split informado (útil para resize com mouse).
func FindSplitArea(root *Node, targetSplit *Node, area rl.Rectangle, gap float32) (rl.Rectangle, bool) {
	if root == nil || targetSplit == nil {
		return rl.Rectangle{}, false
	}
	if root == targetSplit {
		return area, true
	}
	if root.IsLeaf() {
		return rl.Rectangle{}, false
	}

	ratio := clampRatio(root.Ratio)
	halfGap := gap / 2
	var firstRect, secondRect rl.Rectangle
	if root.Axis == AxisVertical {
		splitX := area.X + area.Width*ratio
		firstRect = clampRect(rl.NewRectangle(area.X, area.Y, splitX-area.X-halfGap, area.Height))
		secondRect = clampRect(rl.NewRectangle(splitX+halfGap, area.Y, area.X+area.Width-(splitX+halfGap), area.Height))
	} else {
		splitY := area.Y + area.Height*ratio
		firstRect = clampRect(rl.NewRectangle(area.X, area.Y, area.Width, splitY-area.Y-halfGap))
		secondRect = clampRect(rl.NewRectangle(area.X, splitY+halfGap, area.Width, area.Y+area.Height-(splitY+halfGap)))
	}

	if rect, found := FindSplitArea(root.First, targetSplit, firstRect, gap); found {
		return rect, true
	}
	return FindSplitArea(root.Second, targetSplit, secondRect, gap)
}

type ancestorLink struct {
	node     *Node
	inSecond bool
}

func collectAncestors(root *Node, targetPaneID int) []ancestorLink {
	if root == nil || root.IsLeaf() {
		return nil
	}
	if containsPane(root.First, targetPaneID) {
		rest := collectAncestors(root.First, targetPaneID)
		return append([]ancestorLink{{node: root, inSecond: false}}, rest...)
	}
	if containsPane(root.Second, targetPaneID) {
		rest := collectAncestors(root.Second, targetPaneID)
		return append([]ancestorLink{{node: root, inSecond: true}}, rest...)
	}
	return nil
}

func findParentNode(root *Node, targetPaneID int) *Node {
	if root == nil || root.IsLeaf() {
		return nil
	}
	if (root.First != nil && root.First.IsLeaf() && root.First.PaneID == targetPaneID) ||
		(root.Second != nil && root.Second.IsLeaf() && root.Second.PaneID == targetPaneID) {
		return root
	}
	if parent := findParentNode(root.First, targetPaneID); parent != nil {
		return parent
	}
	return findParentNode(root.Second, targetPaneID)
}

func containsPane(node *Node, targetPaneID int) bool {
	if node == nil {
		return false
	}
	if node.IsLeaf() {
		return node.PaneID == targetPaneID
	}
	return containsPane(node.First, targetPaneID) || containsPane(node.Second, targetPaneID)
}

func axisOverlap(startA, endA, startB, endB float32) float32 {
	overlapStart := startA
	if startB > overlapStart {
		overlapStart = startB
	}
	overlapEnd := endA
	if endB < overlapEnd {
		overlapEnd = endB
	}
	return overlapEnd - overlapStart
}

func clampRatio(ratio float32) float32 {
	if ratio < minSplitRatio {
		return minSplitRatio
	}
	if ratio > maxSplitRatio {
		return maxSplitRatio
	}
	return ratio
}

func clampRect(rect rl.Rectangle) rl.Rectangle {
	if rect.Width < 1 {
		rect.Width = 1
	}
	if rect.Height < 1 {
		rect.Height = 1
	}
	return rect
}
