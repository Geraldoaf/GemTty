package terminal

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	brailleBlockStart rune = 0x2800
	brailleBlockEnd   rune = 0x28FF
	returnArrowRune   rune = 0x21B5
)

type glyphRect struct {
	x int32
	y int32
	w int32
	h int32
}

type brailleBitPosition struct {
	mask uint8
	col  int
	row  int
}

var brailleBitMap = [8]brailleBitPosition{
	{mask: 0x01, col: 0, row: 0},
	{mask: 0x02, col: 0, row: 1},
	{mask: 0x04, col: 0, row: 2},
	{mask: 0x40, col: 0, row: 3},
	{mask: 0x08, col: 1, row: 0},
	{mask: 0x10, col: 1, row: 1},
	{mask: 0x20, col: 1, row: 2},
	{mask: 0x80, col: 1, row: 3},
}

func isProceduralGlyph(ch rune) bool {
	return (ch >= brailleBlockStart && ch <= brailleBlockEnd) || ch == returnArrowRune
}

func drawProceduralGlyph(ch rune, cellX, cellY float32, cellWidth, cellHeight int, color rl.Color) {
	if ch >= brailleBlockStart && ch <= brailleBlockEnd {
		for _, rect := range brailleDotRects(ch, cellX, cellY, cellWidth, cellHeight) {
			rl.DrawRectangle(rect.x, rect.y, rect.w, rect.h, color)
		}
		return
	}

	if ch == returnArrowRune {
		for _, rect := range returnArrowRects(cellX, cellY, cellWidth, cellHeight) {
			rl.DrawRectangle(rect.x, rect.y, rect.w, rect.h, color)
		}
	}
}

func brailleDotRects(ch rune, cellX, cellY float32, cellWidth, cellHeight int) []glyphRect {
	if ch <= brailleBlockStart || ch > brailleBlockEnd || cellWidth <= 0 || cellHeight <= 0 {
		return nil
	}

	pattern := uint8(ch - brailleBlockStart)
	dotW := maxInt32(2, int32(math.Round(float64(cellWidth)*0.35)))
	dotH := maxInt32(2, int32(math.Round(float64(cellHeight)*0.18)))

	rects := make([]glyphRect, 0, 8)
	for _, bit := range brailleBitMap {
		if pattern&bit.mask == 0 {
			continue
		}
		centerX := float64(cellX) + float64(cellWidth)*(float64(bit.col)+0.5)/2.0
		centerY := float64(cellY) + float64(cellHeight)*(float64(bit.row)+0.5)/4.0

		rectX := int32(math.Round(centerX - float64(dotW)/2.0))
		rectY := int32(math.Round(centerY - float64(dotH)/2.0))
		rects = append(rects, glyphRect{
			x: rectX,
			y: rectY,
			w: dotW,
			h: dotH,
		})
	}
	return rects
}

func returnArrowRects(cellX, cellY float32, cellWidth, cellHeight int) []glyphRect {
	if cellWidth <= 0 || cellHeight <= 0 {
		return nil
	}

	stroke := maxInt32(1, int32(math.Round(float64(cellWidth)*0.12)))
	leftX := int32(math.Round(float64(cellX) + float64(cellWidth)*0.20))
	rightX := int32(math.Round(float64(cellX) + float64(cellWidth)*0.74))
	topY := int32(math.Round(float64(cellY) + float64(cellHeight)*0.26))
	midY := int32(math.Round(float64(cellY) + float64(cellHeight)*0.64))

	if rightX <= leftX {
		rightX = leftX + 2
	}
	if midY <= topY {
		midY = topY + 2
	}

	headSize := maxInt32(2, int32(math.Round(float64(cellHeight)*0.12)))
	rects := make([]glyphRect, 0, 2+int(headSize)*2)

	// Haste vertical à direita
	rects = append(rects, glyphRect{
		x: rightX,
		y: topY,
		w: stroke,
		h: midY - topY + stroke,
	})
	// Haste horizontal até a ponta da seta
	rects = append(rects, glyphRect{
		x: leftX,
		y: midY,
		w: rightX - leftX + stroke,
		h: stroke,
	})
	// Pontas da seta apontando para a esquerda
	for step := int32(1); step <= headSize; step++ {
		rects = append(rects, glyphRect{
			x: leftX + step,
			y: midY - step,
			w: stroke,
			h: stroke,
		})
		rects = append(rects, glyphRect{
			x: leftX + step,
			y: midY + step,
			w: stroke,
			h: stroke,
		})
	}
	return rects
}

func maxInt32(leftVal, rightVal int32) int32 {
	if leftVal > rightVal {
		return leftVal
	}
	return rightVal
}
