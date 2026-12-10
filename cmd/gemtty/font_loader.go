package main

import (
	"encoding/binary"
	"gemtty/internal/terminal"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	maxPrimaryAtlasCodepoints = 5000
	fallbackChunkSize         = 2048
	maxGenericFallback        = 8192
	nerdFontPUAThreshold      = 100
)

type fontEntry struct {
	File    string
	Family  string
	Spacing int
}

var (
	systemFontsOnce    sync.Once
	systemFontsEntries []fontEntry
)

func loadFontSet(family string, size int) terminal.FontSet {
	var (
		regular       rl.Font
		regularGlyphs map[rune]struct{}
		regularPath   string
		codepoints    []rune
		primary       []rune
	)

	if resolved := resolveFontPath(family); resolved != "" {
		if data, err := os.ReadFile(resolved); err == nil {
			primary = getTerminalCodepoints(data)
			codepoints = filterCodepointsForAtlas(primary, maxPrimaryAtlasCodepoints)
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
		primary = getTerminalCodepoints(fontData)
		codepoints = filterCodepointsForAtlas(primary, maxPrimaryAtlasCodepoints)
		regular = rl.LoadFontFromMemory(".ttf", fontData, int32(size), codepoints)
		rl.SetTextureFilter(regular.Texture, rl.FilterBilinear)
		regularGlyphs = runeSliceToSet(codepoints)
	}

	baseFamily := strings.TrimSpace(family)
	if baseFamily == "" || regularPath == "" {
		baseFamily = "JetBrains Mono"
	}

	bold, boldGlyphs := loadSystemFontVariant(size, codepoints, baseFamily+":style=Bold")
	italic, italicGlyphs := loadSystemFontVariant(size, codepoints, baseFamily+":style=Italic")
	boldItalic, boldItalicGlyphs := loadSystemFontVariant(size, codepoints, baseFamily+":style=Bold Italic")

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

	// Cópia separada: os glifos de fallback não podem entrar em RegularGlyphs,
	// senão HasGlyph passaria a considerar que a fonte principal cobre tudo.
	loaded := make(map[rune]struct{}, len(regularGlyphs))
	for cp := range regularGlyphs {
		loaded[cp] = struct{}{}
	}

	seenPaths := make(map[string]bool)
	if regularPath != "" {
		seenPaths[regularPath] = true
	}

	// Se a fonte principal já é uma Nerd Font, carregamos os codepoints que não
	// couberam no atlas principal a partir do mesmo arquivo. Assim ícones dos
	// planos suplementares (Arch, por exemplo) continuam disponíveis.
	if regularPath != "" && hasNerdFontGlyphs(primary) {
		loadFallbackFont(&fs, loaded, regularPath, size, fallbackChunkSize, 0)
	} else if nerdFamily := preferredNerdFontFamily(loadSystemFontEntries()); nerdFamily != "" {
		if path := matchFontFile(nerdFamily); path != "" && !seenPaths[path] {
			seenPaths[path] = true
			loadFallbackFont(&fs, loaded, path, size, fallbackChunkSize, 0)
		}
	}

	genericQueries := []string{
		"Noto Sans Symbols 2",
		"Symbola",
		"DejaVu Sans",
		"Noto Sans CJK SC",
		"Noto Color Emoji",
	}
	for _, query := range genericQueries {
		path := matchFontFile(query)
		if path == "" || seenPaths[path] {
			continue
		}
		seenPaths[path] = true
		loadFallbackFont(&fs, loaded, path, size, fallbackChunkSize, maxGenericFallback)
	}
	return fs
}

// loadFallbackFont carrega uma fonte de fallback em blocos de chunkSize
// codepoints. maxCodepoints == 0 significa sem limite (usado para Nerd Fonts).
func loadFallbackFont(fs *terminal.FontSet, loaded map[rune]struct{}, path string, size, chunkSize, maxCodepoints int) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}

	total := 0
	for _, chunk := range fallbackCodepointChunks(data, chunkSize, loaded) {
		if maxCodepoints > 0 {
			remaining := maxCodepoints - total
			if remaining <= 0 {
				break
			}
			if len(chunk) > remaining {
				chunk = chunk[:remaining]
			}
		}
		if len(chunk) == 0 {
			continue
		}

		f := rl.LoadFontEx(path, int32(size), chunk, int32(len(chunk)))
		if f.Texture.ID == 0 {
			continue
		}
		rl.SetTextureFilter(f.Texture, rl.FilterBilinear)
		fs.Fallback = append(fs.Fallback, f)

		glyphs := runeSliceToSet(chunk)
		fs.FallbackGlyphs = append(fs.FallbackGlyphs, glyphs)
		for cp := range glyphs {
			loaded[cp] = struct{}{}
		}
		total += len(chunk)
	}
	return total
}

// hasNerdFontGlyphs distingue uma Nerd Font de uma fonte comum que possui
// apenas alguns poucos símbolos PUA (o Hack, por exemplo, tem só os
// separadores powerline).
func hasNerdFontGlyphs(codepoints []rune) bool {
	count := 0
	for _, cp := range codepoints {
		if isNerdFontPUABMP(cp) || isNerdFontPUASupplementary(cp) {
			count++
			if count >= nerdFontPUAThreshold {
				return true
			}
		}
	}
	return false
}

func loadSystemFontVariant(size int, fallbackCodepoints []rune, query string) (rl.Font, map[rune]struct{}) {
	path := matchFontFile(query)
	if path == "" {
		return rl.Font{}, nil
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

type fcMatchResult struct {
	File   string
	Family string
}

func parseFCMatch(output string) fcMatchResult {
	output = strings.TrimSpace(output)
	parts := strings.SplitN(output, "\t", 2)
	result := fcMatchResult{File: strings.TrimSpace(parts[0])}
	if len(parts) == 2 {
		result.Family = strings.TrimSpace(parts[1])
	}
	return result
}

func normalizeFamily(name string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(name))), " ")
}

func isGenericFontQuery(query string) bool {
	switch normalizeFamily(query) {
	case "monospace", "mono", "sans", "sans-serif", "serif", "cursive", "fantasy", "system-ui", "emoji", "math":
		return true
	}
	return false
}

// normalizeQueryFamily devolve a família pedida, removendo sufixos de estilo.
// Consultas genéricas (monospace, sans...) retornam "" e não são validadas,
// pois o fontconfig pode resolvê-las para qualquer família instalada.
func normalizeQueryFamily(query string) string {
	if idx := strings.Index(query, ":"); idx >= 0 {
		query = query[:idx]
	}
	query = normalizeFamily(query)
	if query == "" || isGenericFontQuery(query) {
		return ""
	}
	return query
}

func familyMatchesQuery(resultFamily, query string) bool {
	wanted := normalizeQueryFamily(query)
	if wanted == "" {
		return true
	}
	for _, family := range strings.Split(resultFamily, ",") {
		if normalizeFamily(family) == wanted {
			return true
		}
	}
	return false
}

// matchFontFile usa o fc-match, mas rejeita resultados que não correspondem à
// família pedida. O fc-match nunca falha: quando a fonte não existe ele devolve
// a melhor alternativa instalada.
func matchFontFile(pattern string) string {
	out, err := exec.Command("fc-match", "-f", "%{file}\t%{family}", pattern).Output()
	if err != nil {
		return ""
	}
	result := parseFCMatch(string(out))
	if result.File == "" {
		return ""
	}
	if !familyMatchesQuery(result.Family, pattern) {
		return ""
	}
	return result.File
}

func parseFontList(output string) []fontEntry {
	var entries []fontEntry
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 2 {
			continue
		}
		file := strings.TrimSpace(parts[0])
		if file == "" {
			continue
		}
		spacing := 0
		if len(parts) == 3 {
			if value, err := strconv.Atoi(strings.TrimSpace(parts[2])); err == nil {
				spacing = value
			}
		}
		for _, family := range strings.Split(parts[1], ",") {
			family = strings.TrimSpace(family)
			if family == "" {
				continue
			}
			entries = append(entries, fontEntry{File: file, Family: family, Spacing: spacing})
		}
	}
	return entries
}

func loadSystemFontEntries() []fontEntry {
	systemFontsOnce.Do(func() {
		out, err := exec.Command("fc-list", "-f", "%{file}\t%{family}\t%{spacing}\n").Output()
		if err != nil {
			return
		}
		systemFontsEntries = parseFontList(string(out))
	})
	return systemFontsEntries
}

// isMonospaceFontFile identifica fontes monoespaçadas pelas métricas do próprio
// arquivo. Muitas fontes mono (inclusive Noto Sans Mono e Nerd Fonts) não
// declaram spacing=100 no fontconfig, então olhamos o flag isFixedPitch da
// tabela post e a proporção PANOSE da tabela OS/2.
func isMonospaceFontFile(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return false
	}
	fileSize := info.Size()

	header := make([]byte, 12)
	if _, err := file.ReadAt(header, 0); err != nil {
		return false
	}

	var base int64
	if string(header[0:4]) == "ttcf" {
		offsetBytes := make([]byte, 4)
		if _, err := file.ReadAt(offsetBytes, 12); err != nil {
			return false
		}
		base = int64(binary.BigEndian.Uint32(offsetBytes))
		if _, err := file.ReadAt(header, base); err != nil {
			return false
		}
	}

	numTables := int(binary.BigEndian.Uint16(header[4:6]))
	if numTables <= 0 || numTables > 4096 {
		return false
	}

	records := make([]byte, numTables*16)
	if _, err := file.ReadAt(records, base+12); err != nil {
		return false
	}

	for tableIdx := 0; tableIdx < numTables; tableIdx++ {
		record := records[tableIdx*16 : (tableIdx+1)*16]
		tag := string(record[0:4])
		offset := int64(binary.BigEndian.Uint32(record[8:12]))
		length := int64(binary.BigEndian.Uint32(record[12:16]))
		if offset < 0 || length < 0 || offset+length > fileSize {
			continue
		}

		switch tag {
		case "post":
			if length < 16 {
				continue
			}
			data := make([]byte, 16)
			if _, err := file.ReadAt(data, offset); err != nil {
				continue
			}
			if binary.BigEndian.Uint32(data[12:16]) != 0 {
				return true
			}
		case "OS/2":
			if length < 42 {
				continue
			}
			panose := make([]byte, 10)
			if _, err := file.ReadAt(panose, offset+32); err != nil {
				continue
			}
			if panose[3] == 9 { // bProportion = monospaced
				return true
			}
		}
	}
	return false
}

func isNerdFontFamily(family string) bool {
	normalized := normalizeFamily(family)
	if strings.Contains(normalized, "nerd font") {
		return true
	}
	tokens := strings.Fields(normalized)
	return len(tokens) > 0 && tokens[len(tokens)-1] == "nf"
}

var preferredNerdFamilies = []string{
	"symbols nerd font mono",
	"symbols nerd font",
	"notosansm nerd font",
	"ubuntumono nerd font",
	"ubuntu nerd font",
}

func nerdFontFamilyScore(family string) int {
	normalized := normalizeFamily(family)
	for idx, preferred := range preferredNerdFamilies {
		if normalized == preferred {
			return idx
		}
	}
	if strings.Contains(normalized, "mono") {
		return len(preferredNerdFamilies)
	}
	return len(preferredNerdFamilies) + 1
}

func prioritizeNerdFamilies(families []string) []string {
	sort.SliceStable(families, func(i, j int) bool {
		scoreI, scoreJ := nerdFontFamilyScore(families[i]), nerdFontFamilyScore(families[j])
		if scoreI != scoreJ {
			return scoreI < scoreJ
		}
		return normalizeFamily(families[i]) < normalizeFamily(families[j])
	})
	return families
}

func preferredNerdFontFamily(entries []fontEntry) string {
	seen := make(map[string]bool)
	var families []string
	for _, entry := range entries {
		key := normalizeFamily(entry.Family)
		if key == "" || seen[key] || !isNerdFontFamily(entry.Family) {
			continue
		}
		seen[key] = true
		families = append(families, entry.Family)
	}
	if len(families) == 0 {
		return ""
	}
	prioritizeNerdFamilies(families)
	return families[0]
}

// availableFontFamilies devolve apenas as famílias monoespaçadas. Usa o
// spacing do fontconfig e, quando ausente, inspeciona as métricas do arquivo.
func availableFontFamilies(entries []fontEntry) []string {
	return availableMonoFontFamilies(entries, isMonospaceFontFile)
}

func availableMonoFontFamilies(entries []fontEntry, isMono func(string) bool) []string {
	displayNames := make(map[string]string)
	familyMono := make(map[string]bool)
	fileMono := make(map[string]bool)

	for _, entry := range entries {
		key := normalizeFamily(entry.Family)
		if key == "" || strings.Contains(key, "emoji") {
			continue
		}
		if _, ok := displayNames[key]; !ok {
			displayNames[key] = entry.Family
		}
		if familyMono[key] {
			continue
		}
		if entry.Spacing == 100 {
			familyMono[key] = true
			continue
		}
		mono, ok := fileMono[entry.File]
		if !ok {
			mono = isMono(entry.File)
			fileMono[entry.File] = mono
		}
		if mono {
			familyMono[key] = true
		}
	}

	families := make([]string, 0, len(familyMono))
	for key := range familyMono {
		families = append(families, displayNames[key])
	}
	sort.Slice(families, func(i, j int) bool {
		left, right := normalizeFamily(families[i]), normalizeFamily(families[j])
		if left == right {
			return families[i] < families[j]
		}
		return left < right
	})
	return families
}

// listAvailableFonts retorna "" (embutida) seguido das famílias
// monoespaçadas instaladas na máquina.
func listAvailableFonts() []string {
	result := []string{""}
	return append(result, availableFontFamilies(loadSystemFontEntries())...)
}
