package ui

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func drawTextVCentered(font rl.Font, text string, x, rectY, rectH, fontSize float32, color rl.Color) {
	sz := rl.MeasureTextEx(font, text, fontSize, 0)
	y := rectY + (rectH-sz.Y)/2
	rl.DrawTextEx(font, text, rl.NewVector2(x, y), fontSize, 0, color)
}

func DrawIconSidebar(cx, cy, s float32, pinned bool, color rl.Color) {
	w := s
	h := s * 0.82
	r := rl.NewRectangle(cx-w/2, cy-h/2, w, h)
	rl.DrawRectangleRoundedLinesEx(r, 0.25, 4, 1.4, color)
	divX := r.X + w*0.36
	rl.DrawLineEx(rl.NewVector2(divX, r.Y+1), rl.NewVector2(divX, r.Y+h-1), 1.4, color)
	if pinned {
		fill := rl.NewRectangle(r.X+1.5, r.Y+1.5, w*0.36-2, h-3)
		rl.DrawRectangleRounded(fill, 0.2, 4, color)
	}
}

func DrawIconChevron(cx, cy, s float32, expanded bool, color rl.Color) {
	half := s * 0.34
	if expanded {
		p1 := rl.NewVector2(cx-half, cy-half*0.45)
		p2 := rl.NewVector2(cx, cy+half*0.55)
		p3 := rl.NewVector2(cx+half, cy-half*0.45)
		rl.DrawLineEx(p1, p2, 1.6, color)
		rl.DrawLineEx(p2, p3, 1.6, color)
		return
	}
	p1 := rl.NewVector2(cx-half*0.45, cy-half)
	p2 := rl.NewVector2(cx+half*0.55, cy)
	p3 := rl.NewVector2(cx-half*0.45, cy+half)
	rl.DrawLineEx(p1, p2, 1.6, color)
	rl.DrawLineEx(p2, p3, 1.6, color)
}

func DrawIconTile(cx, cy, s float32, color rl.Color) {
	gap := float32(2)
	boxW := (s - gap) / 2
	boxH := s * 0.82
	x0 := cx - s/2
	y0 := cy - boxH/2
	rl.DrawRectangleRoundedLinesEx(rl.NewRectangle(x0, y0, boxW, boxH), 0.25, 4, 1.3, color)
	rl.DrawRectangleRoundedLinesEx(rl.NewRectangle(x0+boxW+gap, y0, boxW, boxH), 0.25, 4, 1.3, color)
}

func DrawIconPlus(cx, cy, s float32, color rl.Color) {
	half := s * 0.38
	rl.DrawLineEx(rl.NewVector2(cx-half, cy), rl.NewVector2(cx+half, cy), 1.6, color)
	rl.DrawLineEx(rl.NewVector2(cx, cy-half), rl.NewVector2(cx, cy+half), 1.6, color)
}

func DrawIconClose(cx, cy, s float32, color rl.Color) {
	half := s * 0.32
	rl.DrawLineEx(rl.NewVector2(cx-half, cy-half), rl.NewVector2(cx+half, cy+half), 1.5, color)
	rl.DrawLineEx(rl.NewVector2(cx+half, cy-half), rl.NewVector2(cx-half, cy+half), 1.5, color)
}

func DrawIconTerminal(cx, cy, s float32, color rl.Color) {
	half := s * 0.36
	p1 := rl.NewVector2(cx-half, cy-half*0.7)
	p2 := rl.NewVector2(cx-half*0.15, cy)
	p3 := rl.NewVector2(cx-half, cy+half*0.7)
	rl.DrawLineEx(p1, p2, 1.5, color)
	rl.DrawLineEx(p2, p3, 1.5, color)
	rl.DrawLineEx(rl.NewVector2(cx+half*0.1, cy+half*0.65), rl.NewVector2(cx+half, cy+half*0.65), 1.5, color)
}

func DrawIconGear(cx, cy, s float32, color rl.Color) {
	rOuter := s * 0.34
	rInner := s * 0.16
	rl.DrawCircleLinesV(rl.NewVector2(cx, cy), rOuter, color)
	rl.DrawCircleLinesV(rl.NewVector2(cx, cy), rInner, color)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		x1 := cx + float32(math.Cos(ang))*(rOuter-0.5)
		y1 := cy + float32(math.Sin(ang))*(rOuter-0.5)
		x2 := cx + float32(math.Cos(ang))*(rOuter+2.2)
		y2 := cy + float32(math.Sin(ang))*(rOuter+2.2)
		rl.DrawLineEx(rl.NewVector2(x1, y1), rl.NewVector2(x2, y2), 1.6, color)
	}
}

func DrawIconFolder(cx, cy, s float32, color rl.Color) {
	w := s
	h := s * 0.76
	x0 := cx - w/2
	y0 := cy - h/2
	tabW := w * 0.44
	tabH := h * 0.24
	rl.DrawRectangleRounded(rl.NewRectangle(x0, y0, tabW, tabH+1), 0.35, 4, color)
	rl.DrawRectangleRoundedLinesEx(rl.NewRectangle(x0, y0+tabH*0.7, w, h-tabH*0.7), 0.22, 4, 1.4, color)
}

func DrawIconLayers(cx, cy, s float32, color rl.Color) {
	hw := s * 0.44
	hh := s * 0.22
	top := rl.NewVector2(cx, cy-hh*1.3)
	right := rl.NewVector2(cx+hw, cy-hh*0.2)
	bottom := rl.NewVector2(cx, cy+hh*0.9)
	left := rl.NewVector2(cx-hw, cy-hh*0.2)
	rl.DrawLineEx(top, right, 1.4, color)
	rl.DrawLineEx(right, bottom, 1.4, color)
	rl.DrawLineEx(bottom, left, 1.4, color)
	rl.DrawLineEx(left, top, 1.4, color)
	off := hh * 1.15
	rl.DrawLineEx(rl.NewVector2(left.X, left.Y+off), rl.NewVector2(bottom.X, bottom.Y+off), 1.4, color)
	rl.DrawLineEx(rl.NewVector2(bottom.X, bottom.Y+off), rl.NewVector2(right.X, right.Y+off), 1.4, color)
}
