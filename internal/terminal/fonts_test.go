package terminal

import (
	"testing"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestFontSetHasGlyph(t *testing.T) {
	fs := FontSet{
		RegularGlyphs: map[rune]struct{}{
			'A':      {},
			'\uE0B0': {},
		},
	}

	if !fs.HasGlyph(fs.RegularGlyphs, 'A') {
		t.Error("esperado que 'A' esteja presente")
	}
	if !fs.HasGlyph(fs.RegularGlyphs, '\uE0B0') {
		t.Error("esperado que '\\uE0B0' esteja presente")
	}
	if fs.HasGlyph(fs.RegularGlyphs, '\uF07C') {
		t.Error("esperado que '\\uF07C' esteja ausente")
	}
	// Mapa vazio/nil mantém compatibilidade retornando true
	if !fs.HasGlyph(nil, '\uF07C') {
		t.Error("esperado true quando mapa de glifos é nil")
	}
}

func TestFontSetFindFallbackUsesGlyphSets(t *testing.T) {
	fb1 := rl.Font{Texture: rl.Texture2D{ID: 101}}
	fb2 := rl.Font{Texture: rl.Texture2D{ID: 202}}
	fs := FontSet{
		Fallback: []rl.Font{fb1, fb2},
		FallbackGlyphs: []map[rune]struct{}{
			{'\uE0B0': {}},
			{'\uF07C': {}, '\uF126': {}},
		},
	}

	got, ok := fs.FindFallback('\uF07C')
	if !ok || got.Texture.ID != 202 {
		t.Fatalf("esperado fallback 202 para '\\uF07C', obteve id=%d ok=%v", got.Texture.ID, ok)
	}

	got, ok = fs.FindFallback('\uE0B0')
	if !ok || got.Texture.ID != 101 {
		t.Fatalf("esperado fallback 101 para '\\uE0B0', obteve id=%d ok=%v", got.Texture.ID, ok)
	}

	if _, ok := fs.FindFallback('\u2603'); ok {
		t.Error("esperado false para glifo ausente em todas as fontes de fallback")
	}
}
