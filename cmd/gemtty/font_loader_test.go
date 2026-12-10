package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"
)

func TestParseFCMatch(t *testing.T) {
	result := parseFCMatch("/usr/share/fonts/TTF/Hack-Regular.ttf\tHack\n")
	if result.File != "/usr/share/fonts/TTF/Hack-Regular.ttf" {
		t.Fatalf("arquivo inesperado: %q", result.File)
	}
	if result.Family != "Hack" {
		t.Fatalf("família inesperada: %q", result.Family)
	}

	single := parseFCMatch("/tmp/font.ttf")
	if single.File != "/tmp/font.ttf" || single.Family != "" {
		t.Fatalf("resultado inesperado sem tab: %+v", single)
	}
}

func TestFamilyMatchesQueryRejectsFallback(t *testing.T) {
	cases := []struct {
		resultFamily string
		query        string
		want         bool
	}{
		{"Noto Sans Mono", "Symbols Nerd Font Mono", false},
		{"Noto Sans", "Symbols Nerd Font", false},
		{"Noto Sans", "DejaVu Sans", false},
		{"NotoSansM Nerd Font,NotoSansM NF", "NotoSansM Nerd Font", true},
		{"Hack", "Hack:style=Bold", true},
		{"Noto Sans Mono", "monospace:style=Bold", true},
		{"Noto Sans", "sans", true},
	}
	for _, tc := range cases {
		if got := familyMatchesQuery(tc.resultFamily, tc.query); got != tc.want {
			t.Errorf("familyMatchesQuery(%q, %q) = %v, esperado %v", tc.resultFamily, tc.query, got, tc.want)
		}
	}
}

func TestIsNerdFontFamily(t *testing.T) {
	cases := map[string]bool{
		"NotoSansM Nerd Font": true,
		"NotoSansM NF":        true,
		"Ubuntu Nerd Font":    true,
		"Hack":                false,
		"Noto Sans":           false,
		"NF Sans":             false,
	}
	for family, want := range cases {
		if got := isNerdFontFamily(family); got != want {
			t.Errorf("isNerdFontFamily(%q) = %v, esperado %v", family, got, want)
		}
	}
}

func TestPreferredNerdFontFamilyOrder(t *testing.T) {
	entries := []fontEntry{
		{File: "/fonts/ubuntu.ttf", Family: "Ubuntu Nerd Font"},
		{File: "/fonts/noto.ttf", Family: "NotoSansM Nerd Font"},
		{File: "/fonts/symbols.ttf", Family: "Symbols Nerd Font"},
		{File: "/fonts/hack.ttf", Family: "Hack"},
	}
	if got := preferredNerdFontFamily(entries); got != "Symbols Nerd Font" {
		t.Fatalf("esperado Symbols Nerd Font, obteve %q", got)
	}

	entries = append(entries, fontEntry{File: "/fonts/symbols-mono.ttf", Family: "Symbols Nerd Font Mono"})
	if got := preferredNerdFontFamily(entries); got != "Symbols Nerd Font Mono" {
		t.Fatalf("esperado Symbols Nerd Font Mono, obteve %q", got)
	}

	if got := preferredNerdFontFamily([]fontEntry{{Family: "Hack"}}); got != "" {
		t.Fatalf("esperado nenhuma Nerd Font, obteve %q", got)
	}
}

func TestParseFontListAndAvailableFamilies(t *testing.T) {
	output := "/fonts/Hack-Regular.ttf\tHack\t100\n" +
		"/fonts/Hack-Bold.ttf\tHack\t100\n" +
		"/fonts/Noto.ttf\tNotoSansM Nerd Font,NotoSansM NF\t\n" +
		"/fonts/Ubuntu.ttf\tUbuntu Nerd Font\t\n" +
		"/fonts/Proportional.ttf\tProportional\t\n" +
		"/fonts/Emoji.ttf\tNoto Color Emoji\t100\n"
	entries := parseFontList(output)
	if len(entries) != 7 {
		t.Fatalf("esperado 7 entradas, obteve %d", len(entries))
	}
	if entries[0].Spacing != 100 {
		t.Fatalf("spacing esperado 100, obteve %d", entries[0].Spacing)
	}
	if entries[2].Spacing != 0 {
		t.Fatalf("spacing esperado 0, obteve %d", entries[2].Spacing)
	}

	monoByFile := map[string]bool{
		"/fonts/Noto.ttf": true,
	}
	families := availableMonoFontFamilies(entries, func(path string) bool {
		return monoByFile[path]
	})
	want := []string{"Hack", "NotoSansM Nerd Font", "NotoSansM NF"}
	if !slices.Equal(families, want) {
		t.Fatalf("famílias mono = %v, esperado %v", families, want)
	}
}

func TestIsMonospaceFontFile(t *testing.T) {
	postFixed := make([]byte, 16)
	binary.BigEndian.PutUint32(postFixed[0:4], 0x00020000)
	binary.BigEndian.PutUint32(postFixed[12:16], 1)

	panoseMono := make([]byte, 42)
	panoseMono[32+3] = 9

	postProportional := make([]byte, 16)
	binary.BigEndian.PutUint32(postProportional[0:4], 0x00020000)

	cases := []struct {
		name   string
		tables map[string][]byte
		want   bool
	}{
		{"post fixed pitch", map[string][]byte{"post": postFixed}, true},
		{"panose monospaced", map[string][]byte{"OS/2": panoseMono}, true},
		{"proportional", map[string][]byte{"post": postProportional, "OS/2": make([]byte, 42)}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeTestFont(t, tc.tables)
			if got := isMonospaceFontFile(path); got != tc.want {
				t.Fatalf("isMonospaceFontFile() = %v, esperado %v", got, tc.want)
			}
		})
	}
}

func writeTestFont(t *testing.T, tables map[string][]byte) string {
	t.Helper()

	tags := make([]string, 0, len(tables))
	for tag := range tables {
		tags = append(tags, tag)
	}
	sort.Strings(tags)

	const headerSize = 12
	directorySize := headerSize + len(tags)*16
	content := make([]byte, directorySize)
	binary.BigEndian.PutUint32(content[0:4], 0x00010000)
	binary.BigEndian.PutUint16(content[4:6], uint16(len(tags)))

	offset := directorySize
	for idx, tag := range tags {
		record := content[headerSize+idx*16 : headerSize+(idx+1)*16]
		copy(record[0:4], tag)
		binary.BigEndian.PutUint32(record[8:12], uint32(offset))
		binary.BigEndian.PutUint32(record[12:16], uint32(len(tables[tag])))
		offset += len(tables[tag])
	}
	for _, tag := range tags {
		content = append(content, tables[tag]...)
	}

	path := filepath.Join(t.TempDir(), "test.ttf")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHasNerdFontGlyphs(t *testing.T) {
	var few []rune
	for cp := rune(0xE0A0); cp < 0xE0A7; cp++ {
		few = append(few, cp)
	}
	if hasNerdFontGlyphs(few) {
		t.Fatal("fonte com poucos símbolos PUA não deveria ser tratada como Nerd Font")
	}

	var many []rune
	for cp := rune(0xE000); cp < 0xE000+nerdFontPUAThreshold; cp++ {
		many = append(many, cp)
	}
	if !hasNerdFontGlyphs(many) {
		t.Fatal("fonte com muitos símbolos PUA deveria ser tratada como Nerd Font")
	}

	var supplementary []rune
	for cp := rune(0xF0000); cp < 0xF0000+nerdFontPUAThreshold; cp++ {
		supplementary = append(supplementary, cp)
	}
	if !hasNerdFontGlyphs(supplementary) {
		t.Fatal("fonte com PUA suplementar deveria ser tratada como Nerd Font")
	}
}
