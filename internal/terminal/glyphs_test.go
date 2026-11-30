package terminal

import "testing"

func TestIsProceduralGlyph(t *testing.T) {
	if !isProceduralGlyph('⠀') || !isProceduralGlyph('⣿') || !isProceduralGlyph('↵') {
		t.Fatal("esperado que Braille (U+2800..U+28FF) e U+21B5 sejam tratados como procedurais")
	}
	if isProceduralGlyph('A') || isProceduralGlyph('─') || isProceduralGlyph('■') {
		t.Fatal("glifos padrao da fonte nao devem ser tratados como procedurais")
	}
}

func TestBrailleDotRectsBitMapping(t *testing.T) {
	if rects := brailleDotRects('⠀', 0, 0, 10, 20); len(rects) != 0 {
		t.Fatalf("esperado 0 pontos para Braille vazio U+2800, obteve %d", len(rects))
	}

	full := brailleDotRects('⣿', 0, 0, 10, 20)
	if len(full) != 8 {
		t.Fatalf("esperado 8 pontos para Braille cheio U+28FF, obteve %d", len(full))
	}

	// Ponto 1 (0x01): coluna esquerda, linha topo
	topLeft := brailleDotRects('⠁', 0, 0, 10, 20)
	// Ponto 8 (0x80): coluna direita, linha base
	bottomRight := brailleDotRects('⢀', 0, 0, 10, 20)
	if len(topLeft) != 1 || len(bottomRight) != 1 {
		t.Fatalf("esperado 1 ponto para glifos unitarios, obteve %d e %d", len(topLeft), len(bottomRight))
	}
	if topLeft[0].x >= bottomRight[0].x || topLeft[0].y >= bottomRight[0].y {
		t.Fatalf("mapeamento Braille incorreto: topLeft=%+v bottomRight=%+v", topLeft[0], bottomRight[0])
	}

	// Verifica que todos os pontos permanecem dentro da celula
	for _, rect := range full {
		if rect.x < 0 || rect.y < 0 || rect.x+rect.w > 10 || rect.y+rect.h > 20 {
			t.Errorf("ponto Braille saiu da celula 10x20: %+v", rect)
		}
	}
}

func TestReturnArrowRectsWithinCell(t *testing.T) {
	rects := returnArrowRects(100, 200, 11, 22)
	if len(rects) < 4 {
		t.Fatalf("esperado retangulos suficientes para U+21B5, obteve %d", len(rects))
	}
	for _, rect := range rects {
		if rect.x < 100 || rect.y < 200 || rect.x+rect.w > 111 || rect.y+rect.h > 222 {
			t.Errorf("seta U+21B5 fora dos limites da celula: %+v", rect)
		}
	}
}
