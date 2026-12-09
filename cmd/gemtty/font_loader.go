package main

import (
	"gemtty/internal/terminal"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	maxPrimaryAtlasCodepoints  = 5000
	maxFallbackAtlasCodepoints = 4096
)

func loadFontSet(family string, size int) terminal.FontSet {
	var (
		regular       rl.Font
		regularGlyphs map[rune]struct{}
		regularPath   string
		codepoints    []rune
	)

	if resolved := resolveFontPath(family); resolved != "" {
		if data, err := os.ReadFile(resolved); err == nil {
			codepoints = filterCodepointsForAtlas(getTerminalCodepoints(data), maxPrimaryAtlasCodepoints)
			f := rl.LoadFontEx(resolved, int32(size), codepoints, int32(len(codepoints)))
			if f.Texture.ID != 0 {
				rl.SetTextureFilter(f.Texture, rl.FilterBilinear)
				regular = f
				regularGlyphs = runeSliceToSet(codepoints)
				regularPath = resolved
			}
		}
	}

	if regular.Texture.ID == 0 {
		codepoints = filterCodepointsForAtlas(getTerminalCodepoints(fontData), maxPrimaryAtlasCodepoints)
		regular = rl.LoadFontFromMemory(".ttf", fontData, int32(size), codepoints)
		rl.SetTextureFilter(regular.Texture, rl.FilterBilinear)
		regularGlyphs = runeSliceToSet(codepoints)
	}

	baseFamily := strings.TrimSpace(family)
	if baseFamily == "" || regularPath == "" {
		baseFamily = "JetBrains Mono"
	}

	bold, boldGlyphs := loadSystemFontVariant(size, codepoints, baseFamily+":style=Bold", "monospace:style=Bold")
	italic, italicGlyphs := loadSystemFontVariant(size, codepoints, baseFamily+":style=Italic", "monospace:style=Italic")
	boldItalic, boldItalicGlyphs := loadSystemFontVariant(size, codepoints, baseFamily+":style=Bold Italic", "monospace:style=Bold Italic")

	fs := terminal.FontSet{
		Regular:          regular,
		Bold:             bold,
		Italic:           italic,
		BoldItalic:       boldItalic,
		RegularGlyphs:    regularGlyphs,
		BoldGlyphs:       boldGlyphs,
		ItalicGlyphs:     italicGlyphs,
		BoldItalicGlyphs: boldItalicGlyphs,
	}

	fallbackQueries := []string{
		"Symbols Nerd Font Mono",
		"Symbols Nerd Font",
		"Noto Sans Symbols 2",
		"Symbola",
		"DejaVu Sans",
		"Noto Sans CJK SC",
		"Noto Color Emoji",
	}
	seenPaths := make(map[string]bool)
	if regularPath != "" {
		seenPaths[regularPath] = true
	}
	for _, query := range fallbackQueries {
		path := matchFontFile(query)
		if path == "" || seenPaths[path] {
			continue
		}
		seenPaths[path] = true
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		fbCodepoints := filterFallbackCodepoints(data, maxFallbackAtlasCodepoints)
		if len(fbCodepoints) == 0 {
			continue
		}
		f := rl.LoadFontEx(path, int32(size), fbCodepoints, int32(len(fbCodepoints)))
		if f.Texture.ID != 0 {
			rl.SetTextureFilter(f.Texture, rl.FilterBilinear)
			fs.Fallback = append(fs.Fallback, f)
			fs.FallbackGlyphs = append(fs.FallbackGlyphs, runeSliceToSet(fbCodepoints))
		}
	}
	return fs
}

func loadSystemFontVariant(size int, fallbackCodepoints []int32, queries ...string) (rl.Font, map[rune]struct{}) {
	for _, q := range queries {
		path := matchFontFile(q)
		if path == "" {
			continue
		}
		cps := fallbackCodepoints
		if data, err := os.ReadFile(path); err == nil {
			if extracted := filterCodepointsForAtlas(getTerminalCodepoints(data), maxPrimaryAtlasCodepoints); len(extracted) > 0 {
				cps = extracted
			}
		}
		f := rl.LoadFontEx(path, int32(size), cps, int32(len(cps)))
		if f.Texture.ID != 0 {
			rl.SetTextureFilter(f.Texture, rl.FilterBilinear)
			return f, runeSliceToSet(cps)
		}
	}
	return rl.Font{}, nil
}

func resolveFontPath(family string) string {
	family = strings.TrimSpace(family)
	if family == "" {
		return ""
	}
	expanded := family
	if strings.HasPrefix(expanded, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			expanded = filepath.Join(home, expanded[2:])
		}
	}
	if info, err := os.Stat(expanded); err == nil && !info.IsDir() {
		return expanded
	}
	return matchFontFile(family)
}

func matchFontFile(pattern string) string {
	out, err := exec.Command("fc-match", "-f", "%{file}", pattern).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// listAvailableFonts retorna "" (embutida) seguido das famílias monoespaçadas/Nerd Fonts instaladas.
func listAvailableFonts() []string {
	result := []string{""}
	out, err := exec.Command("fc-list", ":spacing=100", "family").Output()
	if err != nil {
		return result
	}
	seen := map[string]bool{"": true}
	var families []string
	for _, line := range strings.Split(string(out), "\n") {
		for _, part := range strings.Split(line, ",") {
			name := strings.TrimSpace(part)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			families = append(families, name)
		}
	}
	sort.Strings(families)
	return append(result, families...)
}
