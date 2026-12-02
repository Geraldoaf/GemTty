package terminal

import (
	"strings"
	"unicode"
)

type SelectionMode int

const (
	SelectionChar SelectionMode = iota
	SelectionWord
	SelectionLine
)

type CellPos struct {
	Col int
	Row int
}

type Selection struct {
	Active   bool
	Dragging bool
	Mode     SelectionMode
	Anchor   CellPos
	End      CellPos
}

func (s *Selection) Clear() {
	s.Active = false
	s.Dragging = false
	s.Mode = SelectionChar
	s.Anchor = CellPos{}
	s.End = CellPos{}
}

func (s *Selection) HasSelection() bool {
	if !s.Active {
		return false
	}
	if s.Mode == SelectionChar && !s.Dragging && s.Anchor == s.End {
		return false
	}
	return true
}

func (s *Selection) Normalized() (CellPos, CellPos) {
	a, b := s.Anchor, s.End
	if a.Row > b.Row || (a.Row == b.Row && a.Col > b.Col) {
		return b, a
	}
	return a, b
}

func (s *Selection) Contains(col, row int) bool {
	if !s.HasSelection() {
		return false
	}
	start, end := s.Normalized()
	if row < start.Row || row > end.Row {
		return false
	}
	if start.Row == end.Row {
		return col >= start.Col && col <= end.Col
	}
	if row == start.Row {
		return col >= start.Col
	}
	if row == end.Row {
		return col <= end.Col
	}
	return true
}

func isWordRune(ch rune) bool {
	if unicode.IsLetter(ch) || unicode.IsDigit(ch) {
		return true
	}
	switch ch {
	case '_', '-', '.', '/', ':':
		return true
	default:
		return false
	}
}

// WordBounds retorna os limites [startCol, endCol] da palavra ou sequência de espaços sob col.
func WordBounds(rowRunes []rune, col int) (int, int) {
	if len(rowRunes) == 0 {
		return 0, 0
	}
	if col < 0 {
		col = 0
	}
	if col >= len(rowRunes) {
		col = len(rowRunes) - 1
	}

	target := rowRunes[col]
	if target == 0 {
		target = ' '
	}

	match := func(ch rune) bool {
		if ch == 0 {
			ch = ' '
		}
		if unicode.IsSpace(target) {
			return unicode.IsSpace(ch)
		}
		if isWordRune(target) {
			return isWordRune(ch)
		}
		return ch == target
	}

	startCol := col
	for startCol > 0 && match(rowRunes[startCol-1]) {
		startCol--
	}
	endCol := col
	for endCol+1 < len(rowRunes) && match(rowRunes[endCol+1]) {
		endCol++
	}
	return startCol, endCol
}

// ExtractText extrai o texto selecionado entre start e end, removendo espaços à direita de cada linha.
func (s *Selection) ExtractText(cols, rows int, cellAt func(col, row int) rune) string {
	if !s.HasSelection() || cols <= 0 || rows <= 0 {
		return ""
	}
	start, end := s.Normalized()
	if start.Row < 0 {
		start.Row = 0
	}
	if end.Row >= rows {
		end.Row = rows - 1
	}
	if start.Row > end.Row {
		return ""
	}

	var out strings.Builder
	for r := start.Row; r <= end.Row; r++ {
		cStart := 0
		cEnd := cols - 1
		if r == start.Row {
			cStart = start.Col
		}
		if r == end.Row {
			cEnd = end.Col
		}
		if cStart < 0 {
			cStart = 0
		}
		if cEnd >= cols {
			cEnd = cols - 1
		}

		var line strings.Builder
		for c := cStart; c <= cEnd; c++ {
			ch := cellAt(c, r)
			if ch == 0 {
				ch = ' '
			}
			line.WriteRune(ch)
		}
		trimmed := strings.TrimRight(line.String(), " ")
		out.WriteString(trimmed)
		if r < end.Row {
			out.WriteByte('\n')
		}
	}
	return out.String()
}
