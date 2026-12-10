package main

import (
	"slices"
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
	output := "/fonts/Hack-Regular.ttf\tHack\n" +
		"/fonts/Hack-Bold.ttf\tHack\n" +
		"/fonts/Noto.ttf\tNotoSansM Nerd Font,NotoSansM NF\n" +
		"/fonts/Ubuntu.ttf\tUbuntu Nerd Font\n"
	entries := parseFontList(output)
	if len(entries) != 5 {
		t.Fatalf("esperado 5 entradas, obteve %d", len(entries))
	}

	families := availableFontFamilies(entries)
	want := []string{"Hack", "NotoSansM Nerd Font", "NotoSansM NF", "Ubuntu Nerd Font"}
	if !slices.Equal(families, want) {
		t.Fatalf("famílias = %v, esperado %v", families, want)
	}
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
