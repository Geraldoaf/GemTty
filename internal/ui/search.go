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

	const barW = float32(320)
	const barH = float32(38)
	x := bounds.X + bounds.Width - barW - 16
	if x < bounds.X+8 {
		x = bounds.X + 8
	}
	y := bounds.Y + 12
	rect := rl.NewRectangle(x, y, barW, barH)

	DrawCard(rect, 0.35)
	DrawInputBox(font, rl.NewRectangle(x+4, y+4, barW-74, barH-8), s.Query, "Buscar...", true, false)

	if s.Query != "" {
		status := "0/0"
		badgeCol := Theme.Surface1
		textCol := Theme.TextMuted
		if s.MatchCount > 0 {
			status = fmt.Sprintf("%d/%d", s.CurrentIdx+1, s.MatchCount)
			badgeCol = Theme.AccentSoft
			textCol = Theme.Accent
		}
		badge := rl.NewRectangle(x+barW-64, y+7, 56, barH-14)
		rl.DrawRectangleRounded(badge, 0.35, 6, badgeCol)
		sz := rl.MeasureTextEx(font, status, 13, 0)
		rl.DrawTextEx(font, status, rl.NewVector2(badge.X+(badge.Width-sz.X)/2, badge.Y+(badge.Height-sz.Y)/2), 13, 0, textCol)
	}
}
