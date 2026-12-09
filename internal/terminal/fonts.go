package terminal

import rl "github.com/gen2brain/raylib-go/raylib"

// FontSet agrupa as variantes tipográficas do terminal e fontes de fallback (CJK, emojis, símbolos).
type FontSet struct {
	Regular          rl.Font
	Bold             rl.Font
	Italic           rl.Font
	BoldItalic       rl.Font
	Fallback         []rl.Font
	RegularGlyphs    map[rune]struct{}
	BoldGlyphs       map[rune]struct{}
	ItalicGlyphs     map[rune]struct{}
	BoldItalicGlyphs map[rune]struct{}
	FallbackGlyphs   []map[rune]struct{}
}

// Select retorna a fonte mais adequada para (bold, italic) e indica se é necessário faux-bold.
func (fs FontSet) Select(bold, italic bool) (rl.Font, bool) {
	face, _, fauxBold := fs.SelectWithGlyphs(bold, italic)
	return face, fauxBold
}

// SelectWithGlyphs retorna a fonte, o conjunto de glifos carregados nela e se é necessário faux-bold.
func (fs FontSet) SelectWithGlyphs(bold, italic bool) (rl.Font, map[rune]struct{}, bool) {
	if bold && italic {
		if fs.BoldItalic.Texture.ID != 0 {
			return fs.BoldItalic, fs.BoldItalicGlyphs, false
		}
		if fs.Bold.Texture.ID != 0 {
			return fs.Bold, fs.BoldGlyphs, false
		}
		if fs.Italic.Texture.ID != 0 {
			return fs.Italic, fs.ItalicGlyphs, true
		}
		return fs.Regular, fs.RegularGlyphs, true
	}
	if bold {
		if fs.Bold.Texture.ID != 0 {
			return fs.Bold, fs.BoldGlyphs, false
		}
		return fs.Regular, fs.RegularGlyphs, true
	}
	if italic && fs.Italic.Texture.ID != 0 {
		return fs.Italic, fs.ItalicGlyphs, false
	}
	return fs.Regular, fs.RegularGlyphs, false
}

// HasGlyph verifica se ch foi carregado no conjunto de glifos da fonte.
// Quando o mapa está vazio/nil, assume que a fonte tem o glifo (compatibilidade com testes/mocks).
func (fs FontSet) HasGlyph(glyphs map[rune]struct{}, ch rune) bool {
	if len(glyphs) == 0 {
		return true
	}
	_, ok := glyphs[ch]
	return ok
}

// FindFallback procura um glifo presente nas fontes de fallback carregadas.
func (fs FontSet) FindFallback(ch rune) (rl.Font, bool) {
	for i, f := range fs.Fallback {
		if f.Texture.ID == 0 {
			continue
		}
		if i < len(fs.FallbackGlyphs) && len(fs.FallbackGlyphs[i]) > 0 {
			if _, ok := fs.FallbackGlyphs[i][ch]; ok {
				return f, true
			}
			continue
		}
		if rl.GetGlyphIndex(f, ch) != 0 {
			return f, true
		}
	}
	return rl.Font{}, false
}

// Unload libera todas as texturas de fontes secundárias (e a Regular se válida).
func (fs *FontSet) Unload() {
	if fs.Regular.Texture.ID != 0 {
		rl.UnloadFont(fs.Regular)
	}
	if fs.Bold.Texture.ID != 0 {
		rl.UnloadFont(fs.Bold)
	}
	if fs.Italic.Texture.ID != 0 {
		rl.UnloadFont(fs.Italic)
	}
	if fs.BoldItalic.Texture.ID != 0 {
		rl.UnloadFont(fs.BoldItalic)
	}
	for _, f := range fs.Fallback {
		if f.Texture.ID != 0 {
			rl.UnloadFont(f)
		}
	}
	*fs = FontSet{}
}
