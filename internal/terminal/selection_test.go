package terminal

import "testing"

func TestSelectionNormalizedAndContains(t *testing.T) {
	sel := Selection{
		Active:   true,
		Dragging: true,
		Mode:     SelectionChar,
		Anchor:   CellPos{Col: 8, Row: 2},
		End:      CellPos{Col: 3, Row: 1},
	}

	start, end := sel.Normalized()
	if start != (CellPos{Col: 3, Row: 1}) || end != (CellPos{Col: 8, Row: 2}) {
		t.Fatalf("Normalized() = (%v, %v), want ({3 1}, {8 2})", start, end)
	}

	if sel.Contains(2, 1) {
		t.Fatalf("expected (2,1) not to be contained")
	}
	if !sel.Contains(3, 1) || !sel.Contains(9, 1) {
		t.Fatalf("expected (3,1) and (9,1) to be contained")
	}
	if !sel.Contains(0, 2) || !sel.Contains(8, 2) {
		t.Fatalf("expected (0,2) and (8,2) to be contained")
	}
	if sel.Contains(9, 2) {
		t.Fatalf("expected (9,2) not to be contained")
	}
}

func TestWordBounds(t *testing.T) {
	line := []rune("echo /usr/local/bin --flag  end")

	s, e := WordBounds(line, 7) // inside /usr/local/bin
	if got := string(line[s : e+1]); got != "/usr/local/bin" {
		t.Fatalf("WordBounds(7) = %q, want %q", got, "/usr/local/bin")
	}

	s, e = WordBounds(line, 26) // inside spaces
	if got := string(line[s : e+1]); got != "  " {
		t.Fatalf("WordBounds(26) = %q, want %q", got, "  ")
	}
}

func TestExtractTextMultiline(t *testing.T) {
	grid := []string{
		"hello world   ",
		"second line   ",
		"third         ",
	}

	sel := Selection{
		Active: true,
		Mode:   SelectionChar,
		Anchor: CellPos{Col: 6, Row: 0},
		End:    CellPos{Col: 4, Row: 2},
	}

	got := sel.ExtractText(14, 3, func(col, row int) rune {
		return rune(grid[row][col])
	})
	want := "world\nsecond line\nthird"
	if got != want {
		t.Fatalf("ExtractText() = %q, want %q", got, want)
	}
}
