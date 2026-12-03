package terminal

import rl "github.com/gen2brain/raylib-go/raylib"

// FontSet agrupa as variantes tipográficas do terminal e fontes de fallback (CJK, emojis, símbolos).
type FontSet struct {
	Regular    rl.Font
	Bold       rl.Font
	Italic     rl.Font
	BoldItalic rl.Font
	Fallback   []rl.Font
}

// Select retorna a fonte mais adequada para (bold, italic) e indica se é necessário faux-bold.
func (fs FontSet) Select(bold, italic bool) (rl.Font, bool) {
	if bold && italic {
		if fs.BoldItalic.Texture.ID != 0 {
			return fs.BoldItalic, false
		}
		if fs.Bold.Texture.ID != 0 {
			return fs.Bold, false
		}
		if fs.Italic.Texture.ID != 0 {
			return fs.Italic, true
		}
		return fs.Regular, true
	}
	if bold {
		if fs.Bold.Texture.ID != 0 {
			return fs.Bold, false
		}
		return fs.Regular, true
	}
	if italic && fs.Italic.Texture.ID != 0 {
		return fs.Italic, false
	}
	return fs.Regular, false
}

// FindFallback procura um glifo presente nas fontes de fallback carregadas.
func (fs FontSet) FindFallback(ch rune) (rl.Font, bool) {
	for _, f := range fs.Fallback {
		if f.Texture.ID == 0 {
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
