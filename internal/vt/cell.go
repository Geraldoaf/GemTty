package vt

import "unicode"

// Color represents a terminal cell color with explicit tagging so default,
// indexed (0-255), and 24-bit RGB colors never collide.
type Color uint32

const (
	colorTagShift = 24
	colorTagMask  = 0xFF << colorTagShift

	colorTagDefaultFG Color = 0 << colorTagShift
	colorTagDefaultBG Color = 1 << colorTagShift
	colorTagIndexed   Color = 2 << colorTagShift
	colorTagRGB       Color = 3 << colorTagShift

	// ColorDefaultFG represents the terminal's default foreground color.
	ColorDefaultFG Color = colorTagDefaultFG
	// ColorDefaultBG represents the terminal's default background color.
	ColorDefaultBG Color = colorTagDefaultBG
)

// ColorIndexed returns an indexed palette color (0..255).
func ColorIndexed(n uint8) Color {
	return colorTagIndexed | Color(n)
}

// ColorRGB returns a 24-bit TrueColor value.
func ColorRGB(r, g, b uint8) Color {
	return colorTagRGB | (Color(r) << 16) | (Color(g) << 8) | Color(b)
}

// IsDefaultFG reports whether c is the default foreground color.
func (c Color) IsDefaultFG() bool {
	return c == ColorDefaultFG
}

// IsDefaultBG reports whether c is the default background color.
func (c Color) IsDefaultBG() bool {
	return c == ColorDefaultBG
}

// IsIndexed reports whether c is an indexed 0-255 palette color.
func (c Color) IsIndexed() bool {
	return (c & colorTagMask) == colorTagIndexed
}

// IsRGB reports whether c is a 24-bit TrueColor value.
func (c Color) IsRGB() bool {
	return (c & colorTagMask) == colorTagRGB
}

// Index returns the 0-255 palette index if c is indexed, or 0 otherwise.
func (c Color) Index() uint8 {
	if !c.IsIndexed() {
		return 0
	}
	return uint8(c & 0xFF)
}

// RGB returns the 8-bit red, green, and blue components if c is an RGB color,
// or (0, 0, 0) otherwise.
func (c Color) RGB() (r, g, b uint8) {
	if !c.IsRGB() {
		return 0, 0, 0
	}
	return uint8((c >> 16) & 0xFF), uint8((c >> 8) & 0xFF), uint8(c & 0xFF)
}

// Attr is a bitmask of SGR cell attributes and wide-glyph markers.
type Attr uint16

const (
	AttrBold Attr = 1 << iota
	AttrDim
	AttrItalic
	AttrUnderline
	AttrBlink
	AttrReverse
	AttrHidden
	AttrStrikethrough
	AttrWide
	AttrWideContinuation
)

// Cell represents a single character cell on the terminal grid.
type Cell struct {
	Char   rune
	FG     Color
	BG     Color
	Attr   Attr
	LinkID uint32
}

func blankCell(fg, bg Color) Cell {
	return Cell{
		Char: ' ',
		FG:   fg,
		BG:   bg,
	}
}

type runeRange struct {
	lo rune
	hi rune
}

var wideRuneRanges = []runeRange{
	{0x1100, 0x115F},   // Hangul Jamo init. consonants
	{0x231A, 0x231B},   // Watch, Hourglass
	{0x2329, 0x232A},   // Left/Right-Pointing Angle Bracket
	{0x23E9, 0x23EC},   // Fast-forward/rewind symbols
	{0x23F0, 0x23F0},   // Alarm clock
	{0x23F3, 0x23F3},   // Hourglass with flowing sand
	{0x25FD, 0x25FE},   // White/Black medium small square
	{0x2614, 0x2615},   // Umbrella, Hot beverage
	{0x2648, 0x2653},   // Zodiac
	{0x267F, 0x267F},   // Wheelchair symbol
	{0x2693, 0x2693},   // Anchor
	{0x26A1, 0x26A1},   // High voltage
	{0x26AA, 0x26AB},   // Medium white/black circle
	{0x26BD, 0x26BE},   // Soccer ball, Baseball
	{0x26C4, 0x26C5},   // Snowman, Sun behind cloud
	{0x26CE, 0x26CE},   // Ophiuchus
	{0x26D4, 0x26D4},   // No entry
	{0x26EA, 0x26EA},   // Church
	{0x26F2, 0x26F3},   // Fountain, Flag in hole
	{0x26F5, 0x26F5},   // Sailboat
	{0x26FA, 0x26FA},   // Tent
	{0x26FD, 0x26FD},   // Fuel pump
	{0x2705, 0x2705},   // White heavy check mark
	{0x270A, 0x270B},   // Raised fist/hand
	{0x2728, 0x2728},   // Sparkles
	{0x274C, 0x274C},   // Cross mark
	{0x274E, 0x274E},   // Cross mark
	{0x2753, 0x2755},   // Question/exclamation ornaments
	{0x2757, 0x2757},   // Heavy exclamation mark
	{0x2795, 0x2797},   // Heavy plus/minus/division
	{0x27B0, 0x27B0},   // Curly loop
	{0x27BF, 0x27BF},   // Double curly loop
	{0x2B1B, 0x2B1C},   // Black/White large square
	{0x2B50, 0x2B50},   // White medium star
	{0x2B55, 0x2B55},   // Heavy large circle
	{0x2E80, 0x303E},   // CJK Radicals .. CJK Symbols and Punctuation
	{0x3041, 0x33FF},   // Hiragana, Katakana, Bopomofo, Hangul Compat, Kanbun, CJK Enclosed/Compat
	{0x3400, 0x4DBF},   // CJK Unified Ideographs Extension A
	{0x4E00, 0x9FFF},   // CJK Unified Ideographs
	{0xA960, 0xA97C},   // Hangul Jamo Extended-A
	{0xAC00, 0xD7A3},   // Hangul Syllables
	{0xF900, 0xFAFF},   // CJK Compatibility Ideographs
	{0xFE10, 0xFE19},   // Vertical forms
	{0xFE30, 0xFE6B},   // CJK Compatibility Forms .. Small Form Variants
	{0xFF01, 0xFF60},   // Fullwidth ASCII variants
	{0xFFE0, 0xFFE6},   // Fullwidth symbol variants
	{0x1F004, 0x1F004}, // Mahjong tile red dragon
	{0x1F0CF, 0x1F0CF}, // Playing card black joker
	{0x1F18E, 0x1F18E}, // Negative squared AB
	{0x1F191, 0x1F19A}, // Squared CL .. VS
	{0x1F1E6, 0x1F1FF}, // Regional indicator symbols
	{0x1F200, 0x1F2FF}, // Enclosed Ideographic Supplement
	{0x1F300, 0x1F64F}, // Misc Symbols and Pictographs, Emoticons
	{0x1F680, 0x1F6FF}, // Transport and Map Symbols
	{0x1F900, 0x1FAFF}, // Supplemental Symbols and Pictographs, Extended-A
	{0x20000, 0x2FFFD}, // CJK Extension B..F
	{0x30000, 0x3FFFD}, // CJK Extension G..
}

func inRuneRanges(r rune, ranges []runeRange) bool {
	lo, hi := 0, len(ranges)-1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		rg := ranges[mid]
		if r < rg.lo {
			hi = mid - 1
		} else if r > rg.hi {
			lo = mid + 1
		} else {
			return true
		}
	}
	return false
}

// runeWidth returns the terminal column width (0, 1, or 2) of r.
func runeWidth(r rune) int {
	if r < 0x20 || (r >= 0x7F && r < 0xA0) {
		return 0
	}
	if r >= 0x20 && r <= 0x7E {
		return 1
	}
	// Combining marks, format characters, Hangul Jamo medial/final, variation selectors.
	if (r >= 0x1160 && r <= 0x11FF) ||
		(r >= 0x200B && r <= 0x200F) ||
		(r >= 0x202A && r <= 0x202E) ||
		(r >= 0x2060 && r <= 0x206F) ||
		(r >= 0xFE00 && r <= 0xFE0F) ||
		(r >= 0xE0100 && r <= 0xE01EF) ||
		unicode.Is(unicode.Mn, r) ||
		unicode.Is(unicode.Me, r) ||
		unicode.Is(unicode.Cf, r) {
		return 0
	}
	if inRuneRanges(r, wideRuneRanges) {
		return 2
	}
	return 1
}
