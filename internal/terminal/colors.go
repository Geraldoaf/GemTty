package terminal

import (
	"gemtty/internal/vt"

	rl "github.com/gen2brain/raylib-go/raylib"
)

var (
	DefaultFGColor = rl.NewColor(242, 239, 234, 255)
	DefaultBGColor = rl.NewColor(15, 13, 14, 255)
	CursorColor    = rl.NewColor(245, 197, 66, 185)
	SelectionColor = rl.NewColor(245, 197, 66, 65)
)

var xtermCubeLevels = [6]uint8{0, 95, 135, 175, 215, 255}

var defaultANSIPalette = ansiPalette

func SetANSIColor(idx int, c rl.Color) {
	if idx >= 0 && idx < len(ansiPalette) {
		ansiPalette[idx] = c
	}
}

func ResetANSIPalette() {
	ansiPalette = defaultANSIPalette
}

func GetANSIPalette() [16]rl.Color {
	return ansiPalette
}

var ansiPalette = [16]rl.Color{
	rl.NewColor(30, 34, 42, 255),    // 0: Black
	rl.NewColor(224, 108, 117, 255), // 1: Red
	rl.NewColor(152, 195, 121, 255), // 2: Green
	rl.NewColor(229, 192, 123, 255), // 3: Yellow
	rl.NewColor(97, 175, 239, 255),  // 4: Blue
	rl.NewColor(198, 120, 221, 255), // 5: Magenta
	rl.NewColor(86, 182, 194, 255),  // 6: Cyan
	rl.NewColor(171, 178, 191, 255), // 7: LightGrey
	rl.NewColor(92, 99, 112, 255),   // 8: DarkGrey
	rl.NewColor(240, 128, 136, 255), // 9: LightRed
	rl.NewColor(170, 217, 138, 255), // 10: LightGreen
	rl.NewColor(242, 208, 138, 255), // 11: LightYellow
	rl.NewColor(120, 194, 255, 255), // 12: LightBlue
	rl.NewColor(216, 145, 238, 255), // 13: LightMagenta
	rl.NewColor(110, 205, 217, 255), // 14: LightCyan
	rl.NewColor(255, 255, 255, 255), // 15: White
}

func vtColorToRaylib(c vt.Color, isBG bool) rl.Color {
	if c.IsDefaultFG() {
		return DefaultFGColor
	}
	if c.IsDefaultBG() {
		return DefaultBGColor
	}
	if c.IsIndexed() {
		idx := c.Index()
		if idx < 16 {
			return ansiPalette[idx]
		}
		if idx < 232 {
			cubeIndex := int(idx - 16)
			red := xtermCubeLevels[cubeIndex/36]
			green := xtermCubeLevels[(cubeIndex/6)%6]
			blue := xtermCubeLevels[cubeIndex%6]
			return rl.NewColor(red, green, blue, 255)
		}
		gray := uint8(8 + int(idx-232)*10)
		return rl.NewColor(gray, gray, gray, 255)
	}
	if c.IsRGB() {
		r, g, b := c.RGB()
		return rl.NewColor(r, g, b, 255)
	}
	if isBG {
		return DefaultBGColor
	}
	return DefaultFGColor
}
