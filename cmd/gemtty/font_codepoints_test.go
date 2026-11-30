package main

import (
	"slices"
	"testing"
)

func TestGetTerminalCodepointsIncludesBtopAndPromptGlyphs(t *testing.T) {
	codepoints := getTerminalCodepoints(fontData)
	if len(codepoints) < 1000 {
		t.Fatalf("esperado >1000 codepoints extraidos da TTF, obteve %d", len(codepoints))
	}

	required := []rune{
		'A', 'ç', '°', '¹', '²', '³', '⁴',
		'←', '↑', '→', '↓',
		'─', '│', '┌', '┐', '└', '┘', '╭', '╮', '╯', '╰',
		'▀', '▄', '█', '▌', '▐', '░', '▒',
		'■', '▲', '▼', '○',
		'❯', '✓', '✕', '',
	}
	for _, expected := range required {
		if !slices.Contains(codepoints, expected) {
			t.Errorf("codepoint esperado %q (U+%04X) ausente em getTerminalCodepoints", expected, expected)
		}
	}
}

func TestGetTerminalCodepointsFallbackOnInvalidTTF(t *testing.T) {
	codepoints := getTerminalCodepoints([]byte("not-a-ttf"))
	if len(codepoints) == 0 {
		t.Fatal("esperado fallback nao vazio para TTF invalida")
	}
	if !slices.Contains(codepoints, '■') || !slices.Contains(codepoints, '⁴') {
		t.Fatal("fallback deveria conter simbolos de barra e sobrescrito")
	}
}
