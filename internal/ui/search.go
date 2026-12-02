package ui

import (
	"fmt"
	"unicode/utf8"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type SearchBar struct {
	Open       bool
	Query      string
	MatchCount int
	CurrentIdx int
}

type SearchAction struct {
	QueryChanged bool
	Next         bool
	Prev         bool
	Closed       bool
}

func NewSearchBar() *SearchBar {
	return &SearchBar{}
}

func (s *SearchBar) Toggle() {
	s.Open = !s.Open
	if !s.Open {
		s.MatchCount = 0
		s.CurrentIdx = 0
	}
}

func (s *SearchBar) HandleInput() SearchAction {
	var act SearchAction
	if !s.Open {
		return act
	}

	if rl.IsKeyPressed(rl.KeyEscape) {
		s.Open = false
		s.MatchCount = 0
		s.CurrentIdx = 0
		act.Closed = true
		return act
	}

	for key := rl.GetCharPressed(); key > 0; key = rl.GetCharPressed() {
		if key >= 32 {
			s.Query += string(key)
			act.QueryChanged = true
		}
	}

	if rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace) {
		if len(s.Query) > 0 {
			_, lastSize := utf8.DecodeLastRuneInString(s.Query)
			s.Query = s.Query[:len(s.Query)-lastSize]
			act.QueryChanged = true
		}
	}

	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		shiftHeld := rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)
		if shiftHeld {
			act.Prev = true
		} else {
			act.Next = true
		}
	}

	return act
}

func (s *SearchBar) Draw(font rl.Font, bounds rl.Rectangle) {
	if !s.Open {
		return
	}

	const barW = float32(310)
	const barH = float32(34)
	x := bounds.X + bounds.Width - barW - 14
	if x < bounds.X+8 {
		x = bounds.X + 8
	}
	y := bounds.Y + 10
	rect := rl.NewRectangle(x, y, barW, barH)

	rl.DrawRectangleRounded(rect, 0.2, 6, rl.NewColor(24, 28, 36, 235))
	rl.DrawRectangleRoundedLinesEx(rect, 0.2, 6, 1.5, rl.NewColor(97, 175, 239, 200))

	displayText := s.Query
	if displayText == "" {
		displayText = "Buscar..."
		rl.DrawTextEx(font, displayText, rl.NewVector2(x+10, y+8), 15, 0, rl.NewColor(120, 128, 145, 220))
	} else {
		rl.DrawTextEx(font, displayText, rl.NewVector2(x+10, y+8), 15, 0, rl.NewColor(225, 230, 240, 255))
	}

	var status string
	if s.Query != "" {
		if s.MatchCount == 0 {
			status = "0/0"
		} else {
			status = fmt.Sprintf("%d/%d", s.CurrentIdx+1, s.MatchCount)
		}
		rl.DrawTextEx(font, status, rl.NewVector2(x+barW-58, y+9), 14, 0, rl.NewColor(171, 178, 191, 230))
	}
}
