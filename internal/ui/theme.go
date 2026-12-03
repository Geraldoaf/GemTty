package ui

import (
	"fmt"
	"gemtty/internal/config"
	"gemtty/internal/terminal"
	"sort"
	"strconv"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

var Theme = struct {
	Base         rl.Color
	Mantle       rl.Color
	Surface0     rl.Color
	Surface1     rl.Color
	Surface2     rl.Color
	BorderSubtle rl.Color
	BorderFocus  rl.Color
	Accent       rl.Color
	AccentSoft   rl.Color
	TextPrimary  rl.Color
	TextMuted    rl.Color
	Success      rl.Color
	Danger       rl.Color
	Warning      rl.Color
}{
	Base:         rl.NewColor(15, 13, 14, 255),
	Mantle:       rl.NewColor(12, 10, 11, 255),
	Surface0:     rl.NewColor(22, 20, 21, 255),
	Surface1:     rl.NewColor(33, 30, 32, 255),
	Surface2:     rl.NewColor(48, 43, 46, 255),
	BorderSubtle: rl.NewColor(255, 250, 240, 20),
	BorderFocus:  rl.NewColor(245, 197, 66, 220),
	Accent:       rl.NewColor(245, 197, 66, 255),
	AccentSoft:   rl.NewColor(245, 197, 66, 42),
	TextPrimary:  rl.NewColor(242, 239, 234, 255),
	TextMuted:    rl.NewColor(158, 150, 144, 255),
	Success:      rl.NewColor(152, 209, 142, 255),
	Danger:       rl.NewColor(242, 109, 120, 255),
	Warning:      rl.NewColor(245, 197, 66, 255),
}

func DrawShadow(rect rl.Rectangle, roundness float32) {
	offsets := []struct {
		pad   float32
		yOff  float32
		alpha uint8
	}{
		{6, 5, 14},
		{4, 3, 22},
		{2, 2, 32},
	}
	for _, o := range offsets {
		r := rl.NewRectangle(rect.X-o.pad/2, rect.Y-o.pad/2+o.yOff, rect.Width+o.pad, rect.Height+o.pad)
		rl.DrawRectangleRounded(r, roundness, 10, rl.NewColor(0, 0, 0, o.alpha))
	}
}

func DrawCard(rect rl.Rectangle, roundness float32) {
	DrawShadow(rect, roundness)
	rl.DrawRectangleRounded(rect, roundness, 10, Theme.Surface0)
	rl.DrawRectangleRoundedLinesEx(rect, roundness, 10, 1, Theme.BorderSubtle)
}

func DrawButton(font rl.Font, rect rl.Rectangle, label string, primary, hovered bool) bool {
	bg := Theme.Surface1
	fg := Theme.TextPrimary
	border := Theme.BorderSubtle
	if primary {
		bg = Theme.AccentSoft
		fg = Theme.Accent
		border = rl.NewColor(137, 180, 250, 110)
		if hovered {
			bg = rl.NewColor(137, 180, 250, 75)
		}
	} else if hovered {
		bg = Theme.Surface2
	}

	rl.DrawRectangleRounded(rect, 0.25, 8, bg)
	rl.DrawRectangleRoundedLinesEx(rect, 0.25, 8, 1, border)

	const fontSize = float32(13)
	sz := rl.MeasureTextEx(font, label, fontSize, 0)
	tx := rect.X + (rect.Width-sz.X)/2
	ty := rect.Y + (rect.Height-sz.Y)/2
	rl.DrawTextEx(font, label, rl.NewVector2(tx, ty), fontSize, 0, fg)

	return hovered && rl.IsMouseButtonPressed(rl.MouseLeftButton)
}

func DrawInputBox(font rl.Font, rect rl.Rectangle, text, placeholder string, focused, masked bool) {
	bg := Theme.Mantle
	border := Theme.BorderSubtle
	thick := float32(1)
	if focused {
		border = Theme.BorderFocus
		thick = 1.5
	}

	rl.DrawRectangleRounded(rect, 0.22, 8, bg)
	rl.DrawRectangleRoundedLinesEx(rect, 0.22, 8, thick, border)

	display := text
	if masked {
		display = strings.Repeat("*", len([]rune(text)))
	}

	const fontSize = float32(15)
	tx := rect.X + 12
	ty := rect.Y + (rect.Height-fontSize)/2

	if display == "" && placeholder != "" {
		rl.DrawTextEx(font, placeholder, rl.NewVector2(tx, ty), fontSize, 0, Theme.TextMuted)
	} else if display != "" {
		rl.DrawTextEx(font, display, rl.NewVector2(tx, ty), fontSize, 0, Theme.TextPrimary)
	}

	if focused && int(rl.GetTime()*1000/500)%2 == 0 {
		cx := tx
		if display != "" {
			sz := rl.MeasureTextEx(font, display, fontSize, 0)
			cx += sz.X + 1
		}
		rl.DrawRectangle(int32(cx), int32(ty-1), 2, int32(fontSize)+2, Theme.Accent)
	}
}

func DrawKeycap(font rl.Font, x, y float32, key, desc string) float32 {
	const fontSize = float32(12)
	kSz := rl.MeasureTextEx(font, key, fontSize, 0)
	capW := kSz.X + 12
	capH := float32(20)
	capRect := rl.NewRectangle(x, y, capW, capH)

	rl.DrawRectangleRounded(capRect, 0.3, 6, Theme.Surface1)
	rl.DrawRectangleRoundedLinesEx(capRect, 0.3, 6, 1, Theme.BorderSubtle)
	rl.DrawTextEx(font, key, rl.NewVector2(x+6, y+(capH-fontSize)/2), fontSize, 0, Theme.TextPrimary)

	dX := x + capW + 6
	rl.DrawTextEx(font, desc, rl.NewVector2(dX, y+(capH-fontSize)/2), fontSize, 0, Theme.TextMuted)
	dSz := rl.MeasureTextEx(font, desc, fontSize, 0)
	return dX + dSz.X + 14
}

type ThemePreset struct {
	Name   string
	Base   rl.Color
	Mantle rl.Color
	Surf0  rl.Color
	Surf1  rl.Color
	Surf2  rl.Color
	Accent rl.Color
	Text   rl.Color
	Muted  rl.Color
}

var themePresets = []ThemePreset{
	{
		Name:   "canario",
		Base:   rl.NewColor(15, 13, 14, 255),
		Mantle: rl.NewColor(12, 10, 11, 255),
		Surf0:  rl.NewColor(22, 20, 21, 255),
		Surf1:  rl.NewColor(33, 30, 32, 255),
		Surf2:  rl.NewColor(48, 43, 46, 255),
		Accent: rl.NewColor(245, 197, 66, 255),
		Text:   rl.NewColor(242, 239, 234, 255),
		Muted:  rl.NewColor(158, 150, 144, 255),
	},
	{
		Name:   "catppuccin",
		Base:   rl.NewColor(24, 24, 37, 255),
		Mantle: rl.NewColor(17, 17, 27, 255),
		Surf0:  rl.NewColor(30, 30, 46, 255),
		Surf1:  rl.NewColor(49, 50, 68, 255),
		Surf2:  rl.NewColor(69, 71, 90, 255),
		Accent: rl.NewColor(137, 180, 250, 255),
		Text:   rl.NewColor(205, 214, 244, 255),
		Muted:  rl.NewColor(147, 153, 178, 255),
	},
	{
		Name:   "tokyo-night",
		Base:   rl.NewColor(26, 27, 38, 255),
		Mantle: rl.NewColor(22, 22, 30, 255),
		Surf0:  rl.NewColor(36, 40, 59, 255),
		Surf1:  rl.NewColor(41, 46, 66, 255),
		Surf2:  rl.NewColor(59, 66, 97, 255),
		Accent: rl.NewColor(122, 162, 247, 255),
		Text:   rl.NewColor(192, 202, 245, 255),
		Muted:  rl.NewColor(115, 122, 162, 255),
	},
	{
		Name:   "gruvbox",
		Base:   rl.NewColor(40, 40, 40, 255),
		Mantle: rl.NewColor(29, 32, 33, 255),
		Surf0:  rl.NewColor(50, 48, 47, 255),
		Surf1:  rl.NewColor(60, 56, 54, 255),
		Surf2:  rl.NewColor(80, 73, 69, 255),
		Accent: rl.NewColor(250, 189, 47, 255),
		Text:   rl.NewColor(235, 219, 178, 255),
		Muted:  rl.NewColor(168, 153, 132, 255),
	},
	{
		Name:   "dracula",
		Base:   rl.NewColor(40, 42, 54, 255),
		Mantle: rl.NewColor(33, 34, 44, 255),
		Surf0:  rl.NewColor(52, 55, 70, 255),
		Surf1:  rl.NewColor(68, 71, 90, 255),
		Surf2:  rl.NewColor(98, 114, 164, 255),
		Accent: rl.NewColor(189, 147, 249, 255),
		Text:   rl.NewColor(248, 248, 242, 255),
		Muted:  rl.NewColor(139, 146, 178, 255),
	},
}

var customThemes = map[string]config.ColorOverrides{}

func RegisterCustomThemes(custom map[string]config.ColorOverrides) {
	customThemes = make(map[string]config.ColorOverrides, len(custom))
	for k, v := range custom {
		customThemes[k] = v
	}
}

func FormatHexColor(c rl.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func CurrentColorOverrides() config.ColorOverrides {
	pal := terminal.GetANSIPalette()
	ansi := make([]string, len(pal))
	for i, c := range pal {
		ansi[i] = FormatHexColor(c)
	}
	return config.ColorOverrides{
		Background: FormatHexColor(terminal.DefaultBGColor),
		Foreground: FormatHexColor(terminal.DefaultFGColor),
		Sidebar:    FormatHexColor(Theme.Mantle),
		Accent:     FormatHexColor(Theme.Accent),
		Cursor:     FormatHexColor(terminal.CursorColor),
		ANSI:       ansi,
	}
}

func AvailableThemes() []string {
	names := make([]string, 0, len(themePresets)+len(customThemes))
	for _, p := range themePresets {
		names = append(names, p.Name)
	}
	if len(customThemes) > 0 {
		customNames := make([]string, 0, len(customThemes))
		for k := range customThemes {
			customNames = append(customNames, k)
		}
		sort.Strings(customNames)
		names = append(names, customNames...)
	}
	return names
}

func ParseHexColor(hex string) (rl.Color, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 && len(s) != 8 {
		return rl.Color{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return rl.Color{}, false
	}
	if len(s) == 6 {
		return rl.NewColor(uint8((v>>16)&0xFF), uint8((v>>8)&0xFF), uint8(v&0xFF), 255), true
	}
	return rl.NewColor(uint8((v>>24)&0xFF), uint8((v>>16)&0xFF), uint8((v>>8)&0xFF), uint8(v&0xFF)), true
}

func ApplyTheme(name string, overrides *config.ColorOverrides) {
	p := themePresets[0]
	target := strings.ToLower(strings.TrimSpace(name))
	var customBase *config.ColorOverrides
	for _, candidate := range themePresets {
		if candidate.Name == target {
			p = candidate
			break
		}
	}
	if ct, ok := customThemes[target]; ok {
		ctCopy := ct
		customBase = &ctCopy
	}

	Theme.Base = p.Base
	Theme.Mantle = p.Mantle
	Theme.Surface0 = p.Surf0
	Theme.Surface1 = p.Surf1
	Theme.Surface2 = p.Surf2
	Theme.Accent = p.Accent
	Theme.AccentSoft = rl.NewColor(p.Accent.R, p.Accent.G, p.Accent.B, 42)
	Theme.BorderFocus = rl.NewColor(p.Accent.R, p.Accent.G, p.Accent.B, 220)
	Theme.TextPrimary = p.Text
	Theme.TextMuted = p.Muted

	terminal.DefaultBGColor = p.Base
	terminal.DefaultFGColor = p.Text
	terminal.CursorColor = rl.NewColor(p.Accent.R, p.Accent.G, p.Accent.B, 185)
	terminal.SelectionColor = rl.NewColor(p.Accent.R, p.Accent.G, p.Accent.B, 65)
	terminal.ResetANSIPalette()

	applyOverrides := func(ov *config.ColorOverrides) {
		if ov == nil {
			return
		}
		if c, ok := ParseHexColor(ov.Background); ok {
			Theme.Base = c
			terminal.DefaultBGColor = c
		}
		if c, ok := ParseHexColor(ov.Foreground); ok {
			Theme.TextPrimary = c
			terminal.DefaultFGColor = c
		}
		if c, ok := ParseHexColor(ov.Sidebar); ok {
			Theme.Mantle = c
		}
		if c, ok := ParseHexColor(ov.Accent); ok {
			Theme.Accent = c
			Theme.AccentSoft = rl.NewColor(c.R, c.G, c.B, 42)
			Theme.BorderFocus = rl.NewColor(c.R, c.G, c.B, 220)
			terminal.SelectionColor = rl.NewColor(c.R, c.G, c.B, 65)
		}
		if c, ok := ParseHexColor(ov.Cursor); ok {
			terminal.CursorColor = c
		}
		for i, hex := range ov.ANSI {
			if c, ok := ParseHexColor(hex); ok {
				terminal.SetANSIColor(i, c)
			}
		}
	}
	applyOverrides(customBase)
	applyOverrides(overrides)
}
