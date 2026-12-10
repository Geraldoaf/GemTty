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

func TestPrioritizeFallbackCodepoints(t *testing.T) {
	input := []rune{0x00E9, 0x1F600, 0x2500, 0xF0001, 0xE627}
	got := prioritizeFallbackCodepoints(input)
	want := []rune{0xE627, 0xF0001, 0x2500, 0x00E9, 0x1F600}
	if !slices.Equal(got, want) {
		t.Fatalf("ordem = %U, esperado %U", got, want)
	}
}

func TestChunkCodepoints(t *testing.T) {
	input := make([]rune, 123)
	for i := range input {
		input[i] = rune(0x100 + i)
	}

	chunks := chunkCodepoints(input, 50)
	if len(chunks) != 3 {
		t.Fatalf("esperado 3 chunks, obteve %d", len(chunks))
	}
	var sizes []int
	for _, chunk := range chunks {
		sizes = append(sizes, len(chunk))
	}
	if !slices.Equal(sizes, []int{50, 50, 23}) {
		t.Fatalf("tamanhos = %v, esperado [50 50 23]", sizes)
	}

	var joined []rune
	for _, chunk := range chunks {
		joined = append(joined, chunk...)
	}
	if !slices.Equal(joined, input) {
		t.Fatal("chunks deveriam preservar todos os codepoints e a ordem")
	}
	if chunkCodepoints(nil, 10) != nil || chunkCodepoints(input, 0) != nil {
		t.Fatal("entradas vazias ou chunkSize inválido deveriam retornar nil")
	}
}

func TestFallbackCodepointChunksSkipsLoaded(t *testing.T) {
	codepoints := getTerminalCodepoints(fontData)
	var pua rune
	for _, cp := range codepoints {
		if cp >= 0xE000 && cp <= 0xF8FF {
			pua = cp
			break
		}
	}
	if pua == 0 {
		t.Skip("fonte embutida não possui PUA para testar")
	}

	loaded := map[rune]struct{}{pua: {}}
	chunks := fallbackCodepointChunks(fontData, 512, loaded)
	if len(chunks) == 0 {
		t.Fatal("esperado chunks de fallback")
	}
	for _, chunk := range chunks {
		if len(chunk) > 512 {
			t.Fatalf("chunk com %d codepoints excede o limite de 512", len(chunk))
		}
		if slices.Contains(chunk, pua) {
			t.Fatalf("codepoint U+%04X já carregado não deveria aparecer no fallback", pua)
		}
	}
}

func TestFilterCodepointsForAtlasPreservesNerdFontPUA(t *testing.T) {
	input := []rune{'A', ' ', '─', '\uE0B0', '\uE718', '\uF07C', '\uF126', 0xF0001}
	for cp := rune(0x3000); cp < 0x3050; cp++ {
		input = append(input, cp)
	}

	filtered := filterCodepointsForAtlas(input, 20)
	if len(filtered) != 20 {
		t.Fatalf("esperado 20 codepoints, obteve %d", len(filtered))
	}
	for _, nf := range []rune{'A', '─', '\uE0B0', '\uE718', '\uF07C', '\uF126'} {
		if !slices.Contains(filtered, nf) {
			t.Errorf("codepoint Nerd Font/básico U+%04X deveria ter sido preservado", nf)
		}
	}
}
