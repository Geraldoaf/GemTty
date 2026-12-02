package terminal

import "github.com/hinshun/vt10x"

const DefaultScrollbackCap = 5000

type scrollCell struct {
	Char rune
	FG   vt10x.Color
	BG   vt10x.Color
	Mode int16
}

type Scrollback struct {
	lines [][]scrollCell
	cap   int
	head  int
	count int
}

func NewScrollback(capacity int) *Scrollback {
	if capacity <= 0 {
		capacity = DefaultScrollbackCap
	}
	return &Scrollback{
		lines: make([][]scrollCell, capacity),
		cap:   capacity,
	}
}

func (sb *Scrollback) Push(row []scrollCell) {
	if sb.cap <= 0 {
		return
	}
	cp := make([]scrollCell, len(row))
	copy(cp, row)

	if sb.count < sb.cap {
		idx := (sb.head + sb.count) % sb.cap
		sb.lines[idx] = cp
		sb.count++
		return
	}
	sb.lines[sb.head] = cp
	sb.head = (sb.head + 1) % sb.cap
}

func (sb *Scrollback) Len() int {
	return sb.count
}

func (sb *Scrollback) Line(idx int) []scrollCell {
	if idx < 0 || idx >= sb.count {
		return nil
	}
	realIdx := (sb.head + idx) % sb.cap
	return sb.lines[realIdx]
}

func (sb *Scrollback) Clear() {
	for i := range sb.lines {
		sb.lines[i] = nil
	}
	sb.head = 0
	sb.count = 0
}
