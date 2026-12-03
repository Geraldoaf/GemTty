package main

import (
	"gemtty/internal/terminal"
	"os/exec"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func loadFontSet(size int) terminal.FontSet {
	codepoints := getTerminalCodepoints(fontData)
	regular := rl.LoadFontFromMemory(".ttf", fontData, int32(size), codepoints)
	rl.SetTextureFilter(regular.Texture, rl.FilterBilinear)

	fs := terminal.FontSet{
		Regular:    regular,
		Bold:       loadSystemFontVariant(size, codepoints, "JetBrains Mono:style=Bold", "monospace:style=Bold"),
		Italic:     loadSystemFontVariant(size, codepoints, "JetBrains Mono:style=Italic", "monospace:style=Italic"),
		BoldItalic: loadSystemFontVariant(size, codepoints, "JetBrains Mono:style=Bold Italic", "monospace:style=Bold Italic"),
	}

	fallbackQueries := []string{
		"Noto Sans CJK SC",
		"Noto Color Emoji",
		"Symbola",
		"DejaVu Sans",
	}
	seenPaths := make(map[string]bool)
	for _, query := range fallbackQueries {
		path := matchFontFile(query)
		if path == "" || seenPaths[path] {
			continue
		}
		seenPaths[path] = true
		f := rl.LoadFontEx(path, int32(size), nil, 0)
		if f.Texture.ID != 0 {
			rl.SetTextureFilter(f.Texture, rl.FilterBilinear)
			fs.Fallback = append(fs.Fallback, f)
		}
	}
	return fs
}

func loadSystemFontVariant(size int, codepoints []int32, queries ...string) rl.Font {
	for _, q := range queries {
		path := matchFontFile(q)
		if path == "" {
			continue
		}
		f := rl.LoadFontEx(path, int32(size), codepoints, int32(len(codepoints)))
		if f.Texture.ID != 0 {
			rl.SetTextureFilter(f.Texture, rl.FilterBilinear)
			return f
		}
	}
	return rl.Font{}
}

func matchFontFile(pattern string) string {
	out, err := exec.Command("fc-match", "-f", "%{file}", pattern).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
