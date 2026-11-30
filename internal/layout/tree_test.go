package layout

import (
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestSplitDwindleAlternatesByAspectRatio(t *testing.T) {
	area := rl.NewRectangle(0, 0, 1000, 600)
	root := NewLeaf(1)

	// 1000x600 -> largura >= altura -> vertical (esquerda/direita)
	var splitDone bool
	root, splitDone = SplitDwindle(root, 1, 2, area, 6)
	if !splitDone || root.Axis != AxisVertical {
		t.Fatalf("esperado split vertical no primeiro nível, obtido axis=%v done=%v", root.Axis, splitDone)
	}

	// Agora painel 2 tem ~497x600 (altura > largura) -> horizontal (cima/baixo)
	root, splitDone = SplitDwindle(root, 2, 3, area, 6)
	if !splitDone {
		t.Fatalf("esperado split no painel 2")
	}
	if root.Second == nil || root.Second.Axis != AxisHorizontal {
		t.Fatalf("esperado split horizontal no segundo nível (dwindle), obtido %#v", root.Second)
	}

	panes, gaps := ComputeLayout(root, area, 6)
	if len(panes) != 3 {
		t.Fatalf("esperado 3 painéis, obtido %d", len(panes))
	}
	if len(gaps) != 2 {
		t.Fatalf("esperado 2 divisórias, obtido %d", len(gaps))
	}
}

func TestFindNeighborAndRemovePane(t *testing.T) {
	area := rl.NewRectangle(0, 0, 1000, 600)
	root := NewLeaf(1)
	root, _ = SplitDwindle(root, 1, 2, area, 6)
	root, _ = SplitDwindle(root, 2, 3, area, 6)

	panes, _ := ComputeLayout(root, area, 6)

	if nextID, found := FindNeighbor(panes, 1, DirRight); !found || nextID != 2 {
		t.Errorf("vizinho à direita de 1 = (%d, %v), esperado (2, true)", nextID, found)
	}
	if nextID, found := FindNeighbor(panes, 2, DirDown); !found || nextID != 3 {
		t.Errorf("vizinho abaixo de 2 = (%d, %v), esperado (3, true)", nextID, found)
	}
	if nextID, found := FindNeighbor(panes, 3, DirLeft); !found || nextID != 1 {
		t.Errorf("vizinho à esquerda de 3 = (%d, %v), esperado (1, true)", nextID, found)
	}

	// Remove painel 2 -> painel 3 sobe no lugar do split direito
	nextRoot, nextFocus, removed := RemovePane(root, 2)
	if !removed || nextFocus != 3 {
		t.Fatalf("RemovePane(2) = (nextFocus=%d, removed=%v), esperado (3, true)", nextFocus, removed)
	}
	remainingPanes, _ := ComputeLayout(nextRoot, area, 6)
	if len(remainingPanes) != 2 {
		t.Fatalf("esperado 2 painéis restantes, obtido %d", len(remainingPanes))
	}
}

func TestToggleParentAxisAndAdjustRatio(t *testing.T) {
	area := rl.NewRectangle(0, 0, 1000, 600)
	root := NewLeaf(1)
	root, _ = SplitDwindle(root, 1, 2, area, 6)

	if !ToggleParentAxis(root, 2) || root.Axis != AxisHorizontal {
		t.Fatalf("ToggleParentAxis deveria mudar para AxisHorizontal, obtido %v", root.Axis)
	}

	if !AdjustSplitRatio(root, 1, DirDown, 0.10) {
		t.Fatalf("AdjustSplitRatio deveria ajustar o split horizontal")
	}
	if root.Ratio < 0.59 || root.Ratio > 0.61 {
		t.Fatalf("Ratio esperado ~0.60, obtido %v", root.Ratio)
	}
}
