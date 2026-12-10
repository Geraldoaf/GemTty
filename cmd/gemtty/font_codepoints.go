package main

import (
	"encoding/binary"
	"sort"
)

func getTerminalCodepoints(ttfData []byte) []rune {
	extracted := extractTTFCodepoints(ttfData)
	if len(extracted) > 0 {
		return extracted
	}
	return fallbackTerminalCodepoints()
}

func runeSliceToSet(codepoints []rune) map[rune]struct{} {
	set := make(map[rune]struct{}, len(codepoints))
	for _, cp := range codepoints {
		set[cp] = struct{}{}
	}
	return set
}

// filterCodepointsForAtlas limita a quantidade de codepoints para evitar estouro de textura
// no atlas do Raylib, priorizando ASCII/Latin, Box Drawing/Symbols, PUA de Nerd Fonts e BMP.
func filterCodepointsForAtlas(codepoints []rune, maxCount int) []rune {
	if maxCount <= 0 || len(codepoints) <= maxCount {
		return codepoints
	}

	var tier1 []rune // ASCII + Latin + Box Drawing + Block Elements + Geometric/Symbols
	var tier2 []rune // Nerd Font PUA BMP (0xE000..0xF8FF)
	var tier3 []rune // Demais BMP (<= 0xFFFF)
	var tier4 []rune // Suplementares (> 0xFFFF, ex.: Nerd Font MD 0xF0000+)

	for _, cp := range codepoints {
		switch {
		case cp <= 0x024F || (cp >= 0x2000 && cp <= 0x2BFF):
			tier1 = append(tier1, cp)
		case cp >= 0xE000 && cp <= 0xF8FF:
			tier2 = append(tier2, cp)
		case cp <= 0xFFFF:
			tier3 = append(tier3, cp)
		default:
			tier4 = append(tier4, cp)
		}
	}

	result := make([]rune, 0, maxCount)
	appendUpTo := func(src []rune) {
		if len(result) >= maxCount {
			return
		}
		rem := maxCount - len(result)
		if len(src) > rem {
			src = src[:rem]
		}
		result = append(result, src...)
	}

	appendUpTo(tier1)
	appendUpTo(tier2)
	appendUpTo(tier3)
	appendUpTo(tier4)

	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

// isNerdFontPUABMP identifica o bloco BMP da Private Use Area usado por Nerd Fonts.
func isNerdFontPUABMP(cp rune) bool {
	return cp >= 0xE000 && cp <= 0xF8FF
}

// isNerdFontPUASupplementary identifica os planos suplementares usados pelas
// Nerd Fonts modernas (Material Design Icons, por exemplo).
func isNerdFontPUASupplementary(cp rune) bool {
	return (cp >= 0xF0000 && cp <= 0xFFFFD) || (cp >= 0x100000 && cp <= 0x10FFFD)
}

func isSymbolOrBoxCodepoint(cp rune) bool {
	return cp >= 0x2000 && cp <= 0x2BFF
}

// prioritizeFallbackCodepoints reordena uma lista de fallback para carregar
// primeiro os glifos de Nerd Fonts. Isso garante que ícones de linguagem,
// distribuições e branches nunca sejam descartados por limites de atlas.
func prioritizeFallbackCodepoints(codepoints []rune) []rune {
	var (
		puaBMP  []rune
		puaSupp []rune
		symbols []rune
		other   []rune
	)

	for _, cp := range codepoints {
		switch {
		case isNerdFontPUABMP(cp):
			puaBMP = append(puaBMP, cp)
		case isNerdFontPUASupplementary(cp):
			puaSupp = append(puaSupp, cp)
		case isSymbolOrBoxCodepoint(cp):
			symbols = append(symbols, cp)
		default:
			other = append(other, cp)
		}
	}

	result := make([]rune, 0, len(codepoints))
	result = append(result, puaBMP...)
	result = append(result, puaSupp...)
	result = append(result, symbols...)
	result = append(result, other...)
	return result
}

// chunkCodepoints divide os codepoints em blocos com tamanho fixo para que cada
// textura de atlas do Raylib fique em um tamanho seguro.
func chunkCodepoints(codepoints []rune, chunkSize int) [][]rune {
	if chunkSize <= 0 || len(codepoints) == 0 {
		return nil
	}

	chunks := make([][]rune, 0, (len(codepoints)+chunkSize-1)/chunkSize)
	for start := 0; start < len(codepoints); start += chunkSize {
		end := start + chunkSize
		if end > len(codepoints) {
			end = len(codepoints)
		}
		chunks = append(chunks, codepoints[start:end])
	}
	return chunks
}

// fallbackCodepointChunks extrai os codepoints não-ASCII de uma fonte de
// fallback, remove os que já foram carregados e devolve os restantes em blocos
// priorizados para Nerd Fonts.
func fallbackCodepointChunks(ttfData []byte, chunkSize int, alreadyLoaded map[rune]struct{}) [][]rune {
	extracted := extractTTFCodepoints(ttfData)
	if len(extracted) == 0 {
		return nil
	}

	nonASCII := make([]rune, 0, len(extracted))
	for _, cp := range extracted {
		if cp < 0x00A0 {
			continue
		}
		if alreadyLoaded != nil {
			if _, ok := alreadyLoaded[cp]; ok {
				continue
			}
		}
		nonASCII = append(nonASCII, cp)
	}
	return chunkCodepoints(prioritizeFallbackCodepoints(nonASCII), chunkSize)
}

func fallbackTerminalCodepoints() []rune {
	ranges := [][2]rune{
		{0x0020, 0x024F},
		{0x2000, 0x20CF},
		{0x2190, 0x21FF},
		{0x2500, 0x25FF},
		{0x2600, 0x27BF},
		{0xE0A0, 0xE0D4},
	}

	var codepoints []rune
	for _, span := range ranges {
		for codepoint := span[0]; codepoint <= span[1]; codepoint++ {
			codepoints = append(codepoints, codepoint)
		}
	}
	return codepoints
}

func extractTTFCodepoints(ttfData []byte) []rune {
	cmapData, ok := findSFNTTable(ttfData, "cmap")
	if !ok || len(cmapData) < 4 {
		return nil
	}

	numSubtables := int(binary.BigEndian.Uint16(cmapData[2:4]))
	if len(cmapData) < 4+numSubtables*8 {
		return nil
	}

	seen := make(map[rune]struct{}, 1500)
	for subIdx := 0; subIdx < numSubtables; subIdx++ {
		recOffset := 4 + subIdx*8
		platformID := binary.BigEndian.Uint16(cmapData[recOffset : recOffset+2])
		encodingID := binary.BigEndian.Uint16(cmapData[recOffset+2 : recOffset+4])
		subOffset := int(binary.BigEndian.Uint32(cmapData[recOffset+4 : recOffset+8]))

		if !isUnicodeCmapEncoding(platformID, encodingID) {
			continue
		}
		if subOffset < 0 || subOffset+2 > len(cmapData) {
			continue
		}

		subData := cmapData[subOffset:]
		format := binary.BigEndian.Uint16(subData[0:2])
		switch format {
		case 4:
			parseCmapFormat4(subData, seen)
		case 12:
			parseCmapFormat12(subData, seen)
		}
	}

	if len(seen) == 0 {
		return nil
	}

	result := make([]rune, 0, len(seen))
	for codepoint := range seen {
		result = append(result, codepoint)
	}
	sort.Slice(result, func(leftIdx, rightIdx int) bool {
		return result[leftIdx] < result[rightIdx]
	})
	return result
}

func isUnicodeCmapEncoding(platformID, encodingID uint16) bool {
	if platformID == 0 {
		return true
	}
	return platformID == 3 && (encodingID == 1 || encodingID == 10)
}

func findSFNTTable(ttfData []byte, targetTag string) ([]byte, bool) {
	if len(ttfData) < 12 || len(targetTag) != 4 {
		return nil, false
	}
	numTables := int(binary.BigEndian.Uint16(ttfData[4:6]))
	if len(ttfData) < 12+numTables*16 {
		return nil, false
	}

	for tableIdx := 0; tableIdx < numTables; tableIdx++ {
		recOffset := 12 + tableIdx*16
		tag := string(ttfData[recOffset : recOffset+4])
		if tag != targetTag {
			continue
		}
		offset := int(binary.BigEndian.Uint32(ttfData[recOffset+8 : recOffset+12]))
		length := int(binary.BigEndian.Uint32(ttfData[recOffset+12 : recOffset+16]))
		if offset < 0 || length < 0 || offset+length > len(ttfData) {
			return nil, false
		}
		return ttfData[offset : offset+length], true
	}
	return nil, false
}

func parseCmapFormat4(subData []byte, seen map[rune]struct{}) {
	if len(subData) < 16 {
		return
	}
	segCountX2 := int(binary.BigEndian.Uint16(subData[6:8]))
	segCount := segCountX2 / 2
	if segCount <= 0 {
		return
	}

	endCodesOffset := 14
	startCodesOffset := endCodesOffset + 2*segCount + 2
	idDeltasOffset := startCodesOffset + 2*segCount
	idRangeOffsetBase := idDeltasOffset + 2*segCount
	if len(subData) < idRangeOffsetBase+2*segCount {
		return
	}

	for segIdx := 0; segIdx < segCount; segIdx++ {
		endCode := binary.BigEndian.Uint16(subData[endCodesOffset+2*segIdx : endCodesOffset+2*segIdx+2])
		startCode := binary.BigEndian.Uint16(subData[startCodesOffset+2*segIdx : startCodesOffset+2*segIdx+2])
		if startCode == 0xFFFF && endCode == 0xFFFF {
			break
		}

		idDelta := int32(int16(binary.BigEndian.Uint16(subData[idDeltasOffset+2*segIdx : idDeltasOffset+2*segIdx+2])))
		rangeFieldOffset := idRangeOffsetBase + 2*segIdx
		rangeOffset := int(binary.BigEndian.Uint16(subData[rangeFieldOffset : rangeFieldOffset+2]))

		for code := uint32(startCode); code <= uint32(endCode); code++ {
			if code < 32 {
				continue
			}
			var glyphID uint16
			if rangeOffset == 0 {
				glyphID = uint16(int32(code) + idDelta)
			} else {
				glyphPos := rangeFieldOffset + rangeOffset + 2*int(code-uint32(startCode))
				if glyphPos < 0 || glyphPos+2 > len(subData) {
					continue
				}
				rawGlyph := binary.BigEndian.Uint16(subData[glyphPos : glyphPos+2])
				if rawGlyph != 0 {
					glyphID = uint16(int32(rawGlyph) + idDelta)
				}
			}
			if glyphID != 0 {
				seen[rune(code)] = struct{}{}
			}
		}
	}
}

func parseCmapFormat12(subData []byte, seen map[rune]struct{}) {
	if len(subData) < 16 {
		return
	}
	numGroups := int(binary.BigEndian.Uint32(subData[12:16]))
	if numGroups <= 0 || len(subData) < 16+numGroups*12 {
		return
	}

	for groupIdx := 0; groupIdx < numGroups; groupIdx++ {
		groupOffset := 16 + groupIdx*12
		startCode := binary.BigEndian.Uint32(subData[groupOffset : groupOffset+4])
		endCode := binary.BigEndian.Uint32(subData[groupOffset+4 : groupOffset+8])
		if endCode > 0x10FFFF {
			endCode = 0x10FFFF
		}
		if startCode > endCode {
			continue
		}
		for code := startCode; code <= endCode; code++ {
			if code < 32 {
				continue
			}
			seen[rune(code)] = struct{}{}
		}
	}
}
